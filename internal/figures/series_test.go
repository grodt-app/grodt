package figures

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/splits"
)

func TestStart(t *testing.T) {
	for _, c := range []struct{ name, today, first, want string }{
		{"1W", "2026-11-21", "", "2026-11-14"},
		{"1W", "2026-03-03", "", "2026-02-24"},
		{"1M", "2026-11-21", "", "2026-10-21"},
		{"1M", "2026-03-31", "", "2026-02-28"}, // February has no 31st: its last day
		{"1M", "2028-03-30", "", "2028-02-29"}, // a leap year
		{"1M", "2026-01-15", "", "2025-12-15"},
		{"3M", "2026-05-31", "", "2026-02-28"},
		{"3M", "2026-11-21", "", "2026-08-21"},
		{"6M", "2026-08-31", "", "2026-02-28"},
		{"6M", "2026-11-21", "", "2026-05-21"},
		{"YTD", "2026-11-21", "", "2025-12-31"},
		{"YTD", "2026-01-01", "", "2025-12-31"},
		{"1Y", "2026-11-21", "", "2025-11-21"},
		{"1Y", "2028-02-29", "", "2027-02-28"},
		{"ALL", "2026-11-21", "2019-03-01", "2019-02-28"}, // the day before the first: it starts from nothing
		{"ALL", "2026-11-21", "", "2026-11-21"},
		{"ALL", "2026-11-21", "2026-11-21", "2026-11-20"},
	} {
		if got := Start(c.name, c.today, c.first); got != c.want {
			t.Errorf("Start(%s, %s, %q) = %s, want %s", c.name, c.today, c.first, got, c.want)
		}
	}
}

func TestDates(t *testing.T) {
	for _, c := range []struct {
		from, to    string
		n           int
		first, last string
		some        []string // dates that must be among them
	}{
		{"2026-11-21", "2026-11-21", 1, "2026-11-21", "2026-11-21", nil},
		{"2026-11-14", "2026-11-21", 8, "2026-11-14", "2026-11-21", []string{"2026-11-17"}},
		{"2025-12-31", "2026-11-21", 326, "2025-12-31", "2026-11-21", []string{"2026-02-28", "2026-03-01"}},
		{"2025-10-18", "2026-11-21", 400, "2025-10-18", "2026-11-21", nil}, // 400 days: every day
		{"2025-10-17", "2026-11-21", 400, "2025-10-17", "2026-11-21", nil}, // 401 days: 400 of them
		{"2016-11-21", "2026-11-21", 400, "2016-11-21", "2026-11-21", nil}, // ten years
	} {
		got := Dates(c.from, c.to)
		if len(got) != c.n || got[0] != c.first || got[len(got)-1] != c.last {
			t.Errorf("Dates(%s, %s): %d from %s to %s, want %d from %s to %s", c.from, c.to, len(got), got[0],
				got[len(got)-1], c.n, c.first, c.last)
		}
		for i := 1; i < len(got); i++ {
			if got[i] <= got[i-1] {
				t.Errorf("Dates(%s, %s) are not ascending at %d: %s, %s", c.from, c.to, i, got[i-1], got[i])
			}
		}
		for _, d := range c.some {
			if !strings.Contains(strings.Join(got, " "), d) {
				t.Errorf("Dates(%s, %s) leave out %s", c.from, c.to, d)
			}
		}
	}
	// Ten years: every 9 or 10 days.
	got := Dates("2016-11-21", "2026-11-21")
	if got[1] != "2016-11-30" || got[399] != "2026-11-21" || got[398] != "2026-11-11" {
		t.Errorf("ten years are spaced %s, %s … %s, %s", got[0], got[1], got[398], got[399])
	}
}

func TestYearEnds(t *testing.T) {
	for _, c := range []struct {
		first, today string
		want         []string
	}{
		{"", "2026-03-10", nil},
		{"2026-03-10", "2026-12-31", []string{"2025-12-31", "2026-12-31"}},
		{"2024-06-01", "2026-02-14", []string{"2023-12-31", "2024-12-31", "2025-12-31", "2026-02-14"}},
		{"2025-12-31", "2026-01-01", []string{"2024-12-31", "2025-12-31", "2026-01-01"}},
	} {
		if got := YearEnds(c.first, c.today); !slices.Equal(got, c.want) {
			t.Errorf("YearEnds(%q, %s) = %v, want %v", c.first, c.today, got, c.want)
		}
	}
}

