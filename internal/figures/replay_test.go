package figures

import (
	"fmt"
	"strings"
	"testing"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/fx"
	"github.com/grodt-app/grodt/internal/splits"
)

var (
	accountA, accountB = uuid.NewV7(), uuid.NewV7()
	portfolio          = uuid.NewV7()
	share              = uuid.NewV7()
)

// row is a unit row of share in account a, with no portfolio: typ quantity @ price on date, amount given or
// quantity × price.
func row(a uuid.UUID, typ, date, quantity, price string, amount ...string) api.Transaction {
	q, p := decimal.RequireFromString(quantity), decimal.RequireFromString(price)
	m := q.Mul(p)
	if len(amount) > 0 {
		m = decimal.RequireFromString(amount[0])
	}
	return api.Transaction{ID: uuid.NewV7(), AccountID: a, Type: typ, Date: date, InstrumentID: &share, Quantity: &q,
		Price: &p, Amount: api.Money{Amount: m, Currency: "EUR"}}
}

// orNone is *d, or "none" for nil.
func orNone(d *decimal.Decimal) string {
	if d == nil {
		return "none"
	}
	return d.String()
}

// pairOf joins out and in as the two rows of one transfer, naming each other's place.
func pairOf(out, in api.Transaction) (api.Transaction, api.Transaction) {
	out.Counterpart = &api.Counterpart{ID: in.ID, AccountID: in.AccountID, PortfolioID: in.PortfolioID}
	in.Counterpart = &api.Counterpart{ID: out.ID, AccountID: out.AccountID, PortfolioID: out.PortfolioID}
	return out, in
}

// lots describes the lots of a position as "opened quantity@price cost", joined by ", ".
func lots(p *Position) string {
	if p == nil {
		return "no position"
	}
	var out []string
	for _, l := range p.Lots {
		out = append(out, fmt.Sprintf("%s %s@%s %s", l.Opened, l.Quantity, l.Price, l.Cost))
	}
	return strings.Join(out, ", ")
}

func sum(flows []Flow) string {
	s := decimal.Zero
	for _, f := range flows {
		s = s.Add(f.Amount.Amount)
	}
	return s.String()
}

