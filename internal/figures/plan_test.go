package figures

import (
	"testing"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
)

// planTestBuys builds buys and other rows in a portfolio (uuid.Nil for none) for PlanMonth's tests.
type planTest struct {
	buy func(p *uuid.UUID, date string) api.Transaction
}

func newPlanTest() planTest {
	in := func(t api.Transaction, p *uuid.UUID) api.Transaction {
		t.PortfolioID = p
		return t
	}
	return planTest{
		buy: func(p *uuid.UUID, date string) api.Transaction {
			return in(settled(row(accountA, "buy", date, "1", "100"), "cash"), p)
		},
	}
}

func checkPlanMonth(t *testing.T, lines []PlanLine, rows []api.Transaction, want []LineMonth) {
	t.Helper()
	got := bookOf("2026-12-17", "60", rows...).PlanMonth(lines)
	if len(got) != len(want) {
		t.Fatalf("%d results, want %d: %+v", len(got), len(want), got)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("line %d: %+v, want %+v", i, got[i], want[i])
		}
	}
}

// TestPlanMonthMonthly checks a monthly line in a portfolio: a buy this month, a buy last month, another portfolio's
// buy, a zero buy, a sell and a deposit.
func TestPlanMonthMonthly(t *testing.T) {
	p := newPlanTest()
	line := func() []PlanLine {
		return []PlanLine{{Portfolio: portfolio, Period: "monthly", Made: "2026-01-01"}}
	}
	zero := row(accountA, "buy", "2026-12-03", "1", "0")
	zero.PortfolioID = &portfolio
	other := uuid.NewV7()
	for _, c := range []struct {
		name string
		rows []api.Transaction
		want []LineMonth
	}{
		{"buy in P", []api.Transaction{p.buy(&portfolio, "2026-12-03")},
			[]LineMonth{{Shown: true, Done: true}}},
		{"only last month", []api.Transaction{p.buy(&portfolio, "2026-11-30")},
			[]LineMonth{{Shown: true}}},
		{"buy in Q", []api.Transaction{p.buy(&other, "2026-12-05")},
			[]LineMonth{{Shown: true}}},
		{"zero buy", []api.Transaction{settled(zero, "cash")},
			[]LineMonth{{Shown: true}}},
		{"a sell", []api.Transaction{settled(func() api.Transaction {
			x := row(accountA, "sell", "2026-12-03", "1", "100")
			x.PortfolioID = &portfolio
			return x
		}(), "cash")}, []LineMonth{{Shown: true}}},
		{"a deposit", []api.Transaction{cashRow(accountA, &portfolio, "deposit", "2026-12-05", "100", "EUR")},
			[]LineMonth{{Shown: true}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			checkPlanMonth(t, line(), c.rows, c.want)
		})
	}
}

// TestPlanMonthMonthlyNoPortfolio checks a monthly line without a portfolio: it matches only rows with no portfolio.
func TestPlanMonthMonthlyNoPortfolio(t *testing.T) {
	p := newPlanTest()
	line := []PlanLine{{Period: "monthly", Made: "2026-01-01"}}
	for _, c := range []struct {
		name string
		rows []api.Transaction
		want []LineMonth
	}{
		{"buy with no portfolio", []api.Transaction{p.buy(nil, "2026-12-01")},
			[]LineMonth{{Shown: true, Done: true}}},
		{"buy in P", []api.Transaction{p.buy(&portfolio, "2026-12-01")},
			[]LineMonth{{Shown: true}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			checkPlanMonth(t, line, c.rows, c.want)
		})
	}
}

// TestPlanMonthLongerPeriods checks periods of N calendar months: the slot containing today, its first month shown
// even when done, and a buy in an earlier period not counting.
func TestPlanMonthLongerPeriods(t *testing.T) {
	p := newPlanTest()
	for _, c := range []struct {
		name   string
		made   string
		period string
		rows   []api.Transaction
		want   []LineMonth
	}{
		{"every3Months after the first month", "2026-10-05", "every3Months",
			[]api.Transaction{p.buy(&portfolio, "2026-10-10")}, []LineMonth{{Done: true}}},
		{"every3Months after the first month, no buy", "2026-10-05", "every3Months", nil,
			[]LineMonth{{Shown: true}}},
		{"every3Months first month, no buy", "2026-12-01", "every3Months", nil,
			[]LineMonth{{Shown: true}}},
		{"every3Months first month, done", "2026-12-01", "every3Months",
			[]api.Transaction{p.buy(&portfolio, "2026-12-02")}, []LineMonth{{Shown: true, Done: true}}},
		{"every3Months last period's buy", "2026-09-20", "every3Months",
			[]api.Transaction{p.buy(&portfolio, "2026-11-05")}, []LineMonth{{Shown: true}}},
		{"every2Months after the first month", "2026-11-15", "every2Months",
			[]api.Transaction{p.buy(&portfolio, "2026-11-20")}, []LineMonth{{Done: true}}},
		{"every2Months no buy", "2026-11-15", "every2Months", nil, []LineMonth{{Shown: true}}},
		{"every6Months after the first month", "2026-07-01", "every6Months",
			[]api.Transaction{p.buy(&portfolio, "2026-08-01")}, []LineMonth{{Done: true}}},
		{"yearly after the first month", "2026-03-01", "yearly",
			[]api.Transaction{p.buy(&portfolio, "2026-03-10")}, []LineMonth{{Done: true}}},
		{"yearly no buy", "2026-03-01", "yearly", nil, []LineMonth{{Shown: true}}},
		{"yearly a buy in the previous year's period", "2025-12-09", "yearly",
			[]api.Transaction{p.buy(&portfolio, "2026-01-05")}, []LineMonth{{Shown: true}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			checkPlanMonth(t, []PlanLine{{Portfolio: portfolio, Period: c.period, Made: c.made}}, c.rows, c.want)
		})
	}
}

