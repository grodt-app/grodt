// Package splits holds the stock splits of an instrument, how each stands for an owner, and the price scale it gives.
package splits

import (
	"math/big"
	"uuid"

	"github.com/shopspring/decimal"
)

// Split is a stock split of an instrument: each Old units became New units (10:1 is New 10, Old 1). ReportedNew,
// ReportedOld and ReportedDate are what a provider reported, nil for one a user added; Source is UserSource or the
// provider's id.
type Split struct {
	ID, InstrumentID         uuid.UUID
	Date                     string
	New, Old                 int64
	ReportedNew, ReportedOld *int64
	ReportedDate             *string
	Source, Status           string
}

// The statuses of a split.
const (
	Applied   = "applied"
	Asking    = "asking"
	Unchanged = "unchanged"
)

// UserSource is the source of a split a user added.
const UserSource = "user"

// Reported is a split as a provider reported it.
type Reported struct {
	Date     string
	New, Old decimal.Decimal
}

// Ratio returns the ratio new:old as whole numbers in lowest terms, and whether it is one: both are positive, they
// differ, and neither reduced side is over 1000000000.
func Ratio(new, old decimal.Decimal) (n, o int64, ok bool) {
	if !new.IsPositive() || !old.IsPositive() || new.Equal(old) {
		return 0, 0, false
	}
	nc, oc := new.Coefficient(), old.Coefficient()
	ne, oe := int64(new.Exponent()), int64(old.Exponent())
	minExp := ne
	if oe < minExp {
		minExp = oe
	}
	ten := big.NewInt(10)
	if ne > minExp {
		var scale big.Int
		scale.Exp(ten, big.NewInt(ne-minExp), nil)
		nc.Mul(nc, &scale)
	}
	if oe > minExp {
		var scale big.Int
		scale.Exp(ten, big.NewInt(oe-minExp), nil)
		oc.Mul(oc, &scale)
	}
	var g big.Int
	g.GCD(nil, nil, nc, oc)
	nc.Div(nc, &g)
	oc.Div(oc, &g)
	limit := big.NewInt(1000000000)
	if nc.Cmp(limit) > 0 || oc.Cmp(limit) > 0 {
		return 0, 0, false
	}
	return nc.Int64(), oc.Int64(), true
}

// Clear says whether a reduced split ratio n:o is clear: the sides differ, and one is 1 or both are at most 5.
func Clear(n, o int64) bool {
	if n <= 0 || o <= 0 || n == o {
		return false
	}
	return n == 1 || o == 1 || (n <= 5 && o <= 5)
}

// Units returns q units after the split, q times New over Old, rounded to 8 decimals.
func (s Split) Units(q decimal.Decimal) decimal.Decimal {
	return q.Mul(decimal.NewFromInt(s.New)).DivRound(decimal.NewFromInt(s.Old), 8)
}
