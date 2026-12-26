// Package testutil holds what the tests share: a fake execx.Runner, the TypeScript suite's
// fixtures and environment setup. Only _test.go files import it.
package testutil

import (
	"context"
	_ "embed"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/aerixity-labs/vaulby/internal/config"
	"github.com/aerixity-labs/vaulby/internal/execx"
	"github.com/aerixity-labs/vaulby/internal/launchd"
)

// Call is one recorded program invocation.
type Call struct {
	Name string
	Args []string
	Env  []string
}

// Line renders the call as "name arg arg…".
func (c Call) Line() string {
	return strings.TrimSpace(c.Name + " " + strings.Join(c.Args, " "))
}

// Handler answers one invocation.
type Handler func(cmd execx.Cmd) ([]byte, error)

type route struct {
	name    string
	prefix  []string
	handler Handler
}

// Runner is a fake execx.Runner, safe for concurrent use. It records calls and answers from
// routes matched on name and argument prefix; an unmatched call fails, never reaching a real program.
type Runner struct {
	mu     sync.Mutex
	routes []route
	calls  []Call
}

var _ execx.Runner = (*Runner)(nil)

// NewRunner returns a Runner with no routes.
func NewRunner() *Runner {
	return &Runner{}
}

// Handle answers calls to name whose arguments start with prefix.
func (r *Runner) Handle(name string, prefix []string, handler Handler) *Runner {
	r.mu.Lock()
	defer r.mu.Unlock()

	r.routes = append(r.routes, route{name: name, prefix: prefix, handler: handler})

	return r
}

// Respond answers matching calls with stdout.
func (r *Runner) Respond(name string, prefix []string, stdout string) *Runner {
	return r.Handle(name, prefix, func(execx.Cmd) ([]byte, error) { return []byte(stdout), nil })
}

// Fail answers matching calls with err.
func (r *Runner) Fail(name string, prefix []string, err error) *Runner {
	return r.Handle(name, prefix, func(execx.Cmd) ([]byte, error) { return nil, err })
}

// Run implements execx.Runner.
func (r *Runner) Run(_ context.Context, cmd execx.Cmd) ([]byte, error) {
	r.mu.Lock()
	r.calls = append(r.calls, Call{Name: cmd.Name, Args: slices.Clone(cmd.Args), Env: slices.Clone(cmd.Env)})

	var handler Handler

	for _, rt := range r.routes {
		if rt.name == cmd.Name && len(cmd.Args) >= len(rt.prefix) && slices.Equal(cmd.Args[:len(rt.prefix)], rt.prefix) {
			handler = rt.handler

			break
		}
	}
	r.mu.Unlock()

	if handler == nil {
		return nil, fmt.Errorf("fake runner: unexpected call %q", Call{Name: cmd.Name, Args: cmd.Args}.Line())
	}

	return handler(cmd)
}

// Calls returns every recorded call, in order.
func (r *Runner) Calls() []Call {
	r.mu.Lock()
	defer r.mu.Unlock()

	return slices.Clone(r.calls)
}

// CallsTo returns the recorded calls to name.
func (r *Runner) CallsTo(name string) []Call {
	var out []Call

	for _, call := range r.Calls() {
		if call.Name == name {
			out = append(out, call)
		}
	}

	return out
}

// Lines returns every recorded call rendered by Call.Line.
func (r *Runner) Lines() []string {
	calls := r.Calls()
	lines := make([]string, len(calls))

	for i, call := range calls {
		lines[i] = call.Line()
	}

	return lines
}

//go:embed testdata/sample-item.json
var sampleItem []byte

// SampleItem is the TypeScript suite's sampleItem as `op item get` prints it, frozen from the
// TypeScript fixture before that implementation was removed.
func SampleItem() json.RawMessage {
	return slices.Clone(sampleItem)
}

// SampleItemMap returns a fresh, mutable copy of SampleItem.
func SampleItemMap(tb testing.TB) map[string]any {
	tb.Helper()

	var item map[string]any
	if err := json.Unmarshal(sampleItem, &item); err != nil {
		tb.Fatalf("decode sample item: %v", err)
	}

	return item
}

// MakeItemSummary mirrors tests/helpers.ts: a minimal `op item list` entry.
func MakeItemSummary(id, title string) map[string]any {
	return map[string]any{
		"id":         id,
		"title":      title,
		"version":    1,
		"category":   "LOGIN",
		"vault":      map[string]any{"id": "v1", "name": "Vault"},
		"created_at": "2024-01-01T00:00:00Z",
		"updated_at": "2024-01-01T00:00:00Z",
	}
}

// MustJSON encodes v or fails the test.
func MustJSON(tb testing.TB, v any) []byte {
	tb.Helper()

	data, err := json.Marshal(v)
	if err != nil {
		tb.Fatalf("encode %T: %v", v, err)
	}

	return data
}

// Env is the configuration a test runs under.
type Env struct {
	Home       string
	BackupRoot string
}

