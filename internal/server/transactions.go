package server

import (
	"context"
	"errors"
	"net/http"
	"net/url"
	"strings"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/places"
)

// The handlers of the ledger's routes only translate between HTTP and package ledger, which owns the rules.

const (
	noSuchAccount   = "There is no such account."
	noSuchPortfolio = "There is no such portfolio."
	noTimeZone      = "Set your time zone first, in Settings: it says which day is today."
)

// queryError is a bad_request error about the query parameter name, which problem describes, as "is not an id.".
func queryError(name, problem string) error {
	return newError(http.StatusBadRequest, "bad_request", name+" "+problem,
		map[string]string{name: strings.ToUpper(problem[:1]) + problem[1:]})
}

// scopeOf is the scope filters of q. Its error is a bad_request error.
func scopeOf(q url.Values) (s ledger.Scope, err error) {
	for name, field := range map[string]**uuid.UUID{"accountId": &s.AccountID, "brokerageId": &s.BrokerageID, "portfolioId": &s.PortfolioID} {
		if !q.Has(name) {
			continue
		}
		id, err := uuid.Parse(q.Get(name))
		if err != nil {
			return s, queryError(name, "is not an id.")
		}
		*field = &id
	}
	return s, nil
}

var (
	errNoSuchAccount   = newError(http.StatusNotFound, "not_found", noSuchAccount, map[string]string{"accountId": noSuchAccount})
	errNoSuchPortfolio = newError(http.StatusNotFound, "not_found", noSuchPortfolio, map[string]string{"portfolioId": noSuchPortfolio})
)

// checkScope answers the holding routes' 404 when an id of the query's scope filter is not the user's, naming the field
// of that id and not one that is the user's.
func (s *Server) checkScope(r *http.Request, scope ledger.Scope) error {
	ctx, owner := r.Context(), currentUser(r).ID
	for _, c := range []struct {
		id       *uuid.UUID
		own      func(context.Context, db.Querier, uuid.UUID, uuid.UUID) (int64, error)
		notFound error
	}{
		{scope.AccountID, places.OwnAccount, errNoSuchAccount},
		{scope.BrokerageID, places.OwnBrokerage, errNoSuchBrokerage},
		{scope.PortfolioID, places.OwnPortfolio, errNoSuchPortfolio},
	} {
		if c.id == nil {
			continue
		}
		n, err := c.own(ctx, s.db, owner, *c.id)
		if err != nil {
			return err
		}
		if n == 0 {
			return c.notFound
		}
	}
	return nil
}

// getTransactions answers a page of the transactions that the query's filters pick: the scope filters, instrumentId,
// type (repeated for several), and from and to (YYYY-MM-DD, inclusive). limit is 1 to 200, 50 when left out.
func (s *Server) getTransactions(w http.ResponseWriter, r *http.Request) error {
	items, next, err := s.listTransactionsPage(r)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.Transaction]{Items: items, NextCursor: next})
	return nil
}

// listTransactionsPage answers the page of transactions that the query's filters pick, as getTransactions says. Its
// error is bad_request, or the ledger's.
func (s *Server) listTransactionsPage(r *http.Request) ([]api.Transaction, *string, error) {
	q := r.URL.Query()
	scope, err := scopeOf(q)
	if err != nil {
		return nil, nil, err
	}
	if err := s.checkScope(r, scope); err != nil {
		return nil, nil, err
	}
	req := ledger.PageRequest{Scope: scope, Types: q["type"], From: q.Get("from"), To: q.Get("to"),
		FromSet: q.Has("from"), ToSet: q.Has("to"), Cursor: q.Get("cursor"), Limit: q.Get("limit"), LimitSet: q.Has("limit")}
	if q.Has("instrumentId") {
		id, err := uuid.Parse(q.Get("instrumentId"))
		if err != nil {
			return nil, nil, queryError("instrumentId", "is not an id.")
		}
		req.InstrumentID = &id
	}
	page, fields := ledger.CheckFilter(req)
	for _, name := range []string{"type", "from", "to", "limit", "cursor"} {
		if problem, ok := fields[name]; ok {
			return nil, nil, queryError(name, problem)
		}
	}
	items, next, err := s.ledger.List(r.Context(), currentUser(r).ID, page.Filter, req.Cursor, page.Limit)
	if errors.Is(err, ledger.ErrBadCursor) {
		return nil, nil, queryError("cursor", "is not a cursor of this list.")
	} else if err != nil {
		return nil, nil, err
	}
	return items, next, nil
}

