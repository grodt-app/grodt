package auth_test

import (
	"context"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/auth"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// TestTheSessionSetUpMakesUsesTheClockItIsGiven: setup starts its session at the clock the server passes it, not the
// wall clock, so a session made with a fixed clock 30 days before the wall clock is valid on the next request at that
// clock, as it is when the clock is behind the wall.
func TestTheSessionSetUpMakesUsesTheClockItIsGiven(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Open(t)
	now := time.Now().AddDate(0, 0, -30).Truncate(time.Second)
	code, err := auth.NewSetupCode(ctx, d)
	if err != nil || code == "" {
		t.Fatalf("NewSetupCode = %q, %v; want a code", code, err)
	}
	user, token, err := auth.SetUp(ctx, d, auth.NewHasher(auth.MaxHashes), code, "Adam", testPassword, "en-GB", now)
	if err != nil {
		t.Fatalf("SetUp = %v", err)
	}
	if _, renewed, err := auth.Session(ctx, d, token, now); err != nil || renewed {
		t.Errorf("the session SetUp made = %v, renewed %v; want it valid at %v", err, renewed, now)
	}
	var lastUsed db.Time
	if err := d.QueryRow(ctx, "SELECT last_used_at FROM sessions WHERE user_id = $1", user.ID).Scan(&lastUsed); err != nil {
		t.Fatal(err)
	}
	if !lastUsed.Time.Equal(now) {
		t.Errorf("the session's last use = %v, want the clock SetUp was given, %v", lastUsed.Time, now)
	}
}
