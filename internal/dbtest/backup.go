package dbtest

import (
	"context"
	"testing"

	"github.com/grodt-app/grodt/internal/db"
)

// NewAt returns a new empty data folder whose database is migrated up to and including the migration upTo, and closed.
func NewAt(t testing.TB, upTo string) string {
	t.Helper()
	ctx := context.Background()
	dir := New(t)
	d, err := db.Open(ctx, dir)
	if err != nil {
		t.Fatalf("opening the test database: %v", err)
	}
	if err := db.MigrateUpTo(ctx, d, upTo); err != nil {
		t.Fatalf("migrating the test database up to %s: %v", upTo, err)
	}
	if err := d.Close(); err != nil {
		t.Fatalf("closing the test database: %v", err)
	}
	return dir
}
