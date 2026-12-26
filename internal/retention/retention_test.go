package retention_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aerixity-labs/vaulby/internal/dated"
	"github.com/aerixity-labs/vaulby/internal/retention"
	"github.com/aerixity-labs/vaulby/internal/testutil"
)

func date(t *testing.T, s string) time.Time {
	t.Helper()

	d, err := time.ParseInLocation("2006-01-02 15:04", s, time.Local)
	require.NoError(t, err)

	return d
}

// folders builds dated folders, oldest first, as dated.List returns them.
func folders(t *testing.T, names ...string) []dated.Folder {
	t.Helper()

	out := make([]dated.Folder, len(names))

	for i, name := range names {
		d, ok := dated.Parse(name)
		require.True(t, ok, name)

		out[i] = dated.Folder{Name: name, Date: d}
	}

	return out
}

func TestPolicy_Validate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		policy  retention.Policy
		wantErr string
	}{
		{name: "1 day", policy: retention.Policy{Count: 1, Unit: retention.Days}},
		{name: "365 days", policy: retention.Policy{Count: 365, Unit: retention.Days}},
		{name: "104 weeks", policy: retention.Policy{Count: 104, Unit: retention.Weeks}},
		{name: "60 months", policy: retention.Policy{Count: 60, Unit: retention.Months}},
		{name: "zero", policy: retention.Policy{Count: 0, Unit: retention.Days}, wantErr: "retention must be 1-365 days, not 0"},
		{name: "negative", policy: retention.Policy{Count: -1, Unit: retention.Weeks}, wantErr: "retention must be 1-104 weeks"},
		{name: "366 days", policy: retention.Policy{Count: 366, Unit: retention.Days}, wantErr: "retention must be 1-365 days"},
		{name: "105 weeks", policy: retention.Policy{Count: 105, Unit: retention.Weeks}, wantErr: "retention must be 1-104 weeks"},
		{name: "61 months", policy: retention.Policy{Count: 61, Unit: retention.Months}, wantErr: "retention must be 1-60 months"},
		{name: "unknown unit", policy: retention.Policy{Count: 1, Unit: "years"}, wantErr: "retention unit must be days, weeks or months"},
		{name: "empty unit", policy: retention.Policy{Count: 1}, wantErr: "retention unit must be"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.policy.Validate()
			if tt.wantErr != "" {
				assert.ErrorContains(t, err, tt.wantErr)

				return
			}

			assert.NoError(t, err)
		})
	}
}

func TestPolicy_DescribeAndString(t *testing.T) {
	t.Parallel()

	tests := []struct {
		policy        retention.Policy
		describe, env string
	}{
		{policy: retention.Policy{Count: 1, Unit: retention.Days}, describe: "1 day", env: "1d"},
		{policy: retention.Policy{Count: 30, Unit: retention.Days}, describe: "30 days", env: "30d"},
		{policy: retention.Policy{Count: 1, Unit: retention.Weeks}, describe: "1 week", env: "1w"},
		{policy: retention.Policy{Count: 2, Unit: retention.Weeks}, describe: "2 weeks", env: "2w"},
		{policy: retention.Policy{Count: 1, Unit: retention.Months}, describe: "1 month", env: "1m"},
		{policy: retention.Policy{Count: 3, Unit: retention.Months}, describe: "3 months", env: "3m"},
	}

	for _, tt := range tests {
		t.Run(tt.env, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.describe, tt.policy.Describe())
			assert.Equal(t, tt.env, tt.policy.String())

			parsed, err := retention.Parse(tt.policy.String())
			require.NoError(t, err)
			assert.Equal(t, tt.policy, parsed)
		})
	}
}

func TestParse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		in      string
		want    retention.Policy
		wantErr bool
	}{
		{in: "3m", want: retention.Policy{Count: 3, Unit: retention.Months}},
		{in: "  2w\t", want: retention.Policy{Count: 2, Unit: retention.Weeks}},
		{in: "365d", want: retention.Policy{Count: 365, Unit: retention.Days}},
		{in: "", wantErr: true},
		{in: "   ", wantErr: true},
		{in: "0d", wantErr: true},
		{in: "03m", wantErr: true},
		{in: "-1d", wantErr: true},
		{in: "+1d", wantErr: true},
		{in: "366d", wantErr: true},
		{in: "105w", wantErr: true},
		{in: "61m", wantErr: true},
		{in: "3M", wantErr: true},
		{in: "3 m", wantErr: true},
		{in: "3", wantErr: true},
		{in: "m", wantErr: true},
		{in: "3y", wantErr: true},
		{in: "3mm", wantErr: true},
		{in: "1.5w", wantErr: true},
		{in: "99999999999999999999d", wantErr: true},
	}

	for _, tt := range tests {
		t.Run(tt.in, func(t *testing.T) {
			t.Parallel()

			got, err := retention.Parse(tt.in)
			if tt.wantErr {
				assert.Error(t, err)

				return
			}

			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
		})
	}
}

