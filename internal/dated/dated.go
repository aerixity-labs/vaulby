// Package dated owns the backup root's "YYYY-MM-DD" folders. The newest one is the only record
// of the last backup, so the gate, retention, history and status all read them through here.
package dated

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"regexp"
	"time"
)

// Layout is the name format of a backup's dated folder.
const Layout = "2006-01-02"

// time.Parse alone accepts single-digit fields such as "2026-6-1".
var pattern = regexp.MustCompile(`^\d{4}-\d{2}-\d{2}$`)

// Folder is one dated folder directly under the backup root.
type Folder struct {
	Name string
	Date time.Time
}

// Parse reads a dated folder name, "YYYY-MM-DD", as local midnight.
// Overflowing dates such as 2026-13-99 and any other name are rejected.
func Parse(name string) (time.Time, bool) {
	if !pattern.MatchString(name) {
		return time.Time{}, false
	}

	date, err := time.ParseInLocation(Layout, name, time.Local)
	if err != nil {
		return time.Time{}, false
	}

	return date, true
}

// List returns the dated directories in root, oldest first; a symlink or file is not a backup.
// A missing root has none.
func List(root string) ([]Folder, error) {
	entries, err := os.ReadDir(root)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}

	if err != nil {
		return nil, fmt.Errorf("read backup root: %w", err)
	}

	var folders []Folder

	// ReadDir sorts by name, which for "YYYY-MM-DD" is by date, and does not follow symlinks.
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}

		if date, ok := Parse(entry.Name()); ok {
			folders = append(folders, Folder{Name: entry.Name(), Date: date})
		}
	}

	return folders, nil
}

// Latest returns the date of the newest dated folder in root. ok is false when
// there is none.
func Latest(root string) (latest time.Time, ok bool, err error) {
	folders, err := List(root)
	if err != nil || len(folders) == 0 {
		return time.Time{}, false, err
	}

	return folders[len(folders)-1].Date, true, nil
}
