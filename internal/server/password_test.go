package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/auth"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// routePassword is Adam's password in the route's tests.
const routePassword = "password-for-tests"

// passwordServer is a server on the fixtures, with Adam's password routePassword and a hasher.
func passwordServer(t *testing.T) (*Server, *db.DB, string) {
	t.Helper()
	s, d := testServer(t)
	s.hasher = auth.NewHasher(auth.MaxHashes)
	ctx := context.Background()
	hash, err := auth.HashPassword(routePassword)
	if err != nil {
		t.Fatal(err)
	}
	if err := auth.SetPassword(ctx, d, dbtest.Adam, hash); err != nil {
		t.Fatal(err)
	}
	token, err := auth.StartSession(ctx, d, dbtest.Adam, fixedNow)
	if err != nil {
		t.Fatal(err)
	}
	return s, d, token
}

// postPasswordAs posts req to POST /me/password in the session of token and calls the handler.
func postPasswordAs(t *testing.T, s *Server, token string, body string) *apiError {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/api/v1/me/password", strings.NewReader(body))
	r.AddCookie(&http.Cookie{Name: sessionCookie, Value: token})
	r = asUser(r, adam())
	var e *apiError
	if err := s.postPassword(httptest.NewRecorder(), r); err != nil && !errors.As(err, &e) {
		t.Fatalf("postPassword = %v, want an API error", err)
	}
	return e
}

// The route's answers: a change of the right current password to a valid new one is 204 and takes effect; a wrong
// current password, a new one that breaks the rule and a body the decoder refuses are refusals that change nothing.
func TestPostPasswordAnswersTheRoute(t *testing.T) {
	t.Parallel()
	body := func(current, new string) string {
		return `{"currentPassword":` + quote(current) + `,"newPassword":` + quote(new) + `}`
	}
	for _, c := range []struct {
		name    string
		body    string
		status  int
		code    string
		fields  []string
		wantNew bool
	}{
		{"the right current password", body(routePassword, "new-password-for-tests"), http.StatusNoContent, "", nil, true},
		{"the wrong current password", body("not-the-password", "new-password-for-tests"),
			http.StatusUnprocessableEntity, "validation_failed", []string{"currentPassword"}, false},
		{"a new password that breaks the rule", body(routePassword, "short"),
			http.StatusUnprocessableEntity, "validation_failed", []string{"newPassword"}, false},
		{"a body the decoder refuses", `{"currentPassword":1}`, http.StatusBadRequest, "bad_request", nil, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s, d, token := passwordServer(t)
			ctx := context.Background()
			before, err := auth.PasswordHash(ctx, d, dbtest.Adam)
			if err != nil {
				t.Fatal(err)
			}
			e := postPasswordAs(t, s, token, c.body)
			if c.code == "" {
				if e != nil {
					t.Fatalf("postPassword = %d %+v, want 204", e.status, e.detail)
				}
			} else {
				if e == nil || e.status != c.status || e.detail.Code != c.code {
					t.Fatalf("postPassword = %+v, want %d %s", e, c.status, c.code)
				}
				for _, field := range c.fields {
					if e.detail.Fields[field] == "" {
						t.Errorf("postPassword fields %v, want a message on %s", e.detail.Fields, field)
					}
				}
			}
			after, err := auth.PasswordHash(ctx, d, dbtest.Adam)
			if err != nil {
				t.Fatal(err)
			}
			if !c.wantNew {
				if after != before {
					t.Errorf("the password hash changed on a refusal")
				}
				return
			}
			if after == before {
				t.Error("the password hash did not change on success")
			}
			if _, ok, err := auth.CheckPassword(ctx, d, auth.NewHasher(auth.MaxHashes), "Adam", "new-password-for-tests"); err != nil || !ok {
				t.Errorf("CheckPassword with the new password = %v, %v; want true", ok, err)
			}
			// The session that sent the change goes on.
			if _, _, err := auth.Session(ctx, d, token, fixedNow.Add(time.Hour)); err != nil {
				t.Errorf("the session that changed the password = %v, want it to remain", err)
			}
		})
	}
}

// quote writes s as a JSON string.
func quote(s string) string { return `"` + s + `"` }
