package acceptance

import (
	"net/http"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// A user's own name and stock share for an instrument.

// wantInstrument fails unless c's user sees the instrument id, in GET /instruments/{id} and in GET /instruments, with
// name and stockShare, and as their own override overrideName and overrideShare ("" for none).
func wantInstrument(t *testing.T, c *client, id, name, stockShare, overrideName, overrideShare string) {
	t.Helper()
	str := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	check := func(where string, i api.Instrument) {
		t.Helper()
		share := ""
		if i.Override.StockShare != nil {
			share = i.Override.StockShare.String()
		}
		if i.Name != name || i.StockShare.String() != stockShare || str(i.Override.Name) != overrideName || share != overrideShare {
			t.Errorf("%s shows %s as %q, %s, override %q %q; want %q, %s, override %q %q", where, i.Symbol, i.Name,
				i.StockShare, str(i.Override.Name), share, name, stockShare, overrideName, overrideShare)
		}
	}
	check("GET /instruments/{id}", apitest.Must[api.Instrument](c, "GET", "/api/v1/instruments/"+id, nil, http.StatusOK))
	l := apitest.Must[api.List[api.Instrument]](c, "GET", "/api/v1/instruments", nil, http.StatusOK)
	for _, i := range l.Items {
		if i.ID.String() == id {
			check("GET /instruments", i)
		}
	}
}

func TestEachUserRenamesAnInstrumentAndSetsItsStockShareForThemselves(t *testing.T) {
	t.Parallel()
	srv, adam := start(t)
	today := apitest.SetTimeZone(t, adam, "Europe/Budapest")
	createUser(t, srv.DataDir, "Eve", "eve-password-for-tests")
	eve := apitest.NewClient(t, srv.URL)
	if status, _ := apitest.Login(eve, "Eve", "eve-password-for-tests"); status != http.StatusCreated {
		t.Fatalf("login as Eve = %d", status)
	}
	const original = "Vanguard FTSE All-World"
	vwce := addInstrument(t, srv, "equity", "VWCE", "XETR", "EUR", original)
	path := "/api/v1/instruments/" + vwce

	// Only a user who sees it may set their own; others learn nothing of it.
	eve.WantError(t, "PATCH", path, map[string]any{"name": "Mine"}, http.StatusNotFound, "not_found", "")
	addEquity(t, adam, "VWCE", "XETR", "EUR", original)
	addEquity(t, eve, "VWCE", "XETR", "EUR", original)
	wantInstrument(t, adam, vwce, original, "1", "", "")

	// Adam renames it and sets its stock share; Eve still sees the instrument's own.
	got := apitest.Must[api.Instrument](adam, "PATCH", path,
		map[string]any{"name": "  World ETF ", "stockShare": "0.95"}, http.StatusOK)
	apitest.Equal(t, "Adam's PATCH name", got.Name, "World ETF")
	apitest.Equal(t, "Adam's PATCH stock share", got.StockShare.String(), "0.95")
	wantInstrument(t, adam, vwce, "World ETF", "0.95", "World ETF", "0.95")
	wantInstrument(t, eve, vwce, original, "1", "", "")
	apitest.Equal(t, "the name adding it again answers", addEquity(t, adam, "VWCE", "XETR", "EUR", original).Name, "World ETF")

	// Eve's own name is hers; a field left out stays.
	eve.Want("PATCH", path, map[string]any{"name": "All-World"}, http.StatusOK)
	wantInstrument(t, eve, vwce, "All-World", "1", "All-World", "")
	wantInstrument(t, adam, vwce, "World ETF", "0.95", "World ETF", "0.95")

	// A transaction's refusal names it as its user does.
	a := apitest.AddAccount(t, adam, apitest.AddBrokerage(t, adam, "Bank"), "A", "EUR")
	e := apitest.WantUnitsShort(t, adam, "POST", "/api/v1/transactions", apitest.Trade("sell", a, nil, today, vwce, "1", "100", "external"), a, nil, vwce, today, "1")
	if !strings.Contains(e.Message, "VWCE (World ETF)") {
		t.Errorf("the refusal says %q, want it to name VWCE (World ETF)", e.Message)
	}

	// Out of range, too many decimals, an empty name, or a number for a decimal are refused, and change nothing.
	for _, share := range []string{"1.0001", "-0.1", "0.12345"} {
		adam.WantError(t, "PATCH", path, map[string]any{"stockShare": share}, http.StatusUnprocessableEntity, "validation_failed", "stockShare")
	}
	adam.WantError(t, "PATCH", path, map[string]any{"name": " "}, http.StatusUnprocessableEntity, "validation_failed", "name")
	adam.WantError(t, "PATCH", path, map[string]any{"stockShare": 0.5}, http.StatusBadRequest, "bad_request", "")
	got = apitest.Must[api.Instrument](adam, "PATCH", path, map[string]any{"stockShare": "0.12340"}, http.StatusOK)
	apitest.Equal(t, "a stock share of 0.12340", got.StockShare.String(), "0.1234")

	// Clearing goes back to the instrument's own, one field at a time.
	adam.Want("PATCH", path, map[string]any{"name": nil}, http.StatusOK)
	wantInstrument(t, adam, vwce, original, "0.1234", "", "0.1234")
	adam.Want("PATCH", path, map[string]any{"stockShare": nil}, http.StatusOK)
	wantInstrument(t, adam, vwce, original, "1", "", "")
	wantInstrument(t, eve, vwce, "All-World", "1", "All-World", "")
}
