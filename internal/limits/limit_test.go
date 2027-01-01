package limits

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/dbtest"
)

func TestALimitWindowIsTheWholeMinuteOrUTCDay(t *testing.T) {
	minute := time.Date(2026, 11, 19, 12, 34, 0, 0, time.UTC)
	for _, c := range []struct {
		after time.Duration // into the minute
		left  int
	}{
		{0, 60},
		{time.Microsecond, 60},
		{time.Second, 59},
		{30*time.Second + time.Millisecond, 30},
		{59 * time.Second, 1},
		{time.Minute - time.Microsecond, 1},
	} {
		now := minute.Add(c.after)
		if start := now.Truncate(time.Minute); !start.Equal(minute) || RetryAfter(now, start.Add(time.Minute)) != c.left {
			t.Errorf("%v into the minute: window %v with %d s left, want %v with %d s", c.after, start, RetryAfter(now, start.Add(time.Minute)), minute, c.left)
		}
	}
	budapest := time.FixedZone("CET", 3600)
	if start := time.Date(2026, 11, 20, 0, 30, 0, 0, budapest).Truncate(24 * time.Hour); !start.Equal(time.Date(2026, 11, 19, 0, 0, 0, 0, time.UTC)) {
		t.Errorf("00:30 CET, 23:30 UTC the day before, is in the day window from %v", start)
	}
}

// The clock is passed in, so the test moves to the next window without waiting for it.
func TestTakeCountsEveryParallelTakeAndStartsAgainInTheNextWindow(t *testing.T) {
	ctx := context.Background()
	d := dbtest.Open(t)
	now := time.Date(2026, 11, 19, 12, 34, 50, 0, time.UTC)
	take1 := func(key string, now time.Time) int {
		t.Helper()
		retryAt, err := Take(ctx, d, key, 5, time.Minute, now)
		if err != nil {
			t.Fatal(err)
		}
		if retryAt.IsZero() {
			return 0
		}
		return RetryAfter(now, retryAt)
	}

	var allowed atomic.Int32
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if retryAt, err := Take(ctx, d, "k", 5, time.Minute, now); err != nil {
				t.Error(err)
			} else if retryAt.IsZero() {
				allowed.Add(1)
			} else if !retryAt.Equal(now.Add(10 * time.Second)) {
				t.Errorf("retry at %v, want 10 s later at 50 s into the minute", retryAt)
			}
		})
	}
	wg.Wait()
	if n := allowed.Load(); n != 5 {
		t.Errorf("%d of 20 parallel takes were allowed, want 5", n)
	}
	if retryAfter := take1("other", now); retryAfter != 0 {
		t.Errorf("another key was refused")
	}
	if retryAfter := take1("k", now.Add(10*time.Second)); retryAfter != 0 {
		t.Errorf("a take in the next window was refused")
	}
	// A take given back leaves room for one more.
	for range 4 {
		take1("other", now)
	}
	if err := GiveBackLimit(ctx, d, "other", time.Minute, now); err != nil {
		t.Fatal(err)
	}
	if retryAfter := take1("other", now); retryAfter != 0 {
		t.Errorf("the fifth take after one was given back was refused")
	}
	if retryAfter := take1("other", now); retryAfter == 0 {
		t.Errorf("the sixth take was allowed")
	}
}
