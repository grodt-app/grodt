package figures

import (
	"bytes"
	"cmp"
	"errors"
	"slices"
	"sort"
	"time"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/fx"
	"github.com/grodt-app/grodt/internal/splits"
)

// Holding is an instrument within a scope: its positions there.
type Holding struct {
	InstrumentID uuid.UUID
	Positions    []*Position
}

// Holdings groups the positions of s whose place (account and portfolio) in picks, by instrument.
func (s State) Holdings(in func(Key) bool) map[uuid.UUID]*Holding {
	out := map[uuid.UUID]*Holding{}
	for k, p := range s.Positions {
		if !in(Key{Account: k.Account, Portfolio: k.Portfolio}) {
			continue
		}
		h := out[k.Instrument]
		if h == nil {
			h = &Holding{InstrumentID: k.Instrument}
			out[k.Instrument] = h
		}
		h.Positions = append(h.Positions, p)
	}
	return out
}

// PlacedLot is an open lot of a holding, with the position it is in.
type PlacedLot struct {
	Key
	Lot
}

// Lots returns h's open lots, the oldest first: by opening date, then by the row that opened them, then by account
// and portfolio, so that two parts of one lot keep one order.
func (h *Holding) Lots() []PlacedLot {
	var out []PlacedLot
	for _, p := range h.Positions {
		for _, lot := range p.Lots {
			out = append(out, PlacedLot{p.Key, lot})
		}
	}
	slices.SortFunc(out, func(a, b PlacedLot) int {
		return cmp.Or(cmp.Compare(a.Opened, b.Opened), cmp.Compare(a.seq, b.seq),
			bytes.Compare(a.Account[:], b.Account[:]), bytes.Compare(a.Portfolio[:], b.Portfolio[:]))
	})
	return out
}

// Quantity is the units h holds.
func (h *Holding) Quantity() decimal.Decimal {
	q := decimal.Zero
	for _, p := range h.Positions {
		q = q.Add(p.Quantity())
	}
	return q
}

// Quote is a stored price of one unit on Date.
type Quote struct {
	Date  string
	Price decimal.Decimal
}

// Price is the unit price a holding is valued at: from a quote, or, with none, the holding's instrument's latest
// trade (Source "trade").
type Price struct {
	Date   string
	Price  decimal.Decimal
	Source string // "quote" or "trade"
}

// Amounts are a holding's money figures in one currency, exact. Value, Gain and Return are nil when the holding has
// no value (Valuation.Unvalued), or its value has no rate to the Amounts' currency on the valuation date: they are
// unknown, not 0. The rest are facts of the ledger, known all the same.
type Amounts struct {
	Value        *decimal.Decimal // quantity × price, at the valuation date's rate
	Cost         decimal.Decimal  // the cost of the open parts of its lots, each at its opening date's rate
	Gain         *decimal.Decimal // value − cost
	RealisedGain decimal.Decimal  // proceeds − cost of the lots closed, each at its own date's rate
	Closed       decimal.Decimal  // the cost of the lots sales closed, each at its own date's rate
	Income       decimal.Decimal  // each income row at its date's rate
	AvgPrice     *decimal.Decimal // cost ÷ quantity, nil with no units
	// Reinvested is the part of the cost of every lot ever opened (the open ones and those sales closed) that the
	// holding's own income paid, each at its date's rate: of each buy from cash on the day of income in cash from the
	// instrument in the same account and portfolio, up to that income. It is in Cost or Closed, and in
	// Income.
	Reinvested decimal.Decimal
	// Return is the total gain (gain + realised gain + income) ÷ the cost of every lot ever opened (the open ones and
	// those sales closed) less Reinvested, 0 when that is 0; exact to 16 decimals.
	Return *decimal.Decimal
}

// Valuation is a holding valued on a date.
type Valuation struct {
	Quantity decimal.Decimal
	Price    *Price // nil when the instrument has neither a quote nor a trade by the date
	// Stale says that Price is more than five days older than the valuation date.
	Stale bool
	// Native is in the instrument's currency, Reporting in the reporting currency. Without the valuation date's rate,
	// one's value, gain and return are nil, unknown, as with no value. Without the rate of the day of one of the
	// holding's rows (a lot's opening, a sale, an income), it is nil, and for Reporting, Unconverted is the earliest
	// such rate. Missing names each pair a rate was missing for once, with the first date it was missing for.
	Native, Reporting *Amounts
	Unconverted       *fx.Missing
	Missing           []fx.Missing
	// Plugin is the plugin that values a holding of a plugin-valued kind, "" for any other; Price is then nil.
	Plugin string
	// Unvalued says why the holding has no value on the date, "" when it has one: "no price", or for a plugin-valued
	// kind why its plugin gave none. Its value, gain and return are then unknown: nil in Native and Reporting.
	Unvalued string
}

