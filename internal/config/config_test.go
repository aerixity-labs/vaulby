package config_test

import (
	"os"
	"os/user"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aerixity-labs/vaulby/internal/config"
	"github.com/aerixity-labs/vaulby/internal/retention"
	"github.com/aerixity-labs/vaulby/internal/schedule"
	"github.com/aerixity-labs/vaulby/internal/testutil"
)

// These tests change the process environment with t.Setenv, so none of them
// runs in parallel.

const testHome = "/Users/test"

func TestPaths(t *testing.T) {
	t.Setenv("HOME", testHome)

	assert.Equal(t, testHome, config.Home())
	assert.Equal(t, "/Users/test/Library/Mobile Documents/com~apple~CloudDocs/Documents/security/vaulby-backups",
		config.DefaultBackupRoot())
	assert.Equal(t, "/Users/test/.config/vaulby", config.Dir())
	assert.Equal(t, "/Users/test/.config/vaulby/config.env", config.FilePath())
	assert.Equal(t, "/Users/test/.config/vaulby/last-run.json", config.LastRunPath())
}

func TestExpandHome(t *testing.T) {
	t.Setenv("HOME", testHome)

	tests := []struct {
		name, path, want string
	}{
		{name: "tilde alone", path: "~", want: testHome},
		{name: "tilde slash", path: "~/", want: testHome + "/"},
		{name: "tilde path", path: "~/a/b", want: "/Users/test/a/b"},
		{name: "kept uncleaned", path: "~/a/../b", want: "/Users/test/a/../b"},
		{name: "backslash", path: `~\a`, want: `/Users/test\a`},
		{name: "absolute", path: "/tmp/x", want: "/tmp/x"},
		{name: "relative", path: "a/~/b", want: "a/~/b"},
		{name: "other user", path: "~nobody-vaulby/x", want: "~nobody-vaulby/x"},
		{name: "empty", path: "", want: ""},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assert.Equal(t, tt.want, config.ExpandHome(tt.path))
		})
	}
}

func TestExpandHome_currentUser(t *testing.T) {
	t.Setenv("HOME", testHome)

	u, err := user.Current()
	require.NoError(t, err)

	assert.Equal(t, "/Users/test/docs", config.ExpandHome("~"+u.Username+"/docs"))
	assert.Equal(t, testHome, config.ExpandHome("~"+u.Username))
	// untildify's `.` stops at a line break and drops the rest.
	assert.Equal(t, "/Users/test/a", config.ExpandHome("~"+u.Username+"/a\nb"))
}

func TestExpandHome_noHome(t *testing.T) {
	t.Setenv("HOME", "")

	assert.Equal(t, "~/x", config.ExpandHome("~/x"))
}

// Ported from tests/config.test.ts (getBackupRoot).
func TestBackupRoot(t *testing.T) {
	tests := []struct {
		name string
		env  *string
		want string
	}{
		{name: "iCloud default when unset", env: nil, want: "/Users/test/Library/Mobile Documents/com~apple~CloudDocs/Documents/security/vaulby-backups"},
		{name: "default when blank", env: new("  "), want: "/Users/test/Library/Mobile Documents/com~apple~CloudDocs/Documents/security/vaulby-backups"},
		{name: "BACKUP_PATH when set", env: new("/Volumes/Backups/1password"), want: "/Volumes/Backups/1password"},
		{name: "expands a leading ~", env: new("~/backups/1password"), want: "/Users/test/backups/1password"},
		{name: "trims surrounding white space", env: new("  /tmp/backups  "), want: "/tmp/backups"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("HOME", testHome)
			testutil.Setenv(t, config.EnvBackupPath, tt.env)

			assert.Equal(t, tt.want, config.BackupRoot())
			assert.Contains(t, config.DefaultBackupRoot(), "com~apple~CloudDocs")
		})
	}
}

// Ported from tests/config.test.ts (getIntervalDays).
func TestIntervalDays(t *testing.T) {
	tests := []struct {
		name string
		env  *string
		want int
	}{
		{name: "0 when unset", env: nil, want: 0},
		{name: "configured days", env: new("14"), want: 14},
		{name: "0 for zero", env: new("0"), want: 0},
		{name: "0 for negative", env: new("-5"), want: 0},
		{name: "0 for non-numeric", env: new("abc"), want: 0},
		{name: "fraction rounds up", env: new("1.5"), want: 2},
		{name: "huge values are capped", env: new("1e20"), want: 2147483647},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.Setenv(t, config.EnvIntervalDays, tt.env)

			assert.Equal(t, tt.want, config.IntervalDays())
		})
	}
}

