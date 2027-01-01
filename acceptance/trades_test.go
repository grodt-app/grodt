package acceptance

import (
	"net/http"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// addInstrument creates an instrument with `grodt create-instrument` on the database of srv, and returns its
// id. exchange is "" for none, which an equity cannot have.
func addInstrument(t *testing.T, srv *server, kind, symbol, exchange, currency, name string) string {
	t.Helper()
	out, err := runGrodt(t, srv.DataDir, "create-instrument", kind, symbol, exchange, currency, name)
	id := strings.TrimSpace(out)
	if err != nil || len(id) != 36 {
		t.Fatalf("grodt create-instrument %s %s = %v %q, want an id", kind, symbol, err, out)
	}
	return id
}

func TestAUserSeesOnlyTheInstrumentsTheirLedgerHasUsed(t *testing.T) {
	t.Parallel()
	srv, adam := start(t)
	today := apitest.SetTimeZone(t, adam, "Europe/Budapest")
	a := apitest.AddAccount(t, adam, apitest.AddBrokerage(t, adam, "Bank"), "A", "EUR")
	asml := addInstrument(t, srv, "equity", "ASML", "XAMS", "EUR", "ASML Holding")
	besi := addInstrument(t, srv, "equity", "BESI", "XAMS", "EUR", "BE Semiconductor")
	unused := addInstrument(t, srv, "bond", "ASML", "", "HUF", "Same symbol, another kind")

	// The subcommand refuses a taken kind, symbol, exchange and currency, a currency not on the list, an empty name,
	// an equity without an exchange and an exchange that is not a MIC code.
	for _, args := range [][]string{
		{"equity", "ASML", "xams", "EUR", "Again"}, {"equity", "NEW", "XAMS", "XYZ", "New"}, {"equity", "NEW", "XAMS", "EUR", " "},
		{"equity", "NEW", "", "EUR", "New"}, {"equity", "NEW", "AMSTERDAM", "EUR", "New"},
	} {
		out, err := runGrodt(t, srv.DataDir, append([]string{"create-instrument"}, args...)...)
		if err == nil || !strings.HasPrefix(out, "grodt create-instrument: ") || strings.Count(out, "\n") != 1 {
			t.Errorf("grodt create-instrument %v = %v %q, want one line saying why not", args, err, out)
		}
	}

	wantInstruments := func(c *client, want ...string) {
		t.Helper()
		l := apitest.Must[api.List[api.Instrument]](c, "GET", "/api/v1/instruments", nil, http.StatusOK)
		if l.Items == nil || l.NextCursor != nil {
			t.Fatalf("GET /instruments = %+v, want items and no cursor", l)
		}
		var got []string
		for _, i := range l.Items {
			got = append(got, i.ID.String())
		}
		apitest.Equal(t, "GET /instruments", strings.Join(got, " "), strings.Join(want, " "))
	}

	// Before the ledger names one, there is none to see.
	wantInstruments(adam)
	adam.WantError(t, "GET", "/api/v1/instruments/"+asml, nil, http.StatusNotFound, "not_found", "")
	buy := apitest.PostTransaction(t, adam, apitest.Trade("buy", a, nil, today, asml, "1", "1", "external"))
	income := apitest.Entry("income", a, nil, today, "1", "EUR", "external")
	income["instrumentId"] = besi
	paid := apitest.PostTransaction(t, adam, income)
	wantInstruments(adam, asml, besi)
	got := apitest.Must[api.Instrument](adam, "GET", "/api/v1/instruments/"+asml, nil, http.StatusOK)
	apitest.Equal(t, "GET /instruments/ASML's id", got.ID.String(), asml)
	apitest.Equal(t, "GET /instruments/ASML's kind", got.Kind, "equity")
	apitest.Equal(t, "GET /instruments/ASML's symbol", got.Symbol, "ASML")
	apitest.Equal(t, "GET /instruments/ASML's exchange", got.Exchange, new("XAMS"))
	apitest.Equal(t, "GET /instruments/ASML's name", got.Name, "ASML Holding")
	apitest.Equal(t, "GET /instruments/ASML's currency", got.Currency, "EUR")
	adam.WantError(t, "GET", "/api/v1/instruments/"+unused, nil, http.StatusNotFound, "not_found", "")

	// The filter by instrument.
	if got := apitest.Transactions(t, adam, "/api/v1/transactions?instrumentId="+asml); len(got) != 1 || got[0].ID != buy.ID {
		t.Errorf("GET /transactions?instrumentId=ASML = %+v, want the buy", got)
	}
	if got := apitest.Transactions(t, adam, "/api/v1/transactions?instrumentId="+besi+"&type=income"); len(got) != 1 || got[0].ID != paid.ID {
		t.Errorf("GET /transactions?instrumentId=BESI = %+v, want the income", got)
	}
	if got := apitest.Transactions(t, adam, "/api/v1/transactions?instrumentId="+unused); len(got) != 0 {
		t.Errorf("GET /transactions?instrumentId=unused = %+v, want none", got)
	}
	adam.WantError(t, "GET", "/api/v1/transactions?instrumentId=x", nil, http.StatusBadRequest, "bad_request", "instrumentId")

	// Eve sees none of what Adam holds, until her own ledger names it.
	eve := user(t, srv, "Eve")
	apitest.SetTimeZone(t, eve, "Europe/Budapest")
	wantInstruments(eve)
	eve.WantError(t, "GET", "/api/v1/instruments/"+asml, nil, http.StatusNotFound, "not_found", "")
	if got := apitest.Transactions(t, eve, "/api/v1/transactions?instrumentId="+asml); len(got) != 0 {
		t.Errorf("Eve filtering by ASML = %+v, want none", got)
	}
	eveAccount := apitest.AddAccount(t, eve, apitest.AddBrokerage(t, eve, "Eve's bank"), "Eve's", "EUR")
	apitest.PostTransaction(t, eve, apitest.Trade("buy", eveAccount, nil, today, asml, "3", "1", "external"))
	wantInstruments(eve, asml)
	// Her units are hers: Adam still holds 1.
	apitest.WantUnitsShort(t, adam, "POST", "/api/v1/transactions", apitest.Trade("sell", a, nil, today, asml, "2", "1", "external"), a, nil, asml, today, "1")
}