// A series is the figures of each date, as a book read to that date gives them: in EUR, the instrument's currency; in
// USD, whose rates start on 2026-01-01; and in HUF, which has none.
func TestSeriesIsTheFiguresOfEachDate(t *testing.T) {
	out, in := pairOf(row(accountA, "transferOut", "2026-01-13", "3", "70"), row(accountB, "transferIn", "2026-01-13", "3", "70"))
	income := cashRow(accountA, nil, "income", "2026-01-14", "5", "USD")
	income.InstrumentID = &share
	rows := []api.Transaction{
		cashRow(accountA, nil, "deposit", "2026-01-01", "1000", "USD"),
		settled(row(accountA, "buy", "2026-01-02", "10", "50"), "cash"),
		settled(row(accountA, "buy", "2026-01-06", "5", "55"), "cash"),
		settled(row(accountA, "sell", "2026-01-12", "4", "70"), "cash"),
		out, in, income,
		cashRow(accountB, nil, "deposit", "2026-01-15", "1000", "HUF"), // no rate: named from its date on
		cashRow(accountA, nil, "withdrawal", "2026-01-19", "100", "EUR"),
	}
	all := func(Key) bool { return true }
	hist := histories(splits.Counts, splitOn("2026-01-14", 2, 1))
	dates := []string{"2025-12-31", "2026-01-01", "2026-01-05", "2026-01-12", "2026-01-13", "2026-01-15", "2026-01-19", "2026-01-20"}
	for _, currency := range []string{"EUR", "USD", "HUF"} {
		series := bookOfWithSplits("2026-01-20", "60", hist, rows...).Series(all, currency, dates)
		for i, d := range dates {
			var upTo []api.Transaction
			for _, t := range rows {
				if t.Date <= d {
					upTo = append(upTo, t)
				}
			}
			if got, want := describeFigures(series[i]), describeFigures(bookOfWithSplits(d, "60", hist, upTo...).Figures(all, currency)); got != want {
				t.Errorf("in %s on %s the series has\n%s\nwant\n%s", currency, d, got, want)
			}
		}
	}
}

// A holding's income put back into it is neither paid in nor withdrawn in its own figures: the part of a buy
// from cash that its income in cash that day, in the same account and portfolio and currency, paid. Wherever its lot
// goes, that part counts only while the holding has both the lot and the position whose income paid it. Here 10 units
// are bought at 100 on 1 January and 30 of income is put back into 0.3 more on 5 January; each unit is worth 120 on
// 20 January.
func TestAHoldingsReinvestedIncomeIsNeitherPaidInNorWithdrawn(t *testing.T) {
	inA, inB := func(k Key) bool { return k.Account == accountA }, func(k Key) bool { return k.Account == accountB }
	all := func(Key) bool { return true }
	income := func(a uuid.UUID, date, amount, currency, settlement string) api.Transaction {
		t := settled(cashRow(a, nil, "income", date, amount, currency), settlement)
		t.InstrumentID = &share
		return t
	}
	buy := func(a uuid.UUID, date, quantity, settlement string) api.Transaction {
		return settled(row(a, "buy", date, quantity, "100"), settlement)
	}
	transfer := func(quantity string) []api.Transaction {
		out, in := pairOf(row(accountA, "transferOut", "2026-01-10", quantity, "100"), row(accountB, "transferIn", "2026-01-10", quantity, "100"))
		return []api.Transaction{out, in}
	}
	first := []api.Transaction{cashRow(accountA, nil, "deposit", "2026-01-01", "1000", "EUR"), buy(accountA, "2026-01-01", "10", "cash")}
	put := []api.Transaction{income(accountA, "2026-01-05", "30", "EUR", "cash"), buy(accountA, "2026-01-05", "0.3", "cash")}
	for _, c := range []struct {
		name string
		rows []api.Transaction
		in   Scope
		want string
	}{
		// Only the first 1,000 paid in. Each of the next four is not put back: 1,030 paid in for the two buys and 30
		// withdrawn as income, as before; the profit is the same, 1,236 + 30 − 1,030.
		{"put back", put, all, "paid in 1000 withdrawn 0 profit 236 return 0.236"},
		{"paid out", []api.Transaction{income(accountA, "2026-01-05", "30", "EUR", "external"), buy(accountA, "2026-01-05", "0.3", "cash")},
			all, "paid in 1030 withdrawn 30 profit 236 return 0.229126213592233"},
		{"bought from outside", []api.Transaction{income(accountA, "2026-01-05", "30", "EUR", "cash"), buy(accountA, "2026-01-05", "0.3", "external")},
			all, "paid in 1030 withdrawn 30 profit 236 return 0.229126213592233"},
		{"the day before", []api.Transaction{income(accountA, "2026-01-04", "30", "EUR", "cash"), buy(accountA, "2026-01-05", "0.3", "cash")},
			all, "paid in 1030 withdrawn 30 profit 236 return 0.229126213592233"},
		{"in another account", []api.Transaction{income(accountB, "2026-01-05", "30", "EUR", "cash"), buy(accountA, "2026-01-05", "0.3", "cash")},
			all, "paid in 1030 withdrawn 30 profit 236 return 0.229126213592233"},
		// 30 dollars are 15 euros.
		{"in another currency", []api.Transaction{income(accountA, "2026-01-05", "30", "USD", "cash"), buy(accountA, "2026-01-05", "0.3", "cash")},
			all, "paid in 1030 withdrawn 15 profit 221 return 0.2145631067961165"},
		// 40 bought, 30 of it put back: 10 more paid in.
		{"two buys", []api.Transaction{income(accountA, "2026-01-05", "30", "EUR", "cash"), buy(accountA, "2026-01-05", "0.2", "cash"),
			buy(accountA, "2026-01-05", "0.2", "cash")}, all, "paid in 1010 withdrawn 0 profit 238 return 0.2356435643564356"},
		// A sale keeps it: 1,236 brought, of which 1,030 cost.
		{"sold", append(slices.Clone(put), settled(row(accountA, "sell", "2026-01-10", "10.3", "120"), "external")), all,
			"paid in 1000 withdrawn 1236 profit 236 return 0.236"},
		// A transfer moves it with the lot, which B's holding counts at its whole cost, as it has not A's income.
		{"moved, in both", append(slices.Clone(put), transfer("10.3")...), all, "paid in 1000 withdrawn 0 profit 236 return 0.236"},
		{"moved, from A", append(slices.Clone(put), transfer("10.3")...), inA, "paid in 0 withdrawn 30 profit 30 return 0"},
		{"moved, into B", append(slices.Clone(put), transfer("10.3")...), inB, "paid in 1030 withdrawn 0 profit 206 return 0.2"},
		// Half the lot bought with the income moved: 0.15 units, 15 of it.
		{"half moved, in both", append(slices.Clone(put), transfer("10.15")...), all, "paid in 1000 withdrawn 0 profit 236 return 0.236"},
		{"half moved, from A", append(slices.Clone(put), transfer("10.15")...), inA, "paid in 0 withdrawn 15 profit 33 return 0"},
		{"half moved, into B", append(slices.Clone(put), transfer("10.15")...), inB, "paid in 1015 withdrawn 0 profit 203 return 0.2"},
	} {
		b := bookOf("2026-01-20", "120", append(slices.Clone(first), c.rows...)...)
		f := b.HoldingSeries(c.in, share, "EUR", []string{"2026-01-20"})[0]
		if got := fmt.Sprintf("paid in %s withdrawn %s profit %s return %s", f.PaidIn, f.Withdrawn, f.Profit, f.Return); got != c.want {
			t.Errorf("%s: the holding has %s, want %s", c.name, got, c.want)
		}
		// Its return as its rows show it is the same.
		if v := b.Holdings(c.in, "EUR")[0]; !v.Reporting.Return.Equal(f.Return) {
			t.Errorf("%s: the holding's return is %s, its chart's %s", c.name, v.Reporting.Return, f.Return)
		}
	}
}

