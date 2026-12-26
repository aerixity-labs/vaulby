package cli_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aerixity-labs/vaulby/internal/cli"
	"github.com/aerixity-labs/vaulby/internal/config"
	"github.com/aerixity-labs/vaulby/internal/execx"
	"github.com/aerixity-labs/vaulby/internal/launchd"
	"github.com/aerixity-labs/vaulby/internal/testutil"
)

// The CLI loads config.env into the environment, so these tests pin it with
// testutil.SetupEnv and do not run in parallel.

var now = time.Date(2026, 6, 15, 14, 30, 5, 0, time.Local)

type result struct {
	code   int
	stdout string
	stderr string
}

func execute(t *testing.T, runner *testutil.Runner, stdin string, args ...string) result {
	t.Helper()

	var stdout, stderr bytes.Buffer

	app := &cli.App{
		Version: "1.2.3",
		Runner:  runner,
		Stdin:   strings.NewReader(stdin),
		Stdout:  &stdout,
		Stderr:  &stderr,
		Now:     func() time.Time { return now },
	}

	code := app.Execute(t.Context(), args)

	return result{code: code, stdout: stdout.String(), stderr: stderr.String()}
}

// only asserts stdout is exactly one event and returns it.
func only(t *testing.T, stdout string) map[string]any {
	t.Helper()

	all := testutil.Events(t, stdout)
	require.Len(t, all, 1, stdout)

	return all[0]
}

func data(t *testing.T, event map[string]any) map[string]any {
	t.Helper()

	assert.Equal(t, "result", event["type"])

	d, ok := event["data"].(map[string]any)
	require.True(t, ok, "data is an object: %v", event)

	return d
}

func saveConfig(t *testing.T, token string) {
	t.Helper()

	testutil.WriteConfig(t, config.EnvToken+"="+token+"\n"+config.EnvBackupPath+"="+os.Getenv(config.EnvBackupPath)+"\n")
}

func TestStatus_JSON(t *testing.T) {
	env := testutil.SetupEnv(t)
	runner := testutil.NewRunner().Respond("op", []string{"--version"}, "2.30.0\n")

	res := execute(t, runner, "", "status", "--json")
	require.Equal(t, cli.ExitOK, res.code, res.stdout)
	assert.Empty(t, res.stderr)

	d := data(t, only(t, res.stdout))
	assert.Equal(t, "1.2.3", d["version"])
	assert.Equal(t, false, d["configured"])
	assert.Equal(t, env.BackupRoot, d["backupRoot"])
	assert.Equal(t, map[string]any{"installed": true, "version": "2.30.0"}, d["op"])
	assert.Nil(t, d["schedule"])
}

func TestStatus_human(t *testing.T) {
	testutil.SetupEnv(t)

	runner := testutil.NewRunner().Fail("op", nil, fmt.Errorf("op: %w", execx.ErrNotFound))

	res := execute(t, runner, "", "status")
	require.Equal(t, cli.ExitOK, res.code)
	assert.Contains(t, res.stdout, "Vaulby status")
	assert.Contains(t, res.stdout, "Last backup: never")
	assert.Contains(t, res.stdout, "Not configured yet")
	assert.Contains(t, res.stdout, "2026-06-15 14:30:05")
	assert.NotContains(t, res.stdout, "Old backups")
}

func TestStatus_humanRetention(t *testing.T) {
	testutil.SetupEnv(t)
	t.Setenv("BACKUP_RETENTION", "1w")

	res := execute(t, testutil.NewRunner().Respond("op", nil, "2.30.0"), "", "status")
	require.Equal(t, cli.ExitOK, res.code)
	assert.Contains(t, res.stdout, "Old backups: removed after 1 week")
}

