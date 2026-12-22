package backup

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/aerixity-labs/vaulby/internal/config"
	"github.com/aerixity-labs/vaulby/internal/fsutil"
)

// last-run.json is how the latest run went, for the app. The interval gate never reads it:
// only the dated folders decide when backups run.

// Outcome is how a run ended.
type Outcome string

// Outcomes.
const (
	OutcomeSuccess Outcome = "success"
	OutcomeSkipped Outcome = "skipped"
	OutcomeFailed  Outcome = "failed"
)

// RunError is the error that ended a failed run.
type RunError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// LastRun is the record of the most recent run.
type LastRun struct {
	StartedAt  time.Time     `json:"startedAt"`
	FinishedAt time.Time     `json:"finishedAt"`
	Scheduled  bool          `json:"scheduled"`
	Outcome    Outcome       `json:"outcome"`
	Vaults     []VaultResult `json:"vaults"`
	// Removed lists the dated backups the retention policy removed after a
	// successful run, oldest first.
	Removed []string  `json:"removed,omitempty"`
	Error   *RunError `json:"error,omitempty"`
}

// WriteLastRun saves record owner-only, replacing the file atomically so the
// app never reads half a record.
func WriteLastRun(record LastRun) error {
	if record.Vaults == nil {
		record.Vaults = []VaultResult{}
	}

	data, err := json.MarshalIndent(record, "", "  ")
	if err != nil {
		return fmt.Errorf("encode last run: %w", err)
	}

	if err := os.MkdirAll(config.Dir(), fsutil.DirMode); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}

	return fsutil.WriteOwnerOnly(config.LastRunPath(), append(data, '\n'))
}

// ReadLastRun loads the record. ok is false when no run has been recorded.
func ReadLastRun() (record LastRun, ok bool, err error) {
	data, err := os.ReadFile(filepath.Clean(config.LastRunPath()))
	if errors.Is(err, fs.ErrNotExist) {
		return LastRun{}, false, nil
	}

	if err != nil {
		return LastRun{}, false, fmt.Errorf("read last run: %w", err)
	}

	if err := json.Unmarshal(data, &record); err != nil {
		return LastRun{}, false, fmt.Errorf("parse last run: %w", err)
	}

	return record, true, nil
}
