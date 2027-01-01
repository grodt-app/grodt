package cron_test

import (
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/sdk/cron"
)

func TestParseRefuses(t *testing.T) {
	for _, c := range []struct{ expr, message string }{
		{"0 22 * *", "4 fields, not 5"},
		{"0 22 * * * *", "6 fields, not 5"},
		{"60 * * * *", `minute "60": "60" is not a value from 0 to 59`},
		{"* 24 * * *", `hour "24"`},
		{"* * 0 * *", `day of the month "0"`},
		{"* * * 13 *", `month "13"`},
		{"* * * * 8", `day of the week "8"`},
		{"* * * * mon-sun", `day of the week "mon-sun": the range mon-sun ends before it starts`},
		{"*/0 * * * *", `the step "0" is not a whole number above 0`},
		{"x * * * *", `"x" is not a value`},
		{"1,,2 * * * *", `"" is not a value`},
		{"-5 * * * *", `"" is not a value`},
		{"0 0 31 2 *", "no day matches it"},
		{"0 0 30 2 *", "no day matches it"},
	} {
		if _, err := cron.Parse(c.expr); err == nil || !strings.Contains(err.Error(), c.message) {
			t.Errorf("Parse(%q) = %v, want ...%s...", c.expr, err, c.message)
		}
	}
}

func at(t *testing.T, loc *time.Location, s string) time.Time {
	t.Helper()
	v, err := time.ParseInLocation("2006-01-02 15:04", s, loc)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestNextAndPrev(t *testing.T) {
	budapest, err := time.LoadLocation("Europe/Budapest")
	if err != nil {
		t.Fatal(err)
	}
	for _, c := range []struct {
		expr       string
		loc        *time.Location
		from       string // 2026-01-07 is a Wednesday
		prev, next string
	}{
		{"* * * * *", time.UTC, "2026-01-07 10:30", "2026-01-07 10:30", "2026-01-07 10:31"},
		{"0 22 * * 1-5", time.UTC, "2026-01-07 10:30", "2026-01-06 22:00", "2026-01-07 22:00"},
		{"0 22 * * 1-5", time.UTC, "2026-01-07 22:00", "2026-01-07 22:00", "2026-01-08 22:00"},
		{"0 22 * * mon-fri", time.UTC, "2026-01-10 12:00", "2026-01-09 22:00", "2026-01-12 22:00"}, // a Saturday
		{"30 16 * * 1-5", budapest, "2026-01-07 16:29", "2026-01-06 16:30", "2026-01-07 16:30"},
		{"*/15 * * * *", time.UTC, "2026-01-07 10:31", "2026-01-07 10:30", "2026-01-07 10:45"},
		{"5/20 * * * *", time.UTC, "2026-01-07 10:00", "2026-01-07 09:45", "2026-01-07 10:05"},
		{"0 9-17/4 * * *", time.UTC, "2026-01-07 12:00", "2026-01-07 09:00", "2026-01-07 13:00"},
		{"0 6 1 * *", time.UTC, "2026-01-07 00:00", "2026-01-01 06:00", "2026-02-01 06:00"},
		{"0 6 1,15 jan,jul *", time.UTC, "2026-03-01 00:00", "2026-01-15 06:00", "2026-07-01 06:00"},
		{"0 0 29 2 *", time.UTC, "2026-01-07 00:00", "2024-02-29 00:00", "2028-02-29 00:00"},
		{"0 0 * * 7", time.UTC, "2026-01-07 00:00", "2026-01-04 00:00", "2026-01-11 00:00"}, // 7 is Sunday
		// Both day fields given: either matches. 2026-01-13 is the Tuesday after the 7th.
		{"0 0 7 * 2", time.UTC, "2026-01-08 00:00", "2026-01-07 00:00", "2026-01-13 00:00"},
		// One day field starts with *: both must match. The next Tuesday that is an odd day is 2026-01-13.
		{"0 0 */2 * 2", time.UTC, "2026-01-07 00:00", "2025-12-23 00:00", "2026-01-13 00:00"},
		// 2026-03-29 02:30 does not exist in Budapest: the clocks go from 02:00 to 03:00.
		{"30 2 * * *", budapest, "2026-03-29 12:00", "2026-03-28 02:30", "2026-03-30 02:30"},
		{"1/9223372036854775807 * * * *", time.UTC, "2026-01-07 10:30", "2026-01-07 10:01", "2026-01-07 11:01"},
		{"*/9223372036854775807 * * * *", time.UTC, "2026-01-07 10:30", "2026-01-07 10:00", "2026-01-07 11:00"},
		{"0 0 */9223372036854775807 * *", time.UTC, "2026-01-07 10:30", "2026-01-01 00:00", "2026-02-01 00:00"},
	} {
		from := at(t, c.loc, c.from)
		s, err := cron.Parse(c.expr)
		if err != nil {
			t.Fatalf("Parse(%q): %v", c.expr, err)
		}
		if got, want := s.Prev(from), at(t, c.loc, c.prev); !got.Equal(want) {
			t.Errorf("%q Prev(%s) = %s, want %s", c.expr, c.from, got, want)
		}
		if got, want := s.Next(from), at(t, c.loc, c.next); !got.Equal(want) {
			t.Errorf("%q Next(%s) = %s, want %s", c.expr, c.from, got, want)
		}
	}
}

// In the hour that repeats when summer time ends, both 01:30s are slots, an hour apart.
func TestTheRepeatedHourHasTwoSlots(t *testing.T) {
	ny, err := time.LoadLocation("America/New_York")
	if err != nil {
		t.Fatal(err)
	}
	s, _ := cron.Parse("30 1 * * *")
	first := s.Next(time.Date(2026, 11, 1, 0, 0, 0, 0, ny))
	second := s.Next(first)
	if first.Hour() != 1 || second.Hour() != 1 || second.Sub(first) != time.Hour {
		t.Errorf("got %s and %s, want both 01:30, an hour apart", first, second)
	}
	if prev := s.Prev(second.Add(-time.Minute)); !prev.Equal(first) {
		t.Errorf("Prev before the second = %s, want %s", prev, first)
	}
}
