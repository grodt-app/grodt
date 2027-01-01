package figures

import (
	"fmt"
	"strings"
	"testing"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/fx"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/splits"
)

// splitOn is a split of share from oldUnits into newUnits on date.
func splitOn(date string, newUnits, oldUnits int64) splits.Split {
	return splits.Split{ID: uuid.NewV7(), InstrumentID: share, Date: date, New: newUnits, Old: oldUnits,
		Status: splits.Applied}
}

// histories returns share's history with its splits all standing as standing.
func histories(standing splits.Standing, list ...splits.Split) map[uuid.UUID]splits.History {
	d := splits.Decision{Standing: map[uuid.UUID]splits.Standing{}}
	for _, s := range list {
		d.Standing[s.ID] = standing
	}
	return map[uuid.UUID]splits.History{share: {Splits: list, Decision: d}}
}

func TestReplaySplits(t *testing.T) {
	a := Key{Account: accountA, Instrument: share}
	b := Key{Account: accountB, Instrument: share}
	t.Run("10:1", func(t *testing.T) {
		rows := []api.Transaction{row(accountA, "buy", "2024-05-10", "10", "1200", "12000")}
		dates := []string{"2024-06-09", "2024-06-10", "2024-06-11"}
		states := Replay(rows, dates, histories(splits.Counts, splitOn("2024-06-10", 10, 1)))
		wantLots := []string{"2024-05-10 10@1200 12000", "2024-05-10 100@120 12000", "2024-05-10 100@120 12000"}
		wantQuantity := []string{"10", "100", "100"}
		for i, s := range states {
			p := s.Positions[a]
			if got := lots(p); got != wantLots[i] {
				t.Errorf("at %s the lots are %q, want %q", s.Date, got, wantLots[i])
			}
			if got := p.Quantity().String(); got != wantQuantity[i] {
				t.Errorf("at %s the quantity is %s, want %s", s.Date, got, wantQuantity[i])
			}
		}
		if got := sum(states[len(states)-1].Positions[a].Realised); got != "0" {
			t.Errorf("the realised gain is %s, want 0", got)
		}
	})
	t.Run("a sale on the split's day uses the new units", func(t *testing.T) {
		rows := []api.Transaction{
			row(accountA, "buy", "2024-05-10", "10", "1200", "12000"),
			row(accountA, "sell", "2024-06-10", "50", "130"),
		}
		s := Replay(rows, []string{"2024-06-10"}, histories(splits.Counts, splitOn("2024-06-10", 10, 1)))[0]
		p := s.Positions[a]
		if got, want := lots(p), "2024-05-10 50@120 6000"; got != want {
			t.Errorf("the lots are %q, want %q", got, want)
		}
		if got := p.Quantity().String(); got != "50" {
			t.Errorf("the quantity is %s, want 50", got)
		}
		if got := sum(p.Realised); got != "500" {
			t.Errorf("the realised gain is %s, want 500", got)
		}
	})
	t.Run("a transfer moves the split lots", func(t *testing.T) {
		out, in := pairOf(row(accountA, "transferOut", "2024-07-01", "40", "120"),
			row(accountB, "transferIn", "2024-07-01", "40", "120"))
		rows := []api.Transaction{row(accountA, "buy", "2024-05-10", "10", "1200", "12000"), out, in}
		s := Replay(rows, []string{"2024-07-01"}, histories(splits.Counts, splitOn("2024-06-10", 10, 1)))[0]
		if got, want := lots(s.Positions[b]), "2024-05-10 40@120 4800"; got != want {
			t.Errorf("the moved lots are %q, want %q", got, want)
		}
		if got, want := lots(s.Positions[a]), "2024-05-10 60@120 7200"; got != want {
			t.Errorf("the lots left are %q, want %q", got, want)
		}
	})
	t.Run("lots round at the total and the largest takes the remainder", func(t *testing.T) {
		rows := []api.Transaction{
			row(accountA, "buy", "2024-05-10", "1", "300", "100.1234567890123456"),
			row(accountA, "buy", "2024-05-11", "1", "310", "110.01"),
			row(accountA, "buy", "2024-05-12", "2", "320", "640.02"),
		}
		s := Replay(rows, []string{"2024-06-01"}, histories(splits.Counts, splitOn("2024-06-01", 1, 3)))[0]
		p := s.Positions[a]
		want := "2024-05-10 0.33333333@900 100.1234567890123456, 2024-05-11 0.33333333@930 110.01, 2024-05-12 0.66666667@960 640.02"
		if got := lots(p); got != want {
			t.Errorf("the lots are %q, want %q", got, want)
		}
		if got := p.Quantity().String(); got != "1.33333333" {
			t.Errorf("the quantity is %s, want 1.33333333", got)
		}
	})
	t.Run("the first of equal lots takes the remainder", func(t *testing.T) {
		rows := []api.Transaction{
			row(accountA, "buy", "2024-05-10", "1", "300", "100.01"),
			row(accountA, "buy", "2024-05-11", "1", "310", "200.02"),
		}
		s := Replay(rows, []string{"2024-06-01"}, histories(splits.Counts, splitOn("2024-06-01", 1, 3)))[0]
		p := s.Positions[a]
		want := "2024-05-10 0.33333334@900 100.01, 2024-05-11 0.33333333@930 200.02"
		if got := lots(p); got != want {
			t.Errorf("the lots are %q, want %q", got, want)
		}
		if got := p.Quantity().String(); got != "0.66666667" {
			t.Errorf("the quantity is %s, want 0.66666667", got)
		}
	})
	t.Run("a split before the first buy changes nothing", func(t *testing.T) {
		rows := []api.Transaction{row(accountA, "buy", "2024-05-10", "10", "1200", "12000")}
		s := Replay(rows, []string{"2024-05-10"}, histories(splits.Counts, splitOn("2024-05-01", 10, 1)))[0]
		if got, want := lots(s.Positions[a]), "2024-05-10 10@1200 12000"; got != want {
			t.Errorf("the lots are %q, want %q", got, want)
		}
	})
	t.Run("a split on the first buy's day leaves the buy in new units", func(t *testing.T) {
		rows := []api.Transaction{row(accountA, "buy", "2024-05-10", "10", "1200", "12000")}
		s := Replay(rows, []string{"2024-05-10"}, histories(splits.Counts, splitOn("2024-05-10", 10, 1)))[0]
		if got, want := lots(s.Positions[a]), "2024-05-10 10@1200 12000"; got != want {
			t.Errorf("the lots are %q, want %q", got, want)
		}
	})
	t.Run("a split after everything was sold changes nothing", func(t *testing.T) {
		rows := []api.Transaction{
			row(accountA, "buy", "2024-05-10", "10", "1200", "12000"),
			row(accountA, "sell", "2024-05-20", "10", "1300"),
		}
		s := Replay(rows, []string{"2024-06-10"}, histories(splits.Counts, splitOn("2024-06-10", 10, 1)))[0]
		p := s.Positions[a]
		if got := lots(p); got != "" {
			t.Errorf("the lots are %q, want none", got)
		}
		if !p.Quantity().IsZero() {
			t.Errorf("the quantity is %s, want 0", p.Quantity())
		}
		if got := sum(p.Realised); got != "1000" {
			t.Errorf("the realised gain is %s, want 1000", got)
		}
	})
	t.Run("two positions round each on their own", func(t *testing.T) {
		rows := []api.Transaction{
			row(accountA, "buy", "2024-05-10", "1", "300", "300"),
			row(accountB, "buy", "2024-05-10", "1", "300", "300"),
		}
		s := Replay(rows, []string{"2024-06-01"}, histories(splits.Counts, splitOn("2024-06-01", 1, 3)))[0]
		for _, key := range []Key{a, b} {
			if got, want := lots(s.Positions[key]), "2024-05-10 0.33333333@900 300"; got != want {
				t.Errorf("at account %s the lots are %q, want %q", key.Account, got, want)
			}
		}
	})
	t.Run("4:1 and 10:1 multiply", func(t *testing.T) {
		rows := []api.Transaction{row(accountA, "buy", "2024-05-10", "10", "1200", "12000")}
		states := Replay(rows, []string{"2024-06-01", "2024-07-01"},
			histories(splits.Counts, splitOn("2024-06-01", 4, 1), splitOn("2024-07-01", 10, 1)))
		if got, want := lots(states[0].Positions[a]), "2024-05-10 40@300 12000"; got != want {
			t.Errorf("after 4:1 the lots are %q, want %q", got, want)
		}
		p := states[1].Positions[a]
		if got, want := lots(p), "2024-05-10 400@30 12000"; got != want {
			t.Errorf("after 4:1 and 10:1 the lots are %q, want %q", got, want)
		}
		if got := p.Quantity().String(); got != "400" {
			t.Errorf("the quantity is %s, want 400", got)
		}
	})
	t.Run("only counting splits act", func(t *testing.T) {
		rows := []api.Transaction{row(accountA, "buy", "2024-05-10", "10", "1200", "12000")}
		for _, standing := range []splits.Standing{splits.Adjusted, splits.Conflict, splits.Added} {
			s := Replay(rows, []string{"2024-06-10"},
				histories(standing, splitOn("2024-06-10", 10, 1)))[0]
			if got, want := lots(s.Positions[a]), "2024-05-10 10@1200 12000"; got != want {
				t.Errorf("with standing %s the lots are %q, want %q", standing, got, want)
			}
		}
	})
}

