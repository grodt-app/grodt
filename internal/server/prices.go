package server

import (
	"context"
	"log/slog"
	"net/http"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/prices"
)

// queuePrices queues the prices job for the equities never looked at, such as one just added, whose full history it
// fetches. The write has succeeded, so a failure here is only logged; the job's next scheduled run fetches the same.
func (s *Server) queuePrices(ctx context.Context) {
	if err := s.jobs.EnqueueCore(ctx, "prices", prices.NewOnly); err != nil {
		slog.Warn("prices: queueing a run failed", "err", err)
	}
}

// getQuotes answers the stored quotes of an instrument the user's ledger names or the user added, oldest first,
// between the optional days from and to.
func (s *Server) getQuotes(w http.ResponseWriter, r *http.Request) error {
	id, ok := pathID(r)
	if !ok {
		return errNotFound
	}
	q := r.URL.Query()
	var from, to *string
	if q.Has("from") {
		v := q.Get("from")
		from = &v
	}
	if q.Has("to") {
		v := q.Get("to")
		to = &v
	}
	if name := prices.CheckQuoteRange(from, to); name != "" {
		return queryError(name, "is not a date as YYYY-MM-DD.")
	}
	i, err := s.ledger.Instrument(r.Context(), currentUser(r).ID, id)
	if err != nil {
		return ledgerError(err)
	}
	items, err := prices.Quotes(r.Context(), s.db, id, i.Currency, q.Get("from"), q.Get("to"))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.Quote]{Items: items})
	return nil
}

// getProviderCodes answers the equities that need a symbol and those with a provider code set.
func (s *Server) getProviderCodes(w http.ResponseWriter, r *http.Request) error {
	items, err := prices.Codes(r.Context(), s.db)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.InstrumentCodes]{Items: items})
	return nil
}

// putProviderCode sets or removes a user's code of an enabled market-data provider for an equity, queues
// the prices job for it, and answers the list of GET /provider-codes.
func (s *Server) putProviderCode(w http.ResponseWriter, r *http.Request) error {
	var req api.ProviderCodeSet
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	id, equity, err := prices.CodeTarget(r.Context(), s.db, req.InstrumentID)
	if err != nil {
		return err
	}
	providers, err := s.marketDataProviders(r.Context())
	if err != nil {
		return err
	}
	req, fields := prices.CheckCode(req, equity, providers)
	if len(fields) > 0 {
		return invalid(fields)
	}
	if err := prices.SetCode(r.Context(), s.db, id, req.ProviderID, req.Code); err != nil {
		return err
	}
	s.queuePrices(r.Context())
	return s.getProviderCodes(w, r)
}
