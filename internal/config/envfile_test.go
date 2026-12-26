package config_test

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aerixity-labs/vaulby/internal/config"
	"github.com/aerixity-labs/vaulby/internal/retention"
	"github.com/aerixity-labs/vaulby/internal/schedule"
	"github.com/aerixity-labs/vaulby/internal/testutil"
)

var (
	envValues        = config.Values{Token: "ops_abc123", BackupPath: "/Users/me/backups", IntervalDays: 14}
	everyOtherMonday = schedule.Schedule{Frequency: schedule.Weekly, Interval: 2, Weekday: 1, Hour: 2}
)

// Ported from tests/setup/env-file.test.ts (renderEnvFile).
func TestRenderEnv(t *testing.T) {
	t.Parallel()

	t.Run("includes every key with its value", func(t *testing.T) {
		t.Parallel()

		contents := config.RenderEnv(envValues)
		assert.Contains(t, contents, "OP_SERVICE_ACCOUNT_TOKEN=ops_abc123")
		assert.Contains(t, contents, "BACKUP_PATH=/Users/me/backups")
		assert.Contains(t, contents, "BACKUP_INTERVAL_DAYS=14")
	})

	t.Run("ends with a trailing newline", func(t *testing.T) {
		t.Parallel()

		v := envValues
		v.IntervalDays = 0
		assert.True(t, strings.HasSuffix(config.RenderEnv(v), "\n"))
	})

	t.Run("matches the TypeScript file byte for byte", func(t *testing.T) {
		t.Parallel()

		// renderEnvFile in src/setup/env-file.ts, for the same values.
		want := "# 1Password service account token (read-only access to your vaults)\n" +
			"OP_SERVICE_ACCOUNT_TOKEN=ops_abc123\n" +
			"\n" +
			"# Backup destination directory\n" +
			"BACKUP_PATH=/Users/me/backups\n" +
			"\n" +
			"# Minimum days between scheduled runs (0 = every launchd cadence; e.g. 14 = every 2 weeks)\n" +
			"BACKUP_INTERVAL_DAYS=14\n"
		assert.Equal(t, want, config.RenderEnv(envValues))
	})

	t.Run("appends the retention block only when a policy is set", func(t *testing.T) {
		t.Parallel()

		v := envValues
		v.Retention = &retention.Policy{Count: 3, Unit: retention.Months}

		want := config.RenderEnv(envValues) +
			"\n" +
			"# Remove backups older than this after each backup (d = days, w = weeks, m = months)\n" +
			"BACKUP_RETENTION=3m\n"
		assert.Equal(t, want, config.RenderEnv(v))
		assert.NotContains(t, config.RenderEnv(envValues), "BACKUP_RETENTION")
	})

	t.Run("appends the schedule only when one is set", func(t *testing.T) {
		t.Parallel()

		v := envValues
		v.Schedule = &everyOtherMonday

		want := config.RenderEnv(envValues) +
			"\n" +
			"# Backup schedule, kept while automatic backups are off\n" +
			`BACKUP_SCHEDULE='{"frequency":"weekly","interval":2,"weekday":1,"day":0,"hour":2,"minute":0}'` + "\n"
		assert.Equal(t, want, config.RenderEnv(v))
		assert.NotContains(t, config.RenderEnv(envValues), "BACKUP_SCHEDULE")
	})
}

func TestSave(t *testing.T) {
	t.Run("writes the file owner-only and sets the environment", func(t *testing.T) {
		testutil.SetupEnv(t)

		policy := retention.Policy{Count: 3, Unit: retention.Months}
		values := config.Values{Token: "ops_new", BackupPath: "/tmp/b", IntervalDays: 14, Schedule: &everyOtherMonday, Retention: &policy}
		require.NoError(t, config.Save(values))

		data, err := os.ReadFile(config.FilePath())
		require.NoError(t, err)
		assert.Equal(t, config.RenderEnv(values), string(data))
		assert.Equal(t, os.FileMode(0o600), testutil.Mode(t, config.FilePath()))
		assert.Equal(t, os.FileMode(0o700), testutil.Mode(t, config.Dir()))

		assert.Equal(t, "ops_new", os.Getenv(config.EnvToken))
		assert.Equal(t, "/tmp/b", os.Getenv(config.EnvBackupPath))
		assert.Equal(t, "14", os.Getenv(config.EnvIntervalDays))
		assert.Equal(t, "3m", os.Getenv(config.EnvRetention))

		saved, ok := config.Schedule()
		assert.True(t, ok)
		assert.Equal(t, everyOtherMonday, saved)
	})

	t.Run("no schedule unsets the schedule variable", func(t *testing.T) {
		testutil.SetupEnv(t)
		t.Setenv(config.EnvSchedule, `{"frequency":"daily","interval":1}`)

		require.NoError(t, config.Save(config.Values{Token: "ops_new", BackupPath: "/tmp/b"}))

		_, set := os.LookupEnv(config.EnvSchedule)
		assert.False(t, set)
	})

	t.Run("no policy unsets the retention variable", func(t *testing.T) {
		testutil.SetupEnv(t)
		t.Setenv(config.EnvRetention, "3m")

		require.NoError(t, config.Save(config.Values{Token: "ops_new", BackupPath: "/tmp/b"}))

		_, set := os.LookupEnv(config.EnvRetention)
		assert.False(t, set)
	})
}
