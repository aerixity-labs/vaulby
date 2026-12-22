// Package history lists the backups under the backup root, newest first, and
// deletes one on request.
package history

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/aerixity-labs/vaulby/internal/dated"
)

// Backup is one dated folder.
type Backup struct {
	Date   string  `json:"date"`
	Path   string  `json:"path"`
	Bytes  int64   `json:"bytes"`
	Vaults []Vault `json:"vaults"`
}

// Vault is one vault folder inside a backup.
type Vault struct {
	Name     string    `json:"name"`
	Path     string    `json:"path"`
	Bytes    int64     `json:"bytes"`
	Modified time.Time `json:"modified"`
}

// Errors Find and Delete return when there is no backup to delete.
var (
	ErrInvalidDate = errors.New("not a backup date")
	ErrNotFound    = errors.New("backup not found")
)

// Find returns the path of the backup dated date in root. It must be a real folder directly
// under root: a symlink with that name does not count.
func Find(root, date string) (string, error) {
	if _, ok := dated.Parse(date); !ok {
		return "", fmt.Errorf("%q is %w (YYYY-MM-DD)", date, ErrInvalidDate)
	}

	path := filepath.Join(root, date)

	info, err := os.Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("%w: no backup dated %s in %s", ErrNotFound, date, root)
	}

	if err != nil {
		return "", fmt.Errorf("check %s: %w", path, err)
	}

	if !info.IsDir() {
		return "", fmt.Errorf("%w: %s is not a backup folder", ErrNotFound, path)
	}

	return path, nil
}

// Delete permanently removes the backup Find locates and returns its path.
func Delete(root, date string) (string, error) {
	path, err := Find(root, date)
	if err != nil {
		return "", err
	}

	if err := os.RemoveAll(path); err != nil {
		return "", fmt.Errorf("delete %s: %w", path, err)
	}

	return path, nil
}

// List returns the backups in root, newest first. A missing root has none.
func List(root string) ([]Backup, error) {
	folders, err := dated.List(root)
	if err != nil {
		return nil, err
	}

	backups := make([]Backup, 0, len(folders))

	for _, folder := range slices.Backward(folders) {
		backup, err := read(filepath.Join(root, folder.Name), folder.Name)
		if err != nil {
			return nil, err
		}

		backups = append(backups, backup)
	}

	return backups, nil
}

func read(dir, date string) (Backup, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return Backup{}, fmt.Errorf("read %s: %w", dir, err)
	}

	backup := Backup{Date: date, Path: dir, Vaults: []Vault{}}

	// ReadDir sorts by name, so the vaults come out in name order.
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		vault := Vault{Name: entry.Name(), Path: filepath.Join(dir, entry.Name())}

		files, err := os.ReadDir(vault.Path)
		if err != nil {
			return Backup{}, fmt.Errorf("read %s: %w", vault.Path, err)
		}

		for _, file := range files {
			info, err := file.Info()
			if err != nil || !info.Mode().IsRegular() {
				continue
			}

			vault.Bytes += info.Size()
			if info.ModTime().After(vault.Modified) {
				vault.Modified = info.ModTime()
			}
		}

		backup.Bytes += vault.Bytes
		backup.Vaults = append(backup.Vaults, vault)
	}

	return backup, nil
}
