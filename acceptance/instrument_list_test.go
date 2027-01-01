package acceptance

import (
	"net/http"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// The caller's own list of instruments: removing an addition.

// listedInstruments lists GET /api/v1/instruments as c's user, by symbol.
func listedInstruments(t *testing.T, c *client) map[string]api.Instrument {
	t.Helper()
	l := apitest.Must[api.List[api.Instrument]](c, "GET", "/api/v1/instruments", nil, http.StatusOK)
	if l.Items == nil {
		t.Fatalf("GET /api/v1/instruments = %+v, want items", l)
	}
	bySymbol := map[string]api.Instrument{}
	for _, i := range l.Items {
		bySymbol[i.Symbol] = i
	}
	return bySymbol
}

// Removing an equity one added takes it off one's own list only, and is refused once one's ledger names it.
func TestRemovingAnAddedEquityTakesItOffOnlyTheUsersList(t *testing.T) {
	t.Parallel()
	srv, adam := start(t, zone("Europe/Budapest"))
	eve := user(t, srv, "Eve")
	a := apitest.AddAccount(t, adam, apitest.AddBrokerage(t, adam, "Bank"), "A", "EUR")

	eunl := addEquity(t, adam, "EUNL", "XETR", "EUR", "iShares Core MSCI World")
	addEquity(t, eve, "EUNL", "XETR", "EUR", "iShares Core MSCI World")
	adam.Want("DELETE", "/api/v1/instruments/"+eunl.ID.String(), nil, http.StatusNoContent)
	if _, ok := listedInstruments(t, adam)["EUNL"]; ok {
		t.Errorf("Adam's list still names the equity he removed")
	}
	if _, ok := listedInstruments(t, eve)["EUNL"]; !ok {
		t.Errorf("Eve's list lost the equity Adam removed")
	}
	adam.WantError(t, "DELETE", "/api/v1/instruments/"+eunl.ID.String(), nil, http.StatusNotFound, "not_found", "")

	vwce := addEquity(t, adam, "VWCE", "XETR", "EUR", "Vanguard FTSE All-World")
	apitest.PostTransaction(t, adam, apitest.Trade("buy", a, nil, "2026-11-02", vwce.ID.String(), "1", "100", "external"))
	adam.WantError(t, "DELETE", "/api/v1/instruments/"+vwce.ID.String(), nil, http.StatusConflict, "conflict", "")
	if _, ok := listedInstruments(t, adam)["VWCE"]; !ok {
		t.Errorf("removing an equity Adam's ledger names took it off his list")
	}
}
