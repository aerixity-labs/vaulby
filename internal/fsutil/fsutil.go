// Package fsutil writes files only their owner can read: backups hold plaintext
// secrets, config.env the service account token.
package fsutil

import (
	"fmt"
	"os"
	"path/filepath"
)

// Owner-only modes for every file and directory Vaulby writes.
const (
	FileMode os.FileMode = 0o600
	DirMode  os.FileMode = 0o700
)

// WriteOwnerOnly writes data to path with FileMode via a temporary file renamed
// over path, so a reader never sees half a file.
func WriteOwnerOnly(path string, data []byte) error {
	tmp, err := os.CreateTemp(filepath.Dir(path), "."+filepath.Base(path)+".*.tmp")
	if err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	defer func() { _ = os.Remove(tmp.Name()) }() // After the rename there is nothing to remove.

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()

		return fmt.Errorf("write %s: %w", path, err)
	}

	if err := tmp.Close(); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	if err := os.Chmod(tmp.Name(), FileMode); err != nil {
		return fmt.Errorf("restrict %s: %w", path, err)
	}

	if err := os.Rename(tmp.Name(), path); err != nil {
		return fmt.Errorf("write %s: %w", path, err)
	}

	return nil
}
