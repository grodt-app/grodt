package splits

import "github.com/shopspring/decimal"

// scaler multiplies a price by a product of ratios, rounding once to 16 decimals, and leaves it unchanged when nothing
// applies.
type scaler struct {
	num, den decimal.Decimal
	changed  bool
}

func newScaler() scaler {
	return scaler{num: decimal.NewFromInt(1), den: decimal.NewFromInt(1)}
}

// times multiplies the product by num over den.
func (s *scaler) times(num, den int64) {
	s.num = s.num.Mul(decimal.NewFromInt(num))
	s.den = s.den.Mul(decimal.NewFromInt(den))
	s.changed = true
}

func (s scaler) apply(price decimal.Decimal) decimal.Decimal {
	if !s.changed {
		return price
	}
	return price.Mul(s.num).DivRound(s.den, 16)
}

// Price is the price of day priced on the scale of the owner's units on day on. For each applied split on day s:
// Counts or Added multiply by Old/New when priced < s <= on; Adjusted by Old/New when priced < s; Conflict by New/Old
// when priced >= s. It multiplies first and rounds once to 16 decimals, and is unchanged when none applies.
func Price(price decimal.Decimal, priced, on string, splits []Split, d Decision) decimal.Decimal {
	f := newScaler()
	for _, s := range splits {
		st, ok := d.Standing[s.ID]
		if !ok {
			continue
		}
		switch st {
		case Counts, Added:
			if priced < s.Date && s.Date <= on {
				f.times(s.Old, s.New)
			}
		case Adjusted:
			if priced < s.Date {
				f.times(s.Old, s.New)
			}
		case Conflict:
			if priced >= s.Date {
				f.times(s.New, s.Old)
			}
		}
	}
	return f.apply(price)
}

// TradePrice is the price of the owner's own trade on traded, on the scale of its units on on: only Counts and Added
// splits apply, as Price applies them.
func TradePrice(price decimal.Decimal, traded, on string, splits []Split, d Decision) decimal.Decimal {
	f := newScaler()
	for _, s := range splits {
		st, ok := d.Standing[s.ID]
		if !ok || (st != Counts && st != Added) {
			continue
		}
		if traded < s.Date && s.Date <= on {
			f.times(s.Old, s.New)
		}
	}
	return f.apply(price)
}
