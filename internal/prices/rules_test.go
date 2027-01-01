package prices_test

import (
	"context"
	"errors"
	"reflect"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/prices"
)

func TestDataStatus(t *testing.T) {
	t.Parallel()
	day := func(s string) *string { return &s }
	vwce, aapl, bond := uuid.New(), uuid.New(), uuid.New()
	budapest := "Europe/Budapest"
	now := time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC) // 13:00 in Budapest; the cutoff is 2026-11-15
	equity := func(id uuid.UUID, symbol string) api.Instrument {
		return api.Instrument{ID: id, Kind: "equity", Symbol: symbol}
	}
	bondInstrument := api.Instrument{ID: bond, Kind: "bond", Symbol: "BUND"}
	for _, c := range []struct {
		name        string
		latest      *string
		fresh       map[uuid.UUID]prices.Freshness
		instruments []api.Instrument
		jobs        []api.Job
		zone        *string
		want        api.DataStatus
	}{
		{
			name:   "no time zone: nothing is stale",
			latest: day("2026-11-01"),
			fresh: map[uuid.UUID]prices.Freshness{
				vwce: {Last: day("2026-11-01"), Held: true},
				aapl: {Last: day("2026-10-01"), NeedsSymbol: true},
			},
			instruments: []api.Instrument{equity(vwce, "VWCE"), equity(aapl, "AAPL")},
			want: api.DataStatus{FXDate: day("2026-11-01"), QuoteDate: day("2026-10-01"), NeedsSymbol: 1,
				Quotes: []api.KindQuotes{{Kind: "equity", OldestDate: day("2026-11-01"),
					NeedsSymbol: []api.Instrument{equity(aapl, "AAPL")}}}},
		},
		{
			name:   "a rate and a quote older than five days are stale",
			latest: day("2026-11-14"),
			fresh: map[uuid.UUID]prices.Freshness{
				vwce: {Last: day("2026-11-14"), Held: true},
			},
			instruments: []api.Instrument{equity(vwce, "VWCE")},
			zone:        &budapest,
			want: api.DataStatus{FXDate: day("2026-11-14"), QuoteDate: day("2026-11-14"), Stale: true,
				Quotes: []api.KindQuotes{{Kind: "equity", OldestDate: day("2026-11-14"), NeedsSymbol: []api.Instrument{}}}},
		},
		{
			name:   "kinds sorted, the oldest held quote of a kind, and its needs",
			latest: day("2026-11-20"),
			fresh: map[uuid.UUID]prices.Freshness{
				vwce: {Last: day("2026-11-18"), Held: true},
				aapl: {Last: day("2026-11-16"), Held: true, NeedsSymbol: true},
				bond: {Last: day("2026-11-16"), Held: true},
			},
			instruments: []api.Instrument{equity(vwce, "VWCE"), bondInstrument, equity(aapl, "AAPL")},
			zone:        &budapest,
			want: api.DataStatus{FXDate: day("2026-11-20"), QuoteDate: day("2026-11-16"), NeedsSymbol: 1,
				Quotes: []api.KindQuotes{
					{Kind: "bond", OldestDate: day("2026-11-16"), NeedsSymbol: []api.Instrument{}},
					{Kind: "equity", OldestDate: day("2026-11-16"), NeedsSymbol: []api.Instrument{equity(aapl, "AAPL")}},
				}},
		},
		{
			name: "the failed jobs whose newest run failed and none is active",
			zone: &budapest,
			jobs: []api.Job{
				{ID: "a", Last: &api.JobRun{State: "failed"}},
				{ID: "b", Last: &api.JobRun{State: "failed"}, Active: &api.JobRun{State: "waiting"}},
				{ID: "c", Last: &api.JobRun{State: "succeeded"}},
				{ID: "d"},
			},
			want: api.DataStatus{Quotes: []api.KindQuotes{}, FailedJobs: 1},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := prices.DataStatus(c.latest, c.fresh, c.instruments, c.jobs, c.zone, now)
			if !reflect.DeepEqual(got, c.want) {
				t.Errorf("DataStatus(...) = %+v, want %+v", got, c.want)
			}
		})
	}
}