func (s *Server) getTransaction(w http.ResponseWriter, r *http.Request) error {
	id, ok := pathID(r)
	if !ok {
		return errNotFound
	}
	t, err := s.ledger.Get(r.Context(), currentUser(r).ID, id)
	if err := ledgerError(err); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, t)
	return nil
}

// postTransaction creates a transaction. A repeat with the Idempotency-Key of an earlier one creates nothing and
// answers that one, with 201 as the first time, so that a client retries without telling the two apart.
func (s *Server) postTransaction(w http.ResponseWriter, r *http.Request) error {
	var req api.TransactionCreate
	key, today, err := s.readCreate(w, r, &req)
	if err != nil {
		return err
	}
	t, err := s.ledger.Create(r.Context(), currentUser(r).ID, today, key, req)
	if err := ledgerError(err); err != nil {
		return err
	}
	s.queueFX(r.Context())
	writeJSON(w, http.StatusCreated, t)
	return nil
}

// postTransfer creates both rows of a transfer, and answers a repeat as postTransaction does.
func (s *Server) postTransfer(w http.ResponseWriter, r *http.Request) error {
	var req api.TransferCreate
	key, today, err := s.readCreate(w, r, &req)
	if err != nil {
		return err
	}
	t, err := s.ledger.Transfer(r.Context(), currentUser(r).ID, today, key, req)
	if err := ledgerError(err); err != nil {
		return err
	}
	s.queueFX(r.Context())
	writeJSON(w, http.StatusCreated, t)
	return nil
}

// postTransactionBatch records every item of a batch in one write transaction, all or none, in the request's order,
// and answers a repeat with its Idempotency-Key as postTransaction does.
func (s *Server) postTransactionBatch(w http.ResponseWriter, r *http.Request) error {
	var req api.TransactionBatch
	key, today, err := s.readCreate(w, r, &req)
	if err != nil {
		return err
	}
	answer, err := s.ledger.Batch(r.Context(), currentUser(r).ID, today, key, req)
	if err := ledgerError(err); err != nil {
		return err
	}
	s.queueFX(r.Context())
	writeJSON(w, http.StatusCreated, answer)
	return nil
}

// readCreate reads the body of a ledger create into req, and returns its Idempotency-Key and the user's today.
func (s *Server) readCreate(w http.ResponseWriter, r *http.Request, req any) (key, today string, err error) {
	if err := decodeBody(w, r, req); err != nil {
		return "", "", err
	}
	// shortcut: only ledger creates honour Idempotency-Key, other creates rely on unique names
	key = r.Header.Get("Idempotency-Key")
	if message := ledger.CheckKey(key); message != "" {
		return "", "", newError(http.StatusBadRequest, "bad_request", message, nil)
	}
	today, ok := currentUser(r).today(s.now())
	if !ok {
		return key, "", newError(http.StatusUnprocessableEntity, "validation_failed", noTimeZone, map[string]string{"date": noTimeZone})
	}
	return key, today, nil
}

// patchTransaction edits a transaction. It looks the transaction up before it reads the body, so that another user's
// id answers not_found whatever the body.
func (s *Server) patchTransaction(w http.ResponseWriter, r *http.Request) error {
	id, ok := pathID(r)
	if !ok {
		return errNotFound
	}
	u := currentUser(r)
	if _, err := s.ledger.Get(r.Context(), u.ID, id); err != nil {
		return ledgerError(err)
	}
	var req api.TransactionUpdate
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	today, ok := u.today(s.now())
	if !ok {
		return newError(http.StatusUnprocessableEntity, "validation_failed", noTimeZone, map[string]string{"date": noTimeZone})
	}
	t, err := s.ledger.Update(r.Context(), u.ID, id, today, req)
	if err := ledgerError(err); err != nil {
		return err
	}
	s.queueFX(r.Context())
	writeJSON(w, http.StatusOK, t)
	return nil
}

