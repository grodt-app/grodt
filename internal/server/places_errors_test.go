package server

import (
	"errors"
	"maps"
	"net/http"
	"testing"

	"github.com/grodt-app/grodt/internal/places"
)

func TestPlaceError(t *testing.T) {
	t.Parallel()
	other := errors.New("the database is down")
	for _, c := range []struct {
		about       string
		in          error
		wantSame    bool // the error is answered as it is
		wantStatus  int
		wantCode    string
		wantMessage string
		wantFields  map[string]string
	}{
		{"no error", nil, true, 0, "", "", nil},
		{"invalid fields", places.Invalid{"name": places.NameRule}, false, http.StatusUnprocessableEntity,
			"validation_failed", "Some fields are not valid.", map[string]string{"name": places.NameRule}},
		{"a name taken", places.ErrNameTaken, false, http.StatusConflict, "conflict", places.ErrNameTaken.Error(),
			map[string]string{"name": places.ErrNameTaken.Error()}},
		{"no such brokerage", places.ErrNoSuchBrokerage, false, http.StatusNotFound, "not_found",
			noSuchBrokerage, map[string]string{"brokerageId": noSuchBrokerage}},
		{"not found", places.ErrNotFound, false, http.StatusNotFound, "not_found",
			"There is nothing at this address.", nil},
		{"another error", other, true, 0, "", "", nil},
	} {
		t.Run(c.about, func(t *testing.T) {
			t.Parallel()
			got := placeError(c.in)
			if c.wantSame {
				if got != c.in {
					t.Errorf("placeError(%v) = %v, want it as it is", c.in, got)
				}
				return
			}
			var e *apiError
			if !errors.As(got, &e) {
				t.Fatalf("placeError(%v) = %v, want an API error", c.in, got)
			}
			if e.status != c.wantStatus || e.detail.Code != c.wantCode || e.detail.Message != c.wantMessage ||
				!maps.Equal(e.detail.Fields, c.wantFields) {
				t.Errorf("placeError(%v) = %d %+v, want %d %s %q %v", c.in, e.status, e.detail, c.wantStatus,
					c.wantCode, c.wantMessage, c.wantFields)
			}
		})
	}
}
