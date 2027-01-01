package acceptance

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// The prices job: the prices of the equities in use, from the market-data providers in the user's order,
// stored per day with the provider that delivered them. The providers are the probe's, installed as the plugin market
// (first and second), with a fixed series of weekday prices from 2026-11-02 to 2026-11-13: 100.12345678 plus the day
// of the month for a code of the provider's own, 0.5 plus the day for any other. A file history-<provider> in the
// plugin's folder ends the series on another day ("until <date>"), or makes the provider fail, be throttled or
// unable to serve any instrument.

// pricesSetUp starts a server with the fast scheduler, sets up Adam, the user, waits for the prices run every fresh
// install starts with, enables the plugin market and logs in Eve. It returns both and the plugin's folder.
func pricesSetUp(t *testing.T) (srv *server, adam, eve *client, market string) {
	apitest.WithTestJobs(t, envSetter(t))
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	market = installProbe(t, dir, "market")
	srv = startServer(t, dbtest.New(t))
	adam = apitest.NewClient(t, srv.URL)
	setUp(t, srv, adam)
	apitest.WaitIdle(t, adam, "prices")
	enable(t, adam, "market")
	waitForPlugin(t, adam, "market", 5*time.Second, func(p api.Plugin) bool { return p.Status == "running" })
	createUser(t, srv.DataDir, "Eve", apitest.Password)
	return srv, adam, newClientAs(t, srv, "Eve", apitest.Password), market
}

// switchHistory makes the provider of the plugin folder answer history as mode says, or, with "", as it does.
func switchHistory(t *testing.T, folder, provider, mode string) {
	t.Helper()
	path := filepath.Join(folder, "history-"+provider)
	if mode == "" {
		os.Remove(path)
	} else if err := os.WriteFile(path, []byte(mode), 0o644); err != nil {
		t.Fatal(err)
	}
}

// quotes returns the quotes of GET /api/v1/instruments/{id}/quotes with query as c's user, each as "<date> <price>
// <provider>".
func quotes(t *testing.T, c *client, id, query string) []string {
	t.Helper()
	l := apitest.Must[api.List[api.Quote]](c, "GET", "/api/v1/instruments/"+id+"/quotes"+query, nil, http.StatusOK)
	if l.Items == nil {
		t.Fatalf("GET the quotes of %s%s = %+v", id, query, l)
	}
	var out []string
	for _, q := range l.Items {
		if q.FetchedAt.IsZero() {
			t.Errorf("the quote %+v has no fetch time", q)
		}
		out = append(out, q.Date+" "+q.Price.Amount.String()+" "+q.ProviderID)
	}
	return out
}

// wantQuotes fails unless the instrument's quotes, as quotes gives them, are want, joined by ", ".
func wantQuotes(t *testing.T, c *client, id, query, want string) {
	t.Helper()
	if got := strings.Join(quotes(t, c, id, query), ", "); got != want {
		t.Errorf("the quotes of %s%s are\n%s\nwant\n%s", id, query, got, want)
	}
}

// series is the quotes "<date> <price> <provider>" of the probe's weekdays from the day first to last of November
// 2026, priced base plus the day of the month.
func series(first, last int, base, provider string) string {
	var out []string
	for d := first; d <= last; d++ {
		if wd := time.Date(2026, 11, d, 0, 0, 0, 0, time.UTC).Weekday(); wd != time.Saturday && wd != time.Sunday {
			price := decimal.RequireFromString(base).Add(decimal.NewFromInt(int64(d)))
			out = append(out, fmt.Sprintf("2026-11-%02d %s %s", d, price, provider))
		}
	}
	return strings.Join(out, ", ")
}

func dataStatus(t *testing.T, c *client) api.DataStatus {
	t.Helper()
	return apitest.Must[api.DataStatus](c, "GET", "/api/v1/data-status", nil, http.StatusOK)
}

