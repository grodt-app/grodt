package acceptance

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// Equities in the core: search through the market-data providers in the user's order, and adding one.
// The providers are the probe's, installed as the plugin market (testdata/market: first and second) and prices
// (test-prices), with fixed listings; a file search-<provider> in the plugin's folder makes one fail or find nothing.

// answeredBy fails unless searching q as c's user answers with the listings of the provider id ("" for none), each
// as "<symbol> <exchange> <currency>".
func answeredBy(t *testing.T, c *client, q, provider string, listings ...string) {
	t.Helper()
	s := apitest.Must[api.InstrumentSearch](c, "GET", "/api/v1/instruments/search?q="+q, nil, http.StatusOK)
	got := ""
	if s.Provider != nil {
		got = s.Provider.ID
	}
	var items []string
	for _, i := range s.Items {
		items = append(items, i.Symbol+" "+i.Exchange+" "+i.Currency)
	}
	if got != provider || strings.Join(items, ", ") != strings.Join(listings, ", ") || s.Items == nil {
		t.Errorf("searching %q answered %q with %v, want %q with %v", q, got, items, provider, listings)
	}
}

// switchSearch makes the provider of the plugin folder fail ("fail"), find nothing ("empty"), or, with "", answer.
func switchSearch(t *testing.T, folder, provider, mode string) {
	t.Helper()
	path := filepath.Join(folder, "search-"+provider)
	if mode == "" {
		os.Remove(path)
	} else if err := os.WriteFile(path, []byte(mode), 0o644); err != nil {
		t.Fatal(err)
	}
}

// addEquity sends POST /api/v1/instruments as c's user, and fails unless it answers 200.
func addEquity(t *testing.T, c *client, symbol, exchange, currency, name string) api.Instrument {
	t.Helper()
	body := api.InstrumentCandidate{Symbol: symbol, Exchange: exchange, Currency: currency, Name: name}
	return apitest.Must[api.Instrument](c, "POST", "/api/v1/instruments", body, http.StatusOK)
}

func TestSearchAsksTheProvidersInTheUsersOrderAndFallsBack(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	market := installProbe(t, dir, "market")
	installProbe(t, dir, "prices")
	srv, adam := start(t)
	eve := user(t, srv, "Eve")
	eve.WantError(t, "GET", "/api/v1/instruments/search?q=asml", nil, http.StatusServiceUnavailable, "no_provider", "")

	// Wealth says when no market-data provider is enabled, so a user knows equities cannot be searched.
	adam.Want("PATCH", "/api/v1/me", api.MeUpdate{HomeCurrency: new("EUR"), TimeZone: new("Europe/Budapest")}, http.StatusOK)
	noProvider := func() bool {
		return apitest.Must[api.WealthScreen](adam, "GET", "/api/v1/screens/wealth", nil, http.StatusOK).NoProvider
	}
	apitest.Equal(t, "Wealth's noProvider", noProvider(), true)
	enable(t, adam, "market")
	waitForPlugin(t, adam, "market", 5*time.Second, func(p api.Plugin) bool { return p.Status == "running" })
	apitest.Equal(t, "Wealth's noProvider", noProvider(), false)

	// Each provider of a plugin is ordered on its own; until the user orders them, by id.
	providers := apitest.Must[api.List[api.MarketDataProvider]](eve, "GET", "/api/v1/market-data-providers", nil, http.StatusOK)
	if providers.Items == nil {
		t.Fatalf("GET /api/v1/market-data-providers = %+v, want items", providers)
	}
	var ids []string
	for _, p := range providers.Items {
		ids = append(ids, p.ID)
	}
	apitest.Equal(t, "the providers", strings.Join(ids, " "), "market.first market.second")
	answeredBy(t, eve, "asml", "market.first", "ASML XAMS EUR", "ASML XNAS USD")
	answeredBy(t, eve, "nothing-matches", "")
	answeredBy(t, eve, "vusa", "") // found only in pence, which the core does not take

	for _, ids := range [][]string{{"market.second"}, {"market.second", "market.second"}, {"market.second", "market.first", "market.third"}} {
		adam.WantError(t, "PUT", "/api/v1/market-data-providers/order", api.ProviderOrder{IDs: ids}, http.StatusUnprocessableEntity, "validation_failed", "ids")
	}
	adam.Want("PUT", "/api/v1/market-data-providers/order", api.ProviderOrder{IDs: []string{"market.second", "market.first"}}, http.StatusOK)
	answeredBy(t, eve, "asml", "market.second", "ASML XAMS EUR", "ASML XNAS USD")

	// A provider enabled later comes last; a failing or empty one is passed over.
	enable(t, adam, "prices")
	providers = apitest.Must[api.List[api.MarketDataProvider]](eve, "GET", "/api/v1/market-data-providers", nil, http.StatusOK)
	if providers.Items == nil {
		t.Fatalf("GET /api/v1/market-data-providers = %+v, want items", providers)
	}
	ids = nil
	for _, p := range providers.Items {
		ids = append(ids, p.ID)
	}
	apitest.Equal(t, "the providers", strings.Join(ids, " "), "market.second market.first prices.test-prices")
	switchSearch(t, market, "second", "fail")
	answeredBy(t, eve, "vwce", "market.first", "VWCE XETR EUR")
	switchSearch(t, market, "first", "empty")
	answeredBy(t, eve, "vwce", "prices.test-prices", "VWCE XETR EUR")
	adam.Do("POST", "/api/v1/plugins/prices/disable", nil, nil)
	answeredBy(t, eve, "vwce", "")
	switchSearch(t, market, "first", "fail")
	wantPluginError(t, eve, "GET", "/api/v1/instruments/search?q=vwce", nil, http.StatusBadGateway, "plugin_failed", "market")

	// A provider takes from its own limits: at its limit, it fails, and the next answers.
	switchSearch(t, market, "first", "")
	switchSearch(t, market, "second", "")
	adam.Want("PUT", "/api/v1/market-data-providers/order", api.ProviderOrder{IDs: []string{"market.first", "market.second"}}, http.StatusOK)
	perDay := 1
	adam.Want("PUT", "/api/v1/plugins/market/settings",
		api.PluginSettingsUpdate{Limits: map[string]*api.ProviderLimits{"first-api": {PerDay: &perDay}}}, http.StatusOK)
	answeredBy(t, eve, "vwce", "market.first", "VWCE XETR EUR")
	answeredBy(t, eve, "vwce", "market.second", "VWCE XETR EUR")

	// A listing a provider writes loosely is answered as the core would add it, and the core adds it so.
	wantListing := []api.InstrumentCandidate{{Symbol: "IWDA", Exchange: "XAMS", Currency: "EUR", Name: "iShares Core MSCI World"}}
	s := apitest.Must[api.InstrumentSearch](adam, "GET", "/api/v1/instruments/search?q=iwda", nil, http.StatusOK)
	apitest.Equal(t, "the search answered", s.Items, wantListing)
	if len(s.Items) != 1 {
		t.Fatalf("the search answered %d items, want one", len(s.Items))
	}
	i := apitest.Must[api.Instrument](adam, "POST", "/api/v1/instruments", s.Items[0], http.StatusOK)
	apitest.Equal(t, "the added item's symbol", i.Symbol, s.Items[0].Symbol)
	apitest.Equal(t, "the added item's exchange", i.Exchange, &s.Items[0].Exchange)
	apitest.Equal(t, "the added item's name", i.Name, s.Items[0].Name)
}

