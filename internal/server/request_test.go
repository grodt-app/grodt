package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/auth"
	"github.com/grodt-app/grodt/internal/dbtest"
)

func TestDecodeBody(t *testing.T) {
	var v struct {
		Name string `json:"name"`
	}
	decode := func(body string) (*apiError, string) {
		rec := httptest.NewRecorder()
		err := decodeBody(rec, httptest.NewRequest(http.MethodPost, "/", strings.NewReader(body)), &v)
		var e *apiError
		if err != nil && !errors.As(err, &e) {
			t.Fatalf("not an *apiError: %v", err)
		}
		return e, rec.Body.String()
	}
	if e, body := decode(`{"name":"a"}`); e != nil || v.Name != "a" {
		t.Fatalf("a valid body: %v %s", e, body)
	}
	if e, body := decode(`{"Name":"a"}`); e == nil || e.status != http.StatusBadRequest || e.detail.Code != "bad_request" ||
		!strings.Contains(e.detail.Message, "not valid") || e.detail.Fields["Name"] == "" {
		t.Fatalf("a wrongly cased key: %v %s", e, body)
	}
	if e, body := decode(`{"name":"` + strings.Repeat("a", 1<<20) + `"}`); e == nil || e.status != http.StatusBadRequest ||
		!strings.Contains(e.detail.Message, "too large") {
		t.Fatalf("a body over 1 MB: %v %.200s", e, body)
	}
}

func TestUserRoutesNeedASession(t *testing.T) {
	ctx := context.Background()
	d := dbtest.Open(t)
	id := uuid.NewV7()
	if _, err := d.Exec(ctx, "INSERT INTO users (id, username, password_hash) VALUES ($1, 'Plain', 'unused')", id); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Exec(ctx, "INSERT INTO sessions (token_hash, user_id, last_used_at) VALUES ($1, $2, $3)", auth.TokenHash("plain-token"), id, time.Now()); err != nil {
		t.Fatal(err)
	}

	s := &Server{mux: http.NewServeMux(), db: d, now: time.Now}
	var called []string
	h := func(w http.ResponseWriter, r *http.Request) error {
		called = append(called, r.URL.Path+" "+currentUser(r).Username)
		return nil
	}
	s.handle("GET /user", User, h)
	s.handle("GET /undeclared", "", h)
	for _, c := range []struct{ path, cookie, want string }{
		{"/user", "", "unauthenticated"},
		{"/user", "not-a-session", "unauthenticated"},
		{"/undeclared", "plain-token", "forbidden"},
		{"/user", "plain-token", ""},
	} {
		req := httptest.NewRequest(http.MethodGet, c.path, nil)
		if c.cookie != "" {
			req.AddCookie(&http.Cookie{Name: sessionCookie, Value: c.cookie})
		}
		rec := httptest.NewRecorder()
		s.mux.ServeHTTP(rec, req)
		if c.want != "" && !strings.Contains(rec.Body.String(), `"code":"`+c.want+`"`) {
			t.Errorf("GET %s with cookie %q: got %d %s, want %s", c.path, c.cookie, rec.Code, rec.Body, c.want)
		}
	}
	if !slices.Equal(called, []string{"/user Plain"}) {
		t.Errorf("handlers ran for %v, want only /user for Plain", called)
	}
}
