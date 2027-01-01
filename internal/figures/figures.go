package figures

import (
	"iter"
	"maps"
	"slices"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/fx"
	"github.com/grodt-app/grodt/internal/ledger"
)

// Figures are a scope's figures on a date in one reporting currency, exact.
//
// A holding with no value (Valuation.Unvalued) is left out of Value, as its value is unknown, and counted in Profit at
// its cost, as neither gained nor lost: AtCost holds the cost of such holdings, and Profit is value + at cost +
// withdrawn − paid in. Paid in and withdrawn are facts of the ledger and stay whole, so that Return is still profit ÷
// paid in. Counting it at 0 would show its whole cost as a loss; leaving its cost out of paid in instead would make
// the return's base zero or less when it was bought with gains.
//
// A holding whose value has no rate to the reporting currency on the date is counted so too, at its cost in it, from
// its lots' opening dates' rates. One whose cost cannot be converted either, as a rate of one of its rows'
// days is missing, has nothing known to count it at: it is left out whole, and LeftOut names it.
type Figures struct {
	Value     decimal.Decimal // holdings value + cash, at the date's rate; without the holdings that have no value
	Cash      decimal.Decimal // at the date's rate
	PaidIn    decimal.Decimal // each row at its own date's rate
	Withdrawn decimal.Decimal // each row at its own date's rate
	Profit    decimal.Decimal // value + at cost + withdrawn − paid in
	Return    decimal.Decimal // profit ÷ paid in, 0 when paid in is 0; exact to 16 decimals
	Cost      decimal.Decimal // of the open lots, each at its opening date's rate
	// AtCost is the cost of the holdings with no value, or none in the reporting currency, which Value leaves out and
	// Profit counts.
	AtCost decimal.Decimal
	// What the figures leave out, so that they are partial: each pair once with the first date a rate was missing
	// for, the instruments with units but no value: no price, or no value from their kind's plugin (Book.Unvalued
	// says why), and the holdings with units left out whole.
	Missing  []fx.Missing
	Unvalued []uuid.UUID
	LeftOut  []LeftOut
}

// LeftOut is a holding with units that a scope's figures leave out whole, value and cost, as its rows' amounts lack a
// rate to the reporting currency: Missing is the earliest they lack.
type LeftOut struct {
	Instrument uuid.UUID
	Missing    fx.Missing
}

// Partial says whether the figures leave something out.
func (f Figures) Partial() bool {
	return len(f.Missing) > 0 || len(f.Unvalued) > 0 || len(f.LeftOut) > 0
}

// Ratio is a ÷ b to 16 decimals, 0 when b is 0.
func Ratio(a, b decimal.Decimal) decimal.Decimal {
	if b.IsZero() {
		return decimal.Zero
	}
	return a.DivRound(b, 16)
}

// settle sets Profit and Return from the figures' money:
// profit is value + at cost + withdrawn − paid in, and return is profit ÷ paid in.
func (f *Figures) settle() {
	f.Profit = f.Value.Add(f.AtCost).Add(f.Withdrawn).Sub(f.PaidIn)
	f.Return = Ratio(f.Profit, f.PaidIn)
}

// Figures computes the figures of the scope in, in reporting. Money comes in with deposits, external buys and
// transfers in from a place outside the scope (paid in), and goes out with withdrawals, external sells, external
// income and transfers out to such a place (withdrawn), each at its own date's rate. A transfer whose other row is
// gone (its account was deleted) came from or went to outside. An amount whose rate is missing is left out, and
// named in Missing.
func (b *Book) Figures(in Scope, reporting string) Figures {
	return b.figures(in, reporting, slices.Values([]State{b.state}), nil)[0]
}

