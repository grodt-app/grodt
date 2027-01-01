package screens

import (
	"fmt"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/figures"
	"github.com/grodt-app/grodt/internal/splits"
)

// splitRows are the instrument's splits the owner held at the end of the day before, wherever they hold it, newest
// first, formatted on its screen: their checks, effects and trades. Never nil.
func (s *screen) splitRows(h splits.History, rows []splits.Row, currency string) []api.SplitRow {
	out := []api.SplitRow{}
	rowByID := make(map[uuid.UUID]splits.Row, len(rows))
	for _, r := range rows {
		rowByID[r.ID] = r
	}
	for _, sp := range h.Listed(rows) {
		row := api.SplitRow{
			ID: sp.ID, Date: s.f.Date(sp.Date), Day: sp.Date,
			NewUnits: sp.New, OldUnits: sp.Old,
			Ratio: fmt.Sprintf("%d:%d", sp.New, sp.Old), Status: sp.Status,
			Trades: []api.SplitTrade{},
		}
		if sp.ReportedNew != nil && sp.ReportedOld != nil {
			reported := fmt.Sprintf("%d:%d", *sp.ReportedNew, *sp.ReportedOld)
			row.Reported = &reported
		}
		if check := figures.SplitCheck(h, rows, sp); check != "" {
			row.Check = &check
		}
		if sp.Status == splits.Applied && h.Decision.Standing[sp.ID] == splits.Counts {
			before := h.Total(rows, sp.Date)
			after := sp.Units(before)
			effect := s.f.Quantity(before) + " → " + s.f.Quantity(after)
			row.Effect = &effect
		}
		if row.Check != nil {
			switch *row.Check {
			case "adjusted":
				for _, t := range figures.AdjustedBefore(h, rows, sp) {
					r, ok := rowByID[t.Row]
					if !ok {
						continue
					}
					row.Trades = append(row.Trades, s.adjustedTrade(t, r, currency))
				}
			case "added":
				for _, id := range h.Decision.Added {
					r, ok := rowByID[id]
					if !ok || !sp.Records(r) {
						continue
					}
					row.Trades = append(row.Trades, s.addedTrade(r, currency))
				}
			}
		}
		out = append(out, row)
	}
	return out
}

// adjustedTrade is the row r as the fix for trade leaves it: its quantity and price as Trade.Entered makes them from
// the trade, formatted in currency.
func (s *screen) adjustedTrade(t splits.Trade, r splits.Row, currency string) api.SplitTrade {
	quantity, price := r.Change.Abs(), decimal.Zero
	if r.Price != nil {
		price = *r.Price
	}
	enteredQuantity, enteredPrice := t.Entered(quantity, price)
	return api.SplitTrade{
		ID: r.ID, Date: s.f.Date(r.Date),
		From: s.tradeText(quantity, price, currency),
		To:   s.tradeText(enteredQuantity, enteredPrice, currency),
	}
}

// addedTrade is the price-0 row r that records the split itself: its quantity without a sign and its price, formatted
// in currency, and no To.
func (s *screen) addedTrade(r splits.Row, currency string) api.SplitTrade {
	quantity, price := r.Change.Abs(), decimal.Zero
	if r.Price != nil {
		price = *r.Price
	}
	return api.SplitTrade{ID: r.ID, Date: s.f.Date(r.Date), From: s.tradeText(quantity, price, currency), To: ""}
}

// tradeText is a quantity and a price as "100 at $120.89".
func (s *screen) tradeText(quantity, price decimal.Decimal, currency string) string {
	return s.f.Quantity(quantity) + " at " + s.f.Price(price, currency)
}

// splitFraction is the fraction splits.Fraction finds for h, formatted, nil when there is none.
func (s *screen) splitFraction(h splits.History, rows []splits.Row) *api.SplitFraction {
	splitID, accountID, portfolioID, quantity, ok := splits.Fraction(h, rows)
	if !ok {
		return nil
	}
	day := ""
	for _, sp := range h.Splits {
		if sp.ID == splitID {
			day = sp.Date
			break
		}
	}
	out := &api.SplitFraction{
		SplitID: splitID, AccountID: accountID, Account: s.n.Name[accountID],
		Day: day, Date: s.f.Date(day), Quantity: quantity.String(), Text: s.f.Quantity(quantity),
	}
	if portfolioID != (uuid.UUID{}) {
		out.PortfolioID = &portfolioID
	}
	return out
}
