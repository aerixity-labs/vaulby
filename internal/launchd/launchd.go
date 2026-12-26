// Package launchd renders, installs and inspects the LaunchAgent that runs
// scheduled backups. The plist is machine-specific, so it is always generated.
package launchd

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"howett.net/plist"

	"github.com/aerixity-labs/vaulby/internal/config"
	"github.com/aerixity-labs/vaulby/internal/execx"
	"github.com/aerixity-labs/vaulby/internal/fsutil"
)

// Label is the launchd job label of the scheduled-backup agent.
const Label = "com.user.vaulby"

// AgentPath is where the agent's plist is installed for the current user.
func AgentPath() string {
	return filepath.Join(config.Home(), "Library", "LaunchAgents", Label+".plist")
}

// LogPath is the log file the scheduled agent writes to.
func LogPath() string {
	return filepath.Join(config.Home(), "Library", "Logs", "vaulby.log")
}

// Agent is the content of the plist. Field order is the document's key order.
type Agent struct {
	Label                 string            `plist:"Label"`
	ProgramArguments      []string          `plist:"ProgramArguments"`
	WorkingDirectory      string            `plist:"WorkingDirectory"`
	EnvironmentVariables  map[string]string `plist:"EnvironmentVariables"`
	StartCalendarInterval map[string]int    `plist:"StartCalendarInterval"`
	StandardOutPath       string            `plist:"StandardOutPath"`
	StandardErrorPath     string            `plist:"StandardErrorPath"`
}

// NewAgent is the agent that runs `program backup --scheduled` from $HOME on the
// calendar interval, with PATH set to pathEnv and its output in LogPath.
func NewAgent(program string, interval map[string]int, pathEnv string) Agent {
	return Agent{
		Label:                 Label,
		ProgramArguments:      []string{program, "backup", "--scheduled"},
		WorkingDirectory:      config.Home(),
		EnvironmentVariables:  map[string]string{"PATH": pathEnv},
		StartCalendarInterval: interval,
		StandardOutPath:       LogPath(),
		StandardErrorPath:     LogPath(),
	}
}

// Build renders the agent plist as XML. The encoder escapes XML-special
// characters in paths.
func Build(agent Agent) ([]byte, error) {
	out, err := plist.MarshalIndent(agent, plist.XMLFormat, "\t")
	if err != nil {
		return nil, fmt.Errorf("render plist: %w", err)
	}

	return append(out, '\n'), nil
}

// Parse decodes an agent plist.
func Parse(data []byte) (Agent, error) {
	var agent Agent
	if _, err := plist.Unmarshal(data, &agent); err != nil {
		return Agent{}, fmt.Errorf("parse plist: %w", err)
	}

	return agent, nil
}

// ReadInstalled parses the installed agent. ok is false when none is installed.
func ReadInstalled() (agent Agent, ok bool, err error) {
	data, err := os.ReadFile(AgentPath())
	if errors.Is(err, fs.ErrNotExist) {
		return Agent{}, false, nil
	}

	if err != nil {
		return Agent{}, false, fmt.Errorf("read agent: %w", err)
	}

	agent, err = Parse(data)

	return agent, err == nil, err
}

// Install renders agent into AgentPath owner-only and (re)loads it. It returns
// the installed path.
func Install(ctx context.Context, runner execx.Runner, agent Agent) (string, error) {
	dest := AgentPath()

	data, err := Build(agent)
	if err != nil {
		return "", err
	}

	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil { //nolint:gosec // G301: ~/Library/LaunchAgents is world-readable on macOS; the plist itself is 0600.
		return "", fmt.Errorf("create LaunchAgents: %w", err)
	}

	if err := fsutil.WriteOwnerOnly(dest, data); err != nil {
		return "", fmt.Errorf("install agent: %w", err)
	}

	// Unloading fails when no earlier agent is loaded, which is fine.
	_ = launchctl(ctx, runner, "unload", dest)

	if err := launchctl(ctx, runner, "load", dest); err != nil {
		return "", fmt.Errorf("load agent: %w", err)
	}

	return dest, nil
}

// Installed reports whether an agent plist is installed.
func Installed() bool {
	_, err := os.Lstat(AgentPath())

	return err == nil
}

// Uninstall unloads the agent and removes its plist. No agent is not an error.
func Uninstall(ctx context.Context, runner execx.Runner) error {
	dest := AgentPath()

	// Unload fails when the agent is not loaded; removing the plist is what matters.
	_ = launchctl(ctx, runner, "unload", dest)

	if err := os.Remove(dest); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("remove agent: %w", err)
	}

	return nil
}

// IsLoaded reports whether launchd knows the agent.
func IsLoaded(ctx context.Context, runner execx.Runner) bool {
	return launchctl(ctx, runner, "list", Label) == nil
}

func launchctl(ctx context.Context, runner execx.Runner, args ...string) error {
	_, err := runner.Run(ctx, execx.Cmd{Name: "launchctl", Args: args})

	return err
}