func TestReplay(t *testing.T) {
	a := Key{Account: accountA, Instrument: share}
	b := Key{Account: accountB, Instrument: share}
	out, in := pairOf(row(accountA, "transferOut", "2026-01-05", "3", "125"), row(accountB, "transferIn", "2026-01-05", "3", "125"))
	// The sale is typed before the transfer that brings its units, and the transfer before the buy that its source
	// needs: the day still adds, then moves, then takes.
	sameDayOut, sameDayIn := pairOf(row(accountA, "transferOut", "2026-02-01", "2", "1"), row(accountB, "transferIn", "2026-02-01", "2", "1"))
	for _, c := range []struct {
		name         string
		rows         []api.Transaction
		dates        []string
		a, b         []string // lots of a and b at each date
		realisedA    string   // at the last date
		quantityA    string
		incomeA      string
		wantPosition bool
	}{
		{
			name: "FIFO across partial sells",
			rows: []api.Transaction{
				row(accountA, "buy", "2026-01-01", "10", "100", "1005"),
				row(accountA, "buy", "2026-01-02", "10", "110"),
				row(accountA, "sell", "2026-01-03", "4", "120"),
				row(accountA, "sell", "2026-01-04", "8", "130"),
			},
			dates:     []string{"2026-01-02", "2026-01-03", "2026-01-10"},
			a:         []string{"2026-01-01 10@100 1005, 2026-01-02 10@110 1100", "2026-01-01 6@100 603, 2026-01-02 10@110 1100", "2026-01-02 8@110 880"},
			realisedA: "295", // 480 − 402, then 1040 − 603 − 220
			quantityA: "8",
		},
		{
			name: "a partial close keeps the cost whole",
			rows: []api.Transaction{
				row(accountA, "buy", "2026-01-01", "3", "1", "10"),
				row(accountA, "sell", "2026-01-02", "1", "4"),
			},
			dates:     []string{"2026-01-02"},
			a:         []string{"2026-01-01 2@1 6.6666666666666667"},
			realisedA: "0.6666666666666667",
			quantityA: "2",
		},
		{
			name: "rows of one day that add come before rows that take",
			rows: []api.Transaction{
				row(accountA, "buy", "2026-01-01", "1", "100"),
				row(accountA, "sell", "2026-01-02", "2", "150"),
				row(accountA, "buy", "2026-01-02", "1", "120"),
			},
			dates:     []string{"2026-01-02"},
			a:         []string{""},
			realisedA: "80",
			quantityA: "0",
		},
		{
			name: "a transfer moves lots with their date and cost",
			rows: []api.Transaction{
				row(accountA, "buy", "2026-01-01", "2", "100", "201"),
				row(accountA, "buy", "2026-01-02", "4", "110"),
				out, in,
			},
			dates:     []string{"2026-01-05"},
			a:         []string{"2026-01-02 3@110 330"},
			b:         []string{"2026-01-01 2@100 201, 2026-01-02 1@110 110"},
			realisedA: "0",
			quantityA: "3",
		},
		{
			name: "same-day transfers and sales in any typing order",
			rows: []api.Transaction{
				row(accountB, "sell", "2026-02-01", "2", "5"),
				sameDayOut, sameDayIn,
				row(accountA, "buy", "2026-02-01", "2", "1"),
			},
			dates:     []string{"2026-02-01"},
			a:         []string{""},
			b:         []string{""},
			realisedA: "0",
			quantityA: "0",
		},
		{
			name: "a transfer row without its other row opens and closes at its own price",
			rows: []api.Transaction{
				row(accountB, "transferIn", "2026-01-01", "5", "7"),
				row(accountB, "transferOut", "2026-01-02", "2", "9"),
			},
			dates: []string{"2026-01-02"},
			b:     []string{"2026-01-01 3@7 21"},
		},
		{
			name: "income names the instrument",
			rows: []api.Transaction{
				row(accountA, "buy", "2026-01-01", "1", "100"),
				{ID: uuid.NewV7(), AccountID: accountA, Type: "income", Date: "2026-01-03", InstrumentID: &share,
					Amount: api.Money{Amount: decimal.RequireFromString("2.5"), Currency: "EUR"}},
			},
			dates:     []string{"2026-01-02", "2026-01-03"},
			a:         []string{"2026-01-01 1@100 100", "2026-01-01 1@100 100"},
			realisedA: "0",
			quantityA: "1",
			incomeA:   "2.5",
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			states := Replay(c.rows, c.dates, nil)
			if len(states) != len(c.dates) {
				t.Fatalf("%d states for %d dates", len(states), len(c.dates))
			}
			for i, s := range states {
				if s.Date != c.dates[i] {
					t.Errorf("state %d is at %s", i, s.Date)
				}
				if c.a != nil {
					if got := lots(s.Positions[a]); got != c.a[i] {
						t.Errorf("at %s the lots of A are %q, want %q", s.Date, got, c.a[i])
					}
				}
				if c.b != nil {
					if got := lots(s.Positions[b]); got != c.b[i] {
						t.Errorf("at %s the lots of B are %q, want %q", s.Date, got, c.b[i])
					}
				}
			}
			last := states[len(states)-1].Positions[a]
			if c.realisedA != "" && sum(last.Realised) != c.realisedA {
				t.Errorf("the realised gain of A is %s, want %s", sum(last.Realised), c.realisedA)
			}
			if c.quantityA != "" && last.Quantity().String() != c.quantityA {
				t.Errorf("the quantity of A is %s, want %s", last.Quantity(), c.quantityA)
			}
			if c.incomeA != "" && sum(last.Income) != c.incomeA {
				t.Errorf("the income of A is %s, want %s", sum(last.Income), c.incomeA)
			}
		})
	}
}

// A portfolio is part of a position: the same instrument in one account under two labels is two positions.
func TestPositionsArePerPortfolio(t *testing.T) {
	labelled := row(accountA, "buy", "2026-01-01", "1", "10")
	labelled.PortfolioID = &portfolio
	s := Replay([]api.Transaction{labelled, row(accountA, "buy", "2026-01-01", "2", "10")}, []string{"2026-01-01"}, nil)[0]
	if len(s.Positions) != 2 || s.Positions[Key{accountA, portfolio, share}].Quantity().String() != "1" {
		t.Errorf("positions %v", s.Positions)
	}
	in := s.Holdings(func(k Key) bool { return k.Portfolio == portfolio })
	if len(in) != 1 || in[share].Quantity().String() != "1" {
		t.Errorf("the portfolio's holdings are %v", in)
	}
}

