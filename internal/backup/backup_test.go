package backup_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aerixity-labs/vaulby/internal/apperr"
	"github.com/aerixity-labs/vaulby/internal/backup"
	"github.com/aerixity-labs/vaulby/internal/config"
	"github.com/aerixity-labs/vaulby/internal/dated"
	"github.com/aerixity-labs/vaulby/internal/execx"
	"github.com/aerixity-labs/vaulby/internal/export"
	"github.com/aerixity-labs/vaulby/internal/op"
	"github.com/aerixity-labs/vaulby/internal/testutil"
	"github.com/aerixity-labs/vaulby/internal/ui"
)

// Run reads its configuration from the environment, so the Runner tests set
// it with t.Setenv and do not run in parallel.

var now = time.Date(2026, 6, 15, 14, 30, 5, 0, time.Local)

const today = "2026-06-15"

type harness struct {
	env    testutil.Env
	runner *testutil.Runner
	out    bytes.Buffer
}

func newHarness(t *testing.T, token, intervalDays string) *harness {
	t.Helper()

	env := testutil.SetupEnv(t)

	if token != "" {
		t.Setenv(config.EnvToken, token)
	}

	if intervalDays != "" {
		t.Setenv(config.EnvIntervalDays, intervalDays)
	}

	return &harness{env: env, runner: testutil.NewRunner()}
}

func (h *harness) run(t *testing.T, opts backup.Options) error {
	t.Helper()

	return h.runContext(t.Context(), opts)
}

func (h *harness) runContext(ctx context.Context, opts backup.Options) error {
	r := backup.Runner{Op: op.Client{Runner: h.runner}, Out: ui.NewJSON(&h.out), Now: func() time.Time { return now }}

	return r.Run(ctx, opts)
}

// rootEntries lists the backup root, staging folders included.
func (h *harness) rootEntries(t *testing.T) []string {
	t.Helper()

	entries, err := os.ReadDir(h.env.BackupRoot)
	require.NoError(t, err)

	names := make([]string, len(entries))
	for i, entry := range entries {
		names[i] = entry.Name()
	}

	return names
}

// events decodes the NDJSON the run wrote.
func (h *harness) events(t *testing.T) []map[string]any {
	t.Helper()

	return testutil.Events(t, h.out.String())
}

func (h *harness) eventsOf(t *testing.T, kind string) []map[string]any {
	t.Helper()

	return testutil.EventsOf(t, h.out.String(), kind)
}

func (h *harness) mkBackup(t *testing.T, date string) {
	t.Helper()

	testutil.MakeBackup(t, h.env.BackupRoot, date, "vault")
}

// scriptOp answers like op for the given vaults and their items.
func (h *harness) scriptOp(t *testing.T, vaults map[string][]string) {
	t.Helper()

	h.scriptOpWith(t, vaults, func(cmd execx.Cmd) ([]byte, error) {
		item := testutil.SampleItemMap(t)
		item["id"] = cmd.Args[2]

		return json.Marshal(item)
	})
}

// scriptOpWith is scriptOp with getItem answering `op item get`.
func (h *harness) scriptOpWith(t *testing.T, vaults map[string][]string, getItem testutil.Handler) {
	t.Helper()

	names := slices.Sorted(maps.Keys(vaults))

	list := make([]op.Vault, len(names))
	for i, name := range names {
		list[i] = op.Vault{ID: "id-" + name, Name: name}
		summaries := make([]any, len(vaults[name]))

		for j, id := range vaults[name] {
			summaries[j] = testutil.MakeItemSummary(id, "Item "+id)
		}

		h.runner.Respond("op", []string{"item", "list", "--vault", "id-" + name}, string(testutil.MustJSON(t, summaries)))
	}

	h.runner.
		Respond("op", []string{"--version"}, "2.30.0\n").
		Respond("op", []string{"vault", "list"}, string(testutil.MustJSON(t, list))).
		Handle("op", []string{"item", "get"}, getItem)
}

func readLastRun(t *testing.T) backup.LastRun {
	t.Helper()

	record, ok, err := backup.ReadLastRun()
	require.NoError(t, err)
	require.True(t, ok, "last-run.json was not written")

	return record
}

