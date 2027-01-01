package figures

import (
	"fmt"
	"strings"
	"testing"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/fx"
)

// ClassesOf names the asset classes a holding counts in, in the order the allocation lists them: an equity as stocks by
// its stock share and as bonds for the rest, any other kind by its plugin's class.
func TestClassesOf(t *testing.T) {
	t.Parallel()
	b := &Book{kinds: map[string]string{"bond": "plugin"}, class: func(plugin, kind string) string {
		if plugin == "plugin" && kind == "bond" {
			return "bonds"
		}
		return ""
	}}
	table := []struct {
		name, kind, stockShare, want string
	}{
		{"an equity with all its value in stocks", "equity", "1", "stocks"},
		{"a mixed equity", "equity", "0.6", "stocks bonds"},
		{"an equity with none of its value in stocks", "equity", "0", "bonds"},
		{"a kind its plugin classes as bonds", "bond", "1", "bonds"},
		{"a kind no plugin owns", "coin", "1", "other"},
	}
	for _, c := range table {
		t.Run(c.name, func(t *testing.T) {
			v := Valued{Instrument: api.Instrument{Kind: c.kind, StockShare: decimal.RequireFromString(c.stockShare)}}
			if got := strings.Join(b.ClassesOf(v), " "); got != c.want {
				t.Errorf("the classes of %s are %q, want %q", c.name, got, c.want)
			}
		})
	}
}

// allocationBook is a euro portfolio of 10,000 euros: a mixed fund with a stock share of 0.6, seven more equities, one
// of another kind and 200 euros of cash, each valued at its buy's price.
func allocationBook() *Book {
	type held struct {
		kind, symbol, name, price string
		stockShare                string
	}
	rows := []api.Transaction{cashRow(accountA, &portfolio, "deposit", "2026-11-02", "10000", "EUR")}
	var instruments []api.Instrument
	for _, h := range []held{
		{"equity", "MIX", "Mixed Fund", "4000", "0.6"},
		{"equity", "AAA", "A Corp", "1700", "1"},
		{"equity", "BBB", "B Corp", "1200", "1"},
		{"equity", "CCC", "C Corp", "1000", "1"},
		{"equity", "DDD", "D Corp", "800", "1"},
		{"equity", "EEE", "E Corp", "400", "1"},
		{"equity", "FFF", "F Corp", "300", "1"}, // 3 %, the seventh: kept
		{"equity", "GGG", "G Corp", "300", "1"}, // 3 %, the eighth: folded
		{"bond", "HHH", "H Bond", "100", "1"},   // 1 %: folded; class other
	} {
		id := uuid.New()
		instruments = append(instruments, api.Instrument{ID: id, Kind: h.kind, Symbol: h.symbol, Name: h.name, Currency: "EUR",
			StockShare: decimal.RequireFromString(h.stockShare)})
		q, p := decimal.NewFromInt(1), decimal.RequireFromString(h.price)
		rows = append(rows, api.Transaction{ID: uuid.New(), AccountID: accountA, PortfolioID: &portfolio, Type: "buy",
			Date: "2026-11-03", InstrumentID: &id, Quantity: &q, Price: &p, Settlement: "cash",
			Amount: api.Money{Amount: p, Currency: "EUR"}})
	}
	return &Book{Date: "2026-11-10", rows: rows, state: Replay(rows, []string{"2026-11-10"}, nil)[0],
		instruments: instruments, quotes: map[uuid.UUID][]Quote{}, rates: fx.Rates{}}
}

// describeSlices writes slices as "key value share", one per line.
func describeSlices(slices []Slice) string {
	var out []string
	for _, s := range slices {
		out = append(out, fmt.Sprintf("%s %s %s", s.Key, s.Value, s.Share.Round(4)))
	}
	return strings.Join(out, "\n")
}

