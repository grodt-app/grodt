package server

import (
	"context"
	"net/http"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/figures"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/screens"
)

// getHoldings answers the holdings of the query's scope filters (and instrumentId) that hold units today, valued.
func (s *Server) getHoldings(w http.ResponseWriter, r *http.Request) error {
	var instrument *uuid.UUID
	if q := r.URL.Query(); q.Has("instrumentId") {
		id, err := uuid.Parse(q.Get("instrumentId"))
		if err != nil {
			return queryError("instrumentId", "is not an id.")
		}
		instrument = &id
	}
	valued, _, asOf, currency, err := s.readHoldings(r, instrument)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, screens.Holdings(screens.HoldingsInput{Valued: valued, AsOf: asOf, Currency: currency}))
	return nil
}

// getHolding answers one holding of the query's scope filters, with its open lots: not_found unless the user's
// ledger has a row of the instrument in the scope.
func (s *Server) getHolding(w http.ResponseWriter, r *http.Request) error {
	id, err := uuid.Parse(r.PathValue("instrumentId"))
	if err != nil {
		return errNotFound
	}
	// First, so that another user's instrument answers not_found whatever the query.
	if _, err := s.ledger.Instrument(r.Context(), currentUser(r).ID, id); err != nil {
		return ledgerError(err)
	}
	valued, _, asOf, currency, err := s.readHoldings(r, &id)
	if err != nil {
		return err
	}
	if len(valued) == 0 {
		return errNotFound
	}
	writeJSON(w, http.StatusOK, screens.HoldingDetail(screens.HoldingDetailInput{Valued: valued[0], AsOf: asOf, Currency: currency}))
	return nil
}

// readHoldings reads the query's scope filters and currency, and values the user's holdings of the scope, narrowed
// to instrument when not nil, today, with the book they come from.
func (s *Server) readHoldings(r *http.Request, instrument *uuid.UUID) (valued []figures.Valued, book *figures.Book, asOf, currency string, err error) {
	if book, asOf, currency, err = s.book(r, instrument); err != nil {
		return nil, nil, "", "", err
	}
	return s.valueHoldings(r.Context(), book, currency), book, asOf, currency, nil
}

// book reads the query's scope filters and currency, and the book of the user's ledger in the scope, narrowed to
// instrument when not nil, today, before readHoldings values its holdings.
func (s *Server) book(r *http.Request, instrument *uuid.UUID) (book *figures.Book, asOf, currency string, err error) {
	q := r.URL.Query()
	scope, err := scopeOf(q)
	if err != nil {
		return nil, "", "", err
	}
	if err := s.checkScope(r, scope); err != nil {
		return nil, "", "", err
	}
	u := currentUser(r)
	asOf, ok := u.today(s.now())
	if !ok {
		return nil, "", "", errNoTimeZone
	}
	if currency, err = s.reportingCurrencyFor(r, scope); err != nil {
		return nil, "", "", err
	}
	book, err = s.reader.Read(r.Context(), u.ID, scope, instrument, asOf, currency)
	if err != nil {
		return nil, "", "", err
	}
	return book, asOf, currency, nil
}

// valueHoldings values the holdings of book's scope today in currency, as readHoldings does.
func (s *Server) valueHoldings(ctx context.Context, book *figures.Book, currency string) []figures.Valued {
	valued := book.Holdings(book.In, currency)
	for _, v := range valued {
		if len(v.Missing) > 0 {
			s.queueFX(ctx) // the backfill of a missing rate
			break
		}
	}
	return valued
}

// reportingCurrencyFor is the currency the query asks for, or the scope's: its account's, its portfolio's, or the
// user's home currency.
func (s *Server) reportingCurrencyFor(r *http.Request, scope ledger.Scope) (string, error) {
	if c := r.URL.Query().Get("currency"); r.URL.Query().Has("currency") {
		if _, ok := api.Currencies[c]; !ok {
			return "", queryError("currency", "is not a currency of the list.")
		}
		return c, nil
	}
	return scopeCurrency(r.Context(), s.db, currentUser(r).ID, currentUser(r).HomeCurrency, scope)
}

// scopeCurrency is the currency of the scope's account or portfolio, or home when the scope has neither: the
// user's home currency. It reads a scope row that checkScope has already proved is the owner's, so its only error is
// validation_failed while home is nil or the database's.
func scopeCurrency(ctx context.Context, q db.Querier, owner uuid.UUID, home *string, scope ledger.Scope) (string, error) {
	var table string
	var id uuid.UUID
	switch {
	case scope.AccountID != nil:
		table, id = "accounts", *scope.AccountID
	case scope.PortfolioID != nil:
		table, id = "portfolios", *scope.PortfolioID
	case home == nil:
		const noHome = "Choose your home currency first, in Settings: figures across accounts are in it."
		return "", newError(http.StatusUnprocessableEntity, "validation_failed", noHome, map[string]string{"currency": noHome})
	default:
		return *home, nil
	}
	var c string
	err := q.QueryRow(ctx, "SELECT currency FROM "+table+" WHERE id = $1 AND owner_id = $2", id, owner).Scan(&c)
	if err != nil {
		return "", err
	}
	return c, nil
}