// figures computes the figures of the scope in, in reporting, at the end of each state's date, as Figures does: one
// pass over the rows, the states ascending. It is done with each state before it asks for the next, so that they can
// be one replay's as it goes (replayed). each, when not nil, is given what each state's figures add up, before the
// next state: the cash by currency, in its own, and the holdings, valued.
func (b *Book) figures(in Scope, reporting string, states iter.Seq[State],
	each func(s State, cash map[string]decimal.Decimal, holdings []Valued)) []Figures {
	var out []Figures
	paidIn, withdrawn := decimal.Zero, decimal.Zero
	var flowMissing []fx.Missing         // the rates the flows so far lacked, each pair once
	cash := map[string]decimal.Decimal{} // by currency
	conv := func(m api.Money, on string, list *[]fx.Missing) decimal.Decimal {
		x, gap, err := convertAt(b.rate, m.Amount, m.Currency, reporting, on)
		switch {
		case gap != nil:
			*list = fx.AddOnce(*list, *gap)
		case err == nil:
			return *x
		}
		return decimal.Zero // without a rate: left out
	}
	i := 0
	for s := range states {
		for ; i < len(b.rows) && b.rows[i].Date <= s.Date; i++ {
			t := b.rows[i]
			if !in(place(t)) {
				continue
			}
			if change, moves := ledger.CashChange(t); moves {
				cash[t.Amount.Currency] = cash[t.Amount.Currency].Add(change)
			}
			switch countedAs(t, in) {
			case countedPaidIn:
				paidIn = paidIn.Add(conv(t.Amount, t.Date, &flowMissing))
			case countedWithdrawn:
				withdrawn = withdrawn.Add(conv(t.Amount, t.Date, &flowMissing))
			}
		}
		f := Figures{Value: decimal.Zero, Cash: decimal.Zero, PaidIn: paidIn, Withdrawn: withdrawn, Cost: decimal.Zero,
			AtCost: decimal.Zero, Missing: slices.Clone(flowMissing)}
		for _, currency := range slices.Sorted(maps.Keys(cash)) {
			f.Cash = f.Cash.Add(conv(api.Money{Amount: cash[currency], Currency: currency}, s.Date, &f.Missing))
		}
		f.Value = f.Cash
		holdings := b.holdings(s, in, reporting)
		for _, v := range holdings {
			for _, m := range v.Missing {
				f.Missing = fx.AddOnce(f.Missing, m)
			}
			if v.Unvalued != "" && v.Quantity.IsPositive() {
				f.Unvalued = append(f.Unvalued, v.Instrument.ID)
			}
			if v.Unconverted != nil && v.Quantity.IsPositive() {
				f.LeftOut = append(f.LeftOut, LeftOut{v.Instrument.ID, *v.Unconverted})
			}
			if a := v.Reporting; a != nil {
				f.Cost = f.Cost.Add(a.Cost)
				if a.Value != nil {
					f.Value = f.Value.Add(*a.Value)
				} else {
					f.AtCost = f.AtCost.Add(a.Cost)
				}
			}
		}
		f.settle()
		out = append(out, f)
		if each != nil {
			each(s, cash, holdings)
		}
	}
	return out
}

// counted is what a scope's figures count a row's money as: paid in, withdrawn, or neither.
type counted int

const (
	notCounted counted = iota
	countedPaidIn
	countedWithdrawn
)

// countedAs is what Figures counts the row t of the scope in as: the one definition of what is paid in and withdrawn.
// Paid in are deposits, buys paid from outside (external) and transfers in from a place outside the scope; withdrawn
// are withdrawals, sales and income paid out (external) and transfers out to such a place. A transfer whose other row
// is gone (its account was deleted) came from or went to outside.
func countedAs(t api.Transaction, in Scope) counted {
	outside := t.Counterpart == nil || !in(Key{Account: t.Counterpart.AccountID, Portfolio: valueOrZero(t.Counterpart.PortfolioID)})
	switch {
	case t.Type == ledger.Deposit, t.Type == ledger.Buy && t.Settlement == ledger.SettlementExternal,
		t.Type == ledger.TransferIn && outside:
		return countedPaidIn
	case t.Type == ledger.Withdrawal, (t.Type == ledger.Sell || t.Type == ledger.Income) && t.Settlement == ledger.SettlementExternal,
		t.Type == ledger.TransferOut && outside:
		return countedWithdrawn
	}
	return notCounted
}

// valueOrZero is *id, or the zero UUID for nil: no portfolio.
func valueOrZero(id *uuid.UUID) uuid.UUID {
	if id == nil {
		return uuid.UUID{}
	}
	return *id
}