// staleAfter is how old a price may be before it is marked stale.
const staleAfter = 5 * 24 * time.Hour

// sums are what Value has added up of a position in one currency: the cost of its first n changes (of its open lots,
// so far), the realised gain, the cost of the lots sales closed and the income of its first flows and incomes, and of
// its first reinvestments, those its own income paid.
type sums struct {
	cost, realised, closed, income, reinvested decimal.Decimal
	changes, flows, incomes, reinvestments     int
}

type sumsKey struct {
	p  *Position
	to string
}

// Value values h on date, the date of the state it came from, in currency (its instrument's) and in reporting.
// quotes are its instrument's, ascending; trade is its instrument's latest trade by date, if any; history is its
// instrument's splits, whose scale the price is put on for date; rate is fx.Rates.Rate, or Book.rate, which holds what it
// found. memo, when not nil, holds the sums of each position valued before, so that a chart, whose dates value the
// positions of one replay as it goes, adds on each date only what changed since the last; without a rate the sums are
// left out and every open lot is added up again, so that what is missing is named as for one date.
//
// This is how the core's kind, equity, is valued, and any kind that belongs to no plugin: quantity × the
// latest quote, else the latest trade's price. A plugin-valued kind is valued by valueBy.
func (h *Holding) Value(date, currency, reporting string, quotes []Quote, trade *Trade, history splits.History,
	rate func(from, to, on string) (decimal.Decimal, string, error), memo map[sumsKey]sums) Valuation {
	v := Valuation{Quantity: h.Quantity(), Unvalued: "no price"}
	if i := sort.Search(len(quotes), func(i int) bool { return quotes[i].Date > date }) - 1; i >= 0 {
		v.Price = &Price{quotes[i].Date, history.Price(quotes[i].Price, quotes[i].Date, date), "quote"}
	} else if trade != nil {
		v.Price = &Price{trade.Date, history.TradePrice(trade.Price, trade.Date, date), "trade"}
	}
	var value *decimal.Decimal
	if v.Price != nil {
		v.Unvalued = ""
		value = new(v.Quantity.Mul(v.Price.Price))
		day, _ := time.Parse(time.DateOnly, date)
		priced, _ := time.Parse(time.DateOnly, v.Price.Date)
		v.Stale = day.Sub(priced) > staleAfter
	}
	h.amounts(&v, value, date, currency, reporting, rate, memo)
	return v
}

// valueBy values h on date as Value does, for a kind its plugin values: at the sum of the value of each of its
// positions with units, which value gives, or why it has none. A holding one of whose positions has none has no value
// at all, as Value's without a price: Unvalued says why.
func (h *Holding) valueBy(date, currency, reporting string, value func(*Position) (decimal.Decimal, string),
	rate func(from, to, on string) (decimal.Decimal, string, error), memo map[sumsKey]sums) Valuation {
	v := Valuation{Quantity: h.Quantity()}
	sum := decimal.Zero
	for _, p := range h.Positions {
		if !p.Quantity().IsPositive() {
			continue
		}
		x, why := value(p)
		if why != "" && v.Unvalued == "" {
			v.Unvalued = why
		}
		sum = sum.Add(x)
	}
	var valued *decimal.Decimal
	if v.Unvalued == "" {
		valued = &sum
	}
	h.amounts(&v, valued, date, currency, reporting, rate, memo)
	return v
}

