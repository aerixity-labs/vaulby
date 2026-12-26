package migrate_test

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aerixity-labs/vaulby/internal/config"
	"github.com/aerixity-labs/vaulby/internal/launchd"
	"github.com/aerixity-labs/vaulby/internal/migrate"
	"github.com/aerixity-labs/vaulby/internal/testutil"
)

const program = "/Applications/Vaulby.app/Contents/Helpers/vaulby"

const legacyConfig = "# 1Password service account token (read-only access to your vaults)\n" +
	"OP_SERVICE_ACCOUNT_TOKEN=ops_test\n\n" +
	"# Backup destination directory\n" +
	"BACKUP_PATH=/Users/test/Backups/1Password\n\n" +
	"# Minimum days between scheduled runs (0 = every launchd cadence; e.g. 14 = every 2 weeks)\n" +
	"BACKUP_INTERVAL_DAYS=14\n"

// An old setup: config, last run and a weekly agent (Sunday 03:00) under the old label.
func writeLegacy(t *testing.T, cfg string) {
	t.Helper()

	require.NoError(t, os.MkdirAll(migrate.LegacyDir(), 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(migrate.LegacyDir(), "config.env"), []byte(cfg), 0o600))
	require.NoError(t, os.WriteFile(filepath.Join(migrate.LegacyDir(), "last-run.json"), []byte(`{"ok":true}`), 0o600))

	agent := launchd.NewAgent("/Applications/GetReflect.app/Contents/MacOS/get-reflect",
		map[string]int{"Weekday": 0, "Hour": 3, "Minute": 0}, "/usr/bin:/bin")
	agent.Label = migrate.LegacyLabel
	agent.StandardOutPath = migrate.LegacyLogPath()
	agent.StandardErrorPath = migrate.LegacyLogPath()

	data, err := launchd.Build(agent)
	require.NoError(t, err)
	require.NoError(t, os.MkdirAll(filepath.Dir(migrate.LegacyAgentPath()), 0o755))
	require.NoError(t, os.WriteFile(migrate.LegacyAgentPath(), data, 0o600))
}

func TestRunWithNothingToMove(t *testing.T) {
	testutil.SetupEnv(t)

	runner := testutil.NewRunner()

	res, err := migrate.RunResult(context.Background(), runner, program)

	require.NoError(t, err)
	assert.Equal(t, migrate.Result{}, res)
	assert.NoDirExists(t, config.Dir())
	assert.Empty(t, runner.Calls())
}

func TestRunMovesConfigAndAgent(t *testing.T) {
	testutil.SetupEnv(t)
	writeLegacy(t, legacyConfig)
	require.NoError(t, os.MkdirAll(filepath.Dir(migrate.LegacyLogPath()), 0o755))
	require.NoError(t, os.WriteFile(migrate.LegacyLogPath(), []byte("old log\n"), 0o600))

	runner := testutil.NewRunner().Respond("launchctl", nil, "")

	res, err := migrate.RunResult(context.Background(), runner, program)

	require.NoError(t, err)
	assert.Equal(t, migrate.Result{Config: true, Agent: true}, res)

	assert.Equal(t, legacyConfig, string(testutil.ReadFile(t, config.FilePath())))
	assert.Equal(t, os.FileMode(0o600), testutil.Mode(t, config.FilePath()))
	assert.Equal(t, os.FileMode(0o700), testutil.Mode(t, config.Dir()))
	assert.JSONEq(t, `{"ok":true}`, string(testutil.ReadFile(t, config.LastRunPath())))

	agent, err := launchd.Parse(testutil.ReadFile(t, launchd.AgentPath()))
	require.NoError(t, err)
	assert.Equal(t, launchd.Label, agent.Label)
	assert.Equal(t, []string{program, "backup", "--scheduled"}, agent.ProgramArguments)
	assert.Equal(t, map[string]int{"Weekday": 0, "Hour": 3, "Minute": 0}, agent.StartCalendarInterval)
	assert.Equal(t, launchd.LogPath(), agent.StandardOutPath)

	assert.Equal(t, "old log\n", string(testutil.ReadFile(t, launchd.LogPath())))
	assert.NoFileExists(t, migrate.LegacyAgentPath())
	assert.NoFileExists(t, migrate.LegacyLogPath())
	assert.NoDirExists(t, migrate.LegacyDir())
	assert.Contains(t, runner.Lines(), "launchctl load "+launchd.AgentPath())
	assert.Contains(t, runner.Lines(), "launchctl unload "+migrate.LegacyAgentPath())

	again, err := migrate.RunResult(context.Background(), runner, program)
	require.NoError(t, err)
	assert.Equal(t, migrate.Result{}, again)
}

func TestRunKeepsTheOldDefaultBackupFolder(t *testing.T) {
	testutil.SetupEnv(t)
	writeLegacy(t, "OP_SERVICE_ACCOUNT_TOKEN=ops_test\nBACKUP_INTERVAL_DAYS=0\n")

	_, err := migrate.RunResult(context.Background(), testutil.NewRunner().Respond("launchctl", nil, ""), program)
	require.NoError(t, err)

	contents := string(testutil.ReadFile(t, config.FilePath()))
	assert.Contains(t, contents, "OP_SERVICE_ACCOUNT_TOKEN=ops_test\nBACKUP_INTERVAL_DAYS=0\n")
	assert.Contains(t, contents, "\nBACKUP_PATH="+migrate.LegacyDefaultBackupRoot()+"\n")
}

func TestRunWithoutProgramLeavesTheOldAgent(t *testing.T) {
	testutil.SetupEnv(t)
	writeLegacy(t, legacyConfig)

	runner := testutil.NewRunner()

	res, err := migrate.RunResult(context.Background(), runner, "")

	require.NoError(t, err)
	assert.Equal(t, migrate.Result{Config: true}, res)
	assert.FileExists(t, config.FilePath())
	assert.FileExists(t, migrate.LegacyAgentPath())
	assert.DirExists(t, migrate.LegacyDir())
	assert.NoFileExists(t, launchd.AgentPath())
	assert.Empty(t, runner.Calls())
}

func TestRunKeepsAnAgentVaulbyAlreadyInstalled(t *testing.T) {
	for _, running := range []string{program, ""} {
		t.Run("program "+running, func(t *testing.T) {
			testutil.SetupEnv(t)
			writeLegacy(t, legacyConfig)

			current, err := launchd.Build(launchd.NewAgent(program, map[string]int{"Hour": 6, "Minute": 0}, "/usr/bin:/bin"))
			require.NoError(t, err)
			testutil.InstallAgent(t, current)

			runner := testutil.NewRunner().Respond("launchctl", nil, "")

			res, err := migrate.RunResult(context.Background(), runner, running)

			require.NoError(t, err)
			assert.Equal(t, migrate.Result{Config: true, Agent: true}, res)
			assert.Equal(t, current, testutil.ReadFile(t, launchd.AgentPath()), "the old calendar never replaces the new one")
			assert.NoFileExists(t, migrate.LegacyAgentPath())
			assert.NoDirExists(t, migrate.LegacyDir())
			assert.Equal(t, []string{"launchctl unload " + migrate.LegacyAgentPath()}, runner.Lines())
		})
	}
}