func TestHistory_JSON(t *testing.T) {
	t.Run("lists backups in one result line", func(t *testing.T) {
		env := testutil.SetupEnv(t)
		testutil.MakeBackup(t, env.BackupRoot, "2026-06-01", "personal")
		testutil.MakeBackup(t, env.BackupRoot, "2026-06-14", "")

		res := execute(t, testutil.NewRunner(), "", "history", "--json")
		require.Equal(t, cli.ExitOK, res.code)

		event := only(t, res.stdout)
		assert.Equal(t, "result", event["type"])

		backups, ok := event["data"].([]any)
		require.True(t, ok)
		require.Len(t, backups, 2)

		latest, ok := backups[0].(map[string]any)
		require.True(t, ok)
		assert.Equal(t, "2026-06-14", latest["date"])
		assert.Equal(t, []any{}, latest["vaults"])

		oldest, ok := backups[1].(map[string]any)
		require.True(t, ok)
		assert.InDelta(t, 2, oldest["bytes"], 0)
	})

	t.Run("an empty root is an empty array", func(t *testing.T) {
		testutil.SetupEnv(t)

		res := execute(t, testutil.NewRunner(), "", "history", "--json")
		require.Equal(t, cli.ExitOK, res.code)
		assert.JSONEq(t, `{"data":[],"type":"result"}`+"\n", res.stdout)
	})

	t.Run("an unreadable root is a coded error", func(t *testing.T) {
		env := testutil.SetupEnv(t)
		require.NoError(t, os.WriteFile(env.BackupRoot, nil, 0o600))

		res := execute(t, testutil.NewRunner(), "", "history", "--json")
		assert.Equal(t, cli.ExitError, res.code)

		event := only(t, res.stdout)
		assert.Equal(t, "error", event["type"])
		assert.Equal(t, "destination_unwritable", event["code"])
		assert.Contains(t, event["message"], "read backup root")
	})
}

func TestHistory_human(t *testing.T) {
	env := testutil.SetupEnv(t)
	require.NoError(t, os.MkdirAll(filepath.Join(env.BackupRoot, "2026-06-01", "personal"), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(env.BackupRoot, "2026-06-01", "personal", "backup.csv"), make([]byte, 2048), 0o600))

	res := execute(t, testutil.NewRunner(), "", "history")
	require.Equal(t, cli.ExitOK, res.code)
	assert.Contains(t, res.stdout, "2026-06-01  (2.0 KiB)")
	assert.Contains(t, res.stdout, "personal  2.0 KiB")
	assert.Contains(t, res.stdout, "1 backup in "+env.BackupRoot)
}

func TestVerifyToken(t *testing.T) {
	const vaults = `[{"id":"v1","name":"Personal"},{"id":"v2","name":"Work"}]`

	tests := []struct {
		name      string
		args      []string
		stdin     string
		saved     string
		opErr     error
		wantCode  int
		wantError string
		wantToken string
	}{
		{name: "reads the token from stdin", args: []string{"verify-token", "--json"}, stdin: "  ops_from_stdin\n", wantToken: "ops_from_stdin"},
		{name: "empty stdin", args: []string{"verify-token", "--json"}, stdin: " \n", wantCode: cli.ExitError, wantError: "invalid_input"},
		{name: "rejected token", args: []string{"verify-token", "--json"}, stdin: "ops_bad", opErr: errors.New("401 Unauthorized"), wantCode: cli.ExitError, wantError: "token_invalid", wantToken: "ops_bad"},
		{name: "op missing", args: []string{"verify-token", "--json"}, stdin: "ops_x", opErr: fmt.Errorf("op: %w", execx.ErrNotFound), wantCode: cli.ExitError, wantError: "op_missing", wantToken: "ops_x"},
		{name: "cancelled", args: []string{"verify-token", "--json"}, stdin: "ops_x", opErr: context.Canceled, wantCode: cli.ExitCancelled, wantError: "cancelled", wantToken: "ops_x"},
		{name: "--saved verifies the saved token and ignores stdin", args: []string{"verify-token", "--saved", "--json"}, stdin: "ops_from_stdin", saved: "ops_saved", wantToken: "ops_saved"},
		{name: "--saved without a saved token", args: []string{"verify-token", "--saved", "--json"}, stdin: "ops_from_stdin", wantCode: cli.ExitError, wantError: "not_configured"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.SetupEnv(t)

			if tt.saved != "" {
				saveConfig(t, tt.saved)
			}

			runner := testutil.NewRunner()
			if tt.opErr != nil {
				runner.Fail("op", nil, tt.opErr)
			} else {
				runner.Respond("op", []string{"vault", "list"}, vaults)
			}

			res := execute(t, runner, tt.stdin, tt.args...)
			assert.Equal(t, tt.wantCode, res.code, res.stdout)

			event := only(t, res.stdout)
			if tt.wantError != "" {
				assert.Equal(t, "error", event["type"])
				assert.Equal(t, tt.wantError, event["code"])
			} else {
				assert.Equal(t, map[string]any{"vaults": []any{
					map[string]any{"id": "v1", "name": "Personal"},
					map[string]any{"id": "v2", "name": "Work"},
				}}, data(t, event))
			}

			if tt.wantToken == "" {
				assert.Empty(t, runner.Calls())

				return
			}

			// The token reaches op only through the child environment.
			calls := runner.Calls()
			require.Len(t, calls, 1)
			assert.Equal(t, []string{"vault", "list", "--format", "json", "--cache"}, calls[0].Args)
			assert.Equal(t, []string{"OP_SERVICE_ACCOUNT_TOKEN=" + tt.wantToken}, calls[0].Env)
		})
	}
}