// A range's parts are what its change is made of: the value at the start, what was paid in and withdrawn after it, and
// the value at the end, adding up to the change exactly. A scope with nothing at the start has no start: the paid in
// carries the rounding's remainder instead.
func TestRangeParts(t *testing.T) {
	figures := func(value, atCost, paidIn, withdrawn string) Figures {
		f := Figures{Value: decimal.RequireFromString(value), AtCost: decimal.RequireFromString(atCost),
			PaidIn: decimal.RequireFromString(paidIn), Withdrawn: decimal.RequireFromString(withdrawn)}
		f.Profit = f.Value.Add(f.AtCost).Add(f.Withdrawn).Sub(f.PaidIn)
		return f
	}
	for _, c := range []struct {
		name                          string
		first, last                   Figures
		hasStart                      bool
		start, paidIn, withdrawn, end string
	}{
		{"a gain", figures("1000", "0", "500", "0"), figures("1300", "0", "700", "50"),
			true, "1000", "200", "50", "1300"},
		{"from nothing", figures("0", "0", "0", "0"), figures("110", "0", "100", "0"),
			false, "0", "100", "0", "110"},
		{"a holding at its cost", figures("900", "100", "1000", "0"), figures("950", "100", "1000", "0"),
			true, "1000", "0", "0", "1050"},
		{"a remainder in the start", figures("100.004", "0", "0", "0"), figures("200.006", "0", "100.004", "0"),
			true, "100.01", "100", "0", "200.01"},
		{"a remainder in the paid in", figures("0", "0", "0", "0"), figures("100.004", "0", "99.996", "0"),
			false, "0", "99.99", "0", "100"},
		{"a loss", figures("1000", "0", "1000", "0"), figures("900", "0", "1000", "0"),
			true, "1000", "0", "0", "900"},
	} {
		got := RangeParts(c.first, c.last, 2)
		if got.HasStart != c.hasStart || !got.Start.Equal(decimal.RequireFromString(c.start)) ||
			!got.PaidIn.Equal(decimal.RequireFromString(c.paidIn)) ||
			!got.Withdrawn.Equal(decimal.RequireFromString(c.withdrawn)) || !got.End.Equal(decimal.RequireFromString(c.end)) {
			t.Errorf("%s: the parts are %+v, want has start %t, start %s, paid in %s, withdrawn %s, end %s", c.name,
				got, c.hasStart, c.start, c.paidIn, c.withdrawn, c.end)
		}
		change, _ := RangeReturn(c.first, c.last)
		if sum := got.End.Sub(got.Start).Sub(got.PaidIn).Add(got.Withdrawn); !sum.Equal(change.Round(2)) {
			t.Errorf("%s: the parts add up to %s, want the change %s", c.name, sum, change.Round(2))
		}
	}
}
