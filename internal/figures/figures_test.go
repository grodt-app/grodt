package figures

import (
	"fmt"
	"testing"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/fx"
)

// cashRow is a row without an instrument in account a, under portfolio p when not nil.
func cashRow(a uuid.UUID, p *uuid.UUID, typ, date, amount, currency string) api.Transaction {
	return api.Transaction{ID: uuid.NewV7(), AccountID: a, PortfolioID: p, Type: typ, Date: date, Settlement: "cash",
		Amount: api.Money{Amount: decimal.RequireFromString(amount), Currency: currency}}
}

// settled is t with settlement s.
func settled(t api.Transaction, s string) api.Transaction {
	t.Settlement = s
	return t
}

// bookOf is rows replayed to date, with share an equity in EUR quoted at quote on 2026-01-10, and USD at 2 to the euro
// until 2026-01-19, then 4, and HUF at 400.
func bookOf(date, quote string, rows ...api.Transaction) *Book {
	return &Book{Date: date, rows: rows, state: Replay(rows, []string{date}, nil)[0],
		instruments: []api.Instrument{{ID: share, Name: "Share", Currency: "EUR"}},
		quotes:      map[uuid.UUID][]Quote{share: {{"2026-01-10", decimal.RequireFromString(quote)}}},
		rates: fx.Rates{"USD": {{Date: "2026-01-01", Rate: decimal.RequireFromString("2")},
			{Date: "2026-01-19", Rate: decimal.RequireFromString("4")}},
			"HUF": {{Date: "2026-01-01", Rate: decimal.RequireFromString("400")},
				{Date: "2026-01-19", Rate: decimal.RequireFromString("400")}}}}
}

func describeFigures(f Figures) string {
	out := fmt.Sprintf("value %s cash %s paid in %s withdrawn %s profit %s return %s cost %s", f.Value, f.Cash, f.PaidIn,
		f.Withdrawn, f.Profit, f.Return, f.Cost)
	for _, m := range f.Missing {
		out += " missing " + m.From + "/" + m.To + " " + m.Date
	}
	if !f.AtCost.IsZero() || len(f.Unvalued) > 0 {
		out += fmt.Sprintf(" at cost %s unvalued %d", f.AtCost, len(f.Unvalued))
	}
	return out
}

// A holding with no value, here an equity with no price at all (which the ledger never gives today, as every row of
// units has a price), is left out of the value, and counted in profit at its cost, as neither gained nor lost: profit
// is the realised gain alone, not that less the whole cost of the units still held. Paid in stays whole.
func TestAHoldingWithNoValueCountsInProfitAtItsCost(t *testing.T) {
	b := bookOf("2026-01-20", "60",
		cashRow(accountA, nil, "deposit", "2026-01-01", "1000", "EUR"),
		settled(row(accountA, "buy", "2026-01-02", "10", "50"), "cash"),
		settled(row(accountA, "sell", "2026-01-03", "4", "60"), "cash"))
	b.quotes, b.state.Trades = nil, map[uuid.UUID]Trade{}
	// Cash 1000 − 500 + 240; six units left, which cost 300.
	want := "value 740 cash 740 paid in 1000 withdrawn 0 profit 40 return 0.04 cost 300 at cost 300 unvalued 1"
	if got := describeFigures(b.Figures(func(Key) bool { return true }, "EUR")); got != want {
		t.Errorf("got  %s\nwant %s", got, want)
	}
	if v := b.Holdings(func(Key) bool { return true }, "EUR")[0]; v.Unvalued != "no price" || v.Reporting.Value != nil ||
		v.Reporting.Gain != nil || v.Reporting.Return != nil || v.Reporting.Cost.String() != "300" {
		t.Errorf("the holding is unvalued %q, %+v", v.Unvalued, v.Reporting)
	}
}

