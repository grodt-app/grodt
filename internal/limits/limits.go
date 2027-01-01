// Package limits is the rate limits of the server's routes and of the plugins' provider calls: the count of each key
// in the window that now is in, and when the next window lets one through. It is the only writer of the
// limit_counters table.
package limits

import (
	"context"
	"errors"
	"time"

	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/limits/q"
)

// Take counts one more of key in the window of size (a minute or a day; a day is a UTC day) that now is in, in the
// table limit_counters, unless the count has reached limit. It returns the zero time
// when it counted, and otherwise the end of the window, when counting starts again. A key is counted in one size of
// window only: windows of two sizes can start at the same time.
func Take(ctx context.Context, d *db.DB, key string, limit int, size time.Duration, now time.Time) (retryAt time.Time, err error) {
	start := now.Truncate(size)
	// One statement, so that takes at the same moment never lose a count or pass the limit.
	err = d.QueryRow(ctx, `
		INSERT INTO limit_counters (key, window_start, count) VALUES ($1, $2, 1)
		ON CONFLICT (key, window_start) DO UPDATE SET count = limit_counters.count + 1 WHERE limit_counters.count < $3
		RETURNING 1`, key, start, limit).Scan(new(int))
	if errors.Is(err, db.ErrNoRows) {
		return start.Add(size), nil
	}
	return time.Time{}, err
}

// GiveBackLimit undoes a take of key in the window of size at the same now, for an attempt that turned out not to
// count.
func GiveBackLimit(ctx context.Context, d db.Querier, key string, size time.Duration, now time.Time) error {
	return q.New().GiveBackLimit(ctx, d, q.GiveBackLimitParams{Key: key, WindowStart: db.Time{Time: now.Truncate(size)}})
}

// RetryAfter returns the whole seconds from now until retryAt, rounded up, as Retry-After says them.
func RetryAfter(now, retryAt time.Time) int {
	return int((retryAt.Sub(now) + time.Second - 1) / time.Second)
}

// DeleteOldLimitCounters removes the limit windows that started before before.
func DeleteOldLimitCounters(ctx context.Context, d db.Querier, before time.Time) error {
	return q.New().DeleteOldLimitCounters(ctx, d, db.Time{Time: before})
}