func opCalls(runner *testutil.Runner) []string {
	var lines []string

	for _, line := range runner.Lines() {
		if strings.HasPrefix(line, "op ") {
			lines = append(lines, line)
		}
	}

	return lines
}

// Ported from tests/backup.test.ts (backupVault).
func TestRunner_Run_writesBackupFiles(t *testing.T) {
	h := newHarness(t, "test-token", "")
	h.scriptOp(t, map[string][]string{"Test Vault": {"i1"}})

	require.NoError(t, h.run(t, backup.Options{}))

	dir := filepath.Join(h.env.BackupRoot, today, "test-vault")
	jsonPath := filepath.Join(dir, "backup.json")
	csvPath := filepath.Join(dir, "backup.csv")

	// Both files hold plaintext secrets: owner-only files in owner-only folders.
	assert.Equal(t, os.FileMode(0o700), testutil.Mode(t, dir))
	assert.Equal(t, os.FileMode(0o600), testutil.Mode(t, jsonPath))
	assert.Equal(t, os.FileMode(0o600), testutil.Mode(t, csvPath))

	item := testutil.SampleItemMap(t)
	item["id"] = "i1"
	raw := testutil.MustJSON(t, item)

	wantJSON, err := export.JSONArray([]json.RawMessage{raw})
	require.NoError(t, err)
	assert.JSONEq(t, string(wantJSON), string(testutil.ReadFile(t, jsonPath)))

	var parsed export.Item
	require.NoError(t, json.Unmarshal(raw, &parsed))
	assert.Equal(t, export.ToTSV([]export.Row{export.Flatten(parsed)}), string(testutil.ReadFile(t, csvPath)))

	assert.Equal(t, []string{
		"op --version",
		"op vault list --format json --cache",
		"op item list --vault id-Test Vault --format json --cache",
		"op item get i1 --vault id-Test Vault --format json --cache",
	}, opCalls(h.runner))

	saved := h.eventsOf(t, "vaultSaved")
	require.Len(t, saved, 1)
	assert.Equal(t, map[string]any{
		"type": "vaultSaved", "vault": "Test Vault", "items": float64(1), "dir": dir, "json": jsonPath, "csv": csvPath,
	}, saved[0])

	record := readLastRun(t)
	assert.Equal(t, backup.OutcomeSuccess, record.Outcome)
	assert.False(t, record.Scheduled)
	assert.Nil(t, record.Error)
	assert.Equal(t, []backup.VaultResult{{Name: "Test Vault", Items: 1, Dir: dir}}, record.Vaults)
}

// Ported from tests/backup.test.ts (fetches all items concurrently).
func TestRunner_Run_fetchesEveryItemInOrder(t *testing.T) {
	h := newHarness(t, "test-token", "")
	h.scriptOp(t, map[string][]string{"Vault": {"i1", "i2", "i3"}})

	require.NoError(t, h.run(t, backup.Options{}))

	var gets []string

	for _, call := range h.runner.CallsTo("op") {
		if call.Args[0] == "item" && call.Args[1] == "get" {
			gets = append(gets, call.Args[2])
		}
	}

	assert.ElementsMatch(t, []string{"i1", "i2", "i3"}, gets)

	// Fetched concurrently, saved in op's list order.
	var items []map[string]any
	testutil.ReadJSON(t, filepath.Join(h.env.BackupRoot, today, "vault", "backup.json"), &items)
	require.Len(t, items, 3)
	assert.Equal(t, []any{"i1", "i2", "i3"}, []any{items[0]["id"], items[1]["id"], items[2]["id"]})

	assert.Len(t, h.eventsOf(t, "progress"), 3)

	done := h.eventsOf(t, "done")
	require.Len(t, done, 1)
	assert.InDelta(t, 1, done[0]["vaults"], 0)
	assert.InDelta(t, 3, done[0]["items"], 0)
}

