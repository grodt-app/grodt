package server

import (
	"context"
	"fmt"

	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/plugins"
	"github.com/grodt-app/grodt/internal/screens"
	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/wire"
)

// paidInAndWithdrawnMethod answers the SDK call "ledger.paidInAndWithdrawn" of the plugin c.Plugin, in a call for
// c.Owner: the rows of one of owner's accounts dated in the request's dates that the account's figures count as paid in
// or withdrawn, in the request's currency. They come from the book the Account screen reads (getAccountScreen), of the
// same scope, and from the one rule its hero sums (figures.Book.MoneyRows), so that over all dates they add up to its
// "Paid in" and "Withdrawn". Another owner's account, or an id that is none, is not found.
func (s *Server) paidInAndWithdrawnMethod(ctx context.Context, c plugins.Caller, req wire.PaidInAndWithdrawnRequest) (any, error) {
	if err := checkAccountRead(req.Currency, req.From, req.To); err != nil {
		return nil, err
	}
	if req.From > req.To {
		return nil, fmt.Errorf("ledger: from %s is after to %s", req.From, req.To)
	}
	const what = "an account's rows paid in and withdrawn"
	r, err := s.openAccountRead(ctx, c.Plugin, *c.Owner, req.AccountID, what)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return wire.PaidInAndWithdrawnAnswer{NotFound: true}, nil
	}
	book, err := s.reader.Read(ctx, *c.Owner, ledger.Scope{AccountID: &r.id}, nil, req.To, req.Currency)
	if err != nil {
		return nil, r.failed(what, err)
	}
	out := sdk.PaidInAndWithdrawn{Account: r.account, Currency: req.Currency, From: req.From, To: req.To, Rows: []sdk.MoneyRow{},
		LeftOut: []string{}}
	for _, m := range book.MoneyRows(book.In, req.Currency, req.From, req.To) {
		row := sdk.MoneyRow{ID: m.ID.String(), Date: m.Date, Type: m.Type, PaidIn: m.PaidIn,
			Amount: sdk.Money{Amount: m.Amount.Amount, Currency: m.Amount.Currency}, Value: m.Value}
		if m.Missing != nil {
			row.Unconverted = screens.Leave(&out.LeftOut, screens.NoRate(r.f, *m.Missing))
		}
		if m.Counterpart != nil {
			if other, ok := r.accounts[m.Counterpart.AccountID]; ok {
				row.OtherAccount = &other
			}
		}
		if i := m.Instrument; i != nil {
			row.Units = &sdk.MovedUnits{InstrumentID: i.ID.String(), Kind: i.Kind, Symbol: i.Symbol, Name: i.Name,
				Currency: i.Currency, Quantity: *m.Quantity, Cost: m.Cost, CostValue: m.CostValue}
			if m.CostMissing != nil {
				row.Units.Unconverted = screens.Leave(&out.LeftOut, screens.NoRate(r.f, *m.CostMissing))
			}
		}
		out.Rows = append(out.Rows, row)
	}
	out.Partial = len(out.LeftOut) > 0
	if out.Partial {
		s.queueFX(ctx) // as a screen does: a missing rate queues its backfill
	}
	return wire.PaidInAndWithdrawnAnswer{Rows: &out}, nil
}
