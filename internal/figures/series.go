package figures

import (
	"fmt"
	"maps"
	"slices"
	"sort"
	"time"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
)

// Ranges are the ranges a chart can be asked for: a week, one, three and six months, the year to date, a year,
// and all.
var Ranges = []string{"1W", "1M", "3M", "6M", "YTD", "1Y", "ALL"}

// maxPoints is the most dates a chart asks for.
const maxPoints = 400

// Start is the date whose end starts the range name (one of Ranges) that ends at the end of today (YYYY-MM-DD): the
// change over the range is the profit at the end of today less the profit at the end of Start. A month back from a day
// the shorter month lacks is its last day. All starts the day before first, the first date of what the chart shows,
// or today when there is none.
func Start(name, today, first string) string {
	day, _ := time.Parse(time.DateOnly, today)
	months := func(n int) time.Time {
		back := time.Date(day.Year(), day.Month()-time.Month(n), 1, 0, 0, 0, 0, time.UTC)
		last := back.AddDate(0, 1, -1).Day()
		return back.AddDate(0, 0, min(day.Day(), last)-1)
	}
	var start time.Time
	switch name {
	case "1W":
		start = day.AddDate(0, 0, -7)
	case "1M":
		start = months(1)
	case "3M":
		start = months(3)
	case "6M":
		start = months(6)
	case "YTD":
		start = time.Date(day.Year()-1, 12, 31, 0, 0, 0, 0, time.UTC)
	case "1Y":
		start = months(12)
	default: // ALL
		if first == "" || first > today {
			return today
		}
		start, _ = time.Parse(time.DateOnly, first)
		start = start.AddDate(0, 0, -1)
	}
	return start.Format(time.DateOnly)
}

// YearEnds are the dates Home's year by year is worked out at, each YYYY-MM-DD: the day before first's year, the
// end of each year up to the one before today's, then today itself; none when first is "".
func YearEnds(first, today string) []string {
	if first == "" {
		return nil
	}
	f, _ := time.Parse(time.DateOnly, first)
	t, _ := time.Parse(time.DateOnly, today)
	var out []string
	out = append(out, fmt.Sprintf("%d-12-31", f.Year()-1))
	for y := f.Year(); y <= t.Year(); y++ {
		if y == t.Year() {
			out = append(out, today)
		} else {
			out = append(out, fmt.Sprintf("%d-12-31", y))
		}
	}
	return out
}

// Dates are the dates a chart from from to to (YYYY-MM-DD, from not after to) shows: every day while they are at most
// 400, otherwise 400 evenly spaced, the first and the last included.
func Dates(from, to string) []string {
	start, _ := time.Parse(time.DateOnly, from)
	end, _ := time.Parse(time.DateOnly, to)
	days := int(end.Sub(start).Hours()/24) + 1
	n := min(days, maxPoints)
	out := make([]string, n)
	for i := range n {
		step := i
		if n > 1 && days > maxPoints {
			step = i * (days - 1) / (n - 1)
		}
		out[i] = start.AddDate(0, 0, step).Format(time.DateOnly)
	}
	return out
}

// RangeReturn is the change and the return of a range, from its first figures to its last: the change is the profit's
// change, and the return is that change over the value at the start, with the holdings that have none then at their
// cost, as the first figures' profit counts them, plus what was paid in over the range.
func RangeReturn(first, last Figures) (change, ret decimal.Decimal) {
	change = last.Profit.Sub(first.Profit)
	return change, Ratio(change, first.Value.Add(first.AtCost).Add(last.PaidIn).Sub(first.PaidIn))
}

// Parts are what a range's change is made of: the value at the end of its first day (Start, which HasStart says is
// known), what was paid in and withdrawn after it, and the value at the end of its last day. End counts the holdings
// with no value at their cost, as profit does, and the parts add up to the change exactly:
// End − Start − PaidIn + Withdrawn is RangeReturn's change, rounded to the places they are given.
type Parts struct {
	HasStart  bool
	Start     decimal.Decimal
	PaidIn    decimal.Decimal
	Withdrawn decimal.Decimal
	End       decimal.Decimal
}

// RangeParts is what the change of the range from first to last is made of, in places decimals. A scope with nothing
// at the start has no Start (HasStart false): then PaidIn carries the rounding's remainder instead, so that the parts
// still add up to the change.
func RangeParts(first, last Figures, places int32) Parts {
	change, _ := RangeReturn(first, last)
	c := change.Round(places)
	out := Parts{End: last.Value.Add(last.AtCost).Round(places),
		PaidIn: last.PaidIn.Sub(first.PaidIn).Round(places), Withdrawn: last.Withdrawn.Sub(first.Withdrawn).Round(places)}
	out.HasStart = !first.Value.IsZero() || !first.AtCost.IsZero() || !first.PaidIn.IsZero() || !first.Withdrawn.IsZero()
	if out.HasStart {
		out.Start = out.End.Sub(out.PaidIn).Add(out.Withdrawn).Sub(c)
	} else {
		out.PaidIn = out.End.Add(out.Withdrawn).Sub(c)
	}
	return out
}

