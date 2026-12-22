package backup

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"syscall"
	"time"

	"github.com/aerixity-labs/vaulby/internal/apperr"
	"github.com/aerixity-labs/vaulby/internal/fsutil"
	"github.com/aerixity-labs/vaulby/internal/op"
)

// A run writes its vaults into a hidden staging folder in the backup root. The name is
// not a date, so history, the interval gate and retention never see it.
const stagePrefix = ".vaulby-partial-"

// staleStage is the age after which a staging folder belongs to a run that crashed.
const staleStage = 24 * time.Hour

// staged is a vault saved in the staging folder, waiting to move into its dated folder.
type staged struct {
	vault op.Vault
	items int
	dir   string
}

// createStage makes this run's staging folder, owner-only; the random suffix keeps
// concurrent runs apart. Being inside the root makes the final rename atomic.
func createStage(root string, started time.Time) (string, error) {
	if err := os.MkdirAll(root, fsutil.DirMode); err != nil {
		return "", fmt.Errorf("create %s: %w", root, err)
	}

	dir, err := os.MkdirTemp(root, stagePrefix+started.Format("2006-01-02-150405-"))
	if err != nil {
		return "", fmt.Errorf("create a staging folder in %s: %w", root, err)
	}

	return dir, nil
}

// removeStaleStages deletes what crashed runs left behind, which holds plaintext secrets.
// Younger staging folders may belong to a run that is still going.
func removeStaleStages(root string, now time.Time) error {
	// Glob fails only on a malformed pattern, and this one is fixed.
	matches, _ := filepath.Glob(filepath.Join(root, stagePrefix+"*"))

	var errs []error

	for _, dir := range matches {
		info, err := os.Lstat(dir)
		if err != nil || !info.IsDir() || now.Sub(info.ModTime()) < staleStage {
			continue
		}

		errs = append(errs, os.RemoveAll(dir))
	}

	return errors.Join(errs...)
}

// commit moves every staged vault into <root>/<date>/, each into a folder Dir reserves.
// When one move fails, the vaults already moved are removed again, so nothing is half saved.
func commit(root, date string, now time.Time, vaults []staged) (_ []VaultResult, err error) {
	dateDir := filepath.Join(root, date)
	_, statErr := os.Stat(dateDir)
	newDateDir := errors.Is(statErr, fs.ErrNotExist)

	moved := make([]VaultResult, 0, len(vaults))

	defer func() {
		if err == nil {
			return
		}

		// Best effort: the run already failed, and the date folder goes only if it is empty.
		for _, result := range moved {
			_ = os.RemoveAll(result.Dir)
		}

		if newDateDir {
			_ = os.Remove(dateDir)
		}
	}()

	for _, vault := range vaults {
		dir, err := Dir(root, vault.vault, date, now)
		if err != nil {
			return nil, apperr.Wrap(apperr.DestinationUnwritable, err)
		}

		moved = append(moved, VaultResult{Name: vault.vault.Name, Items: vault.items, Dir: dir})

		// rename(2) replaces the empty folder Dir reserved; os.Rename refuses any existing folder.
		if err := syscall.Rename(vault.dir, dir); err != nil {
			return nil, apperr.Wrap(apperr.DestinationUnwritable, fmt.Errorf("move %s into %s: %w", vault.vault.Name, dir, err))
		}
	}

	return moved, nil
}