func TestRunner_Run_limitsConcurrencyAcrossVaults(t *testing.T) {
	h := newHarness(t, "test-token", "")

	var inFlight, peak atomic.Int64

	release := make(chan struct{})

	h.scriptOpWith(t, map[string][]string{"A": {"a1", "a2", "a3", "a4", "a5"}, "B": {"b1", "b2", "b3", "b4", "b5"}},
		func(execx.Cmd) ([]byte, error) {
			n := inFlight.Add(1)
			for p := peak.Load(); n > p; p = peak.Load() {
				if peak.CompareAndSwap(p, n) {
					break
				}
			}

			<-release
			inFlight.Add(-1)

			return testutil.SampleItem(), nil
		})

	errc := make(chan error, 1)

	go func() { errc <- h.run(t, backup.Options{}) }()

	// Every fetch blocks until released: the shared limit must hold them at Concurrency.
	require.Eventually(t, func() bool { return inFlight.Load() == backup.Concurrency }, 5*time.Second, time.Millisecond)
	assert.Never(t, func() bool { return inFlight.Load() > backup.Concurrency }, 50*time.Millisecond, time.Millisecond)
	close(release)

	require.NoError(t, <-errc)
	assert.Equal(t, int64(backup.Concurrency), peak.Load())
	assert.Len(t, h.eventsOf(t, "vaultSaved"), 2)
}

// Ported from tests/backup.test.ts (main: throws if op CLI is not found).
func TestRunner_Run_opFailures(t *testing.T) {
	tests := []struct {
		name     string
		err      error
		wantMsg  string
		wantCode apperr.Code
	}{
		{name: "op not installed", err: fmt.Errorf("op: %w", execx.ErrNotFound), wantMsg: "brew install 1password-cli", wantCode: apperr.OpMissing},
		{name: "op fails", err: errors.New("command not found: op"), wantMsg: "command not found: op", wantCode: apperr.OpFailed},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, "test-token", "")
			h.runner.Fail("op", []string{"--version"}, tt.err)

			err := h.run(t, backup.Options{})
			require.ErrorContains(t, err, tt.wantMsg)
			assert.Equal(t, tt.wantCode, apperr.CodeOf(err))
			assert.NoDirExists(t, h.env.BackupRoot)

			record := readLastRun(t)
			assert.Equal(t, backup.OutcomeFailed, record.Outcome)
			require.NotNil(t, record.Error)
			assert.Equal(t, string(tt.wantCode), record.Error.Code)
			assert.Contains(t, record.Error.Message, tt.wantMsg)
		})
	}
}

func TestRunner_Run_itemFailureFailsTheRun(t *testing.T) {
	h := newHarness(t, "test-token", "")
	h.runner.Fail("op", []string{"item", "get", "i2"}, errors.New("item i2 is gone"))
	h.scriptOp(t, map[string][]string{"Vault": {"i1", "i2", "i3"}})

	err := h.run(t, backup.Options{})
	require.ErrorContains(t, err, "Vault: item i2 is gone")
	assert.Equal(t, apperr.OpFailed, apperr.CodeOf(err))
	assert.NoFileExists(t, filepath.Join(h.env.BackupRoot, today, "vault", "backup.json"))
	assert.Empty(t, h.eventsOf(t, "done"))

	record := readLastRun(t)
	assert.Equal(t, backup.OutcomeFailed, record.Outcome)
	assert.Empty(t, record.Vaults)
}

func TestRunner_Run_failedRunSavesNothing(t *testing.T) {
	h := newHarness(t, "test-token", "7")
	h.mkBackup(t, "2026-06-01")
	h.runner.Fail("op", []string{"item", "get", "b2"}, errors.New("item b2 is gone"))
	h.scriptOp(t, map[string][]string{"A": {"a1"}, "B": {"b1", "b2"}})

	require.ErrorContains(t, h.run(t, backup.Options{Scheduled: true}), "B: item b2 is gone")

	assert.Equal(t, []string{"2026-06-01"}, h.rootEntries(t), "no dated folder and no staging folder")
	assert.Empty(t, h.eventsOf(t, "vaultSaved"))
	assert.Equal(t, "Nothing was saved", h.eventsOf(t, "warning")[0]["message"])

	latest, ok, err := dated.Latest(h.env.BackupRoot)
	require.NoError(t, err)
	require.True(t, ok)
	assert.Equal(t, "2026-06-01", latest.Format(dated.Layout), "the next scheduled run is still due")

	record := readLastRun(t)
	assert.Equal(t, backup.OutcomeFailed, record.Outcome)
	assert.Empty(t, record.Vaults)
}