// Series is the figures of the scope in, in reporting, at the end of each of dates (ascending, none after the book's
// date): one replay that pauses at each.
func (b *Book) Series(in Scope, reporting string, dates []string) []Figures {
	return b.figures(in, reporting, replayed(b.rows, dates, b.splits), nil)
}

// Breakdown is a scope's figures at the end of a date with what they add up: the cash by currency and the holdings.
type Breakdown struct {
	Date string
	Figures
	CashByCurrency []CurrencyCash // what Cash adds up, by currency code; none of a currency whose cash is zero
	// Holdings are the holdings of the scope with units then, valued then, as Book.Holdings lists them. Their
	// Holding is nil, as the replay that valued them has gone on.
	Holdings []Valued
}

// CurrencyCash is a scope's cash in one currency: Amount in Currency, and Value at the date's rate to the reporting
// currency, nil without that rate.
type CurrencyCash struct {
	Currency string
	Amount   decimal.Decimal
	Value    *decimal.Decimal
}

// BreakdownSeries is Series with what each date's figures add up (Breakdown): the figures of the scope in, in
// reporting, at the end of each of dates (ascending, none after the book's date), from the same replay that pauses at
// each.
func (b *Book) BreakdownSeries(in Scope, reporting string, dates []string) []Breakdown {
	out := make([]Breakdown, 0, len(dates))
	each := func(s State, cash map[string]decimal.Decimal, holdings []Valued) {
		d := Breakdown{Date: s.Date}
		for _, currency := range slices.Sorted(maps.Keys(cash)) {
			c := CurrencyCash{Currency: currency, Amount: cash[currency]}
			if c.Amount.IsZero() {
				continue
			}
			c.Value, _ = b.convert(c.Amount, currency, reporting, s.Date)
			d.CashByCurrency = append(d.CashByCurrency, c)
		}
		for _, v := range holdings {
			if v.Quantity.IsPositive() {
				v.Holding = nil
				d.Holdings = append(d.Holdings, v)
			}
		}
		out = append(out, d)
	}
	for n, f := range b.figures(in, reporting, replayed(b.rows, dates, b.splits), each) {
		out[n].Figures = f
	}
	return out
}

// HoldingSeries is the figures of the holding of the instrument id in the scope in, in reporting, at the end of each of
// dates (ascending, none after the book's date), as its chart draws them: one replay that pauses at each, as Series.
// They are the figures of a scope that held only it and no cash, its units bought and sold from outside: its
// value; the cost of every lot it opened as paid in, and what its sales and income brought as withdrawn, so that its
// profit is its gain, realised gain and income; but income it put back into itself, the part of a buy from cash its
// income in cash that day paid (Amounts.Reinvested), is neither, as it is no new money. On a date it has no
// value, it is counted at its cost, and on one its rows lack a rate, left out whole, as Figures counts it.
func (b *Book) HoldingSeries(in Scope, id uuid.UUID, reporting string, dates []string) []Figures {
	n := slices.IndexFunc(b.instruments, func(i api.Instrument) bool { return i.ID == id })
	out := make([]Figures, 0, len(dates))
	for s := range replayed(b.rows, dates, b.splits) {
		f := Figures{Value: decimal.Zero, Cash: decimal.Zero, PaidIn: decimal.Zero, Withdrawn: decimal.Zero, Cost: decimal.Zero,
			AtCost: decimal.Zero}
		if h := s.Holdings(in)[id]; h != nil && n >= 0 {
			v := b.valueHolding(s, b.instruments[n], h, reporting)
			f.Missing = v.Missing
			if v.Unvalued != "" && v.Quantity.IsPositive() {
				f.Unvalued = []uuid.UUID{id}
			}
			if v.Unconverted != nil && v.Quantity.IsPositive() {
				f.LeftOut = []LeftOut{{id, *v.Unconverted}}
			}
			if a := v.Reporting; a != nil {
				f.Cost, f.PaidIn = a.Cost, a.Cost.Add(a.Closed).Sub(a.Reinvested)
				f.Withdrawn = a.RealisedGain.Add(a.Closed).Add(a.Income).Sub(a.Reinvested)
				if a.Value != nil {
					f.Value = *a.Value
				} else {
					f.AtCost = a.Cost
				}
			}
		}
		f.settle()
		out = append(out, f)
	}
	return out
}

// First is the date of the scope in's first row, "" when it has none.
func (b *Book) First(in Scope) string {
	if i := slices.IndexFunc(b.rows, func(t api.Transaction) bool { return in(place(t)) }); i >= 0 {
		return b.rows[i].Date
	}
	return ""
}

// Quotes are the stored quotes of the instrument id up to the book's date, ascending, each on the scale of the book's
// date; none unless the book's ledger has a row of it with a unit price.
func (b *Book) Quotes(id uuid.UUID) []Quote {
	q := b.quotes[id]
	q = q[:sort.Search(len(q), func(i int) bool { return q[i].Date > b.Date })]
	h := b.splits[id]
	if len(h.Splits) == 0 {
		return q
	}
	out := make([]Quote, len(q))
	for i, quote := range q {
		out[i] = Quote{quote.Date, h.Price(quote.Price, quote.Date, b.Date)}
	}
	return out
}
