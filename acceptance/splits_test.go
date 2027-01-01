package acceptance

import (
	"net/http"
	"testing"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

func TestSplits(t *testing.T) {
	t.Parallel()
	srv, c := start(t)
	apitest.SetTimeZone(t, c, "Europe/Budapest")
	account := apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "Bank"), "Shares", "EUR")
	instrument := addInstrument(t, srv, "equity", "SPLT", "XETR", "EUR", "Split Corp")
	apitest.PostTransaction(t, c, apitest.Trade("buy", account, nil, "2024-05-10", instrument, "10", "1200", "external"))

	split := apitest.Must[api.Split](c, "POST", "/api/v1/instruments/"+instrument+"/splits",
		api.SplitWrite{Date: "2024-06-10", NewUnits: 10, OldUnits: 1}, http.StatusCreated)
	if split.ID == (uuid.UUID{}) || split.InstrumentID.String() != instrument || split.Date != "2024-06-10" ||
		split.NewUnits != 10 || split.OldUnits != 1 || split.Status != "applied" || split.Source != "user" {
		t.Fatalf("POST /instruments/%s/splits = %+v, want an applied user split of 10:1 on 2024-06-10", instrument, split)
	}

	list := apitest.Must[api.List[api.Instrument]](c, "GET", "/api/v1/instruments", nil, http.StatusOK)
	found := false
	for _, i := range list.Items {
		if i.ID.String() != instrument {
			continue
		}
		found = true
		if i.Held == nil || !i.Held.Equal(decimal.RequireFromString("100")) {
			t.Errorf("GET /instruments held of SPLT = %v, want 100", i.Held)
		}
	}
	if !found {
		t.Fatalf("GET /instruments has no SPLT: %+v", list.Items)
	}

	apitest.WantUnitsShort(t, c, "POST", "/api/v1/transactions",
		apitest.Trade("sell", account, nil, "2024-07-03", instrument, "101", "120", "external"),
		account, nil, instrument, "2024-07-03", "1")
	apitest.PostTransaction(t, c, apitest.Trade("sell", account, nil, "2024-07-03", instrument, "100", "120", "external"))

	c.WantError(t, "POST", "/api/v1/instruments/"+instrument+"/splits",
		api.SplitWrite{Date: "2024-06-10", NewUnits: 2, OldUnits: 1},
		http.StatusConflict, "conflict", "", "There is already a split on this day.")
	c.WantError(t, "DELETE", "/api/v1/splits/"+split.ID.String(), nil,
		http.StatusConflict, "conflict", "", "Transactions recorded after this split depend on it, so it stays as it is.")
	c.Want("POST", "/api/v1/splits/"+split.ID.String()+"/keep", nil, http.StatusNoContent)
	fix := apitest.Must[api.SplitFix](c, "POST", "/api/v1/splits/"+split.ID.String()+"/fix", nil, http.StatusOK)
	if fix.Changed != 0 {
		t.Errorf("POST /splits/%s/fix changed %d, want 0", split.ID, fix.Changed)
	}
}
