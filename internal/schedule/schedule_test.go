package schedule_test

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/aerixity-labs/vaulby/internal/schedule"
	"github.com/aerixity-labs/vaulby/internal/testutil"
)

func daily(interval, hour, minute int) schedule.Schedule {
	return schedule.Schedule{Frequency: schedule.Daily, Interval: interval, Hour: hour, Minute: minute}
}

func weekly(interval, weekday, hour, minute int) schedule.Schedule {
	return schedule.Schedule{Frequency: schedule.Weekly, Interval: interval, Weekday: weekday, Hour: hour, Minute: minute}
}

func monthly(interval, day, hour, minute int) schedule.Schedule {
	return schedule.Schedule{Frequency: schedule.Monthly, Interval: interval, Day: day, Hour: hour, Minute: minute}
}

func TestFrequency_Valid(t *testing.T) {
	t.Parallel()

	for _, f := range []schedule.Frequency{schedule.Daily, schedule.Weekly, schedule.Monthly} {
		assert.True(t, f.Valid(), f)
	}

	for _, f := range []schedule.Frequency{"", "hourly", "Daily"} {
		assert.False(t, f.Valid(), f)
	}
}

func TestSchedule_Validate(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name    string
		s       schedule.Schedule
		wantErr string
	}{
		{name: "daily", s: daily(1, 2, 0)},
		{name: "weekly Sunday", s: weekly(2, 0, 0, 0)},
		{name: "weekly Saturday", s: weekly(1, 6, 23, 59)},
		{name: "monthly day 1", s: monthly(1, 1, 9, 5)},
		{name: "monthly day 28", s: monthly(12, 28, 9, 5)},
		{name: "daily ignores weekday and day", s: schedule.Schedule{Frequency: schedule.Daily, Interval: 1, Weekday: 9, Day: 99}},
		{name: "unknown frequency", s: schedule.Schedule{Frequency: "hourly", Interval: 1}, wantErr: `unknown frequency "hourly"`},
		{name: "zero interval", s: daily(0, 2, 0), wantErr: "interval must be 1 or more, got 0"},
		{name: "negative interval", s: daily(-1, 2, 0), wantErr: "interval must be 1 or more, got -1"},
		{name: "hour 24", s: daily(1, 24, 0), wantErr: "invalid time 24:00"},
		{name: "negative hour", s: daily(1, -1, 0), wantErr: "invalid time"},
		{name: "minute 60", s: daily(1, 2, 60), wantErr: "invalid time 02:60"},
		{name: "weekday 7", s: weekly(1, 7, 2, 0), wantErr: "weekday must be 0-6, got 7"},
		{name: "negative weekday", s: weekly(1, -1, 2, 0), wantErr: "weekday must be 0-6, got -1"},
		{name: "day 0", s: monthly(1, 0, 2, 0), wantErr: "day must be 1-28, got 0"},
		{name: "day 29", s: monthly(1, 29, 2, 0), wantErr: "day must be 1-28, got 29"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			err := tt.s.Validate()
			if tt.wantErr == "" {
				assert.NoError(t, err)

				return
			}

			assert.ErrorContains(t, err, tt.wantErr)
		})
	}
}

// Ported from tests/setup/schedule.test.ts (parseTime).
func TestParseTime(t *testing.T) {
	t.Parallel()

	tests := []struct {
		input        string
		hour, minute int
		ok           bool
	}{
		{"02:00", 2, 0, true},
		{"23:59", 23, 59, true},
		{"9:5", 9, 5, true},
		{"24:00", 0, 0, false},
		{"12:60", 0, 0, false},
		{"noon", 0, 0, false},
		{"", 0, 0, false},
		{"1200", 0, 0, false},
	}

	for _, tt := range tests {
		t.Run(tt.input, func(t *testing.T) {
			t.Parallel()

			hour, minute, ok := schedule.ParseTime(tt.input)
			assert.Equal(t, tt.ok, ok)
			assert.Equal(t, tt.hour, hour)
			assert.Equal(t, tt.minute, minute)
		})
	}
}

// Ported from tests/setup/schedule.test.ts (intervalToDays).
func TestIntervalToDays(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		s    schedule.Schedule
		want int
	}{
		{name: "daily every 1 needs no gate", s: daily(1, 2, 0), want: 0},
		{name: "weekly every 1 needs no gate", s: weekly(1, 1, 2, 0), want: 0},
		{name: "daily every 3", s: daily(3, 2, 0), want: 3},
		{name: "weekly every 2", s: weekly(2, 1, 2, 0), want: 14},
		{name: "monthly every 2 uses 28-day months", s: monthly(2, 1, 2, 0), want: 56},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, schedule.IntervalToDays(tt.s))
		})
	}
}

// Ported from tests/setup/schedule.test.ts (describeSchedule).
func TestDescribe(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		s    schedule.Schedule
		want string
	}{
		{name: "daily", s: daily(1, 2, 0), want: "Every day at 02:00"},
		{name: "weekly by weekday name", s: weekly(1, 1, 2, 0), want: "Every Monday at 02:00"},
		{name: "monthly", s: monthly(1, 1, 9, 5), want: "On day 1 of every month at 09:05"},
		{name: "every 2 days", s: daily(2, 2, 0), want: "Every 2 days at 02:00"},
		{name: "every 2 weeks", s: weekly(2, 1, 2, 0), want: "Every 2 weeks on Monday at 02:00"},
		{name: "every 3 months", s: monthly(3, 1, 9, 5), want: "On day 1 every 3 months at 09:05"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, schedule.Describe(tt.s))
		})
	}
}

