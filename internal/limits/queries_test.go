package limits_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/limits"
)

// TestDeleteOldLimitCounters says that the limit windows that started before before are removed, and those at or after
// it kept.
func TestDeleteOldLimitCounters(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		key   string
		start time.Time
	}{
		{"old", now.Add(-time.Second)},
		{"at before", now},
		{"fresh", now.Add(time.Second)},
	} {
		dbtest.Exec(t, d, "INSERT INTO limit_counters (key, window_start, count) VALUES ($1, $2, 1)",
			c.key, db.Time{Time: c.start})
	}

	if err := limits.DeleteOldLimitCounters(ctx, d, now); err != nil {
		t.Fatalf("DeleteOldLimitCounters: %v", err)
	}
	rows, err := d.Query(ctx, "SELECT key FROM limit_counters ORDER BY key")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var left []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			t.Fatal(err)
		}
		left = append(left, key)
	}
	if want := []string{"at before", "fresh"}; !slices.Equal(left, want) {
		t.Errorf("the limit counters left = %q, want %q", left, want)
	}
}
