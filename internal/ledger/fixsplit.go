package ledger

import (
	"context"
	"errors"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/splits"
)

// FixSplit fixes owner's transactions for the split as the user, with today (YYYY-MM-DD) the owner's today, and
// returns how many transactions changed. It returns ErrNotFound when there is no such split, or *Shortfall when the
// fix would leave a position short, and then has changed nothing.
func (l *Ledger) FixSplit(ctx context.Context, owner, split uuid.UUID, today string) (n int, err error) {
	err = l.Write(ctx, owner, User, func(w *Writer) error {
		n, err = w.FixSplit(ctx, split, today)
		return err
	})
	return n, err
}

// FixSplit fixes the owner's transactions for split as the writer's source, as Ledger.FixSplit does.
func (w *Writer) FixSplit(ctx context.Context, split uuid.UUID, today string) (int, error) {
	tx, owner := w.tx, w.owner
	s, err := splits.Get(ctx, tx, split)
	if errors.Is(err, db.ErrNoRows) {
		return 0, ErrNotFound
	} else if err != nil {
		return 0, err
	}
	read, _ := tx.Query(ctx, "SELECT "+columns+` FROM transactions
		WHERE owner_id = $1 AND instrument_id = $2 ORDER BY date, created_at, id`, owner, s.InstrumentID)
	ts, err := db.CollectRows(read, func(row db.CollectableRow) (api.Transaction, error) { return scan(row) })
	if err != nil {
		return 0, err
	}
	rows := SplitRows(ts)[s.InstrumentID]
	histories, err := splits.Decided(ctx, tx, owner, map[uuid.UUID][]splits.Row{s.InstrumentID: rows})
	if err != nil {
		return 0, err
	}
	h := histories[s.InstrumentID]
	byID := map[uuid.UUID]api.Transaction{}
	for _, t := range ts {
		byID[t.ID] = t
	}
	rowByID := map[uuid.UUID]splits.Row{}
	for _, r := range rows {
		rowByID[r.ID] = r
	}
	var touched []api.Transaction
	from := ""
	addTouched := func(row api.Transaction) {
		touched = append(touched, row)
		if from == "" || row.Date < from {
			from = row.Date
		}
	}
	changed := 0
	if h.Decision.Standing[s.ID] == splits.Added {
		for _, id := range h.Decision.Added {
			row, ok := rowByID[id]
			if !ok || !s.Records(row) {
				continue
			}
			deleted, err := w.deleteRows(ctx, id)
			if err != nil {
				return 0, err
			}
			for _, old := range deleted {
				addTouched(old)
			}
			changed += len(deleted)
		}
	} else {
		updated := map[uuid.UUID]bool{}
		for _, trade := range h.Decision.Adjusted {
			row, ok := byID[trade.Row]
			if !ok || row.Date >= s.Date {
				continue
			}
			pair := []api.Transaction{row}
			if row.Counterpart != nil {
				if other, ok := byID[row.Counterpart.ID]; ok {
					pair = append(pair, other)
				}
			}
			for _, old := range pair {
				if updated[old.ID] {
					continue
				}
				edited, got := adjustedRow(old, trade)
				updated[old.ID] = true
				now, err := w.updateRow(ctx, old.ID, got, edited)
				if err != nil {
					return 0, err
				}
				addTouched(old)
				addTouched(now)
				changed++
			}
		}
	}
	if changed == 0 {
		return 0, nil
	}
	if err := w.l.guard(ctx, tx, owner, touched, from); err != nil {
		return 0, err
	}
	return changed, nil
}

// adjustedRow returns old's row as the fix for trade leaves it, with quantity and price adjusted by trade's ratio and
// its other fields and amount kept, and the ids the update needs. A row without a price keeps none.
func adjustedRow(old api.Transaction, trade splits.Trade) (api.TransactionCreate, ids) {
	price := decimal.Zero
	if old.Price != nil {
		price = *old.Price
	}
	quantity, price := trade.Entered(*old.Quantity, price)
	edited := api.TransactionCreate{
		Type: old.Type, AccountID: old.AccountID.String(), Date: old.Date,
		Quantity: &quantity, Price: &price, Fees: old.Fees, Amount: &old.Amount, Settlement: &old.Settlement,
	}
	if old.Price == nil {
		edited.Price = nil
	}
	if old.PortfolioID != nil {
		edited.PortfolioID = new(old.PortfolioID.String())
	}
	if old.InstrumentID != nil {
		edited.InstrumentID = new(old.InstrumentID.String())
	}
	got := ids{account: old.AccountID, portfolio: old.PortfolioID, instrument: old.InstrumentID}
	return edited, got
}