// SetupEnv points HOME at a temporary directory and unsets every variable Vaulby reads,
// so the developer's real config never leaks in.
func SetupEnv(t *testing.T) Env {
	t.Helper()

	home := t.TempDir()
	root := filepath.Join(home, "backups")

	t.Setenv("HOME", home)
	t.Setenv(config.EnvBackupPath, root)

	for _, key := range []string{config.EnvToken, config.EnvIntervalDays, config.EnvRetention, config.EnvSchedule} {
		Unsetenv(t, key)
	}

	return Env{Home: home, BackupRoot: root}
}

// Setenv sets key to *value for the rest of the test, or unsets it when value is nil.
func Setenv(t *testing.T, key string, value *string) {
	t.Helper()

	if value == nil {
		Unsetenv(t, key)

		return
	}

	t.Setenv(key, *value)
}

// Unsetenv removes key for the rest of the test and restores it afterwards.
func Unsetenv(t *testing.T, key string) {
	t.Helper()

	// t.Setenv registers the restore; the variable must then be absent, not empty.
	t.Setenv(key, "")

	if err := os.Unsetenv(key); err != nil {
		t.Fatalf("unset %s: %v", key, err)
	}
}

// WriteConfig writes env as config.env, owner-only, creating the config dir.
func WriteConfig(tb testing.TB, env string) {
	tb.Helper()

	if err := os.MkdirAll(config.Dir(), 0o700); err != nil {
		tb.Fatalf("create %s: %v", config.Dir(), err)
	}

	if err := os.WriteFile(config.FilePath(), []byte(env), 0o600); err != nil {
		tb.Fatalf("write %s: %v", config.FilePath(), err)
	}
}

// Mode returns the permission bits of path.
func Mode(tb testing.TB, path string) os.FileMode {
	tb.Helper()

	info, err := os.Stat(path)
	if err != nil {
		tb.Fatalf("stat %s: %v", path, err)
	}

	return info.Mode().Perm()
}

// ReadFile returns path's content or fails the test.
func ReadFile(tb testing.TB, path string) []byte {
	tb.Helper()

	data, err := os.ReadFile(path) //nolint:gosec // test helper reading files the test created.
	if err != nil {
		tb.Fatalf("read %s: %v", path, err)
	}

	return data
}

// ReadJSON decodes the JSON file at path into v.
func ReadJSON(tb testing.TB, path string, v any) {
	tb.Helper()

	if err := json.Unmarshal(ReadFile(tb, path), v); err != nil {
		tb.Fatalf("decode %s: %v", path, err)
	}
}

// Day is local midnight of the given date.
func Day(year int, month time.Month, day int) time.Time {
	return time.Date(year, month, day, 0, 0, 0, 0, time.Local)
}

// Mkdirs creates each named directory, empty, under root.
func Mkdirs(tb testing.TB, root string, names ...string) {
	tb.Helper()

	for _, name := range names {
		if err := os.MkdirAll(filepath.Join(root, name), 0o700); err != nil {
			tb.Fatalf("create %s: %v", name, err)
		}
	}
}

// InstallAgent writes plist as the installed agent.
func InstallAgent(tb testing.TB, plist []byte) {
	tb.Helper()

	if err := os.MkdirAll(filepath.Dir(launchd.AgentPath()), 0o700); err != nil {
		tb.Fatalf("create LaunchAgents: %v", err)
	}

	if err := os.WriteFile(launchd.AgentPath(), plist, 0o600); err != nil {
		tb.Fatalf("write agent: %v", err)
	}
}

// MakeBackup creates root/date holding vault/backup.json with an empty item list, and returns
// root/date. An empty vault leaves the dated folder empty.
func MakeBackup(tb testing.TB, root, date, vault string) string {
	tb.Helper()

	dir := filepath.Join(root, date)
	if err := os.MkdirAll(filepath.Join(dir, vault), 0o700); err != nil {
		tb.Fatalf("create %s: %v", dir, err)
	}

	if vault == "" {
		return dir
	}

	path := filepath.Join(dir, vault, "backup.json")
	if err := os.WriteFile(path, []byte("[]"), 0o600); err != nil {
		tb.Fatalf("write %s: %v", path, err)
	}

	return dir
}

// Events decodes NDJSON output, one event per line. A line that is not a JSON
// object fails the test.
func Events(tb testing.TB, out string) []map[string]any {
	tb.Helper()

	if out == "" {
		return nil
	}

	var events []map[string]any

	for line := range strings.SplitSeq(strings.TrimSuffix(out, "\n"), "\n") {
		var event map[string]any
		if err := json.Unmarshal([]byte(line), &event); err != nil {
			tb.Fatalf("not an NDJSON line: %q: %v", line, err)
		}

		events = append(events, event)
	}

	return events
}

// EventsOf returns the events of type typ, in order.
func EventsOf(tb testing.TB, out, typ string) []map[string]any {
	tb.Helper()

	var events []map[string]any

	for _, event := range Events(tb, out) {
		if event["type"] == typ {
			events = append(events, event)
		}
	}

	return events
}

// LastEvent returns the last event. Output without one fails the test.
func LastEvent(tb testing.TB, out string) map[string]any {
	tb.Helper()

	events := Events(tb, out)
	if len(events) == 0 {
		tb.Fatalf("no events in %q", out)
	}

	return events[len(events)-1]
}