func TestVerifyToken_noVaults(t *testing.T) {
	testutil.SetupEnv(t)

	res := execute(t, testutil.NewRunner().Respond("op", nil, "[]"), "ops_x", "verify-token", "--json")
	require.Equal(t, cli.ExitOK, res.code)
	assert.Equal(t, map[string]any{"vaults": []any{}}, data(t, only(t, res.stdout)))
}

func TestVerifyToken_human(t *testing.T) {
	testutil.SetupEnv(t)

	res := execute(t, testutil.NewRunner().Respond("op", nil, `[{"id":"v1","name":"Personal"}]`), "ops_x", "verify-token")
	require.Equal(t, cli.ExitOK, res.code)
	assert.Contains(t, res.stdout, "Token verified: access to 1 vault")
	assert.Contains(t, res.stdout, "Personal")
	assert.NotContains(t, res.stdout, "ops_x")
}

func TestBackup_JSON(t *testing.T) {
	t.Run("streams events for a full run", func(t *testing.T) {
		env := testutil.SetupEnv(t)
		saveConfig(t, "ops_saved")

		runner := testutil.NewRunner().
			Respond("op", []string{"--version"}, "2.30.0\n").
			Respond("op", []string{"vault", "list"}, `[{"id":"v1","name":"Personal"}]`).
			Respond("op", []string{"item", "list"}, `[{"id":"i1","title":"My Login"}]`).
			Respond("op", []string{"item", "get"}, string(testutil.SampleItem()))

		res := execute(t, runner, "", "backup", "--json")
		require.Equal(t, cli.ExitOK, res.code, res.stdout)

		var kinds []string
		for _, event := range testutil.Events(t, res.stdout) {
			kinds = append(kinds, fmt.Sprint(event["type"]))
		}

		assert.Equal(t, "start", kinds[0])
		assert.Equal(t, "done", kinds[len(kinds)-1])
		assert.Subset(t, kinds, []string{"task", "step", "vaults", "progress", "vaultSaved", "done"})
		assert.NotContains(t, kinds, "error")
		assert.FileExists(t, filepath.Join(env.BackupRoot, "2026-06-15", "personal", "backup.csv"))
	})

	t.Run("a scheduled run that is not due reports skipped", func(t *testing.T) {
		env := testutil.SetupEnv(t)
		t.Setenv(config.EnvToken, "ops_x")
		t.Setenv(config.EnvIntervalDays, "14")
		testutil.MakeBackup(t, env.BackupRoot, "2026-06-10", "")

		runner := testutil.NewRunner()

		res := execute(t, runner, "", "backup", "--scheduled", "--json")
		require.Equal(t, cli.ExitOK, res.code)

		assert.Equal(t, map[string]any{
			"type": "skipped", "lastBackup": "2026-06-10", "intervalDays": float64(14), "nextDue": "2026-06-24",
		}, testutil.LastEvent(t, res.stdout))
		assert.Empty(t, runner.Calls())
	})

	t.Run("a failure ends with one error event and exit code 1", func(t *testing.T) {
		testutil.SetupEnv(t)
		t.Setenv(config.EnvToken, "ops_x")

		runner := testutil.NewRunner().Fail("op", nil, fmt.Errorf("op: %w", execx.ErrNotFound))

		res := execute(t, runner, "", "backup", "--json")
		assert.Equal(t, cli.ExitError, res.code)

		last := testutil.LastEvent(t, res.stdout)
		assert.Equal(t, "error", last["type"])
		assert.Equal(t, "op_missing", last["code"])
		assert.Contains(t, last["message"], "brew install 1password-cli")
	})
}

