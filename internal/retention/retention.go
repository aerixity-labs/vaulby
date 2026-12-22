// Package retention removes dated backups older than a configured period. The app previews
// the same rule, so Cutoff and Expired must stay in step with its RetentionMath.
package retention

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/aerixity-labs/vaulby/internal/dated"
)

// Unit is the unit of a retention period.
type Unit string

// Units.
const (
	Days   Unit = "days"
	Weeks  Unit = "weeks"
	Months Unit = "months"
)

// The longest period per unit: a year of days, two years of weeks, five years of months.
var maxCount = map[Unit]int{Days: 365, Weeks: 104, Months: 60}

var (
	unitSuffix = map[Unit]string{Days: "d", Weeks: "w", Months: "m"}
	suffixUnit = map[string]Unit{"d": Days, "w": Weeks, "m": Months}
	encoded    = regexp.MustCompile(`^([1-9][0-9]*)([dwm])$`)
)

// Policy keeps backups for Count Units. Its JSON form is part of the app contract.
type Policy struct {
	Count int  `json:"count"`
	Unit  Unit `json:"unit"`
}

// Validate checks the unit and that Count is within its bounds.
func (p Policy) Validate() error {
	limit, ok := maxCount[p.Unit]
	if !ok {
		return fmt.Errorf("retention unit must be days, weeks or months, not %q", p.Unit)
	}

	if p.Count < 1 || p.Count > limit {
		return fmt.Errorf("retention must be 1-%d %s, not %d", limit, p.Unit, p.Count)
	}

	return nil
}

// Describe names the period for people: "3 months", "1 week".
func (p Policy) Describe() string {
	unit := string(p.Unit)
	if p.Count == 1 {
		unit = strings.TrimSuffix(unit, "s")
	}

	return strconv.Itoa(p.Count) + " " + unit
}

// String is the config.env encoding: "30d", "2w", "3m".
func (p Policy) String() string {
	return strconv.Itoa(p.Count) + unitSuffix[p.Unit]
}

// Parse reads the config.env encoding, ignoring surrounding spaces.
func Parse(s string) (Policy, error) {
	m := encoded.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return Policy{}, fmt.Errorf("retention %q must be a number followed by d, w or m", s)
	}

	count, err := strconv.Atoi(m[1])
	if err != nil {
		return Policy{}, fmt.Errorf("retention %q: %w", s, err)
	}

	p := Policy{Count: count, Unit: suffixUnit[m[2]]}
	if err := p.Validate(); err != nil {
		return Policy{}, err
	}

	return p, nil
}

// Cutoff is the local date of now minus the period; older backups are expired. Months use
// time.AddDate, so a missing day rolls over: 3 months before 31 May is 3 March.
func (p Policy) Cutoff(now time.Time) time.Time {
	local := now.In(time.Local)
	today := time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.Local)

	switch p.Unit {
	case Days:
		return today.AddDate(0, 0, -p.Count)
	case Weeks:
		return today.AddDate(0, 0, -7*p.Count)
	case Months:
		return today.AddDate(0, -p.Count, 0)
	}

	return today
}

// Expired returns the folders dated before the cutoff, oldest first. folders must be oldest
// first, as dated.List returns them: the last, newest one is never expired.
func Expired(folders []dated.Folder, p Policy, now time.Time) []string {
	cutoff := p.Cutoff(now)
	expired := []string{}

	for i, folder := range folders {
		if i < len(folders)-1 && folder.Date.Before(cutoff) {
			expired = append(expired, folder.Name)
		}
	}

	return expired
}

// Prune removes the expired dated directories under root (never a symlink or file) and
// returns their dates, oldest first. A failed removal does not stop the others.
func Prune(root string, p Policy, now time.Time) ([]string, error) {
	if err := p.Validate(); err != nil {
		return nil, err
	}

	folders, err := dated.List(root)
	if err != nil {
		return nil, err
	}

	removed := []string{}

	var errs []error

	for _, name := range Expired(folders, p, now) {
		if err := os.RemoveAll(filepath.Join(root, name)); err != nil {
			errs = append(errs, fmt.Errorf("remove %s: %w", name, err))

			continue
		}

		removed = append(removed, name)
	}

	return removed, errors.Join(errs...)
}