func TestPricesFetchTheFullHistoryFallBackAndKeepItWhenProvidersSwitch(t *testing.T) {
	t.Parallel()
	_, adam, eve, market := pricesSetUp(t)

	// Adding an equity fetches its full history, from the first provider.
	vwce := addEquity(t, eve, "VWCE", "XETR", "EUR", "Vanguard FTSE All-World").ID.String()
	apitest.WaitIdle(t, adam, "prices")
	wantQuotes(t, eve, vwce, "", series(2, 13, "100.12345678", "market.first"))
	wantQuotes(t, eve, vwce, "?from=2026-11-05&to=2026-11-10", series(5, 10, "100.12345678", "market.first"))
	eve.WantError(t, "GET", "/api/v1/instruments/"+vwce+"/quotes?from=2026-11-5", nil, http.StatusBadRequest, "bad_request", "from")
	adam.WantError(t, "GET", "/api/v1/instruments/"+vwce+"/quotes", nil, http.StatusNotFound, "not_found", "")

	// A provider that fails, or cannot serve the instrument, is passed over for the next.
	switchHistory(t, market, "first", "fail")
	asml := addEquity(t, eve, "ASML", "XAMS", "EUR", "ASML Holding").ID.String()
	apitest.WaitIdle(t, adam, "prices")
	wantQuotes(t, eve, asml, "", series(2, 13, "100.12345678", "market.second"))
	switchHistory(t, market, "first", "cannot")
	adr := addEquity(t, eve, "ASML", "XNAS", "USD", "ASML Holding (ADR)").ID.String()
	apitest.WaitIdle(t, adam, "prices")
	if got := quotes(t, eve, adr, ""); len(got) != 10 || !strings.HasSuffix(got[0], " market.second") {
		t.Errorf("the ADR's quotes are %v, want ten from market.second", got)
	}

	// Switching the order keeps the stored days, and the next run fetches only the days after the last.
	switchHistory(t, market, "first", "")
	switchHistory(t, market, "second", "until 2026-11-20")
	adam.Want("PUT", "/api/v1/market-data-providers/order", api.ProviderOrder{IDs: []string{"market.second", "market.first"}}, http.StatusOK)
	apitest.RunNow(t, adam, "prices", http.StatusCreated)
	apitest.WaitIdle(t, adam, "prices")
	wantQuotes(t, eve, vwce, "", series(2, 13, "100.12345678", "market.first")+", "+series(16, 20, "100.12345678", "market.second"))
	if s := dataStatus(t, eve); s.QuoteDate == nil || *s.QuoteDate != "2026-11-20" || s.NeedsSymbol != 0 {
		t.Errorf("Eve's data status = %+v, want quotes up to 2026-11-20", s)
	}
	if last := apitest.ListJobs(t, adam)["prices"].Last; last == nil || apitest.Text(last.Summary) != "Equities: 3. Prices up to 2026-11-20." {
		t.Errorf("the last prices run is %+v", last)
	}

	// Nothing new: the quotes stay as they were.
	apitest.RunNow(t, adam, "prices", http.StatusCreated)
	apitest.WaitIdle(t, adam, "prices")
	wantQuotes(t, eve, vwce, "", series(2, 13, "100.12345678", "market.first")+", "+series(16, 20, "100.12345678", "market.second"))
}

