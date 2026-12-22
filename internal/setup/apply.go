// Package setup writes the config file and installs the scheduled agent. Apply is the
// non-interactive core shared by the terminal wizard and the app (`configure --json`).
package setup

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/aerixity-labs/vaulby/internal/apperr"
	"github.com/aerixity-labs/vaulby/internal/config"
	"github.com/aerixity-labs/vaulby/internal/execx"
	"github.com/aerixity-labs/vaulby/internal/launchd"
	"github.com/aerixity-labs/vaulby/internal/retention"
	"github.com/aerixity-labs/vaulby/internal/schedule"
	"github.com/aerixity-labs/vaulby/internal/ui"
)

// Input is everything setup needs. An empty Token keeps the saved one. A nil
// Retention turns automatic removal of old backups off.
type Input struct {
	Token      string            `json:"token,omitempty"`
	BackupPath string            `json:"backupPath"`
	Schedule   schedule.Schedule `json:"schedule"`
	Retention  *retention.Policy `json:"retention"`
}

// Result describes what Apply installed.
type Result struct {
	ConfigPath   string            `json:"configPath"`
	AgentPath    string            `json:"agentPath"`
	BackupPath   string            `json:"backupPath"`
	Schedule     string            `json:"schedule"`
	IntervalDays int               `json:"intervalDays"`
	Retention    *retention.Policy `json:"retention"`
	Program      string            `json:"program"`
}

// pathEnv is the PATH the agent runs with: Homebrew's prefixes, where `op`
// lives, then the system directories.
const pathEnv = "/opt/homebrew/bin:/usr/local/bin:/usr/bin:/bin"

// assertMacOS fails on any other system: scheduling is built on launchd.
func assertMacOS() error {
	if runtime.GOOS != "darwin" {
		return apperr.New(apperr.InvalidInput,
			"Vaulby requires macOS. Scheduling is built on launchd; Windows and Linux are not supported.")
	}

	return nil
}

// executable locates the running binary. Tests replace it: a test binary lives in a go-build dir.
var executable = os.Executable

// Program is the executable the agent runs. A Homebrew Cellar path is deleted by `brew upgrade`,
// so the stable symlink in the prefix's bin is used instead.
func Program() (string, error) {
	exe, err := executable()
	if err != nil {
		return "", fmt.Errorf("locate vaulby: %w", err)
	}

	if prefix, _, ok := strings.Cut(exe, "/Cellar/vaulby/"); ok {
		return filepath.Join(prefix, "bin", "vaulby"), nil
	}

	if strings.Contains(exe, "/go-build") {
		return "", apperr.New(apperr.InvalidInput,
			"setup must run from a built binary: `go run` executables are deleted when they exit")
	}

	return exe, nil
}

// normalizeBackupPath expands `~` and requires an absolute path.
func normalizeBackupPath(path string) (string, error) {
	expanded := config.ExpandHome(strings.TrimSpace(path))
	if expanded == "" {
		return "", apperr.New(apperr.InvalidInput, "backup path cannot be empty")
	}

	if !filepath.IsAbs(expanded) {
		return "", apperr.New(apperr.InvalidInput, "enter an absolute backup path (or one starting with ~/)")
	}

	return filepath.Clean(expanded), nil
}

// Apply writes the config file and installs and (re)loads the agent.
func Apply(ctx context.Context, runner execx.Runner, out ui.Reporter, in Input) (Result, error) {
	if err := assertMacOS(); err != nil {
		return Result{}, err
	}

	if err := validate(in); err != nil {
		return Result{}, err
	}

	backupPath, err := normalizeBackupPath(in.BackupPath)
	if err != nil {
		return Result{}, err
	}

	token := strings.TrimSpace(in.Token)
	if token == "" {
		token = config.Token()
	}

	if token == "" {
		return Result{}, apperr.New(apperr.NotConfigured, "a 1Password service account token is required")
	}

	program, err := Program()
	if err != nil {
		return Result{}, err
	}

	intervalDays := schedule.IntervalToDays(in.Schedule)
	configPath := config.FilePath()

	if err := ui.Do(out, "Writing configuration...",
		func() error {
			return config.Save(config.Values{
				Token: token, BackupPath: backupPath, IntervalDays: intervalDays, Schedule: &in.Schedule, Retention: in.Retention,
			})
		},
		"Wrote configuration", "→ "+configPath, "permissions: owner-only (0600)",
	); err != nil {
		return Result{}, err
	}

	description := schedule.Describe(in.Schedule)

	agentPath, err := ui.Run(out, "Installing scheduler...",
		func() (string, error) {
			dest, err := InstallAgent(ctx, runner, program, in.Schedule)

			return dest, apperr.Wrap(apperr.AgentFailed, err)
		},
		func(dest string) (string, []string) {
			return "Installed & loaded scheduler", []string{"→ " + dest, description}
		},
	)
	if err != nil {
		return Result{}, err
	}

	return Result{
		ConfigPath: configPath, AgentPath: agentPath, BackupPath: backupPath,
		Schedule: description, IntervalDays: intervalDays, Retention: in.Retention, Program: program,
	}, nil
}

func validate(in Input) error {
	if err := in.Schedule.Validate(); err != nil {
		return apperr.Wrap(apperr.InvalidInput, err)
	}

	if in.Retention != nil {
		if err := in.Retention.Validate(); err != nil {
			return apperr.Wrap(apperr.InvalidInput, err)
		}
	}

	return nil
}

// InstallAgent installs and loads the agent that runs program on schedule s.
// It returns the installed path.
func InstallAgent(ctx context.Context, runner execx.Runner, program string, s schedule.Schedule) (string, error) {
	return launchd.Install(ctx, runner, launchd.NewAgent(program, schedule.CalendarInterval(s), pathEnv))
}
