package acceptance

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// kindQuotes renders a data status's quotes per kind as "<kind> <oldest date or -> [<symbols needing one>]".
func kindQuotes(s api.DataStatus) string {
	var out []string
	for _, q := range s.Quotes {
		var needs []string
		for _, i := range q.NeedsSymbol {
			needs = append(needs, i.Symbol)
		}
		out = append(out, fmt.Sprintf("%s %s %v", q.Kind, apitest.OrDash(q.OldestDate), needs))
	}
	return fmt.Sprint(out)
}

// GET /data-status judges freshness by the server's clock (GRODT_TEST_NOW), here Friday 2026-11-20 in Budapest: a held
// instrument's last quote or the latest rate before 2026-11-15 is stale.
func TestDataStatusTellsPerKindHowFreshTheHeldInstrumentsAreAndWhetherAJobFailed(t *testing.T) {
	t.Parallel()
	f, _ := apitest.WithFakeRates(t, "2026-11-20T17:00:00+01:00", "2026-11-13", envSetter(t))
	srv, adam, eve, market := pricesSetUp(t)
	eve.Want("PATCH", "/api/v1/me", api.MeUpdate{HomeCurrency: new("EUR"), TimeZone: new("Europe/Budapest")}, http.StatusOK)
	if s := dataStatus(t, eve); kindQuotes(s) != "[]" || s.Stale || s.FailedJobs != 0 {
		t.Errorf("Eve's data status with no instruments = %+v", s)
	}

	// ASML's prices end a week earlier than VWCE's; OTC needs a symbol; a bond, a plugin's kind, has no prices.
	switchHistory(t, market, "first", "until 2026-11-06")
	asml := addEquity(t, eve, "ASML", "XAMS", "EUR", "ASML Holding").ID.String()
	apitest.WaitIdle(t, adam, "prices")
	switchHistory(t, market, "first", "")
	vwce := addEquity(t, eve, "VWCE", "XETR", "EUR", "Vanguard FTSE All-World").ID.String()
	addEquity(t, eve, "OTC", "XXXX", "EUR", "Over the counter")
	bond := addInstrument(t, srv, "bond", "HU2030", "", "EUR", "Bond 2030")
	apitest.WaitIdle(t, adam, "prices")
	if s := dataStatus(t, eve); kindQuotes(s) != "[equity - [OTC]]" || s.Stale || apitest.OrDash(s.QuoteDate) != "2026-11-06" || s.NeedsSymbol != 1 {
		t.Errorf("Eve's data status holding nothing = %s %+v, want no oldest date and nothing stale", kindQuotes(s), s)
	}

	// Only what Eve holds counts: ASML, sold again, does not.
	a := apitest.AddAccount(t, eve, apitest.AddBrokerage(t, eve, "Broker"), "Main", "EUR")
	for _, body := range []map[string]any{
		apitest.Trade("buy", a, nil, "2026-11-10", asml, "2", "100", "external"),
		apitest.Trade("sell", a, nil, "2026-11-11", asml, "2", "100", "external"),
		apitest.Trade("buy", a, nil, "2026-11-10", vwce, "2", "100", "external"),
		apitest.Trade("sell", a, nil, "2026-11-11", vwce, "1", "100", "external"),
		apitest.Trade("buy", a, nil, "2026-11-10", bond, "1", "100", "external"),
	} {
		eve.Want("POST", "/api/v1/transactions", body, http.StatusCreated)
	}
	if s := dataStatus(t, eve); kindQuotes(s) != "[bond - [] equity 2026-11-13 [OTC]]" || !s.Stale || apitest.OrDash(s.QuoteDate) != "2026-11-06" {
		t.Errorf("Eve's data status holding VWCE and the bond = %s %+v, want VWCE's prices, stale", kindQuotes(s), s)
	}

	// Fresh prices are not stale. The fixed clock does not move on, so a run would leave an equity it looked at alone:
	// a user's code makes it due again, as one does for an instrument that needs another provider.
	switchHistory(t, market, "first", "until 2026-11-20")
	adam.Want("PUT", "/api/v1/provider-codes",
		api.ProviderCodeSet{InstrumentID: vwce, ProviderID: "market.first", Code: "VWCE.XETR@first"}, http.StatusOK)
	apitest.WaitIdle(t, adam, "prices")
	apitest.RunNow(t, adam, "prices", http.StatusCreated)
	apitest.WaitIdle(t, adam, "prices")
	if s := dataStatus(t, eve); kindQuotes(s) != "[bond - [] equity 2026-11-20 [OTC]]" || s.Stale {
		t.Errorf("Eve's data status with fresh prices = %s %+v, want not stale", kindQuotes(s), s)
	}

	// Nor fresh rates, but rates up to 2026-11-13 are.
	eve.Want("PATCH", "/api/v1/me", api.MeUpdate{HomeCurrency: new("HUF")}, http.StatusOK)
	s := dataStatus(t, eve)
	apitest.Eventually(t, 15*time.Second, "the fx job to store rates", func() (bool, string) {
		s = dataStatus(t, eve)
		return s.FXDate != nil, fmt.Sprintf("%+v", s)
	})
	if *s.FXDate != "2026-11-13" || !s.Stale {
		t.Errorf("Eve's data status with rates up to 2026-11-13 = %+v, want stale", s)
	}
	f.Publish("2026-11-20")
	apitest.WaitForRun(t, adam, "fx", apitest.RunNow(t, adam, "fx", http.StatusOK).ID, "succeeded", apitest.Finished)
	if s := dataStatus(t, eve); apitest.OrDash(s.FXDate) != "2026-11-20" || s.Stale {
		t.Errorf("Eve's data status with fresh rates = %+v, want not stale", s)
	}

	// A failed job counts for whoever sees it: the system job test for Adam and for Eve alike.
	apitest.Script(t, getEnv(t, "GRODT_TEST_JOBS"), "test", "error the provider is down")
	run := apitest.RunNow(t, adam, "test", http.StatusCreated)
	for i := 1; i < 5; i++ {
		apitest.WaitForRun(t, adam, "test", run.ID, fmt.Sprint("failed ", i, " times"), func(r api.JobRun) bool { return r.Attempt == i })
		apitest.RunNow(t, adam, "test", http.StatusOK)
	}
	apitest.WaitForRun(t, adam, "test", run.ID, "failed", apitest.Finished)
	apitest.Equal(t, "Adam's failed jobs after the test job failed", dataStatus(t, adam).FailedJobs, 1)
	apitest.Equal(t, "Eve's failed jobs after a system job failed", dataStatus(t, eve).FailedJobs, 1)
}
