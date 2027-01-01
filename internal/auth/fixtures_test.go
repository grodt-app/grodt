package auth_test

import (
	"context"
	"testing"

	"github.com/grodt-app/grodt/internal/auth"
	"github.com/grodt-app/grodt/internal/db"
)

// testPassword is the password of every user mustUser makes.
const testPassword = "password-for-tests"

// mustUser creates the user name with testPassword and returns them as they are stored.
func mustUser(t testing.TB, d *db.DB, name string) auth.User {
	t.Helper()
	ctx := context.Background()
	if _, err := auth.CreateUser(ctx, d, name, testPassword); err != nil {
		t.Fatalf("creating %s: %v", name, err)
	}
	user, _, err := auth.UserByUsername(ctx, d, name)
	if err != nil {
		t.Fatalf("reading %s back: %v", name, err)
	}
	return user
}