func TestAnEquityNoProviderMapsNeedsASymbolUntilAUserSetsACode(t *testing.T) {
	t.Parallel()
	srv, adam, eve, _ := pricesSetUp(t)

	otc := addEquity(t, eve, "OTC", "XXXX", "EUR", "Over the counter").ID.String()
	apitest.WaitIdle(t, adam, "prices")
	wantQuotes(t, eve, otc, "", "")
	if s := dataStatus(t, eve); s.NeedsSymbol != 1 || s.QuoteDate != nil {
		t.Errorf("Eve's data status = %+v, want one needing a symbol", s)
	}
	codes := func(c *client) []api.InstrumentCodes {
		t.Helper()
		l := apitest.Must[api.List[api.InstrumentCodes]](c, "GET", "/api/v1/provider-codes", nil, http.StatusOK)
		if l.Items == nil {
			t.Fatalf("GET /api/v1/provider-codes = %+v, want items", l)
		}
		return l.Items
	}
	if l := codes(adam); len(l) != 1 || l[0].InstrumentID.String() != otc || !l[0].NeedsSymbol || len(l[0].Codes) != 0 || l[0].Symbol != "OTC" {
		t.Errorf("the provider codes are %+v, want OTC needing a symbol", l)
	}

	for _, bad := range []struct {
		instrument, provider, code, field string
	}{
		{"0190f5a4-0000-7000-8000-000000000000", "market.second", "X", "instrumentId"},
		{otc, "market.third", "X", "providerId"},
		{otc, "market.second", strings.Repeat("x", 101), "code"},
	} {
		adam.WantError(t, "PUT", "/api/v1/provider-codes", api.ProviderCodeSet{InstrumentID: bad.instrument, ProviderID: bad.provider, Code: bad.code},
			http.StatusUnprocessableEntity, "validation_failed", bad.field)
	}

	// The code is used from then on, and the equity no longer needs a symbol.
	adam.Want("PUT", "/api/v1/provider-codes", api.ProviderCodeSet{InstrumentID: otc, ProviderID: "market.second", Code: " OTC.LISTED "}, http.StatusOK)
	apitest.WaitIdle(t, adam, "prices")
	wantQuotes(t, eve, otc, "", series(2, 13, "0.5", "market.second"))
	if s := dataStatus(t, eve); s.NeedsSymbol != 0 || s.QuoteDate == nil {
		t.Errorf("Eve's data status = %+v, want none needing a symbol", s)
	}
	if l := codes(adam); len(l) != 1 || l[0].NeedsSymbol || len(l[0].Codes) != 1 || l[0].Codes[0] != (api.ProviderCode{ProviderID: "market.second", Code: "OTC.LISTED"}) {
		t.Errorf("the provider codes are %+v, want OTC with its code", l)
	}

	// A user's code wins over the provider's own.
	vwce := addInstrument(t, srv, "equity", "VWCE", "XETR", "EUR", "Vanguard FTSE All-World")
	adam.Want("PUT", "/api/v1/provider-codes", api.ProviderCodeSet{InstrumentID: vwce, ProviderID: "market.first", Code: "MY-VWCE"}, http.StatusOK)
	addEquity(t, eve, "VWCE", "XETR", "EUR", "Vanguard FTSE All-World")
	apitest.WaitIdle(t, adam, "prices")
	wantQuotes(t, eve, vwce, "", series(2, 13, "0.5", "market.first"))

	// Removed, it is gone from the list.
	adam.Want("PUT", "/api/v1/provider-codes", api.ProviderCodeSet{InstrumentID: vwce, ProviderID: "market.first", Code: ""}, http.StatusOK)
	if l := codes(adam); len(l) != 1 || l[0].Symbol != "OTC" {
		t.Errorf("the provider codes are %+v, want OTC alone", l)
	}
}

func TestALimitOrThrottlingPausesThePricesRunOnItsInstrument(t *testing.T) {
	t.Parallel()
	_, adam, eve, market := pricesSetUp(t)
	perDay := 1
	limit := api.PluginSettingsUpdate{Limits: map[string]*api.ProviderLimits{"first-api": {PerDay: &perDay}}}
	adam.Want("PUT", "/api/v1/plugins/market/settings", limit, http.StatusOK)
	vwce := addEquity(t, eve, "VWCE", "XETR", "EUR", "Vanguard FTSE All-World").ID.String()
	apitest.WaitIdle(t, adam, "prices")
	wantQuotes(t, eve, vwce, "", series(2, 13, "100.12345678", "market.first"))

	// The limit is reached: the run waits on ASML, and neither skips to the next provider nor to the next instrument.
	waiting := func(reason string) {
		t.Helper()
		active := apitest.ListJobs(t, adam)["prices"].Active
		if active == nil {
			t.Fatal("the prices job has no active run")
		}
		apitest.WaitForRun(t, adam, "prices", active.ID, "waited", func(r api.JobRun) bool {
			return r.State == "waiting" && strings.Contains(apitest.Text(r.Reason), reason)
		})
	}
	asml := addEquity(t, eve, "ASML", "XAMS", "EUR", "ASML Holding").ID.String()
	waiting("First Market: first-api's limit is reached")
	wantQuotes(t, eve, asml, "", "")

	// Allowed more, "Run now" goes on with it.
	perDay = 5
	adam.Want("PUT", "/api/v1/plugins/market/settings", limit, http.StatusOK)
	apitest.RunNow(t, adam, "prices", http.StatusOK)
	apitest.WaitIdle(t, adam, "prices")
	wantQuotes(t, eve, asml, "", series(2, 13, "100.12345678", "market.first"))

	// A provider that throttles is waited for in the same way.
	switchHistory(t, market, "first", "throttle")
	adr := addEquity(t, eve, "ASML", "XNAS", "USD", "ASML Holding (ADR)").ID.String()
	waiting("First Market: first is throttled on purpose")
	wantQuotes(t, eve, adr, "", "")
	switchHistory(t, market, "first", "")
	apitest.RunNow(t, adam, "prices", http.StatusOK)
	apitest.WaitIdle(t, adam, "prices")
	if got := quotes(t, eve, adr, ""); len(got) != 10 {
		t.Errorf("the ADR's quotes are %v, want ten", got)
	}
}