func TestBackup_human(t *testing.T) {
	t.Run("a failure prints the error and the command's failure line", func(t *testing.T) {
		testutil.SetupEnv(t)

		res := execute(t, testutil.NewRunner(), "", "backup")
		assert.Equal(t, cli.ExitError, res.code)
		assert.Contains(t, res.stdout, "OP_SERVICE_ACCOUNT_TOKEN is not set. Run: vaulby setup")
		assert.Contains(t, res.stdout, "✖ Backup failed")
	})

	t.Run("cancellation prints Cancelled. and exits 130", func(t *testing.T) {
		testutil.SetupEnv(t)
		t.Setenv(config.EnvToken, "ops_x")

		res := execute(t, testutil.NewRunner().Fail("op", nil, context.Canceled), "", "backup")
		assert.Equal(t, cli.ExitCancelled, res.code)
		assert.Equal(t, "Cancelled.\n", res.stderr)
	})
}

func TestUninstall_JSON(t *testing.T) {
	t.Run("nothing installed", func(t *testing.T) {
		testutil.SetupEnv(t)

		runner := testutil.NewRunner()

		res := execute(t, runner, "", "uninstall", "--json")
		require.Equal(t, cli.ExitOK, res.code)
		assert.Equal(t, []map[string]any{
			{"type": "start", "title": "Vaulby uninstall"},
			{"type": "result", "data": map[string]any{"removed": false}},
		}, testutil.Events(t, res.stdout))
		assert.Empty(t, runner.Calls())
	})

	t.Run("requires --yes without a prompt", func(t *testing.T) {
		testutil.SetupEnv(t)
		testutil.InstallAgent(t, testutil.ReadFile(t, filepath.Join("..", "status", "testdata", "legacy-node.plist")))

		res := execute(t, testutil.NewRunner(), "", "uninstall", "--json")
		assert.Equal(t, cli.ExitError, res.code)

		assert.Equal(t, "invalid_input", testutil.LastEvent(t, res.stdout)["code"])
		assert.FileExists(t, launchd.AgentPath())
	})

	t.Run("removes the agent with --yes", func(t *testing.T) {
		testutil.SetupEnv(t)
		testutil.InstallAgent(t, testutil.ReadFile(t, filepath.Join("..", "status", "testdata", "legacy-node.plist")))

		runner := testutil.NewRunner().Respond("launchctl", nil, "")

		res := execute(t, runner, "", "uninstall", "--yes", "--json")
		require.Equal(t, cli.ExitOK, res.code, res.stdout)

		var removed []any
		for _, event := range testutil.EventsOf(t, res.stdout, "result") {
			removed = append(removed, data(t, event)["removed"])
		}

		assert.Equal(t, []any{true}, removed)
		assert.NoFileExists(t, launchd.AgentPath())
		assert.Equal(t, []string{"launchctl unload " + launchd.AgentPath()}, runner.Lines())
	})
}

