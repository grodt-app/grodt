package jobs

import (
	"testing"
	"time"

	"github.com/grodt-app/grodt/sdk/cron"
)

func TestBackoff(t *testing.T) {
	for _, c := range []struct {
		failure  int
		jitter   float64
		min, max time.Duration
	}{
		{1, 0, time.Minute, time.Minute},
		{1, 0.999, time.Minute, 72 * time.Second},
		{2, 0, 5 * time.Minute, 5 * time.Minute},
		{2, 0.5, 5*time.Minute + 30*time.Second, 5*time.Minute + 30*time.Second},
		{3, 0, 15 * time.Minute, 15 * time.Minute},
		{3, 0.999, 15 * time.Minute, 18 * time.Minute},
		{4, 0, time.Hour, time.Hour},
		{4, 0.999, time.Hour, 72 * time.Minute},
	} {
		if d := backoff(c.failure, c.jitter); d < c.min || d > c.max {
			t.Errorf("backoff(%d, %v) = %s, want %s to %s", c.failure, c.jitter, d, c.min, c.max)
		}
	}
	if maxFailures != len(retryDelays)+1 {
		t.Errorf("%d failures fail a run, but there are %d retry delays", maxFailures, len(retryDelays))
	}
}

func TestDueSlot(t *testing.T) {
	daily, _ := cron.Parse("15 3 * * *")
	budapest, _ := time.LoadLocation("Europe/Budapest")
	day := func(d, h, m int) time.Time { return time.Date(2026, 11, d, h, m, 0, 0, time.UTC) }
	for _, c := range []struct {
		name         string
		loc          *time.Location
		now, covered time.Time
		want         time.Time // zero: nothing to enqueue
	}{
		{"a fresh install runs the latest slot", time.UTC, day(21, 10, 0), time.Time{}, day(21, 3, 15)},
		{"before today's slot, yesterday's", time.UTC, day(21, 3, 14), time.Time{}, day(20, 3, 15)},
		{"the slot has a run", time.UTC, day(21, 10, 0), day(21, 3, 15), time.Time{}},
		{"a run started by hand after the slot covers it", time.UTC, day(21, 10, 0), day(21, 9, 0), time.Time{}},
		{"a run started by hand before the slot does not", time.UTC, day(21, 10, 0), day(21, 3, 0), day(21, 3, 15)},
		{"the next day's slot", time.UTC, day(22, 3, 15), day(21, 3, 15), day(22, 3, 15)},
		// Catch-up: down from the 15th to the 21st, the job runs once, for the latest slot, not once per missed day.
		{"after downtime, once", time.UTC, day(21, 10, 0), day(15, 3, 15), day(21, 3, 15)},
		{"in the job's time zone", budapest, day(21, 2, 30), day(20, 2, 15), day(21, 2, 15)}, // 03:15 CET is 02:15 UTC
	} {
		got, ok := dueSlot(daily, c.loc, c.now, c.covered)
		if ok != !c.want.IsZero() || !got.Equal(c.want) {
			t.Errorf("%s: got %s, %v; want %s", c.name, got, ok, c.want)
		}
	}
}
