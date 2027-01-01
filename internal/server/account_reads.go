package server

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/auth"
	"github.com/grodt-app/grodt/internal/format"
	"github.com/grodt-app/grodt/internal/places"
	"github.com/grodt-app/grodt/sdk"
)

// A plugin's reads of one of its owner's accounts (ledger.accountFigures, account_figures.go, and
// ledger.paidInAndWithdrawn, paid_in_and_withdrawn.go) share their checks, the owner's accounts and the sentences
// that say what their figures leave out, which are for the owner, in their locale, as a screen's Partial line is.

// checkAccountRead checks what every read of an account asks for: dates as YYYY-MM-DD and a currency the core knows.
func checkAccountRead(currency string, dates ...string) error {
	for _, date := range dates {
		if !api.IsDate(date) {
			return fmt.Errorf("ledger: %q is not a date as YYYY-MM-DD", date)
		}
	}
	if _, ok := api.Currencies[currency]; !ok {
		return fmt.Errorf("ledger: %q is not a currency the core knows", currency)
	}
	return nil
}

// accountRead is one read of an account of the owner of a call of the plugin: the account, the owner's accounts by
// id, and the formatter of the owner's locale.
type accountRead struct {
	plugin   string
	id       uuid.UUID
	account  sdk.AccountSummary
	accounts map[uuid.UUID]sdk.AccountSummary
	f        format.Formatter
}

// openAccountRead opens the plugin's read of the owner's account accountID, after checkAccountRead: nil when the
// owner has no such account (another user's, a deleted one, or an id that is none). An error is what, which it
// could not read, as the plugin is told.
func (s *Server) openAccountRead(ctx context.Context, plugin string, owner uuid.UUID,
	accountID, what string) (*accountRead, error) {
	id, err := uuid.Parse(accountID)
	if err != nil {
		return nil, nil
	}
	r := &accountRead{plugin: plugin, id: id, accounts: map[uuid.UUID]sdk.AccountSummary{}}
	locale, err := auth.UserLocale(ctx, s.db, owner)
	if err != nil {
		return nil, r.failed(what, err)
	}
	r.f = format.For(locale)
	rows, err := places.AccountSummaries(ctx, s.db, owner)
	if err != nil {
		return nil, r.failed(what, err)
	}
	for _, row := range rows {
		a := sdk.AccountSummary{ID: row.ID.String(), Name: row.Name, Currency: row.Currency, Brokerage: row.Brokerage,
			BrokerageID: row.BrokerageID.String()}
		r.accounts[row.ID] = a
	}
	var ok bool
	if r.account, ok = r.accounts[id]; !ok {
		return nil, nil
	}
	return r, nil
}

// failed logs err, the read's failure to read what, and returns the error the plugin is told: only that the core
// could not.
func (r *accountRead) failed(what string, err error) error {
	slog.Error("a plugin's read of "+what+" failed", "plugin", r.plugin, "err", err)
	return errors.New("ledger: the core could not read " + what)
}