func TestFigures(t *testing.T) {
	all := func(Key) bool { return true }
	only := func(a uuid.UUID) Scope { return func(k Key) bool { return k.Account == a } }
	inPortfolio := func(k Key) bool { return k.Portfolio == portfolio }
	cashOut, cashIn := pairOf(cashRow(accountA, nil, "transferOut", "2026-01-03", "300", "EUR"),
		cashRow(accountB, nil, "transferIn", "2026-01-03", "300", "EUR"))
	unitsOut, unitsIn := row(accountA, "transferOut", "2026-01-04", "4", "55"), row(accountA, "transferIn", "2026-01-04", "4", "55")
	unitsIn.PortfolioID = &portfolio
	unitsOut, unitsIn = pairOf(unitsOut, unitsIn)
	exchangeInsideOut, exchangeInsideIn := pairOf(
		cashRow(accountA, nil, "transferOut", "2026-01-03", "100000", "HUF"),
		cashRow(accountA, nil, "transferIn", "2026-01-03", "250", "EUR"))
	exchangeOut, exchangeIn := pairOf(
		cashRow(accountA, nil, "transferOut", "2026-01-03", "100000", "HUF"),
		cashRow(accountB, nil, "transferIn", "2026-01-03", "250", "EUR"))
	gone := cashRow(accountA, nil, "transferIn", "2026-01-02", "50", "EUR") // its other row's account was deleted
	for _, c := range []struct {
		name string
		in   Scope
		rows []api.Transaction
		want string
	}{
		{"cash buy: value is holdings and cash, profit what it gained", all, []api.Transaction{
			cashRow(accountA, nil, "deposit", "2026-01-01", "1000", "EUR"),
			settled(row(accountA, "buy", "2026-01-02", "10", "50"), "cash"),
		}, "value 1100 cash 500 paid in 1000 withdrawn 0 profit 100 return 0.1 cost 500"},
		{"external buy, sell and income: money in and out, no cash", all, []api.Transaction{
			settled(row(accountA, "buy", "2026-01-02", "10", "50"), "external"),
			settled(row(accountA, "sell", "2026-01-05", "5", "70"), "external"),
			settled(cashRow(accountA, nil, "income", "2026-01-06", "20", "EUR"), "external"),
		}, "value 300 cash 0 paid in 500 withdrawn 370 profit 170 return 0.34 cost 250"},
		{"fees and cash income stay in cash; a withdrawal is withdrawn, not less paid in", all, []api.Transaction{
			cashRow(accountA, nil, "deposit", "2026-01-01", "1000", "EUR"),
			cashRow(accountA, nil, "fee", "2026-01-02", "10", "EUR"),
			cashRow(accountA, nil, "income", "2026-01-03", "30", "EUR"),
			cashRow(accountA, nil, "withdrawal", "2026-01-04", "400", "EUR"),
		}, "value 620 cash 620 paid in 1000 withdrawn 400 profit 20 return 0.02 cost 0"},
		{"a transfer inside the scope cancels", all, []api.Transaction{
			cashRow(accountA, nil, "deposit", "2026-01-01", "1000", "EUR"), cashOut, cashIn,
		}, "value 1000 cash 1000 paid in 1000 withdrawn 0 profit 0 return 0 cost 0"},
		{"a transfer out of the scope is withdrawn", only(accountA), []api.Transaction{
			cashRow(accountA, nil, "deposit", "2026-01-01", "1000", "EUR"), cashOut, cashIn,
		}, "value 700 cash 700 paid in 1000 withdrawn 300 profit 0 return 0 cost 0"},
		{"a transfer into the scope is paid in", only(accountB), []api.Transaction{
			cashRow(accountA, nil, "deposit", "2026-01-01", "1000", "EUR"), cashOut, cashIn,
		}, "value 300 cash 300 paid in 300 withdrawn 0 profit 0 return 0 cost 0"},
		{"a transfer whose other row is gone came from outside", all, []api.Transaction{gone},
			"value 50 cash 50 paid in 50 withdrawn 0 profit 0 return 0 cost 0"},
		// An exchange's rows keep their own currencies: inside a scope they cancel, across it they pay in or out at
		// the row's own date rate (100000 HUF at 400 is 250 EUR).
		{"an exchange inside one account adds neither paid in nor withdrawn", only(accountA), []api.Transaction{
			cashRow(accountA, nil, "deposit", "2026-01-01", "1000", "EUR"), exchangeInsideOut, exchangeInsideIn,
		}, "value 1000 cash 1000 paid in 1000 withdrawn 0 profit 0 return 0 cost 0"},
		{"an exchange into account B is paid in", only(accountB), []api.Transaction{exchangeOut, exchangeIn},
			"value 250 cash 250 paid in 250 withdrawn 0 profit 0 return 0 cost 0"},
		{"an exchange out of account A is withdrawn at its own date's rate", only(accountA), []api.Transaction{exchangeOut, exchangeIn},
			"value -250 cash -250 paid in 0 withdrawn 250 profit 0 return 0 cost 0"},
		{"an exchange between accounts is neither paid in nor withdrawn", all, []api.Transaction{exchangeOut, exchangeIn},
			"value 0 cash 0 paid in 0 withdrawn 0 profit 0 return 0 cost 0"},
		// Units moved into the portfolio count at the transfer's amount, and keep their cost.
		{"units transferred into a portfolio", inPortfolio, []api.Transaction{
			settled(row(accountA, "buy", "2026-01-02", "10", "50"), "external"), unitsOut, unitsIn,
		}, "value 240 cash 0 paid in 220 withdrawn 0 profit 20 return 0.0909090909090909 cost 200"},
		{"units transferred out of the account's unlabelled rows", func(k Key) bool { return k == Key{Account: accountA} }, []api.Transaction{
			settled(row(accountA, "buy", "2026-01-02", "10", "50"), "external"), unitsOut, unitsIn,
		}, "value 360 cash 0 paid in 500 withdrawn 220 profit 80 return 0.16 cost 300"},
		// Money in and out at its own day's rate (2 USD to the euro), value at the valuation date's (4).
		{"another currency", all, []api.Transaction{
			cashRow(accountA, nil, "deposit", "2026-01-01", "1000", "USD"),
			cashRow(accountA, nil, "withdrawal", "2026-01-02", "200", "USD"),
		}, "value 200 cash 200 paid in 500 withdrawn 100 profit -200 return -0.4 cost 0"},
		{"a rate missing: left out and named", all, []api.Transaction{
			cashRow(accountA, nil, "deposit", "2026-01-01", "1000", "EUR"),
			cashRow(accountB, nil, "deposit", "2026-01-02", "1000", "GBP"),
		}, "value 1000 cash 1000 paid in 1000 withdrawn 0 profit 0 return 0 cost 0 missing GBP/EUR 2026-01-02"},
		{"nothing paid in: return 0", all, nil, "value 0 cash 0 paid in 0 withdrawn 0 profit 0 return 0 cost 0"},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := bookOf("2026-01-20", "60", c.rows...)
			f := b.Figures(c.in, "EUR")
			if got := describeFigures(f); got != c.want {
				t.Errorf("got  %s\nwant %s", got, c.want)
			}
			// MoneyRows promises that the values of its rows add up to the figures' paid in and withdrawn.
			paidIn, withdrawn := decimal.Zero, decimal.Zero
			for _, r := range b.MoneyRows(c.in, "EUR", "0001-01-01", b.Date) {
				if r.Value == nil {
					continue // no rate for its date: Figures leaves it out too
				}
				if r.PaidIn {
					paidIn = paidIn.Add(*r.Value)
				} else {
					withdrawn = withdrawn.Add(*r.Value)
				}
			}
			if !paidIn.Equal(f.PaidIn) || !withdrawn.Equal(f.Withdrawn) {
				t.Errorf("MoneyRows add up to paid in %s and withdrawn %s, want %s and %s", paidIn, withdrawn, f.PaidIn, f.Withdrawn)
			}
		})
	}
}

func TestHoldingReturnIsTotalGainOverTheCostOfEveryLot(t *testing.T) {
	b := bookOf("2026-01-20", "120", row(accountA, "buy", "2026-01-01", "10", "100"), row(accountA, "sell", "2026-01-05", "4", "150"))
	// Gain 6 × 120 − 600 = 120, realised 600 − 400 = 200, over 1000 paid for all ten; the same when asked again, from
	// the sums the book holds.
	for range 2 {
		if v := b.Holdings(func(Key) bool { return true }, "EUR")[0]; v.Reporting.Return.String() != "0.32" {
			t.Errorf("the holding's return is %s, want 0.32", v.Reporting.Return)
		}
	}
}
