package server

import (
	"context"
	"errors"
	"log/slog"
	"strings"

	"github.com/grodt-app/grodt/internal/auth"
	"github.com/grodt-app/grodt/internal/batch"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/plugins"
	"github.com/grodt-app/grodt/internal/storage"
	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/wire"
)

// ledgerMethods are the SDK calls through which a plugin writes and reads the owner's ledger: the
// atomic batch, the plugin's own transactions, the owner's today, and the owner's positions of the plugin's kinds and
// the instruments of them the owner ever held (positions.go), and the figures of any of the owner's accounts on dates
// (account_figures.go) and its rows paid in and withdrawn (paid_in_and_withdrawn.go), by name. Each is bound to the
// plugin and the owner of the call it is made in, never to ones the plugin names; a call for no owner has no ledger.
func (s *Server) ledgerMethods() map[string]plugins.Method {
	return map[string]plugins.Method{
		"batch":                     typed(s.batchMethod),
		"ledger.transactions":       ownerOnly(typed(s.ownTransactionsMethod)),
		"ledger.today":              ownerOnly(s.todayMethod),
		"ledger.timeZone":           ownerOnly(s.timeZoneMethod),
		"ledger.positions":          ownerOnly(typed(s.positionsMethod)),
		"ledger.heldInstruments":    ownerOnly(s.heldInstrumentsMethod),
		"ledger.accountFigures":     notInValuation(ownerOnly(typed(s.accountFiguresMethod))),
		"ledger.paidInAndWithdrawn": ownerOnly(typed(s.paidInAndWithdrawnMethod)),
	}
}

// notInValuation refuses an SDK call made in a valuation call (kinds/…/value): the figures it reads value the holdings
// again, which calls the valuation again.
func notInValuation(f plugins.Method) plugins.Method {
	return func(ctx context.Context, c plugins.Caller, body []byte) (any, error) {
		if strings.HasPrefix(c.Handler, "kinds/") {
			return nil, errors.New("ledger.accountFigures: not in a valuation, which the figures of an account would call again")
		}
		return f(ctx, c, body)
	}
}

// todayMethod answers the SDK call "ledger.today" of the plugin c.Plugin, in a call for c.Owner: the owner's today in
// their time zone, as the batch's rules take it, "" while they have none.
func (s *Server) todayMethod(ctx context.Context, c plugins.Caller, _ []byte) (any, error) {
	today, err := s.ownerToday(ctx, *c.Owner)
	if err != nil {
		slog.Error("a plugin's call for its owner's today could not read them", "plugin", c.Plugin, "err", err)
		return nil, errors.New("ledger: the core could not read the owner's today")
	}
	return wire.TodayAnswer{Today: today}, nil
}

// timeZoneMethod answers the SDK call "ledger.timeZone" of the plugin c.Plugin, in a call for c.Owner: the owner's
// time zone, an IANA name such as "Europe/Budapest", "" while they have none.
func (s *Server) timeZoneMethod(ctx context.Context, c plugins.Caller, _ []byte) (any, error) {
	zone, err := auth.UserTimeZone(ctx, s.db, *c.Owner)
	if err != nil {
		slog.Error("a plugin's call for its owner's time zone could not read it", "plugin", c.Plugin, "err", err)
		return nil, errors.New("ledger: the core could not read the owner's time zone")
	}
	answer := wire.TimeZoneAnswer{}
	if zone != nil {
		answer.TimeZone = *zone
	}
	return answer, nil
}

// batchMethod answers the SDK call "batch" of the plugin c.Plugin, in a call for c.Owner: it writes the batch whole, or
// answers its refusal (batch.Run). A database error is logged, and the plugin told only that the core failed.
func (s *Server) batchMethod(ctx context.Context, c plugins.Caller, req wire.BatchRequest) (any, error) {
	b := batch.Binding{Plugin: c.Plugin, Owner: c.Owner, Documents: func(name string) (storage.Scope, storage.Collection, error) {
		return s.storageScope(c, name, true)
	}}
	if c.Owner != nil {
		var err error
		if b.Today, err = s.ownerToday(ctx, *c.Owner); err != nil {
			slog.Error("a plugin's batch could not read its owner", "plugin", c.Plugin, "err", err)
			return nil, errors.New("batch: the core could not write the batch")
		}
	}
	answer, err := batch.Run(ctx, s.db, s.ledger, b, req.Operations, s.now())
	if err != nil {
		slog.Error("a plugin's batch failed", "plugin", c.Plugin, "err", err)
		return nil, errors.New("batch: the core could not write the batch")
	}
	if answer.Refused == nil && c.Owner != nil {
		s.queueFX(ctx) // as after the user's writes: a new currency may need its rates
	}
	return answer, nil
}

// ownTransactionsMethod answers the SDK call "ledger.transactions" of the plugin c.Plugin, in a call for c.Owner: a
// page of the owner's transactions that the plugin wrote, and no other, that the request's filter picks.
func (s *Server) ownTransactionsMethod(ctx context.Context, c plugins.Caller, req wire.TransactionsRequest) (any, error) {
	f, err := batch.CheckOwnTransactions(req)
	if err != nil {
		return nil, err
	}
	items, next, err := s.ledger.Own(ctx, *c.Owner, c.Plugin, f, req.Cursor, req.Limit)
	if errors.Is(err, ledger.ErrBadCursor) {
		return nil, errors.New("ledger: the cursor is not one of this list")
	} else if err != nil {
		slog.Error("a plugin's list of its transactions failed", "plugin", c.Plugin, "err", err)
		return nil, errors.New("ledger: the core could not read the transactions")
	}
	page := wire.TransactionsPage{Transactions: make([]sdk.Transaction, len(items))}
	for i, o := range items {
		page.Transactions[i] = batch.Transaction(o)
	}
	if next != nil {
		page.Next = *next
	}
	return page, nil
}
