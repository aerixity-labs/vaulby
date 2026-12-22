package setup

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aerixity-labs/vaulby/internal/apperr"
	"github.com/aerixity-labs/vaulby/internal/config"
	"github.com/aerixity-labs/vaulby/internal/launchd"
	"github.com/aerixity-labs/vaulby/internal/retention"
	"github.com/aerixity-labs/vaulby/internal/schedule"
	"github.com/aerixity-labs/vaulby/internal/testutil"
	"github.com/aerixity-labs/vaulby/internal/ui"
)

// These tests swap the package's executable lookup and set the environment,
// so none of them runs in parallel.

const cellarBinary = "/opt/homebrew/Cellar/vaulby/1.2.3/bin/vaulby"

func stubExecutable(t *testing.T, path string, err error) {
	t.Helper()

	previous := executable
	executable = func() (string, error) { return path, err }

	t.Cleanup(func() { executable = previous })
}

var everyOtherMonday = schedule.Schedule{Frequency: schedule.Weekly, Interval: 2, Weekday: 1, Hour: 2, Minute: 0}

func TestAssertMacOS(t *testing.T) {
	assert.NoError(t, assertMacOS(), "the tests run on macOS")
}

func TestProgram(t *testing.T) {
	tests := []struct {
		name     string
		exe      string
		exeErr   error
		want     string
		wantCode apperr.Code
	}{
		{name: "Homebrew Cellar path uses the stable bin symlink", exe: cellarBinary, want: "/opt/homebrew/bin/vaulby"},
		{name: "Intel Homebrew prefix", exe: "/usr/local/Cellar/vaulby/2.0.0/bin/vaulby", want: "/usr/local/bin/vaulby"},
		{name: "any other path is used as is", exe: "/Applications/Vaulby.app/Contents/Helpers/vaulby", want: "/Applications/Vaulby.app/Contents/Helpers/vaulby"},
		{name: "go run binaries are refused", exe: "/var/folders/x/T/go-build123/b001/exe/vaulby", wantCode: apperr.InvalidInput},
		{name: "lookup failure", exeErr: errors.New("no proc"), wantCode: apperr.Internal},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stubExecutable(t, tt.exe, tt.exeErr)

			got, err := Program()
			if tt.wantCode != "" {
				require.Error(t, err)
				assert.Equal(t, tt.wantCode, apperr.CodeOf(err))

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestNormalizeBackupPath(t *testing.T) {
	t.Setenv("HOME", "/Users/test")

	tests := []struct {
		name, path, want string
		wantErr          string
	}{
		{name: "expands ~/", path: "~/Backups/1password", want: "/Users/test/Backups/1password"},
		{name: "expands ~ alone", path: "~", want: "/Users/test"},
		{name: "trims and cleans", path: "  /tmp/a/../b/  ", want: "/tmp/b"},
		{name: "cleans after expanding", path: "~/a/../b", want: "/Users/test/b"},
		{name: "empty", path: "", wantErr: "backup path cannot be empty"},
		{name: "blank", path: "   ", wantErr: "backup path cannot be empty"},
		{name: "relative", path: "Backups", wantErr: "enter an absolute backup path"},
		{name: "other user's home", path: "~nobody-vaulby/x", wantErr: "enter an absolute backup path"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := normalizeBackupPath(tt.path)
			if tt.wantErr != "" {
				require.ErrorContains(t, err, tt.wantErr)
				assert.Equal(t, apperr.InvalidInput, apperr.CodeOf(err))

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func apply(t *testing.T, runner *testutil.Runner, in Input) (Result, error) {
	t.Helper()

	var out bytes.Buffer

	return Apply(t.Context(), runner, ui.NewJSON(&out), in)
}

// applyOK applies in from a Homebrew install with a working launchctl.
func applyOK(t *testing.T, in Input) Result {
	t.Helper()

	stubExecutable(t, cellarBinary, nil)

	res, err := apply(t, testutil.NewRunner().Respond("launchctl", nil, ""), in)
	require.NoError(t, err)

	return res
}

func TestApply(t *testing.T) {
	env := testutil.SetupEnv(t)
	stubExecutable(t, cellarBinary, nil)

	runner := testutil.NewRunner().Respond("launchctl", nil, "")
	backupPath := filepath.Join(env.Home, "Backups")

	res, err := apply(t, runner, Input{Token: "  ops_new  ", BackupPath: " ~/Backups ", Schedule: everyOtherMonday})
	require.NoError(t, err)

	agentPath := filepath.Join(env.Home, "Library", "LaunchAgents", "com.user.vaulby.plist")
	configPath := filepath.Join(env.Home, ".config", "vaulby", "config.env")

	assert.Equal(t, Result{
		ConfigPath:   configPath,
		AgentPath:    agentPath,
		BackupPath:   backupPath,
		Schedule:     "Every 2 weeks on Monday at 02:00",
		IntervalDays: 14,
		Program:      "/opt/homebrew/bin/vaulby",
	}, res)

	// config.env: the TypeScript format, owner-only in an owner-only dir.
	assert.Equal(t, "# 1Password service account token (read-only access to your vaults)\n"+
		"OP_SERVICE_ACCOUNT_TOKEN=ops_new\n\n"+
		"# Backup destination directory\n"+
		"BACKUP_PATH="+backupPath+"\n\n"+
		"# Minimum days between scheduled runs (0 = every launchd cadence; e.g. 14 = every 2 weeks)\n"+
		"BACKUP_INTERVAL_DAYS=14\n\n"+
		"# Backup schedule, kept while automatic backups are off\n"+
		`BACKUP_SCHEDULE='{"frequency":"weekly","interval":2,"weekday":1,"day":0,"hour":2,"minute":0}'`+"\n",
		string(testutil.ReadFile(t, configPath)))
	assert.Equal(t, os.FileMode(0o600), testutil.Mode(t, configPath))
	assert.Equal(t, os.FileMode(0o700), testutil.Mode(t, filepath.Dir(configPath)))

	assert.Equal(t, os.FileMode(0o600), testutil.Mode(t, agentPath))
	assert.NoFileExists(t, filepath.Join(env.Home, ".config", "vaulby", "com.user.vaulby.plist"))

	agent, err := launchd.Parse(testutil.ReadFile(t, agentPath))
	require.NoError(t, err)
	assert.Equal(t, launchd.Agent{
		Label:                 "com.user.vaulby",
		ProgramArguments:      []string{"/opt/homebrew/bin/vaulby", "backup", "--scheduled"},
		WorkingDirectory:      env.Home,
		EnvironmentVariables:  map[string]string{"PATH": pathEnv},
		StartCalendarInterval: map[string]int{"Weekday": 1, "Hour": 2, "Minute": 0},
		StandardOutPath:       filepath.Join(env.Home, "Library", "Logs", "vaulby.log"),
		StandardErrorPath:     filepath.Join(env.Home, "Library", "Logs", "vaulby.log"),
	}, agent)

	assert.Equal(t, []string{"launchctl unload " + agentPath, "launchctl load " + agentPath}, runner.Lines())

	// A first backup in the same process reads the new settings.
	assert.Equal(t, "ops_new", config.Token())
	assert.Equal(t, backupPath, config.BackupRoot())
	assert.Equal(t, 14, config.IntervalDays())

	saved, ok := config.Schedule()
	assert.True(t, ok)
	assert.Equal(t, everyOtherMonday, saved)
}

func TestApply_keepsTheSavedToken(t *testing.T) {
	env := testutil.SetupEnv(t)
	t.Setenv(config.EnvToken, "ops_saved")
	applyOK(t, Input{BackupPath: "/tmp/vaulby-backups", Schedule: schedule.Schedule{Frequency: schedule.Daily, Interval: 1, Hour: 6}})

	contents := string(testutil.ReadFile(t, filepath.Join(env.Home, ".config", "vaulby", "config.env")))
	assert.Contains(t, contents, "OP_SERVICE_ACCOUNT_TOKEN=ops_saved\n")
	assert.Contains(t, contents, "BACKUP_INTERVAL_DAYS=0\n")
}

func TestApply_rejectsBadInput(t *testing.T) {
	tests := []struct {
		name     string
		in       Input
		exe      string
		wantCode apperr.Code
		wantMsg  string
	}{
		{
			name:     "invalid schedule",
			in:       Input{Token: "ops_x", BackupPath: "/tmp/b", Schedule: schedule.Schedule{Frequency: schedule.Monthly, Interval: 1, Day: 31}},
			wantCode: apperr.InvalidInput, wantMsg: "day must be 1-28",
		},
		{
			name:     "retention out of bounds",
			in:       Input{Token: "ops_x", BackupPath: "/tmp/b", Schedule: everyOtherMonday, Retention: &retention.Policy{Count: 61, Unit: retention.Months}},
			wantCode: apperr.InvalidInput, wantMsg: "retention must be 1-60 months",
		},
		{
			name:     "retention with an unknown unit",
			in:       Input{Token: "ops_x", BackupPath: "/tmp/b", Schedule: everyOtherMonday, Retention: &retention.Policy{Count: 1, Unit: "years"}},
			wantCode: apperr.InvalidInput, wantMsg: "retention unit must be days, weeks or months",
		},
		{
			name:     "relative backup path",
			in:       Input{Token: "ops_x", BackupPath: "Backups", Schedule: everyOtherMonday},
			wantCode: apperr.InvalidInput, wantMsg: "absolute backup path",
		},
		{
			name:     "no token given or saved",
			in:       Input{Token: "   ", BackupPath: "/tmp/b", Schedule: everyOtherMonday},
			wantCode: apperr.NotConfigured, wantMsg: "service account token is required",
		},
		{
			name:     "go run binary",
			in:       Input{Token: "ops_x", BackupPath: "/tmp/b", Schedule: everyOtherMonday},
			exe:      "/private/var/folders/T/go-build1/b001/exe/vaulby",
			wantCode: apperr.InvalidInput, wantMsg: "built binary",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			env := testutil.SetupEnv(t)

			exe := cellarBinary
			if tt.exe != "" {
				exe = tt.exe
			}

			stubExecutable(t, exe, nil)

			runner := testutil.NewRunner()

			_, err := apply(t, runner, tt.in)
			require.ErrorContains(t, err, tt.wantMsg)
			assert.Equal(t, tt.wantCode, apperr.CodeOf(err))
			assert.Empty(t, runner.Calls())
			assert.NoDirExists(t, filepath.Join(env.Home, ".config"))
		})
	}
}

func TestApply_retention(t *testing.T) {
	threeMonths := &retention.Policy{Count: 3, Unit: retention.Months}

	t.Run("writes the policy and sets it for the rest of the process", func(t *testing.T) {
		env := testutil.SetupEnv(t)
		t.Setenv(config.EnvToken, "ops_saved")
		res := applyOK(t, Input{BackupPath: "/tmp/b", Schedule: everyOtherMonday, Retention: threeMonths})
		assert.Equal(t, threeMonths, res.Retention)

		contents := string(testutil.ReadFile(t, filepath.Join(env.Home, ".config", "vaulby", "config.env")))
		assert.Contains(t, contents, "\nBACKUP_RETENTION=3m\n")

		policy, ok := config.Retention()
		assert.True(t, ok)
		assert.Equal(t, *threeMonths, policy)
	})

	t.Run("nil turns a saved policy off", func(t *testing.T) {
		env := testutil.SetupEnv(t)
		t.Setenv(config.EnvToken, "ops_saved")
		t.Setenv(config.EnvRetention, "2w")
		res := applyOK(t, Input{BackupPath: "/tmp/b", Schedule: everyOtherMonday})
		assert.Nil(t, res.Retention)

		contents := string(testutil.ReadFile(t, filepath.Join(env.Home, ".config", "vaulby", "config.env")))
		assert.NotContains(t, contents, "BACKUP_RETENTION")

		_, ok := config.Retention()
		assert.False(t, ok)
	})
}

func TestSavedRetention(t *testing.T) {
	testutil.SetupEnv(t)
	assert.Nil(t, savedRetention())

	t.Setenv(config.EnvRetention, "30d")
	assert.Equal(t, &retention.Policy{Count: 30, Unit: retention.Days}, savedRetention())

	t.Setenv(config.EnvRetention, "nonsense")
	assert.Nil(t, savedRetention())
}

func TestApply_loadFailure(t *testing.T) {
	testutil.SetupEnv(t)
	t.Setenv(config.EnvToken, "ops_x")
	stubExecutable(t, cellarBinary, nil)

	runner := testutil.NewRunner().
		Respond("launchctl", []string{"unload"}, "").
		Fail("launchctl", []string{"load"}, errors.New("Load failed: 5"))

	_, err := apply(t, runner, Input{BackupPath: "/tmp/b", Schedule: everyOtherMonday})
	require.ErrorContains(t, err, "Load failed: 5")
	assert.Equal(t, apperr.AgentFailed, apperr.CodeOf(err))
}
