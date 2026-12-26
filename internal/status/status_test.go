package status_test

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aerixity-labs/vaulby/internal/backup"
	"github.com/aerixity-labs/vaulby/internal/config"
	"github.com/aerixity-labs/vaulby/internal/execx"
	"github.com/aerixity-labs/vaulby/internal/launchd"
	"github.com/aerixity-labs/vaulby/internal/retention"
	"github.com/aerixity-labs/vaulby/internal/schedule"
	"github.com/aerixity-labs/vaulby/internal/status"
	"github.com/aerixity-labs/vaulby/internal/testutil"
)

// Collect reads HOME and the configuration from the environment: no parallel tests.

func goAgent(t *testing.T, program string) []byte {
	t.Helper()

	data, err := launchd.Build(launchd.NewAgent(program, map[string]int{"Day": 15, "Hour": 6, "Minute": 30}, "/usr/bin:/bin"))
	require.NoError(t, err)

	return data
}

func TestCollect_neverSetUp(t *testing.T) {
	env := testutil.SetupEnv(t)
	runner := testutil.NewRunner().Fail("op", nil, fmt.Errorf("op: %w", execx.ErrNotFound))

	s := status.Collect(t.Context(), runner, "1.2.3")

	assert.Equal(t, "1.2.3", s.Version)
	assert.False(t, s.Configured)
	assert.Equal(t, filepath.Join(env.Home, ".config", "vaulby", "config.env"), s.ConfigPath)
	assert.Equal(t, status.OpStatus{}, s.Op)
	assert.Equal(t, status.AgentStatus{
		Label: "com.user.vaulby",
		Path:  filepath.Join(env.Home, "Library", "LaunchAgents", "com.user.vaulby.plist"),
	}, s.Agent)
	assert.Nil(t, s.Schedule)
	assert.Empty(t, s.ScheduleText)
	assert.Zero(t, s.IntervalDays)
	assert.Nil(t, s.Retention)
	assert.Empty(t, s.RetentionText)
	assert.Equal(t, env.BackupRoot, s.BackupRoot)
	assert.Equal(t, config.DefaultBackupRoot(), s.DefaultBackupRoot)
	assert.Empty(t, s.LastBackup)
	assert.Nil(t, s.LastRun)
	assert.Equal(t, filepath.Join(env.Home, "Library", "Logs", "vaulby.log"), s.LogPath)

	// Read-only: no launchctl call without an agent.
	assert.Equal(t, []string{"op --version"}, runner.Lines())
}

func TestCollect_flagsALegacyNodeAgent(t *testing.T) {
	env := testutil.SetupEnv(t)
	t.Setenv(config.EnvToken, "ops_x")
	t.Setenv(config.EnvIntervalDays, "14")

	// An agent the TypeScript CLI installed (written by its own buildPlist).
	testutil.InstallAgent(t, testutil.ReadFile(t, filepath.Join("testdata", "legacy-node.plist")))

	testutil.WriteConfig(t, "OP_SERVICE_ACCOUNT_TOKEN=ops_x\nBACKUP_PATH="+env.BackupRoot+"\nBACKUP_INTERVAL_DAYS=14\n")
	testutil.MakeBackup(t, env.BackupRoot, "2026-06-01", "personal")
	testutil.MakeBackup(t, env.BackupRoot, "2026-06-14", "personal")

	run := backup.LastRun{
		StartedAt: time.Date(2026, 6, 14, 2, 0, 0, 0, time.UTC), FinishedAt: time.Date(2026, 6, 14, 2, 0, 9, 0, time.UTC),
		Scheduled: true, Outcome: backup.OutcomeSuccess, Vaults: []backup.VaultResult{{Name: "Personal", Items: 3, Dir: "/d"}},
	}
	require.NoError(t, backup.WriteLastRun(run))

	runner := testutil.NewRunner().
		Respond("op", []string{"--version"}, "2.30.0\n").
		Respond("launchctl", []string{"list", launchd.Label}, "{}")

	s := status.Collect(t.Context(), runner, "1.2.3")

	assert.True(t, s.Configured)
	assert.Equal(t, status.OpStatus{Installed: true, Version: "2.30.0"}, s.Op)
	assert.True(t, s.Agent.Installed)
	assert.True(t, s.Agent.Loaded)
	assert.Equal(t, "/opt/homebrew/bin/node", s.Agent.Program)
	assert.False(t, s.Agent.ProgramValid, "a Node.js agent must be re-pointed by setup")

	require.NotNil(t, s.Schedule)
	assert.Equal(t, schedule.Schedule{Frequency: schedule.Weekly, Interval: 2, Weekday: 1, Hour: 2}, *s.Schedule)
	assert.Equal(t, "Every 2 weeks on Monday at 02:00", s.ScheduleText)
	assert.Equal(t, 14, s.IntervalDays)
	assert.Equal(t, "2026-06-14", s.LastBackup)
	require.NotNil(t, s.LastRun)
	assert.Equal(t, run, *s.LastRun)

	assert.Equal(t, []string{"op --version", "launchctl list com.user.vaulby"}, runner.Lines())
}

