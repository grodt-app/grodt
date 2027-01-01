package auth_test

import (
	"context"
	"testing"

	"github.com/grodt-app/grodt/internal/auth"
	"github.com/grodt-app/grodt/internal/dbtest"
)

func TestCheckPassword(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Open(t)
	mustUser(t, d, "Adam")
	h := auth.NewHasher(auth.MaxHashes)

	for _, c := range []struct {
		name, username, password string
		want                     bool
	}{
		{"the right password", "Adam", testPassword, true},
		{"a wrong password", "Adam", "not-the-password", false},
		{"an unknown name", "Eve", testPassword, false},
		{"a name the pattern refuses", "Adam Borbas", testPassword, false}, // no lookup: no such name can exist
		{"the name in other capitals", "ADAM", testPassword, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			u, ok, err := auth.CheckPassword(ctx, d, h, c.username, c.password)
			if err != nil {
				t.Fatal(err)
			}
			if ok != c.want {
				t.Errorf("CheckPassword(%q, %q) matched %v, want %v", c.username, c.password, ok, c.want)
			}
			if ok && u.Username != "Adam" {
				t.Errorf("CheckPassword(%q, %q) returned %q, want Adam", c.username, c.password, u.Username)
			}
		})
	}
}
