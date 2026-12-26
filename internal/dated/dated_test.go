package dated_test

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aerixity-labs/vaulby/internal/dated"
	"github.com/aerixity-labs/vaulby/internal/testutil"
)

func names(folders []dated.Folder) []string {
	out := make([]string, len(folders))
	for i, folder := range folders {
		out[i] = folder.Name
	}

	return out
}

// Ported from tests/utils/schedule-gate.test.ts (parseLatestBackupDate).
func TestParse(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name   string
		want   time.Time
		wantOK bool
	}{
		{name: "2026-03-14", want: testutil.Day(2026, 3, 14), wantOK: true},
		{name: "2028-02-29", want: testutil.Day(2028, 2, 29), wantOK: true},
		{name: ".DS_Store"},
		{name: "notes"},
		{name: ""},
		{name: "2026-13-99"},
		{name: "2026-02-30"},
		{name: "2027-02-29"},
		{name: "2026-6-1"},
		{name: "2026-06-01-copy"},
		{name: "x2026-06-01"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			got, ok := dated.Parse(tt.name)
			assert.Equal(t, tt.wantOK, ok)

			if tt.wantOK {
				assert.True(t, tt.want.Equal(got), "want %s, got %s", tt.want, got)
				assert.Equal(t, time.Local, got.Location())
			}
		})
	}
}

func TestList(t *testing.T) {
	t.Parallel()

	t.Run("lists real dated directories oldest first", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		testutil.Mkdirs(t, root, "2026-06-10", "2026-01-01", "2026-03-14", "notes", "2026-13-99", "2026-06-01-copy")

		// A dated file or symlink is not a backup folder.
		require.NoError(t, os.WriteFile(filepath.Join(root, "2026-12-31"), nil, 0o600))
		require.NoError(t, os.Symlink(filepath.Join(root, "2026-01-01"), filepath.Join(root, "2026-12-30")))

		folders, err := dated.List(root)
		require.NoError(t, err)
		assert.Equal(t, []string{"2026-01-01", "2026-03-14", "2026-06-10"}, names(folders))
		assert.True(t, testutil.Day(2026, 3, 14).Equal(folders[1].Date), "got %s", folders[1].Date)
	})

	t.Run("a missing root has none", func(t *testing.T) {
		t.Parallel()

		folders, err := dated.List(filepath.Join(t.TempDir(), "missing"))
		require.NoError(t, err)
		assert.Empty(t, folders)
	})

	t.Run("a root that is a file is an error", func(t *testing.T) {
		t.Parallel()

		file := filepath.Join(t.TempDir(), "file")
		require.NoError(t, os.WriteFile(file, nil, 0o600))

		_, err := dated.List(file)
		require.ErrorContains(t, err, "read backup root")
	})
}

// Ported from tests/utils/schedule-gate.test.ts (findLastBackupDate).
func TestLatest(t *testing.T) {
	t.Parallel()

	t.Run("returns the latest dated directory in the backup root", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		testutil.Mkdirs(t, root, "2026-01-01", "2026-06-10", "notes")

		// A dated file is not a backup folder.
		require.NoError(t, os.WriteFile(filepath.Join(root, "2026-12-31"), nil, 0o600))
		require.NoError(t, os.WriteFile(filepath.Join(root, "backup.json"), nil, 0o600))

		got, ok, err := dated.Latest(root)
		require.NoError(t, err)
		assert.True(t, ok)
		assert.True(t, testutil.Day(2026, 6, 10).Equal(got), "got %s", got)
	})

	t.Run("accepts a leap day", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		testutil.Mkdirs(t, root, "2028-02-29", "2027-12-31")

		got, ok, err := dated.Latest(root)
		require.NoError(t, err)
		assert.True(t, ok)
		assert.True(t, testutil.Day(2028, 2, 29).Equal(got), "got %s", got)
	})

	t.Run("reports no backup when the root does not exist", func(t *testing.T) {
		t.Parallel()

		_, ok, err := dated.Latest(filepath.Join(t.TempDir(), "missing"))
		require.NoError(t, err)
		assert.False(t, ok)
	})

	t.Run("reports no backup for an empty root", func(t *testing.T) {
		t.Parallel()

		_, ok, err := dated.Latest(t.TempDir())
		require.NoError(t, err)
		assert.False(t, ok)
	})

	t.Run("reports no backup when no folder is a date", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		testutil.Mkdirs(t, root, "random", "2026-13-99", "2026-02-30")

		_, ok, err := dated.Latest(root)
		require.NoError(t, err)
		assert.False(t, ok)
	})

	t.Run("fails when the root is not a directory", func(t *testing.T) {
		t.Parallel()

		file := filepath.Join(t.TempDir(), "file")
		require.NoError(t, os.WriteFile(file, nil, 0o600))

		_, _, err := dated.Latest(file)
		require.ErrorContains(t, err, "read backup root")
	})
}