// amounts sets v's amounts, Native in currency and Reporting in reporting, its value being value in currency on date,
// as Value says; nil when it has none, so that its value, gain and return are unknown and need no rate.
//
// The value needs the rate of date; the rest, the rates of the days of the holding's rows: each lot's opening, each
// sale and each income. Without the first, the amounts are known but for the value, gain and return, which are
// unknown, as for a holding with no value. Without one of the others, they are nil, and for reporting,
// Unconverted is the earliest such rate.
func (h *Holding) amounts(v *Valuation, value *decimal.Decimal, date, currency, reporting string,
	rate func(from, to, on string) (decimal.Decimal, string, error), memo map[sumsKey]sums) {
	in := func(to string, memo map[sumsKey]sums) (*Amounts, *fx.Missing) {
		// try converts amount from from to to at on's rate; without the rate, it names the pair in v.Missing, once.
		try := func(amount decimal.Decimal, from, on string) (decimal.Decimal, error) {
			x, m, err := convertAt(rate, amount, from, to, on)
			if m != nil {
				v.Missing = fx.AddOnce(v.Missing, *m)
				return decimal.Zero, *m
			}
			if err != nil {
				return decimal.Zero, err
			}
			return *x, nil
		}
		ok := true          // every amount of the rows converted
		var gap *fx.Missing // the earliest rate one of them lacked
		conv := func(amount decimal.Decimal, from, on string) decimal.Decimal {
			x, err := try(amount, from, on)
			if err != nil {
				ok = false
				var m fx.Missing
				if errors.As(err, &m) && (gap == nil || m.Date < gap.Date) {
					gap = &m
				}
			}
			return x
		}
		a := &Amounts{Cost: decimal.Zero, RealisedGain: decimal.Zero, Closed: decimal.Zero, Income: decimal.Zero,
			Reinvested: decimal.Zero}
		held := make(map[Key]bool, len(h.Positions))
		for _, p := range h.Positions {
			held[p.Key] = true
		}
		if value != nil {
			if x, err := try(*value, currency, date); err == nil {
				a.Value = &x
			}
		}
		for _, p := range h.Positions {
			s, lots := sums{}, p.Lots
			if memo != nil {
				s = memo[sumsKey{p, to}]
				lots = p.changes[s.changes:]
			}
			for _, lot := range lots {
				s.cost = s.cost.Add(conv(lot.Cost, currency, lot.Opened))
			}
			for _, f := range p.Realised[s.flows:] {
				x := conv(f.Amount.Amount, f.Amount.Currency, f.Date)
				s.realised = s.realised.Add(x)
				if f.Amount.Amount.IsNegative() { // a closed lot's cost; a sale's proceeds are never below zero
					s.closed = s.closed.Sub(x)
				}
			}
			for _, f := range p.Income[s.incomes:] {
				s.income = s.income.Add(conv(f.Amount.Amount, f.Amount.Currency, f.Date))
			}
			for _, r := range p.reinvested[s.reinvestments:] {
				if r.paidBy == p.Key {
					s.reinvested = s.reinvested.Add(conv(r.amount, currency, r.date))
				}
			}
			if memo != nil && ok {
				s.changes, s.flows, s.incomes, s.reinvestments = len(p.changes), len(p.Realised), len(p.Income), len(p.reinvested)
				memo[sumsKey{p, to}] = s
			}
			a.Cost, a.RealisedGain, a.Income = a.Cost.Add(s.cost), a.RealisedGain.Add(s.realised), a.Income.Add(s.income)
			a.Closed, a.Reinvested = a.Closed.Add(s.closed), a.Reinvested.Add(s.reinvested)
			// Parts of lots a transfer moved that another position's income paid count only when the holding has that
			// position too, its income with them; so they depend on the holding, and are not kept.
			for _, r := range p.reinvested {
				if r.paidBy != p.Key && held[r.paidBy] {
					a.Reinvested = a.Reinvested.Add(conv(r.amount, currency, r.date))
				}
			}
		}
		if !ok {
			return nil, gap
		}
		if a.Value != nil {
			a.Gain = new(a.Value.Sub(a.Cost))
			a.Return = new(Ratio(a.Gain.Add(a.RealisedGain).Add(a.Income), a.Cost.Add(a.Closed).Sub(a.Reinvested)))
		}
		if v.Quantity.IsPositive() {
			a.AvgPrice = new(a.Cost.DivRound(v.Quantity, 16))
		}
		return a, nil
	}
	valued := func(to string) (*Amounts, *fx.Missing) {
		if memo != nil {
			n := len(v.Missing)
			if a, _ := in(to, memo); a != nil {
				return a, nil
			}
			v.Missing = v.Missing[:n]
		}
		return in(to, nil)
	}
	v.Native, _ = valued(currency)
	v.Reporting, v.Unconverted = valued(reporting)
}