func TestCheckCode(t *testing.T) {
	t.Parallel()
	providers := []api.MarketDataProvider{{ID: "market.first"}, {ID: "market.second"}}
	const codeRule = "Use at most 100 characters, or none to remove the code."
	for _, c := range []struct {
		name     string
		req      api.ProviderCodeSet
		equity   bool
		wantCode string
		want     map[string]string
	}{
		{"valid", api.ProviderCodeSet{InstrumentID: "x", ProviderID: "market.second", Code: "OTC"}, true, "OTC", nil},
		{"trimmed", api.ProviderCodeSet{InstrumentID: "x", ProviderID: "market.first", Code: " OTC.LISTED "}, true, "OTC.LISTED", nil},
		{"none removes the code", api.ProviderCodeSet{InstrumentID: "x", ProviderID: "market.first", Code: ""}, true, "", nil},
		{"not an equity", api.ProviderCodeSet{InstrumentID: "x", ProviderID: "market.first", Code: "X"}, false, "X",
			map[string]string{"instrumentId": "There is no such equity."}},
		{"a provider that is not enabled", api.ProviderCodeSet{InstrumentID: "x", ProviderID: "market.third", Code: "X"}, true, "X",
			map[string]string{"providerId": "Choose an enabled market-data provider."}},
		{"100 characters", api.ProviderCodeSet{InstrumentID: "x", ProviderID: "market.first", Code: strings.Repeat("x", 100)}, true,
			strings.Repeat("x", 100), nil},
		{"101 characters", api.ProviderCodeSet{InstrumentID: "x", ProviderID: "market.first", Code: strings.Repeat("x", 101)}, true,
			strings.Repeat("x", 101), map[string]string{"code": codeRule}},
		{"a control character", api.ProviderCodeSet{InstrumentID: "x", ProviderID: "market.first", Code: "OT\x00C"}, true, "OT\x00C",
			map[string]string{"code": codeRule}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, fields := prices.CheckCode(c.req, c.equity, providers)
			if got.Code != c.wantCode || !reflect.DeepEqual(fields, c.want) {
				t.Errorf("CheckCode(%+v, %v) = %+v, %v; want code %q, %v", c.req, c.equity, got, fields, c.wantCode, c.want)
			}
		})
	}
}

func TestOrder(t *testing.T) {
	t.Parallel()
	provider := func(id string) api.MarketDataProvider { return api.MarketDataProvider{ID: id} }
	for _, c := range []struct {
		name      string
		providers []api.MarketDataProvider
		position  map[string]int
		want      string
	}{
		{"no order: by id", []api.MarketDataProvider{provider("market.second"), provider("market.first")}, nil,
			"market.first market.second"},
		{"the user's order", []api.MarketDataProvider{provider("market.first"), provider("market.second")},
			map[string]int{"market.first": 2, "market.second": 1}, "market.second market.first"},
		{"those not named come last, by id", []api.MarketDataProvider{provider("probe.c"), provider("market.b"), provider("market.a")},
			map[string]int{"market.b": 1}, "market.b market.a probe.c"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var ids []string
			for _, p := range prices.Order(c.providers, c.position) {
				ids = append(ids, p.ID)
			}
			if got := strings.Join(ids, " "); got != c.want {
				t.Errorf("Order(...) = %s, want %s", got, c.want)
			}
		})
	}
}

func TestCheckOrder(t *testing.T) {
	t.Parallel()
	providers := []api.MarketDataProvider{{ID: "market.first"}, {ID: "market.second"}}
	const rule = "List each enabled market-data provider exactly once."
	for _, c := range []struct {
		name string
		ids  []string
		want map[string]string
	}{
		{"each once", []string{"market.second", "market.first"}, nil},
		{"one missing", []string{"market.second"}, map[string]string{"ids": rule}},
		{"one twice", []string{"market.second", "market.second"}, map[string]string{"ids": rule}},
		{"one that is not enabled", []string{"market.second", "market.third"}, map[string]string{"ids": rule}},
		{"none", nil, map[string]string{"ids": rule}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := prices.CheckOrder(c.ids, providers); !reflect.DeepEqual(got, c.want) {
				t.Errorf("CheckOrder(%v) = %v, want %v", c.ids, got, c.want)
			}
		})
	}
}

func TestCheckQuery(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		q    string
		want bool
	}{
		{"asml", true},
		{"", false},
		{" ", false},
		{strings.Repeat("x", 100), true},
		{strings.Repeat("x", 101), false},
	} {
		if got := prices.CheckQuery(c.q); got != c.want {
			t.Errorf("CheckQuery(%q) = %v, want %v", c.q, got, c.want)
		}
	}
}