// usdRow is row in USD.
func usdRow(a uuid.UUID, typ, date, quantity, price string, amount ...string) api.Transaction {
	t := row(a, typ, date, quantity, price, amount...)
	t.Amount.Currency = "USD"
	return t
}

// valueAt values share on date from rows, its splits histories and its quotes, in USD and reporting USD, with its
// latest trade from the replay.
func valueAt(date string, rows []api.Transaction, histories map[uuid.UUID]splits.History, quotes []Quote) Valuation {
	s := Replay(rows, []string{date}, histories)[0]
	h := s.Holdings(func(Key) bool { return true })[share]
	var trade *Trade
	if t, ok := s.Trades[share]; ok {
		trade = &t
	}
	return h.Value(date, "USD", "USD", quotes, trade, histories[share], nil, nil)
}

func checkValue(t *testing.T, v Valuation, quantity, price, value string) {
	t.Helper()
	if got := v.Quantity.String(); got != quantity {
		t.Errorf("quantity is %s, want %s", got, quantity)
	}
	if v.Price == nil {
		t.Errorf("price is none, want %s", price)
	} else if got := fmt.Sprintf("%s %s %s", v.Price.Date, v.Price.Price, v.Price.Source); got != price {
		t.Errorf("price is %s, want %s", got, price)
	}
	if got := orNone(v.Native.Value); got != value {
		t.Errorf("native value is %s, want %s", got, value)
	}
	if got := orNone(v.Reporting.Value); got != value {
		t.Errorf("reporting value is %s, want %s", got, value)
	}
}