func (s *Server) deleteTransaction(w http.ResponseWriter, r *http.Request) error {
	id, ok := pathID(r)
	if !ok {
		return errNotFound
	}
	if err := ledgerError(s.ledger.Delete(r.Context(), currentUser(r).ID, id)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// ledgerAnswers is the status and API code of each refusal of package ledger that the API answers, keyed by the
// refusal's code.
var ledgerAnswers = map[string]struct {
	status int
	code   string
}{
	"invalid":               {http.StatusUnprocessableEntity, "validation_failed"},
	"insufficient_cash":     {http.StatusUnprocessableEntity, "insufficient_cash"},
	"insufficient_quantity": {http.StatusUnprocessableEntity, "insufficient_quantity"},
	"not_found":             {http.StatusNotFound, "not_found"},
	"no_such_account":       {http.StatusNotFound, "not_found"},
	"no_such_portfolio":     {http.StatusNotFound, "not_found"},
	"no_such_instrument":    {http.StatusNotFound, "not_found"},
	"key_taken":             {http.StatusConflict, "conflict"},
	"split_that_day":        {http.StatusConflict, "conflict"},
	"split_needed":          {http.StatusConflict, "conflict"},
}

// ledgerError is err, an error of package ledger, as the API's answer; nil for nil. A refusal whose code the API does
// not answer, and any other error, is left as it is.
func ledgerError(err error) error {
	r, ok := ledger.RefusalOf(err)
	if !ok {
		return err
	}
	var short *ledger.Shortfall
	if errors.As(err, &short) { // the answer carries the shortfall itself, which no other refusal does
		return &apiError{status: http.StatusUnprocessableEntity, detail: api.ErrorDetail{
			Code: r.Code, Message: r.Message, Fields: r.Fields, Shortfall: &short.Shortfall}}
	}
	answer, ok := ledgerAnswers[r.Code]
	if !ok {
		return err
	}
	return newError(answer.status, answer.code, r.Message, r.Fields)
}

// getCash answers the cash of each account and currency in the query's scope filters, summed from the ledger now and rounded to the currency's
// minor unit only here, at the edge. portfolioId=none asks for the cash outside every portfolio.
func (s *Server) getCash(w http.ResponseWriter, r *http.Request) error {
	q := r.URL.Query()
	noPortfolio := q.Get("portfolioId") == "none"
	if noPortfolio {
		q.Del("portfolioId")
	}
	scope, err := scopeOf(q)
	if err != nil {
		return err
	}
	scope.NoPortfolio = noPortfolio
	if err := s.checkScope(r, scope); err != nil {
		return err
	}
	cash, err := s.ledger.Cash(r.Context(), currentUser(r).ID, scope)
	if err != nil {
		return err
	}
	items := make([]api.Cash, len(cash))
	for i, c := range cash {
		items[i] = api.Cash{AccountID: c.AccountID, Amount: c.Amount.Rounded()}
	}
	writeJSON(w, http.StatusOK, api.List[api.Cash]{Items: items})
	return nil
}

// getInstruments answers the instruments the user's ledger has used, and no other: instruments are shared, and the
// list must not tell what other users hold.
func (s *Server) getInstruments(w http.ResponseWriter, r *http.Request) error {
	owner := currentUser(r).ID
	items, err := s.ledger.Instruments(r.Context(), owner)
	if err != nil {
		return err
	}
	held, err := ledger.Held(r.Context(), s.db, owner)
	if err != nil {
		return err
	}
	for n := range items {
		quantity := held[items[n].ID]
		items[n].Held = &quantity
	}
	writeJSON(w, http.StatusOK, api.List[api.Instrument]{Items: items})
	return nil
}

// getInstrument answers an instrument the user's ledger has used; any other answers not_found.
func (s *Server) getInstrument(w http.ResponseWriter, r *http.Request) error {
	id, ok := pathID(r)
	if !ok {
		return errNotFound
	}
	i, err := s.ledger.Instrument(r.Context(), currentUser(r).ID, id)
	if err := ledgerError(err); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, i)
	return nil
}

// patchInstrument sets or clears the user's own name and stock share for an instrument they see; any other
// answers not_found, whatever the body.
func (s *Server) patchInstrument(w http.ResponseWriter, r *http.Request) error {
	id, ok := pathID(r)
	if !ok {
		return errNotFound
	}
	owner := currentUser(r).ID
	if _, err := s.ledger.Instrument(r.Context(), owner, id); err != nil {
		return ledgerError(err)
	}
	var req api.InstrumentUpdate
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	i, err := s.ledger.SetOverride(r.Context(), owner, id, req.Name, req.StockShare)
	if err := ledgerError(err); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, i)
	return nil
}