func TestValue(t *testing.T) {
	rows := []api.Transaction{
		row(accountA, "buy", "2026-01-01", "10", "100"),
		row(accountA, "sell", "2026-01-05", "4", "150"),
	}
	s := Replay(rows, []string{"2026-01-20"}, nil)[0]
	h := s.Holdings(func(Key) bool { return true })[share]
	trade := s.Trades[share]
	rates := fx.Rates{"USD": {{Date: "2026-01-01", Rate: decimal.RequireFromString("2")}, {Date: "2026-01-19", Rate: decimal.RequireFromString("4")}},
		"GBP": {{Date: "2026-01-01", Rate: decimal.RequireFromString("2")}}, // none within ten days of 2026-01-20
		"CHF": {{Date: "2026-01-19", Rate: decimal.RequireFromString("4")}}} // none by 2026-01-01 or 2026-01-05
	quotes := []Quote{{"2026-01-10", decimal.RequireFromString("120")}, {"2026-01-21", decimal.RequireFromString("999")}}
	describe := func(a *Amounts) string {
		if a == nil {
			return "missing"
		}
		return fmt.Sprintf("value %s cost %s gain %s realised %s avg %s return %s", orNone(a.Value), a.Cost, orNone(a.Gain),
			a.RealisedGain, orNone(a.AvgPrice), orNone(a.Return))
	}
	for _, c := range []struct {
		name                string
		quotes              []Quote
		trade               *Trade
		currency            string
		price               string
		stale               bool
		native, inReporting string
		missing             string
	}{
		{"the latest quote on or before the date, stale after five days", quotes, &trade, "EUR", "2026-01-10 120 quote", true,
			"value 720 cost 600 gain 120 realised 200 avg 100 return 0.32", "value 720 cost 600 gain 120 realised 200 avg 100 return 0.32", ""},
		{"with no quote, the latest trade", nil, &trade, "EUR", "2026-01-05 150 trade", true,
			"value 900 cost 600 gain 300 realised 200 avg 100 return 0.5", "value 900 cost 600 gain 300 realised 200 avg 100 return 0.5", ""},
		// The value at the valuation date's rate (4), cost and the sale's flows at their own dates' rates (2).
		{"values at the date's rate, cost at each lot's", quotes, &trade, "USD", "2026-01-10 120 quote", true,
			"value 720 cost 600 gain 120 realised 200 avg 100 return 0.32", "value 2880 cost 1200 gain 1680 realised 400 avg 200 return 1.04", ""},
		{"a missing rate", quotes, &trade, "HUF", "2026-01-10 120 quote", true,
			"value 720 cost 600 gain 120 realised 200 avg 100 return 0.32", "missing",
			"No EUR/HUF rate within ten days before 2026-01-20. unconverted 2026-01-01"},
		// Without the valuation date's rate, the value, gain and return are unknown, as with no price; the cost and the
		// sale's flows, at their own dates' rate (2), are known.
		{"the valuation date's rate missing", quotes, &trade, "GBP", "2026-01-10 120 quote", true,
			"value 720 cost 600 gain 120 realised 200 avg 100 return 0.32", "value none cost 1200 gain none realised 400 avg 200 return none",
			"No EUR/GBP rate within ten days before 2026-01-20."},
		// Without the rate of a lot's or a sale's day, the amounts are not known, whatever the value's: Unconverted
		// names the earliest rate they lack.
		{"a row's day's rate missing", quotes, &trade, "CHF", "2026-01-10 120 quote", true,
			"value 720 cost 600 gain 120 realised 200 avg 100 return 0.32", "missing",
			"No EUR/CHF rate within ten days before 2026-01-01. unconverted 2026-01-01"},
		// With neither a quote nor a trade, its value, gain and return are unknown, not 0 and its whole cost lost; what
		// the ledger says, its cost, realised gain and average price, is known all the same.
		{"no price at all", nil, nil, "EUR", "none", false,
			"value none cost 600 gain none realised 200 avg 100 return none", "value none cost 600 gain none realised 200 avg 100 return none", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			v := h.Value("2026-01-20", "EUR", c.currency, c.quotes, c.trade, splits.History{}, rates.Rate, nil)
			price, unvalued := "none", "no price"
			if v.Price != nil {
				price, unvalued = fmt.Sprintf("%s %s %s", v.Price.Date, v.Price.Price, v.Price.Source), ""
			}
			if price != c.price || v.Stale != c.stale || v.Unvalued != unvalued {
				t.Errorf("price %s stale %v unvalued %q, want %s stale %v", price, v.Stale, v.Unvalued, c.price, c.stale)
			}
			if got := describe(v.Native); got != c.native {
				t.Errorf("native %s, want %s", got, c.native)
			}
			if got := describe(v.Reporting); got != c.inReporting {
				t.Errorf("reporting %s, want %s", got, c.inReporting)
			}
			var missing []string
			for _, m := range v.Missing {
				missing = append(missing, m.Error())
			}
			if v.Unconverted != nil {
				missing = append(missing, "unconverted "+v.Unconverted.Date)
			}
			if got := strings.Join(missing, " "); got != c.missing {
				t.Errorf("missing %q, want %q", got, c.missing)
			}
		})
	}
	fresh := h.Value("2026-01-12", "EUR", "EUR", quotes, &trade, splits.History{}, rates.Rate, nil)
	if fresh.Stale {
		t.Errorf("a price two days old is stale")
	}
}

