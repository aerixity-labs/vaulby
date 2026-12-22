package backup

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aerixity-labs/vaulby/internal/apperr"
	"github.com/aerixity-labs/vaulby/internal/op"
)

func TestCommit_rollsBackWhenAMoveFails(t *testing.T) {
	t.Parallel()

	root := t.TempDir()
	staged0 := filepath.Join(root, ".stage", "0")
	require.NoError(t, os.MkdirAll(staged0, 0o700))
	require.NoError(t, os.WriteFile(filepath.Join(staged0, "backup.json"), []byte("[]"), 0o600))

	_, err := commit(root, "2026-06-15", time.Now(), []staged{
		{vault: op.Vault{ID: "a", Name: "A"}, items: 1, dir: staged0},
		{vault: op.Vault{ID: "b", Name: "B"}, items: 1, dir: filepath.Join(root, ".stage", "missing")},
	})

	assert.Equal(t, apperr.DestinationUnwritable, apperr.CodeOf(err))
	assert.NoDirExists(t, filepath.Join(root, "2026-06-15"), "the moved vault and the new date folder are removed")
}
