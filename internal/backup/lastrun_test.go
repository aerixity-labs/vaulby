package backup_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aerixity-labs/vaulby/internal/backup"
	"github.com/aerixity-labs/vaulby/internal/config"
	"github.com/aerixity-labs/vaulby/internal/testutil"
)

func TestWriteLastRun(t *testing.T) {
	t.Run("writes the record owner-only and atomically", func(t *testing.T) {
		testutil.SetupEnv(t)

		record := backup.LastRun{
			StartedAt:  time.Date(2026, 6, 15, 2, 0, 0, 0, time.UTC),
			FinishedAt: time.Date(2026, 6, 15, 2, 0, 3, 0, time.UTC),
			Scheduled:  true,
			Outcome:    backup.OutcomeFailed,
			Error:      &backup.RunError{Code: "op_failed", Message: "boom"},
		}
		require.NoError(t, backup.WriteLastRun(record))

		assert.Equal(t, os.FileMode(0o700), testutil.Mode(t, config.Dir()))
		assert.Equal(t, os.FileMode(0o600), testutil.Mode(t, config.LastRunPath()))
		assert.JSONEq(t, `{
			"startedAt": "2026-06-15T02:00:00Z",
			"finishedAt": "2026-06-15T02:00:03Z",
			"scheduled": true,
			"outcome": "failed",
			"vaults": [],
			"error": {"code": "op_failed", "message": "boom"}
		}`, string(testutil.ReadFile(t, config.LastRunPath())))

		// The temporary file is renamed into place, never left behind.
		entries, err := os.ReadDir(config.Dir())
		require.NoError(t, err)
		require.Len(t, entries, 1)
		assert.Equal(t, "last-run.json", entries[0].Name())
	})

	t.Run("replaces an earlier record and its loose mode", func(t *testing.T) {
		testutil.SetupEnv(t)
		require.NoError(t, os.MkdirAll(config.Dir(), 0o700))
		require.NoError(t, os.WriteFile(config.LastRunPath(), []byte("{}"), 0o600))
		require.NoError(t, os.Chmod(config.LastRunPath(), 0o644))

		require.NoError(t, backup.WriteLastRun(backup.LastRun{Outcome: backup.OutcomeSuccess}))

		assert.Equal(t, os.FileMode(0o600), testutil.Mode(t, config.LastRunPath()))
		assert.Equal(t, backup.OutcomeSuccess, readLastRun(t).Outcome)
	})

	t.Run("omits error on success and ends with a newline", func(t *testing.T) {
		testutil.SetupEnv(t)

		require.NoError(t, backup.WriteLastRun(backup.LastRun{
			Outcome: backup.OutcomeSuccess, Vaults: []backup.VaultResult{{Name: "V", Items: 2, Dir: "/d"}},
		}))

		data := string(testutil.ReadFile(t, config.LastRunPath()))
		assert.NotContains(t, data, `"error"`)
		assert.Contains(t, data, "\n  \"vaults\": [\n")
		assert.Equal(t, byte('\n'), data[len(data)-1])
	})

	t.Run("fails when the config dir cannot be created", func(t *testing.T) {
		env := testutil.SetupEnv(t)
		require.NoError(t, os.WriteFile(filepath.Join(env.Home, ".config"), nil, 0o600))

		assert.ErrorContains(t, backup.WriteLastRun(backup.LastRun{}), "create config dir")
	})
}

func TestReadLastRun(t *testing.T) {
	t.Run("reports no record when none was written", func(t *testing.T) {
		testutil.SetupEnv(t)

		_, ok, err := backup.ReadLastRun()
		require.NoError(t, err)
		assert.False(t, ok)
	})

	t.Run("round-trips a record", func(t *testing.T) {
		testutil.SetupEnv(t)

		want := backup.LastRun{
			StartedAt:  time.Date(2026, 6, 15, 2, 0, 0, 0, time.UTC),
			FinishedAt: time.Date(2026, 6, 15, 2, 1, 0, 0, time.UTC),
			Outcome:    backup.OutcomeSkipped,
			Vaults:     []backup.VaultResult{},
		}
		require.NoError(t, backup.WriteLastRun(want))

		assert.Equal(t, want, readLastRun(t))
	})

	t.Run("fails on a corrupt record", func(t *testing.T) {
		testutil.SetupEnv(t)
		require.NoError(t, os.MkdirAll(config.Dir(), 0o700))
		require.NoError(t, os.WriteFile(config.LastRunPath(), []byte("{"), 0o600))

		_, ok, err := backup.ReadLastRun()
		require.ErrorContains(t, err, "parse last run")
		assert.False(t, ok)
	})
}