func TestRunner_Run_cancelledRunSavesNothing(t *testing.T) {
	h := newHarness(t, "test-token", "")
	ctx, cancel := context.WithCancel(t.Context())
	h.scriptOpWith(t, map[string][]string{"A": {"a1"}, "B": {"b1"}}, func(execx.Cmd) ([]byte, error) {
		cancel()

		return nil, context.Canceled
	})

	err := h.runContext(ctx, backup.Options{})
	assert.Equal(t, apperr.Cancelled, apperr.CodeOf(err))
	assert.Empty(t, h.rootEntries(t))
}

func TestRunner_Run_keepsTodaysEarlierBackup(t *testing.T) {
	h := newHarness(t, "test-token", "")
	first := testutil.MakeBackup(t, h.env.BackupRoot, today, "vault")
	h.scriptOp(t, map[string][]string{"Vault": {"i1"}})

	require.NoError(t, h.run(t, backup.Options{}))

	assert.DirExists(t, first)
	assert.Equal(t, []string{today + "/vault-143005"}, vaultDirs(t, h))
	assert.Equal(t, []string{today}, h.rootEntries(t))
}

func TestRunner_Run_removesStaleStagingFolders(t *testing.T) {
	h := newHarness(t, "test-token", "")
	stale := filepath.Join(h.env.BackupRoot, ".vaulby-partial-stale")
	fresh := filepath.Join(h.env.BackupRoot, ".vaulby-partial-fresh")
	testutil.Mkdirs(t, h.env.BackupRoot, ".vaulby-partial-stale/0", ".vaulby-partial-fresh/0")
	require.NoError(t, os.Chtimes(stale, now.Add(-25*time.Hour), now.Add(-25*time.Hour)))
	require.NoError(t, os.Chtimes(fresh, now.Add(-time.Hour), now.Add(-time.Hour)))
	h.scriptOp(t, map[string][]string{"Vault": {"i1"}})

	require.NoError(t, h.run(t, backup.Options{}))

	assert.NoDirExists(t, stale)
	assert.DirExists(t, fresh, "it may belong to a run that is still going")
}

func TestRunner_Run_notConfigured(t *testing.T) {
	h := newHarness(t, "", "")

	err := h.run(t, backup.Options{})
	require.ErrorContains(t, err, "OP_SERVICE_ACCOUNT_TOKEN is not set")
	assert.Equal(t, apperr.NotConfigured, apperr.CodeOf(err))
	assert.Empty(t, h.runner.Calls())
	assert.Equal(t, backup.OutcomeFailed, readLastRun(t).Outcome)
}

// Ported from tests/backup.test.ts (main: the interval gate).
func TestRunner_Run_gate(t *testing.T) {
	tests := []struct {
		name         string
		scheduled    bool
		intervalDays string
		lastBackup   string
		wantSkip     bool
	}{
		{name: "skips a scheduled run when the interval has not elapsed", scheduled: true, intervalDays: "14", lastBackup: "2026-06-14", wantSkip: true},
		{name: "runs a scheduled run when due", scheduled: true, intervalDays: "14", lastBackup: "2026-05-01"},
		{name: "runs a scheduled run on the exact due day", scheduled: true, intervalDays: "14", lastBackup: "2026-06-01"},
		{name: "runs a scheduled run with no previous backup", scheduled: true, intervalDays: "14"},
		{name: "runs every scheduled fire without an interval", scheduled: true, lastBackup: "2026-06-15"},
		{name: "ignores the gate for manual runs", scheduled: false, intervalDays: "14", lastBackup: "2026-06-14"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(t, "test-token", tt.intervalDays)
			h.scriptOp(t, map[string][]string{})

			if tt.lastBackup != "" {
				h.mkBackup(t, tt.lastBackup)
			}

			require.NoError(t, h.run(t, backup.Options{Scheduled: tt.scheduled}))

			record := readLastRun(t)
			assert.Equal(t, tt.scheduled, record.Scheduled)

			if tt.wantSkip {
				// Returned early: never touched the 1Password CLI.
				assert.Empty(t, h.runner.Calls())
				assert.Equal(t, backup.OutcomeSkipped, record.Outcome)

				skipped := h.eventsOf(t, "skipped")
				require.Len(t, skipped, 1)
				assert.Equal(t, map[string]any{
					"type": "skipped", "lastBackup": "2026-06-14", "intervalDays": float64(14), "nextDue": "2026-06-28",
				}, skipped[0])

				return
			}

			assert.Equal(t, []string{"op --version", "op vault list --format json --cache"}, opCalls(h.runner))
			assert.Equal(t, backup.OutcomeSuccess, record.Outcome)
			assert.Empty(t, h.eventsOf(t, "skipped"))
		})
	}
}