// Allocation splits a portfolio's value by instrument and by asset class: a mixed fund by its stock share, the small
// slices folded into Other, and the cash kept out of them.
func TestAllocationSplitsAFundFoldsSmallSlicesAndKeepsCashApart(t *testing.T) {
	t.Parallel()
	b := allocationBook()
	all := func(Key) bool { return true }
	byInstrument, byClass, fig := b.Allocation(all, "EUR")
	wantInstrument := strings.Join([]string{
		"instrument 4000 0.4",  // Mixed Fund
		"instrument 1700 0.17", // A Corp
		"instrument 1200 0.12", // B Corp
		"instrument 1000 0.1",  // C Corp
		"instrument 800 0.08",  // D Corp
		"instrument 400 0.04",  // E Corp
		"instrument 300 0.03",  // F Corp, the seventh
		"cash 200 0.02",
		"other 400 0.04", // G Corp, the eighth, and H Bond
	}, "\n")
	if got := describeSlices(byInstrument); got != wantInstrument {
		t.Errorf("the allocation by instrument =\n%s\nwant\n%s", got, wantInstrument)
	}
	wantClass := strings.Join([]string{
		"stocks 8100 0.81",
		"bonds 1600 0.16",
		"cash 200 0.02",
		"other 100 0.01",
	}, "\n")
	if got := describeSlices(byClass); got != wantClass {
		t.Errorf("the allocation by class =\n%s\nwant\n%s", got, wantClass)
	}
	if fig.Value.String() != "10000" || fig.Partial() {
		t.Errorf("the figures are value %s, partial %v; want 10000 and not partial", fig.Value, fig.Partial())
	}

	// Dollars with no rate to the euro are left out of the allocation, and named.
	rows := append(b.rows, cashRow(accountA, &portfolio, "deposit", "2026-11-04", "100", "USD"))
	b = &Book{Date: b.Date, rows: rows, state: Replay(rows, []string{b.Date}, nil)[0], instruments: b.instruments,
		quotes: b.quotes, rates: b.rates}
	byInstrument, byClass, fig = b.Allocation(all, "EUR")
	if !fig.Partial() || len(fig.Missing) != 1 || fig.Missing[0].From != "USD" || fig.Missing[0].To != "EUR" {
		t.Errorf("the allocation with a missing rate is partial %v, missing %+v; want USD/EUR", fig.Partial(), fig.Missing)
	}
	if got := describeSlices(byInstrument); got != wantInstrument {
		t.Errorf("the allocation with a missing rate =\n%s\nwant the same instruments", got)
	}
	if got := describeSlices(byClass); got != wantClass {
		t.Errorf("the classes with a missing rate =\n%s\nwant the same classes", got)
	}
}

// Holdings are by name, ignoring case and accents, so "iShares" sorts among the I's and "Ásványi" among the A's.
func TestHoldingsAreByNameIgnoringCaseAndAccents(t *testing.T) {
	t.Parallel()
	rows := []api.Transaction{cashRow(accountA, &portfolio, "deposit", "2026-11-02", "1000", "EUR")}
	var instruments []api.Instrument
	for _, name := range []string{"Vanguard", "iShares", "Ásványi", "Apple"} {
		id := uuid.New()
		instruments = append(instruments, api.Instrument{ID: id, Kind: "equity", Symbol: name, Name: name, Currency: "EUR",
			StockShare: decimal.NewFromInt(1)})
		q, p := decimal.NewFromInt(1), decimal.NewFromInt(10)
		rows = append(rows, api.Transaction{ID: uuid.New(), AccountID: accountA, PortfolioID: &portfolio, Type: "buy",
			Date: "2026-11-03", InstrumentID: &id, Quantity: &q, Price: &p, Settlement: "cash",
			Amount: api.Money{Amount: p, Currency: "EUR"}})
	}
	b := &Book{Date: "2026-11-10", rows: rows, state: Replay(rows, []string{"2026-11-10"}, nil)[0],
		instruments: instruments, quotes: map[uuid.UUID][]Quote{}, rates: fx.Rates{}}
	var got []string
	for _, v := range b.Holdings(func(Key) bool { return true }, "EUR") {
		got = append(got, v.Instrument.Name)
	}
	if want := "Apple Ásványi iShares Vanguard"; strings.Join(got, " ") != want {
		t.Errorf("the holdings are %q, want %q", strings.Join(got, " "), want)
	}
}
