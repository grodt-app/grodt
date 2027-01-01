package apitest_test

import (
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// Start serves a Grodt on a database of its own, whose first user is Adam, and User makes another.
func TestStartServesTheUser(t *testing.T) {
	t.Parallel()
	s, c := apitest.Start(t)
	if me := apitest.Must[api.Me](c, "GET", "/api/v1/me", nil, 200); me.Username != "Adam" {
		t.Errorf("Adam's /me is %q, want Adam", me.Username)
	}
	if me := apitest.Must[api.Me](s.User(t, "Eve"), "GET", "/api/v1/me", nil, 200); me.Username != "Eve" {
		t.Errorf("Eve's /me is %q, want Eve", me.Username)
	}
}