func TestRunner_Run_unreadableBackupRootFailsScheduledRun(t *testing.T) {
	h := newHarness(t, "test-token", "14")
	require.NoError(t, os.WriteFile(h.env.BackupRoot, nil, 0o600))

	err := h.run(t, backup.Options{Scheduled: true})
	require.Error(t, err)
	assert.Equal(t, apperr.DestinationUnwritable, apperr.CodeOf(err))
	assert.Empty(t, h.runner.Calls())
}

func TestRunner_Run_warnsWhenTheRunCannotBeRecorded(t *testing.T) {
	h := newHarness(t, "test-token", "")
	h.scriptOp(t, map[string][]string{})

	// The config dir is a file, so last-run.json cannot be written.
	require.NoError(t, os.MkdirAll(filepath.Join(h.env.Home, ".config"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(h.env.Home, ".config", "vaulby"), nil, 0o600))

	require.NoError(t, h.run(t, backup.Options{}))

	warnings := h.eventsOf(t, "warning")
	require.Len(t, warnings, 1)
	assert.Equal(t, "Could not record the run for the Vaulby app", warnings[0]["message"])
}

func TestRunner_Run_eventOrder(t *testing.T) {
	h := newHarness(t, "test-token", "")
	h.scriptOp(t, map[string][]string{"Vault": {"i1"}})

	require.NoError(t, h.run(t, backup.Options{}))

	var types []string
	for _, event := range h.events(t) {
		types = append(types, fmt.Sprint(event["type"]))
	}

	assert.Equal(t, []string{
		"start",
		"task", "step", // configuration
		"task", "step", // op version
		"task", "step", // vault list
		"vaults",
		"task", "progress", "step", // fetch
		"step", "vaultSaved",
		"done",
	}, types)
	assert.Equal(t, map[string]any{"type": "vaults", "vaults": []any{"Vault"}}, h.eventsOf(t, "vaults")[0])
}

func TestRunner_Run_retention(t *testing.T) {
	t.Run("a successful run removes expired backups", func(t *testing.T) {
		h := newHarness(t, "test-token", "")
		t.Setenv("BACKUP_RETENTION", "1m")
		h.scriptOp(t, map[string][]string{"Vault": {"i1"}})
		h.mkBackup(t, "2026-04-01")
		h.mkBackup(t, "2026-05-14")
		h.mkBackup(t, "2026-05-15")

		require.NoError(t, h.run(t, backup.Options{}))

		assert.NoDirExists(t, filepath.Join(h.env.BackupRoot, "2026-04-01"))
		assert.NoDirExists(t, filepath.Join(h.env.BackupRoot, "2026-05-14"))
		assert.DirExists(t, filepath.Join(h.env.BackupRoot, "2026-05-15"))
		assert.FileExists(t, filepath.Join(h.env.BackupRoot, today, "vault", "backup.json"))

		pruned := h.eventsOf(t, "pruned")
		require.Len(t, pruned, 1)
		assert.Equal(t, map[string]any{
			"type": "pruned", "dates": []any{"2026-04-01", "2026-05-14"}, "cutoff": "2026-05-15",
		}, pruned[0])

		var messages []any
		for _, step := range h.eventsOf(t, "step") {
			messages = append(messages, step["message"])
		}

		assert.Contains(t, messages, "Removed 2 backups older than 15 May 2026")

		types := h.events(t)
		assert.Equal(t, "done", types[len(types)-1]["type"], "done stays the last event")

		record := readLastRun(t)
		assert.Equal(t, backup.OutcomeSuccess, record.Outcome)
		assert.Equal(t, []string{"2026-04-01", "2026-05-14"}, record.Removed)
	})

	t.Run("nothing expired sends no event", func(t *testing.T) {
		h := newHarness(t, "test-token", "")
		t.Setenv("BACKUP_RETENTION", "3m")
		h.scriptOp(t, map[string][]string{"Vault": {"i1"}})
		h.mkBackup(t, "2026-06-01")

		require.NoError(t, h.run(t, backup.Options{}))

		assert.DirExists(t, filepath.Join(h.env.BackupRoot, "2026-06-01"))
		assert.Empty(t, h.eventsOf(t, "pruned"))
		assert.Empty(t, readLastRun(t).Removed)
	})

	t.Run("a failed run removes nothing", func(t *testing.T) {
		h := newHarness(t, "test-token", "")
		t.Setenv("BACKUP_RETENTION", "1d")
		h.runner.Fail("op", []string{"item", "get"}, errors.New("item is gone"))
		h.scriptOp(t, map[string][]string{"Vault": {"i1"}})
		h.mkBackup(t, "2026-01-01")
		h.mkBackup(t, "2026-02-01")

		require.Error(t, h.run(t, backup.Options{}))

		assert.DirExists(t, filepath.Join(h.env.BackupRoot, "2026-01-01"))
		assert.DirExists(t, filepath.Join(h.env.BackupRoot, "2026-02-01"))
		assert.Empty(t, h.eventsOf(t, "pruned"))
		assert.Empty(t, readLastRun(t).Removed)
	})

	t.Run("a skipped run removes nothing", func(t *testing.T) {
		h := newHarness(t, "test-token", "14")
		t.Setenv("BACKUP_RETENTION", "1d")
		h.mkBackup(t, "2026-01-01")
		h.mkBackup(t, "2026-06-14")

		require.NoError(t, h.run(t, backup.Options{Scheduled: true}))

		assert.Equal(t, backup.OutcomeSkipped, readLastRun(t).Outcome)
		assert.DirExists(t, filepath.Join(h.env.BackupRoot, "2026-01-01"))
	})

	t.Run("a removal error is a warning and the run still succeeds", func(t *testing.T) {
		h := newHarness(t, "test-token", "")
		t.Setenv("BACKUP_RETENTION", "1m")
		h.scriptOp(t, map[string][]string{"Vault": {"i1"}})
		h.mkBackup(t, "2026-01-01")
		h.mkBackup(t, "2026-02-01")

		// A folder without write permission keeps its entries, so it cannot be removed.
		locked := filepath.Join(h.env.BackupRoot, "2026-01-01", "vault")
		require.NoError(t, os.Chmod(locked, 0o500))
		t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })

		require.NoError(t, h.run(t, backup.Options{}))

		warnings := h.eventsOf(t, "warning")
		require.Len(t, warnings, 1)
		assert.Equal(t, "Could not remove old backups", warnings[0]["message"])
		assert.Contains(t, fmt.Sprint(warnings[0]["details"]), "remove 2026-01-01")

		pruned := h.eventsOf(t, "pruned")
		require.Len(t, pruned, 1)
		assert.Equal(t, []any{"2026-02-01"}, pruned[0]["dates"])

		record := readLastRun(t)
		assert.Equal(t, backup.OutcomeSuccess, record.Outcome)
		assert.Equal(t, []string{"2026-02-01"}, record.Removed)
		assert.Len(t, h.eventsOf(t, "done"), 1)
	})

	t.Run("without a policy nothing is removed", func(t *testing.T) {
		h := newHarness(t, "test-token", "")
		h.scriptOp(t, map[string][]string{"Vault": {"i1"}})
		h.mkBackup(t, "2020-01-01")

		require.NoError(t, h.run(t, backup.Options{}))

		assert.DirExists(t, filepath.Join(h.env.BackupRoot, "2020-01-01"))
		assert.Empty(t, h.eventsOf(t, "pruned"))
		assert.Empty(t, readLastRun(t).Removed)
	})
}