func TestPolicy_Cutoff(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		policy retention.Policy
		now    string
		want   string
	}{
		{name: "days", policy: retention.Policy{Count: 30, Unit: retention.Days}, now: "2026-12-21 23:59", want: "2026-11-21"},
		{name: "weeks", policy: retention.Policy{Count: 2, Unit: retention.Weeks}, now: "2026-12-21 00:00", want: "2026-12-07"},
		{name: "months", policy: retention.Policy{Count: 3, Unit: retention.Months}, now: "2026-12-21 12:00", want: "2026-09-21"},
		{name: "across a year", policy: retention.Policy{Count: 2, Unit: retention.Months}, now: "2026-01-15 08:00", want: "2025-11-15"},
		// time.AddDate rolls a missing day over into the next month.
		{name: "3 months before 31 May rolls over to 3 March", policy: retention.Policy{Count: 3, Unit: retention.Months}, now: "2026-05-31 09:00", want: "2026-03-03"},
		{name: "1 month before 31 March rolls over to 3 March", policy: retention.Policy{Count: 1, Unit: retention.Months}, now: "2026-03-31 09:00", want: "2026-03-03"},
		{name: "1 month before 31 December", policy: retention.Policy{Count: 1, Unit: retention.Months}, now: "2026-12-31 09:00", want: "2026-12-01"},
		{name: "leap day", policy: retention.Policy{Count: 1, Unit: retention.Months}, now: "2028-03-29 09:00", want: "2028-02-29"},
		{name: "1 day", policy: retention.Policy{Count: 1, Unit: retention.Days}, now: "2026-03-01 00:30", want: "2026-02-28"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got := tt.policy.Cutoff(date(t, tt.now))
			assert.Equal(t, tt.want, got.Format("2006-01-02"))
			assert.Equal(t, time.Local, got.Location())
			assert.Zero(t, got.Hour())
		})
	}
}

func TestExpired(t *testing.T) {
	t.Parallel()

	threeMonths := retention.Policy{Count: 3, Unit: retention.Months}

	tests := []struct {
		name  string
		names []string
		now   string
		want  []string
	}{
		{
			name:  "removes dates before the cutoff, oldest first",
			names: []string{"2026-01-15", "2026-06-01", "2026-09-20", "2026-12-21"},
			now:   "2026-12-21 10:00", want: []string{"2026-01-15", "2026-06-01", "2026-09-20"},
		},
		{
			name:  "the cutoff date itself is kept",
			names: []string{"2026-09-21", "2026-12-21"},
			now:   "2026-12-21 10:00", want: []string{},
		},
		{
			name:  "keeps the newest backup when everything is old",
			names: []string{"2025-01-01", "2025-02-01", "2025-03-01"},
			now:   "2026-12-21 10:00", want: []string{"2025-01-01", "2025-02-01"},
		},
		{
			name:  "a single old backup is kept",
			names: []string{"2020-01-01"},
			now:   "2026-12-21 10:00", want: []string{},
		},
		{
			name: "month-end cutoff rolls over (3 March)",
			names: []string{
				"2026-02-28", "2026-03-02", "2026-03-03", "2026-05-31",
			},
			now: "2026-05-31 10:00", want: []string{"2026-02-28", "2026-03-02"},
		},
		{name: "no folders", names: nil, now: "2026-12-21 10:00", want: []string{}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, retention.Expired(folders(t, tt.names...), threeMonths, date(t, tt.now)))
		})
	}
}

