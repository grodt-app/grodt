package server

import (
	"context"
	"fmt"
	"slices"

	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/plugins"
	"github.com/grodt-app/grodt/internal/screens"
	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/wire"
)

// accountFiguresMethod answers the SDK call "ledger.accountFigures" of the plugin c.Plugin, in a call for c.Owner: the
// figures of one of owner's accounts in the request's currency at the end of each of its dates, from the same replay and
// valuation as the Account screen (getAccountScreen): one book read to the latest date, which asks the plugin of each
// plugin-valued kind it holds once for every date. Another owner's account, or an id that is none, is not found.
func (s *Server) accountFiguresMethod(ctx context.Context, c plugins.Caller, req wire.AccountFiguresRequest) (any, error) {
	if err := checkAccountRead(req.Currency, req.Dates...); err != nil {
		return nil, err
	}
	if n := len(req.Dates); n < 1 || n > sdk.MaxFigureDates {
		return nil, fmt.Errorf("ledger: ask for 1 to %d dates, not %d", sdk.MaxFigureDates, n)
	}
	const what = "an account's figures"
	r, err := s.openAccountRead(ctx, c.Plugin, *c.Owner, req.AccountID, what)
	if err != nil {
		return nil, err
	}
	if r == nil {
		return wire.AccountFiguresAnswer{NotFound: true}, nil
	}
	dates := slices.Compact(slices.Sorted(slices.Values(req.Dates)))
	book, err := s.reader.Read(ctx, *c.Owner, ledger.Scope{AccountID: &r.id}, nil, dates[len(dates)-1], req.Currency)
	if err != nil {
		return nil, r.failed(what, err)
	}
	book.Ask(dates...) // one valuation call per plugin-valued kind, for every date
	byDate := map[string]sdk.DateFigures{}
	missing := false
	for _, d := range book.BreakdownSeries(book.In, req.Currency, dates) {
		byDate[d.Date] = screens.DateFigures(d, req.Currency, r.f)
		missing = missing || len(d.Missing) > 0
	}
	out := sdk.AccountFigures{Account: r.account, Currency: req.Currency, Dates: make([]sdk.DateFigures, len(req.Dates))}
	for n, date := range req.Dates {
		out.Dates[n] = byDate[date]
	}
	if missing {
		s.queueFX(ctx) // as a screen does: a missing rate queues its backfill
	}
	return wire.AccountFiguresAnswer{Figures: &out}, nil
}