func TestCollect_scheduleWithoutAgent(t *testing.T) {
	t.Run("comes from the config when automatic backups are off", func(t *testing.T) {
		testutil.SetupEnv(t)
		t.Setenv(config.EnvSchedule, `{"frequency":"monthly","interval":1,"weekday":0,"day":15,"hour":6,"minute":30}`)

		s := status.Collect(t.Context(), testutil.NewRunner(), "1.2.3")

		assert.False(t, s.Agent.Installed)
		require.NotNil(t, s.Schedule)
		assert.Equal(t, schedule.Schedule{Frequency: schedule.Monthly, Interval: 1, Day: 15, Hour: 6, Minute: 30}, *s.Schedule)
		assert.Equal(t, "On day 15 of every month at 06:30", s.ScheduleText)
	})

	t.Run("the installed agent wins over the config", func(t *testing.T) {
		testutil.SetupEnv(t)
		t.Setenv(config.EnvSchedule, `{"frequency":"daily","interval":1,"weekday":0,"day":0,"hour":1,"minute":0}`)
		testutil.InstallAgent(t, goAgent(t, "/usr/local/bin/vaulby"))

		s := status.Collect(t.Context(), testutil.NewRunner().Respond("launchctl", nil, ""), "1.2.3")

		require.NotNil(t, s.Schedule)
		assert.Equal(t, schedule.Monthly, s.Schedule.Frequency)
	})
}

func TestCollect_programValid(t *testing.T) {
	tests := []struct {
		name string
		file string
		// mode is the file's mode; 0 leaves it missing.
		mode os.FileMode
		dir  bool
		want bool
	}{
		{name: "an executable vaulby binary", file: "vaulby", mode: 0o755, want: true},
		{name: "not executable", file: "vaulby", mode: 0o600},
		{name: "missing", file: "vaulby"},
		{name: "a directory", file: "vaulby", dir: true},
		{name: "another program", file: "other", mode: 0o755},
		{name: "the Node.js entry script", file: "vaulby.js", mode: 0o755},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.SetupEnv(t)

			program := filepath.Join(t.TempDir(), tt.file)

			switch {
			case tt.dir:
				require.NoError(t, os.Mkdir(program, 0o755))
			case tt.mode != 0:
				mustWrite(t, program, tt.mode)
			}

			testutil.InstallAgent(t, goAgent(t, program))

			runner := testutil.NewRunner().
				Respond("op", nil, "2.30.0").
				Fail("launchctl", nil, errors.New("Could not find service"))

			s := status.Collect(t.Context(), runner, "dev")
			assert.Equal(t, program, s.Agent.Program)
			assert.Equal(t, tt.want, s.Agent.ProgramValid)
			assert.True(t, s.Agent.Installed)
			assert.False(t, s.Agent.Loaded)
			assert.Equal(t, "On day 15 of every month at 06:30", s.ScheduleText)
		})
	}
}

func mustWrite(t *testing.T, path string, mode os.FileMode) {
	t.Helper()

	require.NoError(t, os.WriteFile(path, []byte("#!/bin/sh\n"), 0o600))
	require.NoError(t, os.Chmod(path, mode))
}

func TestCollect_retention(t *testing.T) {
	testutil.SetupEnv(t)
	t.Setenv(config.EnvRetention, "3m")

	s := status.Collect(t.Context(), testutil.NewRunner(), "dev")
	assert.Equal(t, &retention.Policy{Count: 3, Unit: retention.Months}, s.Retention)
	assert.Equal(t, "3 months", s.RetentionText)
}

func TestCollect_corruptAgentIsReportedAsAbsent(t *testing.T) {
	testutil.SetupEnv(t)
	testutil.InstallAgent(t, []byte("garbage"))

	s := status.Collect(t.Context(), testutil.NewRunner(), "dev")
	assert.False(t, s.Agent.Installed)
	assert.Nil(t, s.Schedule)
}

// The macOS app decodes these names: they are part of the JSON contract.
func TestStatus_JSONContract(t *testing.T) {
	env := testutil.SetupEnv(t)
	t.Setenv(config.EnvRetention, "1w")
	testutil.InstallAgent(t, testutil.ReadFile(t, filepath.Join("testdata", "legacy-node.plist")))
	require.NoError(t, backup.WriteLastRun(backup.LastRun{Outcome: backup.OutcomeSuccess, Removed: []string{"2026-01-01"}}))
	testutil.MakeBackup(t, env.BackupRoot, "2026-06-14", "")

	runner := testutil.NewRunner().Respond("op", nil, "2.30.0").Respond("launchctl", nil, "")

	data, err := json.Marshal(status.Collect(t.Context(), runner, "dev"))
	require.NoError(t, err)

	var decoded map[string]any
	require.NoError(t, json.Unmarshal(data, &decoded))

	assert.ElementsMatch(t, []string{
		"version", "configured", "configPath", "op", "homebrew", "agent", "schedule", "scheduleText",
		"intervalDays", "retention", "retentionText", "backupRoot", "defaultBackupRoot", "lastBackup", "lastRun", "logPath",
	}, keys(decoded))
	assert.Equal(t, map[string]any{"count": float64(1), "unit": "weeks"}, decoded["retention"])
	assert.Equal(t, "1 week", decoded["retentionText"])
	assert.ElementsMatch(t, []string{"installed", "version"}, keys(decoded["op"]))
	assert.ElementsMatch(t, []string{"label", "path", "installed", "loaded", "program", "programValid"}, keys(decoded["agent"]))
	assert.ElementsMatch(t, []string{"frequency", "interval", "weekday", "day", "hour", "minute"}, keys(decoded["schedule"]))
	assert.ElementsMatch(t, []string{"startedAt", "finishedAt", "scheduled", "outcome", "vaults", "removed"}, keys(decoded["lastRun"]))
}

func keys(v any) []string {
	m, ok := v.(map[string]any)
	if !ok {
		return nil
	}

	return slices.Sorted(maps.Keys(m))
}
