package screens

import (
	"slices"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/figures"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/sdk"
)

// HoldingListInput is what HoldingList is built from: the scope's holdings valued in currency, the scope it is of,
// what the screen says about the user's data, and the asset classes a holding counts in.
type HoldingListInput struct {
	Base
	Currency  string
	Holdings  []figures.Valued
	Scope     ledger.Scope
	ClassesOf func(figures.Valued) []string
}

// HoldingList answers the Holdings screen: every holding of a scope with units, in currency, as the Account screen
// shows it; the ids ordered by value and by gain, the highest first; the ids of each asset class held; and whether a
// rate was missing.
func HoldingList(in HoldingListInput) (api.HoldingListScreen, bool) {
	s := &screen{f: in.Format, n: in.Names, reasons: in.Unvalued}
	var name *string
	switch {
	case in.Scope.AccountID != nil:
		name = new(in.Names.Name[*in.Scope.AccountID])
	case in.Scope.PortfolioID != nil:
		name = new(in.Names.Name[*in.Scope.PortfolioID])
	case in.Scope.BrokerageID != nil:
		name = new(in.Names.Name[*in.Scope.BrokerageID])
	}
	out := api.HoldingListScreen{Holdings: s.holdingRows(in.Holdings, in.Currency), ScopeName: name,
		ByValue: []uuid.UUID{}, ByGain: []uuid.UUID{}, AssetClasses: []api.AssetClassHoldings{}, Incomplete: s.close()}
	type ordered struct {
		id     uuid.UUID
		amount decimal.Decimal
	}
	var byValue, byGain []ordered
	classes := map[string][]uuid.UUID{}
	for _, v := range in.Holdings {
		if !v.Quantity.IsPositive() { // not a row, so not in any of the three
			continue
		}
		if a, cur := amountsIn(v, in.Currency); a != nil && cur == in.Currency {
			if a.Value != nil {
				byValue = append(byValue, ordered{v.Instrument.ID, *a.Value})
			}
			if a.Gain != nil {
				byGain = append(byGain, ordered{v.Instrument.ID, *a.Gain})
			}
		}
		for _, class := range in.ClassesOf(v) {
			classes[class] = append(classes[class], v.Instrument.ID)
		}
	}
	ids := func(rows []ordered) []uuid.UUID {
		slices.SortStableFunc(rows, func(a, b ordered) int { return b.amount.Cmp(a.amount) }) // a tie keeps the rows' order
		out := make([]uuid.UUID, len(rows))
		for i, r := range rows {
			out[i] = r.id
		}
		return out
	}
	out.ByValue, out.ByGain = ids(byValue), ids(byGain)
	for _, class := range sdk.AssetClasses {
		if ids, ok := classes[class]; ok {
			out.AssetClasses = append(out.AssetClasses, api.AssetClassHoldings{Class: class, IDs: ids})
		}
	}
	return out, s.missingRate()
}
