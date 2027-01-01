package figures

import (
	"errors"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/fx"
)

// MoneyRow is a row of a scope that its figures count as paid in (PaidIn) or withdrawn (not PaidIn), with its amount
// in a reporting currency: Value, at the rate of its date, nil without it, and Missing then the rate it lacks.
//
// A transfer of units also has what it moved: Instrument, as the owner sees it; Moved, the lots it moved, each with
// its cost in the instrument's currency, Cost their sum; and CostValue, that cost in the reporting currency, each lot
// at the rate of its opening date as a holding's cost is, nil when one of them lacks it, and CostMissing then the
// earliest it lacks.
type MoneyRow struct {
	api.Transaction
	PaidIn  bool
	Value   *decimal.Decimal
	Missing *fx.Missing

	Instrument  *api.Instrument
	Moved       []Lot
	Cost        decimal.Decimal
	CostValue   *decimal.Decimal
	CostMissing *fx.Missing
}

// MoneyRows are the rows of the scope in dated from from to to (YYYY-MM-DD, both included; none after the book's
// date) that Figures counts as paid in or withdrawn, in the order they are replayed, each converted to reporting as
// Figures converts it: so the Values of those up to the book's date add up to its PaidIn and Withdrawn.
func (b *Book) MoneyRows(in Scope, reporting, from, to string) []MoneyRow {
	out := []MoneyRow{}
	for _, t := range b.rows {
		if t.Date < from || t.Date > to || !in(place(t)) {
			continue
		}
		c := countedAs(t, in)
		if c == notCounted {
			continue
		}
		r := MoneyRow{Transaction: t, PaidIn: c == countedPaidIn}
		r.Value, r.Missing = b.convert(t.Amount.Amount, t.Amount.Currency, reporting, t.Date)
		if moved, ok := b.state.Moved[t.ID]; ok && t.InstrumentID != nil {
			for _, i := range b.instruments {
				if i.ID == *t.InstrumentID {
					r.Instrument = &i
					break
				}
			}
			r.Moved, r.Cost = moved, decimal.Zero
			costValue := decimal.Zero
			converted := true
			for _, lot := range moved {
				r.Cost = r.Cost.Add(lot.Cost)
				currency := t.Amount.Currency // the instrument's, as a transfer of units carries its amount in it
				if r.Instrument != nil {
					currency = r.Instrument.Currency
				}
				v, m := b.convert(lot.Cost, currency, reporting, lot.Opened)
				if v == nil {
					converted = false
					if m != nil && (r.CostMissing == nil || m.Date < r.CostMissing.Date) {
						r.CostMissing = m
					}
					continue
				}
				costValue = costValue.Add(*v)
			}
			if converted {
				r.CostValue = &costValue
			}
		}
		out = append(out, r)
	}
	return out
}

// convert is amount in currency in reporting at the rate of on, nil without it, and then the rate it lacks.
func (b *Book) convert(amount decimal.Decimal, currency, reporting, on string) (*decimal.Decimal, *fx.Missing) {
	v, m, err := convertAt(b.rate, amount, currency, reporting, on)
	if err != nil {
		return nil, &fx.Missing{From: currency, To: reporting, Date: on}
	}
	return v, m
}

// convertAt is amount in from in to at the rate of on, nil without it, and then the rate it lacks; and an error when
// the rate's lookup failed for another reason.
func convertAt(rate func(from, to, on string) (decimal.Decimal, string, error),
	amount decimal.Decimal, from, to, on string) (*decimal.Decimal, *fx.Missing, error) {
	if from == to {
		return &amount, nil, nil
	}
	r, _, err := rate(from, to, on)
	if err != nil {
		var m fx.Missing
		if errors.As(err, &m) {
			return nil, &m, nil
		}
		return nil, nil, err
	}
	return new(amount.Mul(r)), nil, nil
}
