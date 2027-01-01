package server

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/internal/dbtest"
)

// TestSplitRoutesRefuseABadIDWithoutALedger checks that every split route answers a path id that is not a UUID as
// not_found before it reads the database or the body.
func TestSplitRoutesRefuseABadIDWithoutALedger(t *testing.T) {
	t.Parallel()
	s := &Server{}
	for _, c := range []struct {
		name   string
		method string
		path   string
		handle func(http.ResponseWriter, *http.Request) error
	}{
		{"add", http.MethodPost, "/api/v1/instruments/", s.postInstrumentSplit},
		{"change", http.MethodPut, "/api/v1/splits/", s.putSplit},
		{"remove", http.MethodDelete, "/api/v1/splits/", s.deleteSplit},
		{"fix", http.MethodPost, "/api/v1/splits/", s.postSplitFix},
		{"keep", http.MethodPost, "/api/v1/splits/", s.postSplitKeep},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			r := httptest.NewRequest(c.method, c.path+"not-an-id", strings.NewReader(`{}`))
			r.SetPathValue("id", "not-an-id")
			r = asUser(r, adam())
			var e *apiError
			if err := c.handle(httptest.NewRecorder(), r); !errors.As(err, &e) {
				t.Fatalf("%s = %v, want an API error", c.name, err)
			}
			if e.status != http.StatusNotFound || e.detail.Code != "not_found" {
				t.Errorf("%s = %d %+v, want 404 not_found", c.name, e.status, e.detail)
			}
		})
	}
}

// TestSplitRoutesRefuseABadBodyAndAnotherUsersIDFirst checks that a body the decoder refuses is 400 bad_request, and
// that another user's instrument or split answers 404 not_found before the body is read.
func TestSplitRoutesRefuseABadBodyAndAnotherUsersIDFirst(t *testing.T) {
	t.Parallel()
	s, d := testServer(t)
	dbtest.Exec(t, d, "INSERT INTO instrument_additions (owner_id, instrument_id) VALUES ($1, $2)", dbtest.Adam, dbtest.VWCE)
	split, err := s.ledger.AddSplit(context.Background(), dbtest.Adam, dbtest.VWCE, "2026-01-05", 10, 1, january31)
	if err != nil {
		t.Fatal(err)
	}
	eve := user{ID: dbtest.Eve, Username: "Eve", TimeZone: new("Europe/Budapest")}

	call := func(u user, handle func(http.ResponseWriter, *http.Request) error, method, path, id, body string) *apiError {
		t.Helper()
		r := httptest.NewRequest(method, path, strings.NewReader(body))
		r.SetPathValue("id", id)
		r = asUser(r, u)
		var e *apiError
		if err := handle(httptest.NewRecorder(), r); err != nil && !errors.As(err, &e) {
			t.Fatalf("%s %s = %v, want an API error", method, path, err)
		}
		return e
	}

	for _, c := range []struct {
		name   string
		handle func(http.ResponseWriter, *http.Request) error
		method string
		path   string
		id     string
	}{
		{"POST /instruments/{id}/splits", s.postInstrumentSplit, http.MethodPost, "/api/v1/instruments/", dbtest.VWCE.String()},
		{"PUT /splits/{id}", s.putSplit, http.MethodPut, "/api/v1/splits/", split.ID.String()},
	} {
		t.Run(c.name+" bad body", func(t *testing.T) {
			t.Parallel()
			e := call(adam(), c.handle, c.method, c.path, c.id, `{"date":1}`)
			if e == nil || e.status != http.StatusBadRequest || e.detail.Code != "bad_request" {
				t.Errorf("%s = %+v, want 400 bad_request", c.name, e)
			}
		})
		t.Run(c.name+" another user's id", func(t *testing.T) {
			t.Parallel()
			e := call(eve, c.handle, c.method, c.path, c.id, `{"date":1}`)
			if e == nil || e.status != http.StatusNotFound || e.detail.Code != "not_found" {
				t.Errorf("%s as Eve = %+v, want 404 not_found before the body", c.name, e)
			}
		})
	}

	// The split routes with no body answer another user's split as not_found too.
	for _, c := range []struct {
		name   string
		handle func(http.ResponseWriter, *http.Request) error
		method string
	}{
		{"DELETE /splits/{id}", s.deleteSplit, http.MethodDelete},
		{"POST /splits/{id}/fix", s.postSplitFix, http.MethodPost},
		{"POST /splits/{id}/keep", s.postSplitKeep, http.MethodPost},
	} {
		t.Run(c.name+" another user's id", func(t *testing.T) {
			t.Parallel()
			e := call(eve, c.handle, c.method, "/api/v1/splits/", split.ID.String(), `{}`)
			if e == nil || e.status != http.StatusNotFound || e.detail.Code != "not_found" {
				t.Errorf("%s as Eve = %+v, want 404 not_found", c.name, e)
			}
		})
	}
}