func TestValueWithSplits(t *testing.T) {
	counting := histories(splits.Counts, splitOn("2024-06-10", 10, 1))
	buy := usdRow(accountA, "buy", "2024-05-10", "10", "1200", "12000")
	quotes := []Quote{{"2024-06-07", decimal.RequireFromString("1208.88")},
		{"2024-06-10", decimal.RequireFromString("121.79")}}
	t.Run("quotes on each side of the split", func(t *testing.T) {
		for _, c := range []struct{ date, quantity, price, value string }{
			{"2024-06-07", "10", "2024-06-07 1208.88 quote", "12088.8"},
			{"2024-06-08", "10", "2024-06-07 1208.88 quote", "12088.8"},
			{"2024-06-09", "10", "2024-06-07 1208.88 quote", "12088.8"},
			{"2024-06-10", "100", "2024-06-10 121.79 quote", "12179"},
		} {
			checkValue(t, valueAt(c.date, []api.Transaction{buy}, counting, quotes), c.quantity, c.price, c.value)
		}
	})
	t.Run("no quote yet on the split's day", func(t *testing.T) {
		v := valueAt("2024-06-10", []api.Transaction{buy}, counting,
			[]Quote{{"2024-06-07", decimal.RequireFromString("1208.88")}})
		checkValue(t, v, "100", "2024-06-07 120.888 quote", "12088.8")
	})
	t.Run("no quotes at all", func(t *testing.T) {
		v := valueAt("2024-06-10", []api.Transaction{buy}, counting, nil)
		checkValue(t, v, "100", "2024-05-10 120 trade", "12000")
	})
	t.Run("adjusted rows", func(t *testing.T) {
		adjusted := histories(splits.Adjusted, splitOn("2024-06-10", 10, 1))
		adj := usdRow(accountA, "buy", "2024-06-07", "100", "120.89")
		checkValue(t, valueAt("2024-06-07", []api.Transaction{adj}, adjusted, quotes),
			"100", "2024-06-07 120.888 quote", "12088.8")
		checkValue(t, valueAt("2024-06-10", []api.Transaction{adj}, adjusted, quotes),
			"100", "2024-06-10 121.79 quote", "12179")
	})
	t.Run("a conflict", func(t *testing.T) {
		conflict := histories(splits.Conflict, splitOn("2021-08-02", 1, 8))
		rows := []api.Transaction{
			usdRow(accountA, "buy", "2021-07-15", "80", "13"),
			usdRow(accountA, "sell", "2021-09-01", "80", "14"),
		}
		v := valueAt("2021-08-03", rows, conflict,
			[]Quote{{"2021-08-02", decimal.RequireFromString("104")}})
		checkValue(t, v, "80", "2021-08-02 13 quote", "1040")
	})
}