// The lots a plugin is sent for a position (position): every lot that came into it, the oldest first, as it came, with
// what closed it there. A transfer closes part of a lot in its source and brings it into its destination on its own
// date, with its opening date, its price and its part of the cost; a state of an earlier date keeps what it had.
func TestAPluginIsSentEveryLotOfAPositionWithWhatClosedIt(t *testing.T) {
	first := row(accountA, "buy", "2026-01-01", "10", "100", "1003.5")
	second := row(accountA, "buy", "2026-01-03", "5", "102")
	out, in := pairOf(row(accountA, "transferOut", "2026-01-05", "4", "101"), row(accountB, "transferIn", "2026-01-05", "4", "101"))
	sale := row(accountA, "sell", "2026-01-07", "8", "110")
	states := Replay([]api.Transaction{first, second, out, in, sale}, []string{"2026-01-04", "2026-01-07"}, nil)
	describe := func(s State, a uuid.UUID) string {
		p := s.Positions[Key{Account: a, Instrument: share}]
		if p == nil {
			return "no position"
		}
		sent := position(api.Instrument{ID: share, Symbol: "S", Currency: "EUR"}, p.Key, p.sortedHistory(), nil)
		var lots []string
		for _, l := range sent.Lots {
			tx := map[string]string{first.ID.String(): "first", second.ID.String(): "second"}[l.Transaction]
			lots = append(lots, fmt.Sprintf("%s %s since %s %s@%s cost %s closes %v; at 01-06 %s", tx, l.Opened, l.Since,
				l.Quantity, l.Price, l.Cost, l.Closes, l.QuantityAt("2026-01-06")))
		}
		return strings.Join(lots, "\n")
	}
	for _, c := range []struct {
		state   int
		account uuid.UUID
		want    string
	}{
		{0, accountA, "first 2026-01-01 since 2026-01-01 10@100 cost 1003.5 closes []; at 01-06 10\n" +
			"second 2026-01-03 since 2026-01-03 5@102 cost 510 closes []; at 01-06 5"},
		{0, accountB, "no position"},
		{1, accountA, "first 2026-01-01 since 2026-01-01 10@100 cost 1003.5 closes [{2026-01-05 4} {2026-01-07 6}]; at 01-06 6\n" +
			"second 2026-01-03 since 2026-01-03 5@102 cost 510 closes [{2026-01-07 2}]; at 01-06 5"},
		{1, accountB, "first 2026-01-01 since 2026-01-05 4@100 cost 401.4 closes []; at 01-06 4"},
	} {
		if got := describe(states[c.state], c.account); got != c.want {
			t.Errorf("state %d, account A %v: the plugin is sent\n%s\nwant\n%s", c.state, c.account == accountA, got, c.want)
		}
	}
}
