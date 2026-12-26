// Package schedule models the backup schedule. launchd cannot express "every N weeks", so it
// fires at the base unit and scheduled runs skip until Interval units have elapsed.
package schedule

import (
	"fmt"
	"regexp"
	"strconv"

	"github.com/aerixity-labs/vaulby/internal/jscompat"
)

// Frequency is the base unit launchd fires at.
type Frequency string

// Frequencies.
const (
	Daily   Frequency = "daily"
	Weekly  Frequency = "weekly"
	Monthly Frequency = "monthly"
)

// Valid reports whether f is a known frequency.
func (f Frequency) Valid() bool {
	_, ok := unitDays[f]

	return ok
}

// Schedule is when backups run. Weekday is used only by Weekly and Day only by Monthly.
// Interval is the count of base units between runs (1 = every unit).
type Schedule struct {
	Frequency Frequency `json:"frequency"`
	Interval  int       `json:"interval"`
	Weekday   int       `json:"weekday"`
	Day       int       `json:"day"`
	Hour      int       `json:"hour"`
	Minute    int       `json:"minute"`
}

// Weekdays maps launchd's Weekday 0 (Sunday) .. 6 (Saturday) to names.
var Weekdays = [7]string{"Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"}

// MaxMonthDay is the last day a monthly schedule may use, so every month has it.
const MaxMonthDay = 28

// Validate checks every field against the ranges the wizard accepts.
func (s Schedule) Validate() error {
	switch {
	case !s.Frequency.Valid():
		return fmt.Errorf("unknown frequency %q", s.Frequency)
	case s.Interval < 1:
		return fmt.Errorf("interval must be 1 or more, got %d", s.Interval)
	case s.Hour < 0 || s.Hour > 23 || s.Minute < 0 || s.Minute > 59:
		return fmt.Errorf("invalid time %02d:%02d", s.Hour, s.Minute)
	case s.Frequency == Weekly && (s.Weekday < 0 || s.Weekday > 6):
		return fmt.Errorf("weekday must be 0-6, got %d", s.Weekday)
	case s.Frequency == Monthly && (s.Day < 1 || s.Day > MaxMonthDay):
		return fmt.Errorf("day must be 1-%d, got %d", MaxMonthDay, s.Day)
	default:
		return nil
	}
}

var timePattern = regexp.MustCompile(`^(\d{1,2}):(\d{1,2})$`)

// ParseTime parses a 24-hour "HH:MM", trimming white space as JavaScript's trim does.
// ok is false when the value is malformed or out of range.
func ParseTime(value string) (hour, minute int, ok bool) {
	match := timePattern.FindStringSubmatch(jscompat.Trim(value))
	if match == nil {
		return 0, 0, false
	}

	hour, _ = strconv.Atoi(match[1])
	minute, _ = strconv.Atoi(match[2])

	if hour > 23 || minute > 59 {
		return 0, 0, false
	}

	return hour, minute, true
}

// unitDays is the length of one base unit. Monthly uses 28, a conservative
// lower bound for any real month.
var unitDays = map[Frequency]int{Daily: 1, Weekly: 7, Monthly: 28}

// IntervalToDays is the minimum number of days between runs. It is 0 when the
// interval is 1: the calendar cadence alone is then correct.
func IntervalToDays(s Schedule) int {
	if s.Interval <= 1 {
		return 0
	}

	return s.Interval * unitDays[s.Frequency]
}

func formatTime(hour, minute int) string {
	return fmt.Sprintf("%02d:%02d", hour, minute)
}

// Describe renders s for people, e.g. "Every 2 weeks on Monday at 02:00".
func Describe(s Schedule) string {
	at := "at " + formatTime(s.Hour, s.Minute)
	n := s.Interval

	switch s.Frequency {
	case Weekly:
		day := weekdayName(s.Weekday)
		if n == 1 {
			return fmt.Sprintf("Every %s %s", day, at)
		}

		return fmt.Sprintf("Every %d weeks on %s %s", n, day, at)
	case Monthly:
		if n == 1 {
			return fmt.Sprintf("On day %d of every month %s", s.Day, at)
		}

		return fmt.Sprintf("On day %d every %d months %s", s.Day, n, at)
	default:
		if n == 1 {
			return "Every day " + at
		}

		return fmt.Sprintf("Every %d days %s", n, at)
	}
}

func weekdayName(weekday int) string {
	if weekday < 0 || weekday >= len(Weekdays) {
		return "day " + strconv.Itoa(weekday)
	}

	return Weekdays[weekday]
}

// CalendarInterval is launchd's StartCalendarInterval: Hour, Minute, plus Weekday or Day.
// Interval is deliberately absent: launchd fires at the base unit and the gate does the rest.
func CalendarInterval(s Schedule) map[string]int {
	interval := map[string]int{"Hour": s.Hour, "Minute": s.Minute}

	switch s.Frequency {
	case Weekly:
		interval["Weekday"] = s.Weekday
	case Monthly:
		interval["Day"] = s.Day
	case Daily:
	}

	return interval
}

// FromCalendarInterval rebuilds a Schedule from an agent's StartCalendarInterval and the
// gate's days: the inverse of CalendarInterval plus IntervalToDays.
func FromCalendarInterval(interval map[string]int, intervalDays int) Schedule {
	s := Schedule{Frequency: Daily, Interval: 1, Hour: interval["Hour"], Minute: interval["Minute"]}

	if weekday, ok := interval["Weekday"]; ok {
		s.Frequency = Weekly
		s.Weekday = weekday
	} else if day, ok := interval["Day"]; ok {
		s.Frequency = Monthly
		s.Day = day
	}

	if unit := unitDays[s.Frequency]; intervalDays >= unit && intervalDays%unit == 0 {
		s.Interval = intervalDays / unit
	}

	return s
}