func TestValuedCheckSplit(t *testing.T) {
	buy := usdRow(accountA, "buy", "2024-05-10", "10", "1200", "12000")
	counting := splitOn("2024-06-10", 10, 1)
	adjusted := splitOn("2024-06-10", 10, 1)
	asking := splitOn("2024-06-10", 10, 1)
	asking.Status = splits.Asking
	added := splitOn("2024-06-10", 10, 1)
	conflict := splitOn("2024-06-10", 1, 8)
	before := splitOn("2024-05-01", 10, 1)
	adjustedTrade := splits.Trade{Row: buy.ID, New: 10, Old: 1}
	for _, tt := range []struct {
		name string
		h    splits.History
		want bool
	}{
		{"a counting split with nothing waiting", splits.History{Splits: []splits.Split{counting},
			Decision: splits.Decision{Standing: map[uuid.UUID]splits.Standing{counting.ID: splits.Counts}}}, false},
		{"an asking split", splits.History{Splits: []splits.Split{asking}}, true},
		{"an adjusted split", splits.History{Splits: []splits.Split{adjusted},
			Decision: splits.Decision{Standing: map[uuid.UUID]splits.Standing{adjusted.ID: splits.Adjusted}}}, true},
		{"an added split", splits.History{Splits: []splits.Split{added},
			Decision: splits.Decision{Standing: map[uuid.UUID]splits.Standing{added.ID: splits.Added}}}, true},
		{"a conflict split", splits.History{Splits: []splits.Split{conflict},
			Decision: splits.Decision{Standing: map[uuid.UUID]splits.Standing{conflict.ID: splits.Conflict}}}, true},
		{"a counted split with an adjusted row", splits.History{Splits: []splits.Split{adjusted},
			Decision: splits.Decision{Standing: map[uuid.UUID]splits.Standing{adjusted.ID: splits.Counts},
				Adjusted: []splits.Trade{adjustedTrade}}}, true},
		{"a kept counted split with an adjusted row", splits.History{Splits: []splits.Split{adjusted},
			Decision: splits.Decision{Standing: map[uuid.UUID]splits.Standing{adjusted.ID: splits.Counts},
				Adjusted: []splits.Trade{adjustedTrade}}, Kept: map[uuid.UUID]bool{adjusted.ID: true}}, false},
		{"a split before the first trade", splits.History{Splits: []splits.Split{before},
			Decision: splits.Decision{Standing: map[uuid.UUID]splits.Standing{before.ID: splits.Adjusted}}}, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			rows := []api.Transaction{buy}
			b := &Book{Date: "2024-06-10", rows: rows, state: Replay(rows, []string{"2024-06-10"}, map[uuid.UUID]splits.History{share: tt.h})[0],
				instruments: []api.Instrument{{ID: share, Name: "Share", Currency: "USD"}},
				quotes:      map[uuid.UUID][]Quote{share: {{"2024-06-07", decimal.RequireFromString("1200")}}},
				splits:      map[uuid.UUID]splits.History{share: tt.h}, splitRows: map[uuid.UUID][]splits.Row{share: ledger.SplitRows(rows)[share]}}
			vs := b.Holdings(func(Key) bool { return true }, "USD")
			if len(vs) != 1 || vs[0].CheckSplit != tt.want {
				t.Errorf("CheckSplit = %v, want %v", len(vs) > 0 && vs[0].CheckSplit, tt.want)
			}
		})
	}
}

