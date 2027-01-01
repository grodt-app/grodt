package auth_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/auth"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// TestDeleteExpiredSessions says that the sessions last used at or after now are kept, and those before it removed.
func TestDeleteExpiredSessions(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)
	insert := func(token string, lastUsed time.Time) {
		t.Helper()
		dbtest.Exec(t, d, "INSERT INTO sessions (token_hash, user_id, last_used_at) VALUES ($1, $2, $3)",
			[]byte(token), dbtest.Adam.String(), db.Time{Time: lastUsed})
	}
	// The caller passes the cutoff: housekeeping passes now minus the session lifetime.
	cutoff := now.Add(-auth.SessionLifetime)
	insert("expired", cutoff.Add(-time.Second))
	insert("at the cutoff", cutoff)
	insert("fresh", now)

	n, err := auth.DeleteExpiredSessions(ctx, d, cutoff)
	if err != nil {
		t.Fatalf("DeleteExpiredSessions: %v", err)
	}
	if n != 1 {
		t.Errorf("DeleteExpiredSessions removed %d sessions, want 1", n)
	}
	rows, err := d.Query(ctx, "SELECT token_hash FROM sessions ORDER BY token_hash")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var left []string
	for rows.Next() {
		var token []byte
		if err := rows.Scan(&token); err != nil {
			t.Fatal(err)
		}
		left = append(left, string(token))
	}
	if want := []string{"at the cutoff", "fresh"}; !slices.Equal(left, want) {
		t.Errorf("the sessions left = %q, want %q", left, want)
	}
}