// A price fetched on its own day may be the unfinished bar of a market still open, so the next run asks for that day
// again and replaces it. The probe's series ends on 2026-11-13, so the test makes that quote one fetched that day.
func TestAPriceFetchedOnItsOwnDayIsReplacedByTheNextRun(t *testing.T) {
	t.Parallel()
	srv, adam, eve, _ := pricesSetUp(t)
	vwce := addEquity(t, eve, "VWCE", "XETR", "EUR", "Vanguard FTSE All-World").ID.String()
	apitest.WaitIdle(t, adam, "prices")
	fetchedThatDay := func(price string) { setQuotePrice(t, srv.DataDir, vwce, "2026-11-13", price) }

	// The close is the price it had: the quotes stay as they were.
	fetchedThatDay("113.12345678")
	apitest.RunNow(t, adam, "prices", http.StatusCreated)
	apitest.WaitIdle(t, adam, "prices")
	wantQuotes(t, eve, vwce, "", series(2, 13, "100.12345678", "market.first"))

	// Another close replaces it.
	fetchedThatDay("1")
	apitest.RunNow(t, adam, "prices", http.StatusCreated)
	apitest.WaitIdle(t, adam, "prices")
	wantQuotes(t, eve, vwce, "", series(2, 13, "100.12345678", "market.first"))
}

// An equity every provider fails for is tried once more in the run, and then the run goes on without it, and says so:
// one delisted ticker does not fail every night's run. When every equity a provider maps fails in a run, as in a
// provider outage, the run fails instead, so that /health says so.
func TestAnEquityEveryProviderFailsForIsRetriedOnceAndTheRunGoesOn(t *testing.T) {
	t.Parallel()
	_, adam, eve, market := pricesSetUp(t)
	for _, provider := range []string{"first", "second"} {
		switchHistory(t, market, provider, "fail ASML.XAMS")
	}
	asml := addEquity(t, eve, "ASML", "XAMS", "EUR", "ASML Holding").ID.String()
	active := apitest.ListJobs(t, adam)["prices"].Active
	if active == nil {
		t.Fatal("adding an equity queued no prices run")
	}
	apitest.WaitForRun(t, adam, "prices", active.ID, "failed once", func(r api.JobRun) bool { return r.Attempt == 1 && r.State == "queued" })
	vwce := addEquity(t, eve, "VWCE", "XETR", "EUR", "Vanguard FTSE All-World").ID.String()
	apitest.RunNow(t, adam, "prices", http.StatusOK) // its retry, now

	run := apitest.WaitForRun(t, adam, "prices", active.ID, "finished", apitest.Finished)
	if run.State != "succeeded" || apitest.Text(run.Summary) != "Equities: 2. Prices up to 2026-11-13. Failed: 1." || run.Attempt != 1 {
		t.Errorf("the run = %+v (summary %q), want succeeded with one failed", run, apitest.Text(run.Summary))
	}
	wantQuotes(t, eve, vwce, "", series(2, 13, "100.12345678", "market.first"))
	wantQuotes(t, eve, asml, "", "")
	apitest.Equal(t, "failed jobs", apitest.FailedJobs(t, adam), 0)

	// Every equity failing: on a fresh ledger, the run fails, so that /health says so.
	_, adam, eve, market = pricesSetUp(t)
	for _, provider := range []string{"first", "second"} {
		switchHistory(t, market, provider, "fail")
	}
	addEquity(t, eve, "ASML", "XAMS", "EUR", "ASML Holding")
	active = apitest.ListJobs(t, adam)["prices"].Active
	if active == nil {
		t.Fatal("adding an equity queued no prices run")
	}
	for i := 1; i < 5; i++ { // Run now makes each retry due at once
		apitest.WaitForRun(t, adam, "prices", active.ID, fmt.Sprint("failed ", i, " times"), func(r api.JobRun) bool { return r.Attempt == i && r.State == "queued" })
		apitest.RunNow(t, adam, "prices", http.StatusOK)
	}
	run = apitest.WaitForRun(t, adam, "prices", active.ID, "finished", apitest.Finished)
	if want := "no provider delivered any prices: Equities: 1. Failed: 1."; run.State != "failed" || apitest.Text(run.Error) != want {
		t.Errorf("the run = %+v (error %q), want failed with %q", run, apitest.Text(run.Error), want)
	}
	apitest.Equal(t, "failed jobs", apitest.FailedJobs(t, adam), 1)
}
