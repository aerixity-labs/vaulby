package history_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aerixity-labs/vaulby/internal/history"
)

func writeFile(t *testing.T, path string, size int, modified time.Time) {
	t.Helper()

	require.NoError(t, os.MkdirAll(filepath.Dir(path), 0o700))
	require.NoError(t, os.WriteFile(path, []byte(strings.Repeat("x", size)), 0o600))
	require.NoError(t, os.Chtimes(path, modified, modified))
}

func TestList(t *testing.T) {
	t.Parallel()

	t.Run("lists dated backups newest first with their sizes", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		t1 := time.Date(2026, 3, 14, 2, 0, 0, 0, time.UTC)
		t2 := t1.Add(time.Minute)

		writeFile(t, filepath.Join(root, "2026-03-14", "work", "backup.json"), 100, t1)
		writeFile(t, filepath.Join(root, "2026-03-14", "work", "backup.csv"), 20, t2)
		writeFile(t, filepath.Join(root, "2026-03-14", "personal", "backup.json"), 7, t1)
		writeFile(t, filepath.Join(root, "2026-01-05", "personal", "backup.json"), 3, t1)
		writeFile(t, filepath.Join(root, "2026-02-20", "personal", "backup.json"), 5, t1)

		// Not backups: a non-date folder, an impossible date, a dated file.
		writeFile(t, filepath.Join(root, "notes", "x.txt"), 1, t1)
		writeFile(t, filepath.Join(root, "2026-13-99", "v", "backup.json"), 1, t1)
		writeFile(t, filepath.Join(root, "2026-12-31"), 1, t1)
		// Loose files inside a dated folder are not vaults.
		writeFile(t, filepath.Join(root, "2026-03-14", ".DS_Store"), 9, t1)
		// A subfolder inside a vault is not counted.
		require.NoError(t, os.MkdirAll(filepath.Join(root, "2026-03-14", "work", "nested"), 0o700))

		backups, err := history.List(root)
		require.NoError(t, err)

		require.Len(t, backups, 3)
		assert.Equal(t, []string{"2026-03-14", "2026-02-20", "2026-01-05"},
			[]string{backups[0].Date, backups[1].Date, backups[2].Date})

		latest := backups[0]
		assert.Equal(t, filepath.Join(root, "2026-03-14"), latest.Path)
		assert.Equal(t, int64(127), latest.Bytes)
		require.Len(t, latest.Vaults, 2)

		assert.Equal(t, "personal", latest.Vaults[0].Name)
		assert.Equal(t, int64(7), latest.Vaults[0].Bytes)

		work := latest.Vaults[1]
		assert.Equal(t, "work", work.Name)
		assert.Equal(t, filepath.Join(root, "2026-03-14", "work"), work.Path)
		assert.Equal(t, int64(120), work.Bytes)
		assert.True(t, t2.Equal(work.Modified), "modified is the newest file's time, got %s", work.Modified)
	})

	t.Run("a missing root has no backups", func(t *testing.T) {
		t.Parallel()

		backups, err := history.List(filepath.Join(t.TempDir(), "missing"))
		require.NoError(t, err)
		assert.NotNil(t, backups)
		assert.Empty(t, backups)
	})

	t.Run("an empty dated folder has no vaults", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		require.NoError(t, os.Mkdir(filepath.Join(root, "2026-06-01"), 0o700))

		backups, err := history.List(root)
		require.NoError(t, err)
		require.Len(t, backups, 1)
		assert.NotNil(t, backups[0].Vaults)
		assert.Empty(t, backups[0].Vaults)
		assert.Zero(t, backups[0].Bytes)
	})

	t.Run("a root that is a file is an error", func(t *testing.T) {
		t.Parallel()

		root := filepath.Join(t.TempDir(), "file")
		require.NoError(t, os.WriteFile(root, nil, 0o600))

		_, err := history.List(root)
		assert.ErrorContains(t, err, "read backup root")
	})
}

func TestDelete(t *testing.T) {
	t.Parallel()

	modified := time.Date(2026, 3, 14, 2, 0, 0, 0, time.UTC)

	t.Run("removes the dated folder and everything in it", func(t *testing.T) {
		t.Parallel()

		root := t.TempDir()
		writeFile(t, filepath.Join(root, "2026-03-14", "work", "backup.json"), 10, modified)
		writeFile(t, filepath.Join(root, "2026-03-15", "work", "backup.json"), 10, modified)

		path, err := history.Delete(root, "2026-03-14")
		require.NoError(t, err)
		assert.Equal(t, filepath.Join(root, "2026-03-14"), path)
		assert.NoDirExists(t, path)
		assert.FileExists(t, filepath.Join(root, "2026-03-15", "work", "backup.json"))
	})

	tests := []struct {
		name    string
		date    string
		wantErr error
	}{
		{name: "not a date", date: "archive", wantErr: history.ErrInvalidDate},
		{name: "an impossible date", date: "2026-02-30", wantErr: history.ErrInvalidDate},
		{name: "a path", date: "../2026-03-14", wantErr: history.ErrInvalidDate},
		{name: "a date with a suffix", date: "2026-03-14/work", wantErr: history.ErrInvalidDate},
		{name: "empty", date: "", wantErr: history.ErrInvalidDate},
		{name: "missing", date: "2026-03-13", wantErr: history.ErrNotFound},
		{name: "a file with a date name", date: "2026-03-16", wantErr: history.ErrNotFound},
		{name: "a symlink to a folder", date: "2026-03-17", wantErr: history.ErrNotFound},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			root := t.TempDir()
			writeFile(t, filepath.Join(root, "2026-03-14", "work", "backup.json"), 10, modified)
			writeFile(t, filepath.Join(root, "2026-03-16"), 10, modified)

			target := filepath.Join(t.TempDir(), "elsewhere")
			writeFile(t, filepath.Join(target, "backup.json"), 10, modified)
			require.NoError(t, os.Symlink(target, filepath.Join(root, "2026-03-17")))

			_, err := history.Delete(root, tt.date)
			require.ErrorIs(t, err, tt.wantErr)

			assert.FileExists(t, filepath.Join(root, "2026-03-14", "work", "backup.json"))
			assert.FileExists(t, filepath.Join(root, "2026-03-16"))
			assert.FileExists(t, filepath.Join(target, "backup.json"))

			_, err = os.Lstat(filepath.Join(root, "2026-03-17"))
			assert.NoError(t, err, "the symlink is left in place")
		})
	}

	t.Run("a missing root is not found", func(t *testing.T) {
		t.Parallel()

		_, err := history.Delete(filepath.Join(t.TempDir(), "missing"), "2026-03-14")
		require.ErrorIs(t, err, history.ErrNotFound)
	})
}
