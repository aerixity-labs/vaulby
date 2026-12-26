package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"strconv"
	"strings"

	"github.com/aerixity-labs/vaulby/internal/fsutil"
	"github.com/aerixity-labs/vaulby/internal/retention"
	"github.com/aerixity-labs/vaulby/internal/schedule"
)

// Values are the settings saved in config.env.
type Values struct {
	Token      string
	BackupPath string
	// IntervalDays is the minimum days between scheduled runs; 0 runs on every
	// calendar cadence.
	IntervalDays int
	// Schedule is kept so turning automatic backups back on restores it.
	Schedule *schedule.Schedule
	// Retention removes old backups after each one; nil keeps them all.
	Retention *retention.Policy
}

// renderEnv renders config.env in the TypeScript version's format, so existing installs keep
// working; the schedule and retention blocks appear only when set.
func renderEnv(v Values) string {
	lines := []string{
		"# 1Password service account token (read-only access to your vaults)",
		EnvToken + "=" + v.Token,
		"",
		"# Backup destination directory",
		EnvBackupPath + "=" + v.BackupPath,
		"",
		"# Minimum days between scheduled runs (0 = every launchd cadence; e.g. 14 = every 2 weeks)",
		EnvIntervalDays + "=" + strconv.Itoa(v.IntervalDays),
		"",
	}

	if v.Schedule != nil {
		lines = append(lines,
			"# Backup schedule, kept while automatic backups are off",
			EnvSchedule+"='"+encodeSchedule(*v.Schedule)+"'",
			"",
		)
	}

	if v.Retention != nil {
		lines = append(lines,
			"# Remove backups older than this after each backup (d = days, w = weeks, m = months)",
			EnvRetention+"="+v.Retention.String(),
			"",
		)
	}

	return strings.Join(lines, "\n")
}

// Save writes the config file and sets the same values in this process's environment,
// so the rest of the run (a first backup) reads what the file now holds.
func Save(v Values) error {
	if err := os.MkdirAll(Dir(), fsutil.DirMode); err != nil {
		return fmt.Errorf("create %s: %w", Dir(), err)
	}

	if err := fsutil.WriteOwnerOnly(FilePath(), []byte(renderEnv(v))); err != nil {
		return err
	}

	return setEnv(v)
}

func encodeSchedule(s schedule.Schedule) string {
	data, _ := json.Marshal(s) // A struct of strings and ints always encodes.

	return string(data)
}

func setEnv(v Values) error {
	set := map[string]string{EnvToken: v.Token, EnvBackupPath: v.BackupPath, EnvIntervalDays: strconv.Itoa(v.IntervalDays)}

	var unset []string

	if v.Schedule != nil {
		set[EnvSchedule] = encodeSchedule(*v.Schedule)
	} else {
		unset = append(unset, EnvSchedule)
	}

	if v.Retention != nil {
		set[EnvRetention] = v.Retention.String()
	} else {
		unset = append(unset, EnvRetention)
	}

	for key, value := range set {
		if err := os.Setenv(key, value); err != nil {
			return fmt.Errorf("set %s: %w", key, err)
		}
	}

	for _, key := range unset {
		if err := os.Unsetenv(key); err != nil {
			return fmt.Errorf("unset %s: %w", key, err)
		}
	}

	return nil
}

// FileExists reports whether the config file exists, that is, whether
// Vaulby has been set up.
func FileExists() (bool, error) {
	_, err := os.Stat(FilePath())
	if err == nil {
		return true, nil
	}

	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}

	return false, fmt.Errorf("check config: %w", err)
}