func TestBookQuotesAreOnTheBookDatesScale(t *testing.T) {
	raw := map[uuid.UUID][]Quote{share: {
		{"2024-06-07", decimal.RequireFromString("1208.88")},
		{"2024-06-10", decimal.RequireFromString("121.79")},
	}}
	quotesAt := func(date string, hist map[uuid.UUID]splits.History) string {
		b := &Book{Date: date, quotes: raw, splits: hist}
		var out []string
		for _, q := range b.Quotes(share) {
			out = append(out, q.Date+" "+q.Price.String())
		}
		return strings.Join(out, ", ")
	}
	hist := histories(splits.Counts, splitOn("2024-06-10", 10, 1))
	if got, want := quotesAt("2024-06-10", hist), "2024-06-07 120.888, 2024-06-10 121.79"; got != want {
		t.Errorf("quotes at 2024-06-10 are %q, want %q", got, want)
	}
	if got, want := quotesAt("2024-06-07", hist), "2024-06-07 1208.88"; got != want {
		t.Errorf("quotes at 2024-06-07 are %q, want %q", got, want)
	}
	if got, want := quotesAt("2024-06-10", nil), "2024-06-07 1208.88, 2024-06-10 121.79"; got != want {
		t.Errorf("quotes without splits are %q, want %q", got, want)
	}
}

// bookOfWithSplits is bookOf with share's splits histories.
func bookOfWithSplits(date, quote string, hist map[uuid.UUID]splits.History, rows ...api.Transaction) *Book {
	return &Book{Date: date, rows: rows, state: Replay(rows, []string{date}, hist)[0],
		instruments: []api.Instrument{{ID: share, Name: "Share", Currency: "EUR"}},
		quotes:      map[uuid.UUID][]Quote{share: {{"2026-01-10", decimal.RequireFromString(quote)}}},
		rates: fx.Rates{"USD": {{Date: "2026-01-01", Rate: decimal.RequireFromString("2")},
			{Date: "2026-01-19", Rate: decimal.RequireFromString("4")}}},
		splits: hist}
}

func TestSeriesWithSplits(t *testing.T) {
	hist := histories(splits.Counts, splitOn("2024-06-10", 10, 1))
	rows := []api.Transaction{settled(usdRow(accountA, "buy", "2024-05-10", "10", "1200", "12000"), "external")}
	b := &Book{Date: "2024-06-10", rows: rows, state: Replay(rows, []string{"2024-06-10"}, hist)[0],
		instruments: []api.Instrument{{ID: share, Name: "Share", Currency: "USD"}},
		quotes: map[uuid.UUID][]Quote{share: {
			{"2024-06-07", decimal.RequireFromString("1208.88")},
			{"2024-06-10", decimal.RequireFromString("121.79")},
		}},
		rates: fx.Rates{}, splits: hist}
	dates := []string{"2024-06-07", "2024-06-09", "2024-06-10"}
	wantValue := []string{"12088.8", "12088.8", "12179"}
	wantProfit := []string{"88.8", "88.8", "179"}
	series := b.Series(func(Key) bool { return true }, "USD", dates)
	for i, f := range series {
		if got := f.Value.String(); got != wantValue[i] {
			t.Errorf("on %s the value is %s, want %s", dates[i], got, wantValue[i])
		}
		if got := f.Profit.String(); got != wantProfit[i] {
			t.Errorf("on %s the profit is %s, want %s", dates[i], got, wantProfit[i])
		}
	}
}