func TestDelete_JSON(t *testing.T) {
	t.Run("deletes one dated backup with --yes", func(t *testing.T) {
		env := testutil.SetupEnv(t)
		dir := testutil.MakeBackup(t, env.BackupRoot, "2026-06-01", "personal")
		other := testutil.MakeBackup(t, env.BackupRoot, "2026-06-14", "personal")

		runner := testutil.NewRunner()

		res := execute(t, runner, "", "delete", "2026-06-01", "--yes", "--json")
		require.Equal(t, cli.ExitOK, res.code, res.stdout)

		var results []map[string]any
		for _, event := range testutil.EventsOf(t, res.stdout, "result") {
			results = append(results, data(t, event))
		}

		assert.Equal(t, []map[string]any{{"date": "2026-06-01", "path": dir}}, results)
		assert.NoDirExists(t, dir)
		assert.DirExists(t, other)
		assert.Empty(t, runner.Calls())
	})

	t.Run("requires --yes without a prompt", func(t *testing.T) {
		env := testutil.SetupEnv(t)
		dir := testutil.MakeBackup(t, env.BackupRoot, "2026-06-01", "personal")

		res := execute(t, testutil.NewRunner(), "", "delete", "2026-06-01", "--json")
		assert.Equal(t, cli.ExitError, res.code)

		last := testutil.LastEvent(t, res.stdout)
		assert.Equal(t, "invalid_input", last["code"])
		assert.Contains(t, last["message"], "--yes")
		assert.DirExists(t, dir)
	})

	tests := []struct {
		name, date, wantMsg string
	}{
		{name: "not a date", date: "latest", wantMsg: "not a backup date"},
		{name: "a path", date: "../2026-06-01", wantMsg: "not a backup date"},
		{name: "not found", date: "2026-05-01", wantMsg: "backup not found"},
		{name: "a file, not a backup folder", date: "2026-06-02", wantMsg: "not a backup folder"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := testutil.SetupEnv(t)
			dir := testutil.MakeBackup(t, env.BackupRoot, "2026-06-01", "personal")
			require.NoError(t, os.WriteFile(filepath.Join(env.BackupRoot, "2026-06-02"), nil, 0o600))

			res := execute(t, testutil.NewRunner(), "", "delete", tt.date, "--yes", "--json")
			assert.Equal(t, cli.ExitError, res.code)

			last := testutil.LastEvent(t, res.stdout)
			assert.Equal(t, "error", last["type"])
			assert.Equal(t, "invalid_input", last["code"])
			assert.Contains(t, last["message"], tt.wantMsg)
			assert.DirExists(t, dir)
			assert.FileExists(t, filepath.Join(env.BackupRoot, "2026-06-02"))
		})
	}

	t.Run("needs exactly one date", func(t *testing.T) {
		testutil.SetupEnv(t)

		res := execute(t, testutil.NewRunner(), "", "delete", "--yes", "--json")
		assert.Equal(t, cli.ExitError, res.code)
		assert.Equal(t, "error", only(t, res.stdout)["type"])
	})
}

func TestDelete_human(t *testing.T) {
	env := testutil.SetupEnv(t)
	dir := testutil.MakeBackup(t, env.BackupRoot, "2026-06-01", "")

	res := execute(t, testutil.NewRunner(), "", "delete", "2026-06-01", "--yes")
	require.Equal(t, cli.ExitOK, res.code, res.stdout)
	assert.Contains(t, res.stdout, "Deleted backup 2026-06-01")
	assert.Contains(t, res.stdout, "→ "+dir)
	assert.Contains(t, res.stdout, "✔ Deleted")
	assert.NoDirExists(t, dir)
}

func TestConfigure_rejectsBadInput(t *testing.T) {
	tests := []struct {
		name, stdin string
	}{
		{name: "not JSON", stdin: "token=ops_x"},
		{name: "unknown field", stdin: `{"backupPath":"/tmp/b","schedule":{"frequency":"daily","interval":1},"extra":1}`},
		{name: "empty", stdin: ""},
		{name: "retention with an unknown field", stdin: `{"backupPath":"/tmp/b","schedule":{"frequency":"daily","interval":1},"retention":{"count":1,"unit":"days","keep":1}}`},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.SetupEnv(t)

			runner := testutil.NewRunner()

			res := execute(t, runner, tt.stdin, "configure", "--json")
			assert.Equal(t, cli.ExitError, res.code)

			event := only(t, res.stdout)
			assert.Equal(t, "error", event["type"])
			assert.Equal(t, "invalid_input", event["code"])
			assert.Empty(t, runner.Calls())
			assert.NoFileExists(t, config.FilePath())
		})
	}
}

