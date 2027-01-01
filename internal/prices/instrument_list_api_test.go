package prices_test

import (
	"net/http"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// wantUse fails unless GET /api/v1/instruments lists the instrument id with held ("" for none), lastUsed ("" for null)
// and hidden.
func wantUse(t *testing.T, c *apitest.Client, id, held, lastUsed string, hidden bool) {
	t.Helper()
	l := apitest.Must[api.List[api.Instrument]](c, "GET", "/api/v1/instruments", nil, http.StatusOK)
	var got *api.Instrument
	for n, i := range l.Items {
		if i.ID.String() == id {
			got = &l.Items[n]
		}
	}
	if got == nil {
		t.Fatalf("GET /api/v1/instruments does not list the instrument %s", id)
	}
	gotHeld, gotLast := "", ""
	if got.Held != nil {
		gotHeld = got.Held.String()
	}
	if got.LastUsed != nil {
		gotLast = *got.LastUsed
	}
	if gotHeld != held || gotLast != lastUsed || got.Hidden != hidden {
		t.Errorf("%s: held %q, lastUsed %q, hidden %t; want %q, %q, %t", got.Symbol, gotHeld, gotLast, got.Hidden,
			held, lastUsed, hidden)
	}
}

// Hiding takes an instrument off one's list once none is held; its rows stay, and showing it again undoes it.
func TestHidingAnInstrumentIsRefusedWhileHeldAndKeepsItsHistory(t *testing.T) {
	t.Parallel()
	_, adam := apitest.Start(t)
	apitest.SetTimeZone(t, adam, "Europe/Budapest")
	a := apitest.AddAccount(t, adam, apitest.AddBrokerage(t, adam, "Bank"), "A", "EUR")

	id := apitest.AddEquity(t, adam, "VWCE", "XETR", "EUR", "Vanguard FTSE All-World")
	apitest.PostTransaction(t, adam, apitest.Trade("buy", a, nil, "2026-11-02", id, "2", "100", "external"))
	wantUse(t, adam, id, "2", "2026-11-02", false)
	adam.WantError(t, "PUT", "/api/v1/instruments/"+id+"/hidden", nil, http.StatusConflict, "conflict", "")

	apitest.PostTransaction(t, adam, apitest.Trade("sell", a, nil, "2026-11-03", id, "2", "110", "external"))
	wantUse(t, adam, id, "0", "2026-11-03", false)

	adam.Want("PUT", "/api/v1/instruments/"+id+"/hidden", nil, http.StatusNoContent)
	wantUse(t, adam, id, "0", "2026-11-03", true)
	if got := apitest.Transactions(t, adam, "/api/v1/transactions"); len(got) != 2 {
		t.Errorf("Adam's transactions after hiding = %d, want the two rows", len(got))
	}

	adam.Want("DELETE", "/api/v1/instruments/"+id+"/hidden", nil, http.StatusNoContent)
	wantUse(t, adam, id, "0", "2026-11-03", false)
}