// Ported from tests/utils/fs.test.ts (sanitizeVaultName).
func TestSanitizeVaultName(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name, want string
	}{
		{"My Personal Vault!", "my-personal-vault"},
		{"Vault---Name", "vault-name"},
		{"!Hello World!", "hello-world"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, backup.SanitizeVaultName(tt.name))
		})
	}
}

// The goldens hold TypeScript sanitizeVaultName for tricky names (Unicode case mapping included).
func TestSanitizeVaultName_parity(t *testing.T) {
	t.Parallel()

	var goldens []struct {
		Name string `json:"name"`
		Slug string `json:"slug"`
	}
	testutil.ReadJSON(t, filepath.Join("testdata", "parity", "sanitize.json"), &goldens)
	require.NotEmpty(t, goldens)

	for _, g := range goldens {
		t.Run(g.Name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, g.Slug, backup.SanitizeVaultName(g.Name))
		})
	}
}

// scriptVaults answers like op for empty vaults with the given IDs and names.
func (h *harness) scriptVaults(t *testing.T, vaults ...op.Vault) {
	t.Helper()

	for _, vault := range vaults {
		h.runner.Respond("op", []string{"item", "list", "--vault", vault.ID}, "[]")
	}

	h.runner.
		Respond("op", []string{"--version"}, "2.30.0\n").
		Respond("op", []string{"vault", "list"}, string(testutil.MustJSON(t, vaults)))
}