func TestConfigure_rejectsBadRetention(t *testing.T) {
	tests := []struct {
		name, retention, wantMsg string
	}{
		{name: "zero", retention: `{"count":0,"unit":"days"}`, wantMsg: "retention must be 1-365 days"},
		{name: "too many months", retention: `{"count":61,"unit":"months"}`, wantMsg: "retention must be 1-60 months"},
		{name: "unknown unit", retention: `{"count":1,"unit":"years"}`, wantMsg: "retention unit must be days, weeks or months"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.SetupEnv(t)
			t.Setenv(config.EnvToken, "ops_x")

			runner := testutil.NewRunner()
			stdin := `{"backupPath":"/tmp/b","schedule":{"frequency":"daily","interval":1},"retention":` + tt.retention + `}`

			res := execute(t, runner, stdin, "configure", "--json")
			assert.Equal(t, cli.ExitError, res.code)

			last := testutil.LastEvent(t, res.stdout)
			assert.Equal(t, "invalid_input", last["code"])
			assert.Contains(t, last["message"], tt.wantMsg)
			assert.Empty(t, runner.Calls())
			assert.NoFileExists(t, config.FilePath())
		})
	}
}

func TestSetup_JSONIsRefused(t *testing.T) {
	for _, args := range [][]string{{"setup", "--json"}, {"--json"}} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			testutil.SetupEnv(t)

			runner := testutil.NewRunner()

			res := execute(t, runner, "", args...)
			assert.Equal(t, cli.ExitError, res.code)

			event := only(t, res.stdout)
			assert.Equal(t, "invalid_input", event["code"])
			assert.Contains(t, event["message"], "configure --json")
			assert.Empty(t, runner.Calls())
		})
	}
}

func TestVersion(t *testing.T) {
	testutil.SetupEnv(t)

	res := execute(t, testutil.NewRunner(), "", "--version")
	require.Equal(t, cli.ExitOK, res.code)
	assert.Equal(t, "1.2.3\n", res.stdout)
}

func TestUnknownCommand(t *testing.T) {
	testutil.SetupEnv(t)

	res := execute(t, testutil.NewRunner(), "", "frobnicate", "--json")
	assert.Equal(t, cli.ExitError, res.code)
	assert.Equal(t, "error", only(t, res.stdout)["type"])
}

func TestShowToken(t *testing.T) {
	t.Run("json", func(t *testing.T) {
		testutil.SetupEnv(t)
		saveConfig(t, "ops_saved")

		runner := testutil.NewRunner()
		res := execute(t, runner, "", "show-token", "--json")
		require.Equal(t, cli.ExitOK, res.code, res.stdout)
		assert.Equal(t, map[string]any{"token": "ops_saved"}, data(t, only(t, res.stdout)))
		assert.Empty(t, runner.Calls())
	})

	t.Run("plain", func(t *testing.T) {
		testutil.SetupEnv(t)
		saveConfig(t, "ops_saved")

		res := execute(t, testutil.NewRunner(), "", "show-token")
		require.Equal(t, cli.ExitOK, res.code, res.stderr)
		assert.Equal(t, "ops_saved\n", res.stdout)
	})

	t.Run("nothing saved", func(t *testing.T) {
		testutil.SetupEnv(t)

		res := execute(t, testutil.NewRunner(), "", "show-token", "--json")
		assert.Equal(t, cli.ExitError, res.code)
		assert.Equal(t, "not_configured", only(t, res.stdout)["code"])
	})
}

func TestReadOnlyCommandsDoNotMigrate(t *testing.T) {
	for _, args := range [][]string{
		{"status", "--json"}, {"history", "--json"}, {"show-token", "--json"}, {"verify-token", "--saved", "--json"},
	} {
		t.Run(args[0], func(t *testing.T) {
			env := testutil.SetupEnv(t)
			legacy := filepath.Join(env.Home, ".config", "get-reflect")
			require.NoError(t, os.MkdirAll(legacy, 0o700))
			require.NoError(t, os.WriteFile(filepath.Join(legacy, "config.env"), []byte("OP_SERVICE_ACCOUNT_TOKEN=ops_old\n"), 0o600))

			runner := testutil.NewRunner().
				Respond("op", []string{"--version"}, "2.30.0\n").
				Respond("op", []string{"vault", "list"}, "[]")

			execute(t, runner, "", args...)

			assert.DirExists(t, legacy)
			assert.NoFileExists(t, config.FilePath())
		})
	}
}