func TestSearch(t *testing.T) {
	t.Parallel()
	first, second := "market-data/first/search", "market-data/second/search"
	vwce := `[{"symbol":"VWCE","exchange":"XETR","currency":"EUR","name":"Vanguard FTSE All-World"}]`
	asml := `[{"symbol":"ASML","exchange":"XAMS","currency":"EUR","name":"ASML Holding"}]`
	pence := `[{"symbol":"VUSA","exchange":"XLON","currency":"GBp","name":"Vanguard S&P 500"}]`
	for _, c := range []struct {
		name       string
		ids        []string
		answers    map[string]string
		failures   map[string]error
		wantCalls  []string
		wantID     string
		wantItems  []string
		wantNoProv bool
		wantFailed string // the last failure's message, "" for none
		wantPlugin string
	}{
		{
			name: "the first that finds any", ids: []string{"market.first", "market.second"},
			answers:   map[string]string{first: asml, second: vwce},
			wantCalls: []string{"market " + first},
			wantID:    "market.first", wantItems: []string{"ASML XAMS EUR"},
		},
		{
			name: "a failing provider is passed over", ids: []string{"market.first", "market.second"},
			answers: map[string]string{second: vwce}, failures: map[string]error{first: errors.New("it is down")},
			wantCalls: []string{"market " + first, "market " + second},
			wantID:    "market.second", wantItems: []string{"VWCE XETR EUR"},
		},
		{
			name: "one that finds nothing is passed over", ids: []string{"market.first", "market.second"},
			answers:   map[string]string{first: "[]", second: vwce},
			wantCalls: []string{"market " + first, "market " + second},
			wantID:    "market.second", wantItems: []string{"VWCE XETR EUR"},
		},
		{
			name: "only listings the core cannot add are passed over", ids: []string{"market.first", "market.second"},
			answers:   map[string]string{first: pence, second: vwce},
			wantCalls: []string{"market " + first, "market " + second},
			wantID:    "market.second", wantItems: []string{"VWCE XETR EUR"},
		},
		{
			name: "none found", ids: []string{"market.first"},
			answers:   map[string]string{first: "[]"},
			wantCalls: []string{"market " + first},
			wantID:    "",
		},
		{
			name: "every provider failed", ids: []string{"market.first", "market.second"},
			failures:   map[string]error{first: errors.New("it is down"), second: errors.New("it is too")},
			wantCalls:  []string{"market " + first, "market " + second},
			wantFailed: "it is too", wantPlugin: "market",
		},
		{
			name: "no provider", ids: nil,
			wantNoProv: true,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			var calls []string
			call := func(_ context.Context, plugin, handler string, _ []byte) ([]byte, error) {
				calls = append(calls, plugin+" "+handler)
				if err, ok := c.failures[handler]; ok {
					return nil, err
				}
				return []byte(c.answers[handler]), nil
			}
			id, items, err := prices.Search(context.Background(), c.ids, call, "asml")
			if !reflect.DeepEqual(calls, c.wantCalls) {
				t.Errorf("the calls were %v, want %v", calls, c.wantCalls)
			}
			var failed *prices.AllProvidersFailed
			switch {
			case c.wantNoProv:
				if !errors.Is(err, prices.ErrNoProvider) {
					t.Errorf("Search without a provider = %v, want ErrNoProvider", err)
				}
				return
			case c.wantFailed != "":
				if !errors.As(err, &failed) || failed.Last.Error() != c.wantFailed || failed.PluginID != c.wantPlugin {
					t.Errorf("Search with every provider failed = %v, want %q of %q", err, c.wantFailed, c.wantPlugin)
				}
				return
			case err != nil:
				t.Fatalf("Search: %v", err)
			}
			var got []string
			for _, i := range items {
				got = append(got, i.Symbol+" "+i.Exchange+" "+i.Currency)
			}
			if id != c.wantID || strings.Join(got, ", ") != strings.Join(c.wantItems, ", ") || items == nil {
				t.Errorf("Search = %q %v, want %q %v", id, got, c.wantID, c.wantItems)
			}
		})
	}
}

func TestCheckQuoteRange(t *testing.T) {
	t.Parallel()
	day := func(s string) *string { return &s }
	for _, c := range []struct {
		name     string
		from, to *string
		want     string
	}{
		{"both absent", nil, nil, ""},
		{"both dates", day("2026-11-01"), day("2026-11-20"), ""},
		{"from is not a date", day("2026-11-1"), day("2026-11-20"), "from"},
		{"to is not a date", day("2026-11-01"), day("2026-11-31"), "to"},
		{"both are not dates: from first", day(""), day(""), "from"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := prices.CheckQuoteRange(c.from, c.to); got != c.want {
				t.Errorf("CheckQuoteRange(...) = %q, want %q", got, c.want)
			}
		})
	}
}

func TestWindow(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name, last string
		open       bool
		from, keep string
	}{
		{"no quote asks for all and keeps all", "", true, "", ""},
		{"closed: from 10 days before last, keep the day after", "2026-01-30", false, "2026-01-20", "2026-01-31"},
		{"open: from 10 days before last, keep last", "2026-01-30", true, "2026-01-20", "2026-01-30"},
		{"across a year", "2026-01-05", true, "2025-12-26", "2026-01-05"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			from, keep := prices.Window(c.last, c.open)
			if from != c.from || keep != c.keep {
				t.Errorf("Window(%q, %v) = %q, %q; want %q, %q", c.last, c.open, from, keep, c.from, c.keep)
			}
		})
	}
}