func TestPrune(t *testing.T) {
	t.Parallel()

	oneMonth := retention.Policy{Count: 1, Unit: retention.Months}
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)

	t.Run("removes expired dated folders and leaves everything else", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		testutil.MakeBackup(t, root, "2026-10-01", "personal")
		testutil.MakeBackup(t, root, "2026-11-20", "personal")
		testutil.MakeBackup(t, root, "2026-11-21", "personal")
		testutil.MakeBackup(t, root, "2026-12-21", "personal")
		testutil.MakeBackup(t, root, "archive", "")
		require.NoError(t, os.WriteFile(filepath.Join(root, "2026-01-01"), []byte("a file, not a backup"), 0o600))

		removed, err := retention.Prune(root, oneMonth, now)
		require.NoError(t, err)
		assert.Equal(t, []string{"2026-10-01", "2026-11-20"}, removed)

		assert.NoDirExists(t, filepath.Join(root, "2026-10-01"))
		assert.NoDirExists(t, filepath.Join(root, "2026-11-20"))
		assert.DirExists(t, filepath.Join(root, "2026-11-21", "personal"))
		assert.DirExists(t, filepath.Join(root, "2026-12-21", "personal"))
		assert.DirExists(t, filepath.Join(root, "archive"))
		assert.FileExists(t, filepath.Join(root, "2026-01-01"))
	})

	t.Run("keeps the newest folder when every backup is old", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		testutil.MakeBackup(t, root, "2025-01-01", "")
		testutil.MakeBackup(t, root, "2025-06-01", "")

		removed, err := retention.Prune(root, oneMonth, now)
		require.NoError(t, err)
		assert.Equal(t, []string{"2025-01-01"}, removed)
		assert.DirExists(t, filepath.Join(root, "2025-06-01"))
	})

	t.Run("never follows or removes a symlink to a directory", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		elsewhere := testutil.MakeBackup(t, t.TempDir(), "keep-me", "personal")
		require.NoError(t, os.Symlink(elsewhere, filepath.Join(root, "2025-01-01")))
		testutil.MakeBackup(t, root, "2026-12-21", "")

		removed, err := retention.Prune(root, oneMonth, now)
		require.NoError(t, err)
		assert.Equal(t, []string{}, removed)

		_, err = os.Lstat(filepath.Join(root, "2025-01-01"))
		require.NoError(t, err, "the symlink is left in place")
		assert.FileExists(t, filepath.Join(elsewhere, "personal", "backup.json"))
	})

	t.Run("a symlink does not count as the newest backup", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		testutil.MakeBackup(t, root, "2025-01-01", "")
		testutil.MakeBackup(t, root, "2025-02-01", "")
		require.NoError(t, os.Symlink(filepath.Join(root, "2025-01-01"), filepath.Join(root, "2026-12-21")))

		removed, err := retention.Prune(root, oneMonth, now)
		require.NoError(t, err)
		assert.Equal(t, []string{"2025-01-01"}, removed)
		assert.DirExists(t, filepath.Join(root, "2025-02-01"))
	})
}

func TestPrune_errors(t *testing.T) {
	t.Parallel()

	oneMonth := retention.Policy{Count: 1, Unit: retention.Months}
	now := time.Date(2026, 12, 21, 10, 0, 0, 0, time.Local)

	t.Run("a missing root removes nothing", func(t *testing.T) {
		t.Parallel()

		removed, err := retention.Prune(filepath.Join(t.TempDir(), "missing"), oneMonth, now)
		require.NoError(t, err)
		assert.Empty(t, removed)
	})

	t.Run("a root that is a file is an error", func(t *testing.T) {
		t.Parallel()

		root := filepath.Join(t.TempDir(), "file")
		require.NoError(t, os.WriteFile(root, nil, 0o600))

		_, err := retention.Prune(root, oneMonth, now)
		assert.ErrorContains(t, err, "read backup root")
	})

	t.Run("an invalid policy removes nothing", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		testutil.MakeBackup(t, root, "2020-01-01", "")
		testutil.MakeBackup(t, root, "2026-12-21", "")

		_, err := retention.Prune(root, retention.Policy{Count: 0, Unit: retention.Days}, now)
		require.Error(t, err)
		assert.DirExists(t, filepath.Join(root, "2020-01-01"))
	})

	t.Run("continues past a failed removal and reports it", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		testutil.MakeBackup(t, root, "2025-01-01", "locked")
		testutil.MakeBackup(t, root, "2025-02-01", "")
		testutil.MakeBackup(t, root, "2026-12-21", "")

		// A folder without write permission keeps its entries.
		locked := filepath.Join(root, "2025-01-01", "locked")
		require.NoError(t, os.Chmod(locked, 0o500))
		t.Cleanup(func() { _ = os.Chmod(locked, 0o700) })

		removed, err := retention.Prune(root, oneMonth, now)
		require.ErrorContains(t, err, "remove 2025-01-01")
		assert.Equal(t, []string{"2025-02-01"}, removed)
		assert.NoDirExists(t, filepath.Join(root, "2025-02-01"))
	})
}