// Ported from tests/setup/schedule.test.ts (WEEKDAYS).
func TestWeekdays(t *testing.T) {
	t.Parallel()

	assert.Len(t, schedule.Weekdays, 7)
	assert.Equal(t, "Sunday", schedule.Weekdays[0])
	assert.Equal(t, "Saturday", schedule.Weekdays[6])
}

// Ported from tests/setup/launchd.test.ts (scheduleToCalendarInterval).
func TestCalendarInterval(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name string
		s    schedule.Schedule
		want map[string]int
	}{
		{name: "daily has Hour and Minute only", s: daily(1, 2, 0), want: map[string]int{"Hour": 2, "Minute": 0}},
		{name: "weekly adds Weekday", s: weekly(1, 1, 2, 0), want: map[string]int{"Weekday": 1, "Hour": 2, "Minute": 0}},
		{name: "monthly adds Day", s: monthly(1, 15, 6, 30), want: map[string]int{"Day": 15, "Hour": 6, "Minute": 30}},
		{name: "interval does not change the cadence", s: weekly(2, 1, 2, 0), want: map[string]int{"Weekday": 1, "Hour": 2, "Minute": 0}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, schedule.CalendarInterval(tt.s))
		})
	}
}

func TestFromCalendarInterval(t *testing.T) {
	t.Parallel()

	tests := []struct {
		name         string
		interval     map[string]int
		intervalDays int
		want         schedule.Schedule
	}{
		{name: "empty dict is daily at midnight", interval: map[string]int{}, want: daily(1, 0, 0)},
		{name: "nil dict is daily at midnight", interval: nil, want: daily(1, 0, 0)},
		{name: "days not a multiple of a week keep interval 1", interval: map[string]int{"Weekday": 1, "Hour": 2}, intervalDays: 10, want: weekly(1, 1, 2, 0)},
		{name: "days shorter than a month keep interval 1", interval: map[string]int{"Day": 5}, intervalDays: 14, want: monthly(1, 5, 0, 0)},
		{name: "negative days keep interval 1", interval: map[string]int{"Hour": 3}, intervalDays: -7, want: daily(1, 3, 0)},
		{name: "Weekday wins over Day", interval: map[string]int{"Weekday": 3, "Day": 9}, intervalDays: 21, want: weekly(3, 3, 0, 0)},
		{name: "launchd's Weekday 7 (Sunday) is kept as is", interval: map[string]int{"Weekday": 7}, want: weekly(1, 7, 0, 0)},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			assert.Equal(t, tt.want, schedule.FromCalendarInterval(tt.interval, tt.intervalDays))
		})
	}
}

type scheduleGolden struct {
	Schedule         schedule.Schedule `json:"schedule"`
	Describe         string            `json:"describe"`
	IntervalDays     int               `json:"intervalDays"`
	CalendarInterval map[string]int    `json:"calendarInterval"`
}

func scheduleGoldens(t *testing.T) []scheduleGolden {
	t.Helper()

	var goldens []scheduleGolden
	testutil.ReadJSON(t, filepath.Join("testdata", "parity", "schedules.json"), &goldens)
	require.NotEmpty(t, goldens)

	return goldens
}

// The goldens hold the TypeScript describeSchedule, intervalToDays and
// scheduleToCalendarInterval results over a matrix of schedules.
func TestSchedule_parity(t *testing.T) {
	t.Parallel()

	for _, g := range scheduleGoldens(t) {
		t.Run(g.Describe, func(t *testing.T) {
			t.Parallel()

			require.NoError(t, g.Schedule.Validate())
			assert.Equal(t, g.Describe, schedule.Describe(g.Schedule))
			assert.Equal(t, g.IntervalDays, schedule.IntervalToDays(g.Schedule))
			assert.Equal(t, g.CalendarInterval, schedule.CalendarInterval(g.Schedule))
		})
	}
}

// What setup installs, status must read back: the plist dict plus the gate's days.
func TestFromCalendarInterval_roundTrip(t *testing.T) {
	t.Parallel()

	for _, g := range scheduleGoldens(t) {
		t.Run(g.Describe, func(t *testing.T) {
			t.Parallel()

			s := g.Schedule
			got := schedule.FromCalendarInterval(schedule.CalendarInterval(s), schedule.IntervalToDays(s))
			assert.Equal(t, s, got)
			assert.Equal(t, g.Describe, schedule.Describe(got))
		})
	}
}

// The goldens hold the TypeScript parseTime result for each input, including white space edge cases.
func TestParseTime_parity(t *testing.T) {
	t.Parallel()

	var goldens []struct {
		Input  string `json:"input"`
		Result *struct {
			Hour   int `json:"hour"`
			Minute int `json:"minute"`
		} `json:"result"`
	}
	testutil.ReadJSON(t, filepath.Join("testdata", "parity", "parse-time.json"), &goldens)
	require.NotEmpty(t, goldens)

	for _, g := range goldens {
		t.Run(g.Input, func(t *testing.T) {
			t.Parallel()

			hour, minute, ok := schedule.ParseTime(g.Input)
			if g.Result == nil {
				assert.False(t, ok, "TypeScript rejects %q", g.Input)

				return
			}

			assert.True(t, ok, "TypeScript accepts %q", g.Input)
			assert.Equal(t, g.Result.Hour, hour)
			assert.Equal(t, g.Result.Minute, minute)
		})
	}
}

func TestFormatTime(t *testing.T) {
	t.Parallel()

	assert.Equal(t, "00:00", schedule.FormatTime(0, 0))
	assert.Equal(t, "09:05", schedule.FormatTime(9, 5))
	assert.Equal(t, "23:59", schedule.FormatTime(23, 59))
}
