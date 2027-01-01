package sdk

import "github.com/shopspring/decimal"

// AsTraded returns the quotes as traded: a new slice in the same order, the input untouched. Each price is multiplied
// by New/Old of every split whose Date is after the quote's Date, all News first and then one DivRound by the product
// of the Olds to 16 decimals; a split with New or Old not positive is skipped. A quote with no split after it keeps its
// price bit for bit.
func AsTraded(quotes []Quote, splits []Split) []Quote {
	out := make([]Quote, len(quotes))
	for i, q := range quotes {
		news := decimal.NewFromInt(1)
		olds := decimal.NewFromInt(1)
		found := false
		for _, s := range splits {
			if !s.New.IsPositive() || !s.Old.IsPositive() || s.Date <= q.Date {
				continue
			}
			news = news.Mul(s.New)
			olds = olds.Mul(s.Old)
			found = true
		}
		if found {
			q.Price = q.Price.Mul(news).DivRound(olds, 16)
		}
		out[i] = q
	}
	return out
}

// SplitFactor turns one number a service gives for a split, such as "10.0000" or "0.3333", into the whole numbers New
// and Old: those from 1 to 20 whose quotient, rounded half away from zero to 4 decimals, equals factor rounded to 4
// decimals, with the smallest Old and then the smallest New; otherwise factor and 1. A factor not positive gives 0, 0.
func SplitFactor(factor decimal.Decimal) (new, old decimal.Decimal) {
	if !factor.IsPositive() {
		return decimal.Zero, decimal.Zero
	}
	target := factor.Round(4)
	for o := int64(1); o <= 20; o++ {
		for n := int64(1); n <= 20; n++ {
			if decimal.NewFromInt(n).DivRound(decimal.NewFromInt(o), 4).Equal(target) {
				return decimal.NewFromInt(n), decimal.NewFromInt(o)
			}
		}
	}
	return factor, decimal.NewFromInt(1)
}
