// Package config resolves Vaulby's paths and settings. It is the only package that reads
// configuration from the environment, and the only one that loads the config file into it.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"math"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/joho/godotenv"

	"github.com/aerixity-labs/vaulby/internal/jscompat"
	"github.com/aerixity-labs/vaulby/internal/retention"
	"github.com/aerixity-labs/vaulby/internal/schedule"
)

// Environment variable names, shared with config.env.
const (
	EnvToken        = "OP_SERVICE_ACCOUNT_TOKEN" //nolint:gosec // G101: the variable's name, not a credential.
	EnvBackupPath   = "BACKUP_PATH"
	EnvIntervalDays = "BACKUP_INTERVAL_DAYS"
	EnvRetention    = "BACKUP_RETENTION"
	EnvSchedule     = "BACKUP_SCHEDULE"
)

// Home returns $HOME, the base of every default path.
func Home() string {
	return os.Getenv("HOME")
}

// DefaultBackupRoot is iCloud Drive → Documents/security/vaulby-backups.
func DefaultBackupRoot() string {
	return filepath.Join(Home(), "Library", "Mobile Documents", "com~apple~CloudDocs",
		"Documents", "security", "vaulby-backups")
}

// ExpandHome expands a leading `~` as the TypeScript version's untildify did: `~`, `~/`, `~\`,
// and `~name` for the current user. The rest of the path is kept as written.
func ExpandHome(path string) string {
	home := Home()
	if home == "" || !strings.HasPrefix(path, "~") {
		return path
	}

	if path == "~" || strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		return home + path[1:]
	}

	if m := userTilde.FindStringSubmatch(path); m != nil && m[1] == currentUsername() {
		return home + m[2]
	}

	return path
}

// untildify's /^~([^/\\]+)(.*)/: JavaScript's `.` stops at line terminators,
// and whatever follows one is dropped.
var userTilde = regexp.MustCompile(`^~([^/\\]+)([^\n\r\x{2028}\x{2029}]*)`)

func currentUsername() string {
	u, err := user.Current()
	if err != nil {
		return ""
	}

	return u.Username
}

// BackupRoot honors a BACKUP_PATH override (with `~` expanded) and falls back
// to DefaultBackupRoot when it is unset or blank.
func BackupRoot() string {
	if override := jscompat.Trim(os.Getenv(EnvBackupPath)); override != "" {
		return ExpandHome(override)
	}

	return DefaultBackupRoot()
}

// IntervalDays is the minimum days between scheduled backups, read as JavaScript's Number():
// 0 (no gating) when unset, invalid or not positive; a fraction rounds up to whole days.
func IntervalDays() int {
	days, ok := jscompat.ParseNumber(os.Getenv(EnvIntervalDays))
	if !ok || math.IsInf(days, 0) || days <= 0 {
		return 0
	}

	return int(min(math.Ceil(days), maxIntervalDays))
}

// Larger intervals never come due either way; the cap keeps int conversion defined.
const maxIntervalDays = math.MaxInt32

// Retention is the policy for removing old backups, from BACKUP_RETENTION ("3m", "2w").
// ok is false, and nothing is ever removed, when it is unset or invalid.
func Retention() (policy retention.Policy, ok bool) {
	policy, err := retention.Parse(os.Getenv(EnvRetention))
	if err != nil {
		return retention.Policy{}, false
	}

	return policy, true
}

// Schedule is the schedule setup saved in BACKUP_SCHEDULE, which outlives the
// agent. ok is false when it is unset or not a valid schedule.
func Schedule() (s schedule.Schedule, ok bool) {
	if err := json.Unmarshal([]byte(os.Getenv(EnvSchedule)), &s); err != nil || s.Validate() != nil {
		return schedule.Schedule{}, false
	}

	return s, true
}

// Token returns the 1Password service account token from the environment.
func Token() string {
	return os.Getenv(EnvToken)
}

// Dir holds Vaulby's user configuration.
func Dir() string {
	return filepath.Join(Home(), ".config", "vaulby")
}

// FilePath is the env-format config file written by setup (mode 0600).
func FilePath() string {
	return filepath.Join(Dir(), "config.env")
}

// LastRunPath is the record of the most recent backup run, read by the app.
func LastRunPath() string {
	return filepath.Join(Dir(), "last-run.json")
}

// LoadFile loads the config file into the environment; variables already set win, as with
// Node's process.loadEnvFile. A missing file is not an error.
func LoadFile() error {
	err := godotenv.Load(FilePath())
	if err == nil || errors.Is(err, fs.ErrNotExist) {
		return nil
	}

	return fmt.Errorf("read %s: %w", FilePath(), err)
}

// Validate checks the variables a backup needs.
func Validate() error {
	if Home() == "" {
		return errors.New("HOME environment variable is not set")
	}

	if Token() == "" {
		return fmt.Errorf("%s is not set. Run: vaulby setup", EnvToken)
	}

	return nil
}
