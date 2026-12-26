package schedule

import "time"

// IsBackupDue reports whether a scheduled backup should run now: always with no interval
// (<= 0) or no previous backup, else once intervalDays calendar days have elapsed.
func IsBackupDue(last time.Time, hasLast bool, intervalDays int, now time.Time) bool {
	if intervalDays <= 0 || !hasLast {
		return true
	}

	return calendarDaysBetween(last, now) >= intervalDays
}

// calendarDaysBetween counts calendar days from a to b in local time,
// ignoring the time of day and DST shifts.
func calendarDaysBetween(a, b time.Time) int {
	day := func(t time.Time) time.Time {
		local := t.In(time.Local)

		return time.Date(local.Year(), local.Month(), local.Day(), 0, 0, 0, 0, time.UTC)
	}

	return int(day(b).Sub(day(a)).Hours() / 24)
}
