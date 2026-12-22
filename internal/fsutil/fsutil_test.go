package fsutil_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aerixity-labs/vaulby/internal/fsutil"
)

func TestWriteOwnerOnly(t *testing.T) {
	t.Parallel()

	t.Run("writes a new file owner-only", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "secret")
		require.NoError(t, fsutil.WriteOwnerOnly(path, []byte("data")))

		got, err := os.ReadFile(path)
		require.NoError(t, err)
		assert.Equal(t, "data", string(got))

		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, fsutil.FileMode, info.Mode().Perm())
	})

	t.Run("tightens an existing file's mode", func(t *testing.T) {
		t.Parallel()

		path := filepath.Join(t.TempDir(), "secret")
		require.NoError(t, os.WriteFile(path, []byte("old"), 0o644))
		require.NoError(t, fsutil.WriteOwnerOnly(path, []byte("new")))

		info, err := os.Stat(path)
		require.NoError(t, err)
		assert.Equal(t, fsutil.FileMode, info.Mode().Perm())
	})

	t.Run("replaces the file instead of writing through it", func(t *testing.T) {
		t.Parallel()

		dir := t.TempDir()
		path := filepath.Join(dir, "secret")
		require.NoError(t, os.WriteFile(path, []byte("old"), 0o600))
		require.NoError(t, os.Link(path, filepath.Join(dir, "reader")))

		require.NoError(t, fsutil.WriteOwnerOnly(path, []byte("new")))

		old, err := os.ReadFile(filepath.Join(dir, "reader"))
		require.NoError(t, err)
		assert.Equal(t, "old", string(old), "a reader of the old file never sees a partial write")

		entries, err := os.ReadDir(dir)
		require.NoError(t, err)
		assert.Len(t, entries, 2, "no temporary file is left behind")
	})

	t.Run("a missing directory is a write error", func(t *testing.T) {
		t.Parallel()

		err := fsutil.WriteOwnerOnly(filepath.Join(t.TempDir(), "missing", "secret"), nil)
		assert.ErrorContains(t, err, "write ")
	})
}
