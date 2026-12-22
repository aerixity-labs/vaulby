package schedule_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"

	"github.com/aerixity-labs/vaulby/internal/schedule"
	"github.com/aerixity-labs/vaulby/internal/testutil"
)

// Ported from tests/utils/schedule-gate.test.ts (isBackupDue).
func TestIsBackupDue(t *testing.T) {
	t.Parallel()

	now := testutil.Day(2026, 6, 15)

	tests := []struct {
		name         string
		last         time.Time
		hasLast      bool
		intervalDays int
		now          time.Time
		want         bool
	}{
		{name: "due when interval is 0 (no gating)", last: testutil.Day(2026, 6, 14), hasLast: true, intervalDays: 0, now: now, want: true},
		{name: "due with no previous backup", intervalDays: 14, now: now, want: true},
		{name: "due once exactly intervalDays have elapsed", last: testutil.Day(2026, 6, 1), hasLast: true, intervalDays: 14, now: now, want: true},
		{name: "not due before intervalDays have elapsed", last: testutil.Day(2026, 6, 8), hasLast: true, intervalDays: 14, now: now, want: false},
		{name: "every 2 days skips the day in between", last: testutil.Day(2026, 6, 11), hasLast: true, intervalDays: 2, now: testutil.Day(2026, 6, 12), want: false},
		{name: "every 2 days runs on the second day", last: testutil.Day(2026, 6, 11), hasLast: true, intervalDays: 2, now: testutil.Day(2026, 6, 13), want: true},
		{name: "time of day is ignored", last: testutil.Day(2026, 6, 11).Add(23 * time.Hour), hasLast: true, intervalDays: 1, now: testutil.Day(2026, 6, 12).Add(time.Minute), want: true},
		{name: "negative interval never gates", last: testutil.Day(2026, 6, 15), hasLast: true, intervalDays: -3, now: now, want: true},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, schedule.IsBackupDue(tt.last, tt.hasLast, tt.intervalDays, tt.now))
		})
	}
}

func TestCalendarDaysBetween(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		a, b time.Time
		want int
	}{
		{name: "same day", a: testutil.Day(2026, 6, 15).Add(time.Hour), b: testutil.Day(2026, 6, 15).Add(22 * time.Hour), want: 0},
		{name: "late evening to early morning", a: testutil.Day(2026, 6, 14).Add(23 * time.Hour), b: testutil.Day(2026, 6, 15).Add(time.Hour), want: 1},
		{name: "across a month", a: testutil.Day(2026, 1, 31), b: testutil.Day(2026, 3, 1), want: 29},
		{name: "across DST start", a: testutil.Day(2026, 3, 1), b: testutil.Day(2026, 4, 1), want: 31},
		{name: "across DST end", a: testutil.Day(2026, 10, 1), b: testutil.Day(2026, 11, 30), want: 60},
		{name: "backwards", a: testutil.Day(2026, 6, 15), b: testutil.Day(2026, 6, 1), want: -14},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, schedule.CalendarDaysBetween(tt.a, tt.b))
		})
	}
}