func vaultDirs(t *testing.T, h *harness) []string {
	t.Helper()

	var dirs []string

	for _, v := range readLastRun(t).Vaults {
		rel, err := filepath.Rel(h.env.BackupRoot, v.Dir)
		require.NoError(t, err)

		dirs = append(dirs, rel)
	}

	slices.Sort(dirs)

	return dirs
}

func TestRunner_Run_vaultFolders(t *testing.T) {
	t.Run("a name without Latin letters falls back to the vault ID", func(t *testing.T) {
		h := newHarness(t, "test-token", "")
		h.scriptVaults(t, op.Vault{ID: "abc123", Name: "Работа"}, op.Vault{ID: "def456", Name: "Личное"})

		require.NoError(t, h.run(t, backup.Options{}))
		assert.Equal(t, []string{today + "/abc123", today + "/def456"}, vaultDirs(t, h))

		entries, err := os.ReadDir(h.env.BackupRoot)
		require.NoError(t, err)
		require.Len(t, entries, 1, "everything stays inside today's folder")
	})

	t.Run("vaults with the same slug get separate folders", func(t *testing.T) {
		h := newHarness(t, "test-token", "")
		h.scriptVaults(t, op.Vault{ID: "w1", Name: "Work"}, op.Vault{ID: "w2", Name: "work!"})

		require.NoError(t, h.run(t, backup.Options{}))
		assert.Equal(t, []string{today + "/work", today + "/work-143005"}, vaultDirs(t, h))
	})
}

// Ported from tests/utils/fs.test.ts (getBackupDir).
func TestDir(t *testing.T) {
	t.Parallel()

	t.Run("creates <root>/<date>/<slug> owner-only", func(t *testing.T) {
		t.Parallel()

		root := filepath.Join(t.TempDir(), "backups")

		dir, err := backup.Dir(root, op.Vault{ID: "id1", Name: "My Vault"}, "2026-03-14", now)
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(root, "2026-03-14", "my-vault"), dir)
		assert.Equal(t, os.FileMode(0o700), testutil.Mode(t, dir))
		assert.Equal(t, os.FileMode(0o700), testutil.Mode(t, filepath.Dir(dir)))
	})

	t.Run("appends -HHmmss when the folder already exists", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		first, err := backup.Dir(root, op.Vault{ID: "id1", Name: "My Vault"}, "2026-03-14", now)
		require.NoError(t, err)

		second, err := backup.Dir(root, op.Vault{ID: "id1", Name: "My Vault"}, "2026-03-14", now)
		require.NoError(t, err)

		assert.Equal(t, first+"-143005", second)
		assert.Regexp(t, `/2026-03-14/my-vault-\d{6}$`, second)
		assert.Equal(t, os.FileMode(0o700), testutil.Mode(t, second))
	})

	t.Run("counts up when the suffixed folder exists too", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		testutil.Mkdirs(t, root, "2026-03-14/my-vault", "2026-03-14/my-vault-143005")

		third, err := backup.Dir(root, op.Vault{ID: "id1", Name: "My Vault"}, "2026-03-14", now)
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(root, "2026-03-14", "my-vault-143005-2"), third)
	})

	t.Run("fails when the root is not a directory", func(t *testing.T) {
		t.Parallel()

		root := filepath.Join(t.TempDir(), "file")
		require.NoError(t, os.WriteFile(root, nil, 0o600))

		_, err := backup.Dir(root, op.Vault{ID: "id1", Name: "My Vault"}, "2026-03-14", now)
		assert.Error(t, err)
	})
}
