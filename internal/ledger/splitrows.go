package ledger

import (
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/splits"
)

// SplitRows returns, by instrument, the rows of ts that move units, in the order given, with Change signed by
// QuantityChange, Price the row's, and Transfer set for a transfer of units.
func SplitRows(ts []api.Transaction) map[uuid.UUID][]splits.Row {
	out := map[uuid.UUID][]splits.Row{}
	for _, t := range ts {
		if t.InstrumentID == nil || (t.Type != Buy && t.Type != Sell && t.Type != TransferIn && t.Type != TransferOut) {
			continue
		}
		change := decimal.Zero
		if t.Quantity != nil {
			change = QuantityChange(t.Type, *t.Quantity)
		}
		portfolio := uuid.UUID{}
		if t.PortfolioID != nil {
			portfolio = *t.PortfolioID
		}
		out[*t.InstrumentID] = append(out[*t.InstrumentID], splits.Row{
			ID:        t.ID,
			Account:   t.AccountID,
			Portfolio: portfolio,
			Date:      t.Date,
			Change:    change,
			Price:     t.Price,
			Transfer:  t.Type == TransferIn || t.Type == TransferOut,
		})
	}
	return out
}
