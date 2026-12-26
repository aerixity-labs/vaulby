// Package migrate moves a setup made under the old name, get-reflect, to Vaulby's config dir,
// agent and log. Commands that change things run it first; it is a no-op once done.
package migrate

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"syscall"

	"github.com/joho/godotenv"

	"github.com/aerixity-labs/vaulby/internal/config"
	"github.com/aerixity-labs/vaulby/internal/execx"
	"github.com/aerixity-labs/vaulby/internal/fsutil"
	"github.com/aerixity-labs/vaulby/internal/launchd"
	"github.com/aerixity-labs/vaulby/internal/schedule"
	"github.com/aerixity-labs/vaulby/internal/setup"
)

// LegacyLabel is the launchd label the agent had under the old name.
const LegacyLabel = "com.user.get-reflect"

// LegacyDir is the config dir under the old name.
func LegacyDir() string { return filepath.Join(config.Home(), ".config", "get-reflect") }

// LegacyAgentPath is where the old agent's plist is installed.
func LegacyAgentPath() string {
	return filepath.Join(config.Home(), "Library", "LaunchAgents", LegacyLabel+".plist")
}

// LegacyLogPath is the old agent's log file.
func LegacyLogPath() string {
	return filepath.Join(config.Home(), "Library", "Logs", "get-reflect.log")
}

// LegacyDefaultBackupRoot is where backups went by default under the old name.
func LegacyDefaultBackupRoot() string {
	return filepath.Join(config.Home(), "Library", "Mobile Documents", "com~apple~CloudDocs",
		"Documents", "security", "get-reflect-backups")
}

// result says what run moved: the old config.env, and the old agent.
type result struct {
	Config bool
	Agent  bool
}

// Run moves an old setup over. With no program (a `go run` binary) it only copies the config,
// leaving the old agent and dir so scheduled backups keep running.
func Run(ctx context.Context, runner execx.Runner, program string) error {
	_, err := run(ctx, runner, program)

	return err
}

func run(ctx context.Context, runner execx.Runner, program string) (result, error) {
	if !exists(filepath.Join(LegacyDir(), "config.env")) && !exists(LegacyAgentPath()) {
		return result{}, nil
	}

	if err := os.MkdirAll(config.Dir(), fsutil.DirMode); err != nil {
		return result{}, fmt.Errorf("create %s: %w", config.Dir(), err)
	}

	// The app starts several engine processes at once; only one may move things.
	unlock, err := lock(filepath.Join(config.Dir(), ".migrate.lock"))
	if err != nil {
		return result{}, err
	}
	defer unlock()

	var res result

	if !exists(config.FilePath()) && exists(filepath.Join(LegacyDir(), "config.env")) {
		if err := copyConfig(); err != nil {
			return res, err
		}

		res.Config = true
	}

	if exists(LegacyAgentPath()) {
		if program == "" && !exists(launchd.AgentPath()) {
			return res, nil
		}

		if err := replaceAgent(ctx, runner, program); err != nil {
			return res, err
		}

		res.Agent = true
	}

	moveLog()

	// The old dir holds a copy of the token; nothing reads it any more.
	if err := os.RemoveAll(LegacyDir()); err != nil {
		return res, fmt.Errorf("remove %s: %w", LegacyDir(), err)
	}

	return res, nil
}

// copyConfig copies config.env byte for byte. A setup on the old default backup folder gets it
// written in, so its backups, history and gate stay where they are.
func copyConfig() error {
	src := filepath.Join(LegacyDir(), "config.env")

	data, err := os.ReadFile(filepath.Clean(src))
	if err != nil {
		return fmt.Errorf("read %s: %w", src, err)
	}

	values, err := godotenv.UnmarshalBytes(data)
	if err != nil {
		return fmt.Errorf("parse %s: %w", src, err)
	}

	if strings.TrimSpace(values[config.EnvBackupPath]) == "" {
		text := strings.TrimRight(string(data), "\n")
		text += "\n\n# Backup destination directory\n" + config.EnvBackupPath + "=" + LegacyDefaultBackupRoot() + "\n"
		data = []byte(text)
	}

	if err := fsutil.WriteOwnerOnly(config.FilePath(), data); err != nil {
		return err
	}

	lastRun := filepath.Join(LegacyDir(), "last-run.json")
	if exists(lastRun) && !exists(config.LastRunPath()) {
		run, err := os.ReadFile(filepath.Clean(lastRun))
		if err != nil {
			return fmt.Errorf("read %s: %w", lastRun, err)
		}

		if err := fsutil.WriteOwnerOnly(config.LastRunPath(), run); err != nil {
			return err
		}
	}

	return nil
}

// The new agent keeps the old one's calendar, unless Vaulby already installed its own.
func replaceAgent(ctx context.Context, runner execx.Runner, program string) error {
	if exists(launchd.AgentPath()) {
		return removeLegacyAgent(ctx, runner)
	}

	data, err := os.ReadFile(filepath.Clean(LegacyAgentPath()))
	if err != nil {
		return fmt.Errorf("read %s: %w", LegacyAgentPath(), err)
	}

	old, err := launchd.Parse(data)
	if err != nil {
		return fmt.Errorf("parse %s: %w", LegacyAgentPath(), err)
	}

	if _, err := setup.InstallAgent(ctx, runner, program, schedule.FromCalendarInterval(old.StartCalendarInterval, 0)); err != nil {
		return fmt.Errorf("install agent: %w", err)
	}

	return removeLegacyAgent(ctx, runner)
}

func removeLegacyAgent(ctx context.Context, runner execx.Runner) error {
	// Unload fails when the old agent is not loaded; removing its plist is what matters.
	_, _ = runner.Run(ctx, execx.Cmd{Name: "launchctl", Args: []string{"unload", LegacyAgentPath()}})

	if err := os.Remove(LegacyAgentPath()); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove %s: %w", LegacyAgentPath(), err)
	}

	return nil
}

// The log is a convenience; when it can't move, the old file simply stays.
func moveLog() {
	if exists(LegacyLogPath()) && !exists(launchd.LogPath()) {
		_ = os.Rename(LegacyLogPath(), launchd.LogPath())
	}
}

func lock(path string) (func(), error) {
	f, err := os.OpenFile(filepath.Clean(path), os.O_CREATE|os.O_RDWR, fsutil.FileMode)
	if err != nil {
		return nil, fmt.Errorf("open %s: %w", path, err)
	}

	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX); err != nil {
		_ = f.Close()

		return nil, fmt.Errorf("lock %s: %w", path, err)
	}

	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		_ = f.Close()
	}, nil
}

func exists(path string) bool {
	_, err := os.Stat(path)

	return err == nil
}