// TestPlanMonthWeekly checks weekly lines: done when today's week has a buy, and SoFar counting the distinct weeks
// with a buy in this month.
func TestPlanMonthWeekly(t *testing.T) {
	p := newPlanTest()
	line := []PlanLine{{Portfolio: portfolio, Period: "weekly", Made: "2026-01-01"}}
	for _, c := range []struct {
		name string
		rows []api.Transaction
		want []LineMonth
	}{
		{"three weeks, none this week", []api.Transaction{
			p.buy(&portfolio, "2026-12-01"), p.buy(&portfolio, "2026-12-02"), p.buy(&portfolio, "2026-12-09")},
			[]LineMonth{{Shown: true, SoFar: 2}}},
		{"three weeks with a buy this week", []api.Transaction{
			p.buy(&portfolio, "2026-12-01"), p.buy(&portfolio, "2026-12-02"), p.buy(&portfolio, "2026-12-09"),
			p.buy(&portfolio, "2026-12-15")},
			[]LineMonth{{Shown: true, Done: true, SoFar: 3}}},
		{"a buy last month only", []api.Transaction{p.buy(&portfolio, "2026-11-30")},
			[]LineMonth{{Shown: true}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			checkPlanMonth(t, line, c.rows, c.want)
		})
	}
}

// TestPlanMonthEveryTwoWeeks checks everyTwoWeeks lines: 14-day runs from Monday of Made's week, and SoFar counting
// the distinct runs with a buy in this month.
func TestPlanMonthEveryTwoWeeks(t *testing.T) {
	p := newPlanTest()
	line := []PlanLine{{Portfolio: portfolio, Period: "everyTwoWeeks", Made: "2026-12-02"}}
	for _, c := range []struct {
		name string
		rows []api.Transaction
		want []LineMonth
	}{
		{"one buy in the first run", []api.Transaction{p.buy(&portfolio, "2026-12-03")},
			[]LineMonth{{Shown: true, SoFar: 1}}},
		{"a buy in today's run too", []api.Transaction{
			p.buy(&portfolio, "2026-12-03"), p.buy(&portfolio, "2026-12-16")},
			[]LineMonth{{Shown: true, Done: true, SoFar: 2}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			checkPlanMonth(t, line, c.rows, c.want)
		})
	}
}

// TestPlanMonthTwiceAMonth checks twiceAMonth lines: the two halves of the month, and SoFar counting the distinct
// halves with a buy in this month.
func TestPlanMonthTwiceAMonth(t *testing.T) {
	p := newPlanTest()
	line := []PlanLine{{Portfolio: portfolio, Period: "twiceAMonth", Made: "2026-01-01"}}
	for _, c := range []struct {
		name string
		rows []api.Transaction
		want []LineMonth
	}{
		{"a buy in the first half", []api.Transaction{p.buy(&portfolio, "2026-12-10")},
			[]LineMonth{{Shown: true, SoFar: 1}}},
		{"a buy in both halves", []api.Transaction{
			p.buy(&portfolio, "2026-12-10"), p.buy(&portfolio, "2026-12-16")},
			[]LineMonth{{Shown: true, Done: true, SoFar: 2}}},
		{"two buys in the first half", []api.Transaction{
			p.buy(&portfolio, "2026-12-02"), p.buy(&portfolio, "2026-12-05")},
			[]LineMonth{{Shown: true, SoFar: 1}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			checkPlanMonth(t, line, c.rows, c.want)
		})
	}
}

// TestPlanMonthUnknownPeriod checks a line with an unknown period is not shown.
func TestPlanMonthUnknownPeriod(t *testing.T) {
	lines := []PlanLine{{Portfolio: portfolio, Period: "fortnightly", Made: "2026-01-01"}}
	checkPlanMonth(t, lines, nil, []LineMonth{{}})
}

// TestPlanMonthKeepsOrder checks several lines keep their order.
func TestPlanMonthKeepsOrder(t *testing.T) {
	p := newPlanTest()
	lines := []PlanLine{
		{Portfolio: portfolio, Period: "monthly", Made: "2026-01-01"},
		{Period: "monthly", Made: "2026-01-01"},
	}
	rows := []api.Transaction{p.buy(&portfolio, "2026-12-03")}
	checkPlanMonth(t, lines, rows, []LineMonth{{Shown: true, Done: true}, {Shown: true}})
}
