package auth

import (
	"context"
	"testing"

	"github.com/grodt-app/grodt/internal/dbtest"
)

// The write refuses an empty hash, so that no password is ever set to none.
func TestWritePasswordRefusesAnEmptyHash(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	if err := writePassword(ctx, d, dbtest.Adam, nil, ""); err == nil {
		t.Error("writePassword with an empty hash = nil, want an error")
	}
	if hash, err := PasswordHash(ctx, d, dbtest.Adam); err != nil || hash != "not-a-real-hash" {
		t.Errorf("the stored hash after the refusal = %q, %v; want it unchanged", hash, err)
	}
}
