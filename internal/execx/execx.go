// Package execx runs external programs without a shell. It is the single seam
// tests replace to fake `op`, `launchctl` and `brew`.
package execx

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// Runner runs a program with an argument list and returns its stdout.
type Runner interface {
	Run(ctx context.Context, cmd Cmd) ([]byte, error)
}

// Cmd describes one program invocation. Env entries are appended to the
// current environment; they never replace it.
type Cmd struct {
	Name string
	Args []string
	Env  []string
}

// ErrNotFound reports that the program is not installed.
var ErrNotFound = errors.New("executable not found")

// fallbackDirs are searched when PATH misses a program. Apps launched from
// Finder or launchd get a minimal PATH that omits Homebrew's prefixes.
var fallbackDirs = []string{"/opt/homebrew/bin", "/usr/local/bin"}

// LookPath resolves a program from PATH, then from the Homebrew prefixes.
func LookPath(name string) (string, error) {
	if path, err := exec.LookPath(name); err == nil {
		return path, nil
	}

	for _, dir := range fallbackDirs {
		candidate := filepath.Join(dir, name)
		if IsExecutable(candidate) {
			return candidate, nil
		}
	}

	return "", fmt.Errorf("%s: %w", name, ErrNotFound)
}

// IsExecutable reports whether path is a file with an execute bit set.
func IsExecutable(path string) bool {
	info, err := os.Stat(path)

	return err == nil && !info.IsDir() && info.Mode()&0o111 != 0
}

// OS runs programs on the host.
type OS struct{}

// Run executes cmd and returns its stdout. A failing exit status becomes an
// error that carries the program's trimmed stderr.
func (OS) Run(ctx context.Context, cmd Cmd) ([]byte, error) {
	path, err := LookPath(cmd.Name)
	if err != nil {
		return nil, err
	}

	c := exec.CommandContext(ctx, path, cmd.Args...) //nolint:gosec // G204: running op, launchctl and brew with argument lists (no shell) is this package's purpose.
	if len(cmd.Env) > 0 {
		c.Env = append(os.Environ(), cmd.Env...)
	}

	var stdout, stderr bytes.Buffer

	c.Stdout = &stdout
	c.Stderr = &stderr

	if err := c.Run(); err != nil {
		if ctx.Err() != nil {
			return nil, ctx.Err()
		}

		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			return nil, fmt.Errorf("%s %s: %w", cmd.Name, strings.Join(cmd.Args, " "), err)
		}

		return nil, fmt.Errorf("%s: %s: %w", cmd.Name, msg, err)
	}

	return stdout.Bytes(), nil
}
