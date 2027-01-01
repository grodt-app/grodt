package acceptance

import (
	"net/http"
	"reflect"
	"slices"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

func TestARefusedDeleteChangesNothing(t *testing.T) {
	t.Parallel()
	srv, c := start(t, zone("Europe/Budapest"))
	l := apitest.NewRichLedger(t, c, "refused")
	createUser(t, srv.DataDir, "Eve", "eve-password-for-tests")
	eve := apitest.NewClient(t, srv.URL)
	if status, _ := apitest.Login(eve, "Eve", "eve-password-for-tests"); status != http.StatusCreated {
		t.Fatalf("login as Eve = %d", status)
	}
	evePortfolio := apitest.AddPortfolio(t, eve, "Eve's", "EUR")
	before := apitest.Snapshot(t, c)

	pPath, aPath := "/api/v1/portfolios/"+l.P.ID.String(), "/api/v1/accounts/"+l.A.ID.String()
	unknown := "01990000-0000-7000-8000-000000000000"
	for _, x := range []struct {
		body   any
		fields []string
	}{
		{nil, []string{"password", "transactions"}},
		{map[string]any{}, []string{"password", "transactions"}},
		{map[string]any{"password": apitest.Password}, []string{"transactions"}},
		{map[string]any{"transactions": "delete"}, []string{"password"}},
		{map[string]any{"password": "not-the-password", "transactions": "delete"}, []string{"password"}},
		{map[string]any{"password": apitest.Password, "transactions": "drop"}, []string{"transactions"}},
		{map[string]any{"password": apitest.Password, "transactions": "move"}, []string{"moveTo"}},
		{map[string]any{"password": apitest.Password, "transactions": "move", "moveTo": "x"}, []string{"moveTo"}},
		{map[string]any{"password": apitest.Password, "transactions": "move", "moveTo": unknown}, []string{"moveTo"}},
		{map[string]any{"password": apitest.Password, "transactions": "move", "moveTo": l.P.ID.String()}, []string{"moveTo"}},
		{map[string]any{"password": apitest.Password, "transactions": "move", "moveTo": evePortfolio.ID.String()}, []string{"moveTo"}},
		{map[string]any{"password": apitest.Password, "transactions": "keep", "moveTo": l.Q.ID.String()}, []string{"moveTo"}},
	} {
		status, _, e := apitest.Call[api.ErrorDetail](c, "DELETE", pPath, x.body)
		got := slices.Sorted(func(yield func(string) bool) {
			for k := range e.Fields {
				if !yield(k) {
					return
				}
			}
		})
		if status != http.StatusUnprocessableEntity || e.Code != "validation_failed" || !slices.Equal(got, x.fields) {
			t.Errorf("DELETE P %v = %d %+v, want 422 validation_failed on %v", x.body, status, e, x.fields)
		}
	}
	// Another user's portfolio as the target reads as one that does not exist.
	var unknownAnswer, evesAnswer apitest.ErrorBody
	c.Do("DELETE", pPath, map[string]any{"password": apitest.Password, "transactions": "move", "moveTo": unknown}, &unknownAnswer)
	c.Do("DELETE", pPath, map[string]any{"password": apitest.Password, "transactions": "move", "moveTo": evePortfolio.ID.String()}, &evesAnswer)
	if !reflect.DeepEqual(unknownAnswer, evesAnswer) {
		t.Errorf("another user's target = %+v, an unknown one = %+v, want the same", evesAnswer, unknownAnswer)
	}
	c.WantError(t, "DELETE", pPath, map[string]any{"Password": apitest.Password}, http.StatusBadRequest, "bad_request", "Password")
	for _, body := range []any{nil, map[string]any{}, map[string]any{"password": "not-the-password"}} {
		c.WantError(t, "DELETE", aPath, body, http.StatusUnprocessableEntity, "validation_failed", "password")
	}
	c.WantError(t, "DELETE", aPath, map[string]any{"password": apitest.Password, "transactions": "delete"},
		http.StatusBadRequest, "bad_request", "transactions")
	// Another user, with their own password and a valid choice, finds nothing.
	for path, body := range map[string]any{
		pPath: map[string]any{"password": "eve-password-for-tests", "transactions": "delete"},
		aPath: map[string]any{"password": "eve-password-for-tests"},
	} {
		eve.WantError(t, "DELETE", path, body, http.StatusNotFound, "not_found", "")
	}
	if after := apitest.Snapshot(t, c); after != before {
		t.Errorf("a refused delete changed something:\nbefore %s\nafter  %s", before, after)
	}

	// An empty account or portfolio is deleted without a body, as before.
	empty := apitest.AddAccount(t, c, l.Bank, "Empty", "EUR")
	c.Want("DELETE", "/api/v1/accounts/"+empty.ID.String(), nil, http.StatusNoContent)
}