func TestRetention(t *testing.T) {
	tests := []struct {
		name   string
		env    *string
		want   retention.Policy
		wantOK bool
	}{
		{name: "off when unset", env: nil},
		{name: "off when blank", env: new("  ")},
		{name: "off when invalid", env: new("3y")},
		{name: "off when out of bounds", env: new("61m")},
		{name: "off for zero", env: new("0d")},
		{name: "months", env: new("3m"), want: retention.Policy{Count: 3, Unit: retention.Months}, wantOK: true},
		{name: "weeks with spaces", env: new(" 2w "), want: retention.Policy{Count: 2, Unit: retention.Weeks}, wantOK: true},
		{name: "days", env: new("30d"), want: retention.Policy{Count: 30, Unit: retention.Days}, wantOK: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.Setenv(t, config.EnvRetention, tt.env)

			got, ok := config.Retention()
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestSchedule(t *testing.T) {
	weekly := schedule.Schedule{Frequency: schedule.Weekly, Interval: 2, Weekday: 1, Hour: 2}

	tests := []struct {
		name   string
		env    *string
		want   schedule.Schedule
		wantOK bool
	}{
		{name: "none when unset, as in an older config.env", env: nil},
		{name: "none when blank", env: new(" ")},
		{name: "none when not JSON", env: new("weekly")},
		{name: "none when invalid", env: new(`{"frequency":"hourly","interval":1}`)},
		{
			name: "the saved schedule", env: new(`{"frequency":"weekly","interval":2,"weekday":1,"day":0,"hour":2,"minute":0}`),
			want: weekly, wantOK: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			testutil.Setenv(t, config.EnvSchedule, tt.env)

			got, ok := config.Schedule()
			assert.Equal(t, tt.wantOK, ok)
			assert.Equal(t, tt.want, got)
		})
	}
}

// Ported from tests/config.test.ts (loadConfig).
func TestValidate(t *testing.T) {
	tests := []struct {
		name    string
		home    string
		token   *string
		wantErr string
	}{
		{name: "fails without a token", home: testHome, token: nil, wantErr: "OP_SERVICE_ACCOUNT_TOKEN"},
		{name: "fails with an empty token", home: testHome, token: new(""), wantErr: "OP_SERVICE_ACCOUNT_TOKEN"},
		{name: "fails without HOME", home: "", token: new("test-token"), wantErr: "HOME"},
		{name: "passes when both are set", home: testHome, token: new("test-token")},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Setenv("HOME", tt.home)
			testutil.Setenv(t, config.EnvToken, tt.token)

			err := config.Validate()
			if tt.wantErr == "" {
				assert.NoError(t, err)

				return
			}

			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

func TestToken(t *testing.T) {
	t.Setenv(config.EnvToken, "ops_abc")

	assert.Equal(t, "ops_abc", config.Token())
}

func TestLoadFile(t *testing.T) {
	t.Run("a missing file is not an error", func(t *testing.T) {
		t.Setenv("HOME", t.TempDir())

		assert.NoError(t, config.LoadFile())
	})

	t.Run("loads the file without overriding the environment", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		testutil.Unsetenv(t, config.EnvToken)
		testutil.Unsetenv(t, config.EnvIntervalDays)
		testutil.Unsetenv(t, config.EnvRetention)
		testutil.Unsetenv(t, config.EnvSchedule)
		t.Setenv(config.EnvBackupPath, "/from/environment")

		testutil.WriteConfig(t, config.RenderEnv(config.Values{
			Token: "ops_file", BackupPath: "/from/file", IntervalDays: 14, Schedule: &everyOtherMonday,
			Retention: &retention.Policy{Count: 2, Unit: retention.Weeks},
		}))

		require.NoError(t, config.LoadFile())
		assert.Equal(t, "ops_file", config.Token())
		assert.Equal(t, 14, config.IntervalDays())

		saved, ok := config.Schedule()
		assert.True(t, ok)
		assert.Equal(t, everyOtherMonday, saved)

		policy, ok := config.Retention()
		assert.True(t, ok)
		assert.Equal(t, retention.Policy{Count: 2, Unit: retention.Weeks}, policy)
		assert.Equal(t, "/from/environment", config.BackupRoot())
	})

	t.Run("an unreadable path is an error", func(t *testing.T) {
		home := t.TempDir()
		t.Setenv("HOME", home)
		require.NoError(t, os.MkdirAll(filepath.Join(config.FilePath(), "dir"), 0o700))

		assert.ErrorContains(t, config.LoadFile(), "config.env")
	})
}

type configGoldens struct {
	Home       string `json:"home"`
	BackupRoot []struct {
		Env  *string `json:"env"`
		Root string  `json:"root"`
	} `json:"backupRoot"`
	IntervalDays []struct {
		Env  *string `json:"env"`
		Days float64 `json:"days"`
	} `json:"intervalDays"`
}

func readConfigGoldens(t *testing.T) configGoldens {
	t.Helper()

	var g configGoldens
	testutil.ReadJSON(t, filepath.Join("testdata", "parity", "config.json"), &g)
	require.NotEmpty(t, g.BackupRoot)
	require.NotEmpty(t, g.IntervalDays)

	return g
}

// The goldens hold TypeScript getBackupRoot() for each BACKUP_PATH value.
func TestBackupRoot_parity(t *testing.T) {
	g := readConfigGoldens(t)

	for _, c := range g.BackupRoot {
		name := "unset"
		if c.Env != nil {
			name = *c.Env
		}

		t.Run(name, func(t *testing.T) {
			t.Setenv("HOME", g.Home)
			testutil.Setenv(t, config.EnvBackupPath, c.Env)

			assert.Equal(t, c.Root, config.BackupRoot())
		})
	}
}

// The goldens hold TypeScript getIntervalDays() per value. TypeScript gates on a fraction
// (`days >= 1.5`); Go rounds up to the same whole-day decision, as the contract needs an int.
func TestIntervalDays_parity(t *testing.T) {
	g := readConfigGoldens(t)

	for _, c := range g.IntervalDays {
		name := "unset"
		if c.Env != nil {
			name = *c.Env
		}

		t.Run(name, func(t *testing.T) {
			testutil.Setenv(t, config.EnvIntervalDays, c.Env)

			want := int(c.Days)
			if float64(want) != c.Days {
				want++
			}

			assert.Equal(t, want, config.IntervalDays())
		})
	}
}

func TestFileExists(t *testing.T) {
	testutil.SetupEnv(t)

	exists, err := config.FileExists()
	require.NoError(t, err)
	assert.False(t, exists)

	testutil.WriteConfig(t, "OP_SERVICE_ACCOUNT_TOKEN=ops_x\n")

	exists, err = config.FileExists()
	require.NoError(t, err)
	assert.True(t, exists)
}