func TestAddingAnEquityCreatesItOnceAndOnlyTheAdderSeesIt(t *testing.T) {
	t.Parallel()
	srv, adam := start(t)
	today := apitest.SetTimeZone(t, adam, "Europe/Budapest")
	eve := user(t, srv, "Eve")

	asml := addEquity(t, eve, "ASML", "XAMS", "EUR", "ASML Holding")
	apitest.Equal(t, "the added equity's kind", asml.Kind, "equity")
	apitest.Equal(t, "the added equity's exchange", asml.Exchange, new("XAMS"))
	apitest.Equal(t, "the added equity's name", asml.Name, "ASML Holding")
	got := apitest.Must[api.Instrument](eve, "GET", "/api/v1/instruments/"+asml.ID.String(), nil, http.StatusOK)
	apitest.Equal(t, "the equity Eve added", got, asml)
	adam.WantError(t, "GET", "/api/v1/instruments/"+asml.ID.String(), nil, http.StatusNotFound, "not_found", "")

	// The same ticker, exchange and currency is the same instrument, with its first name; another exchange or
	// currency is another one.
	apitest.Equal(t, "Adam adding the same equity", addEquity(t, adam, "ASML", "XAMS", "EUR", "ASML Holding N.V."), asml)
	adr := addEquity(t, adam, "ASML", "XNAS", "USD", "ASML Holding (ADR)")
	usdInAmsterdam := addEquity(t, adam, "ASML", "XAMS", "USD", "ASML Holding")
	if adr.ID == asml.ID || usdInAmsterdam.ID == asml.ID || adr.ID == usdInAmsterdam.ID {
		t.Errorf("other listings share an id: %v %v %v", asml.ID, adr.ID, usdInAmsterdam.ID)
	}
	l := apitest.Must[api.List[api.Instrument]](adam, "GET", "/api/v1/instruments", nil, http.StatusOK)
	apitest.Equal(t, "Adam's instruments", len(l.Items), 3)
	l = apitest.Must[api.List[api.Instrument]](eve, "GET", "/api/v1/instruments", nil, http.StatusOK)
	if len(l.Items) != 1 {
		t.Errorf("Eve's instruments are %+v, want only ASML on XAMS", l.Items)
	} else if held := l.Items[0].Held; held == nil || held.String() != "0" {
		t.Errorf("Eve's ASML lists held %v, want the zero decimal", held)
	} else {
		l.Items[0].Held = nil
		apitest.Equal(t, "Eve's instruments", l.Items[0], asml)
	}

	// Added, it is bought next.
	a := apitest.AddAccount(t, adam, apitest.AddBrokerage(t, adam, "Bank"), "A", "USD")
	apitest.PostTransaction(t, adam, apitest.Trade("buy", a, nil, today, adr.ID.String(), "2", "700", "external"))
}
