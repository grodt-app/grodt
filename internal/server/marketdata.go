package server

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/prices"
)

// marketDataProviders returns the market-data providers of the plugins a user enabled for the installation, as
// their manifests are now, in the user's order; those it does not name yet come last, by id.
func (s *Server) marketDataProviders(ctx context.Context) ([]api.MarketDataProvider, error) {
	snap := s.snapshot()
	position, err := prices.ProviderOrder(ctx, s.db)
	if err != nil {
		return nil, err
	}
	out := []api.MarketDataProvider{}
	for _, f := range snap.Enabled() { // only installation plugins declare market-data providers
		for key, m := range f.Manifest.MarketDataProviders {
			out = append(out, api.MarketDataProvider{ID: f.Folder + "." + key, PluginID: f.Folder, Name: m.Name})
		}
	}
	return prices.Order(out, position), nil
}

// getMarketDataProviders answers the enabled market-data providers, in the order search asks them.
func (s *Server) getMarketDataProviders(w http.ResponseWriter, r *http.Request) error {
	items, err := s.marketDataProviders(r.Context())
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.MarketDataProvider]{Items: items})
	return nil
}

// putMarketDataProviderOrder stores the user's order of the enabled market-data providers, which must each be named
// once, and answers the list in it.
func (s *Server) putMarketDataProviderOrder(w http.ResponseWriter, r *http.Request) error {
	var req api.ProviderOrder
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	providers, err := s.marketDataProviders(r.Context())
	if err != nil {
		return err
	}
	if fields := prices.CheckOrder(req.IDs, providers); len(fields) > 0 {
		return invalid(fields)
	}
	if err := db.BeginFunc(r.Context(), s.db, func(tx *db.Tx) error {
		return prices.SetProviderOrder(r.Context(), tx, req.IDs)
	}); err != nil {
		return err
	}
	return s.getMarketDataProviders(w, r)
}

// searchInstruments asks the market-data providers for the equities that q finds, in the user's order, and answers
// with the first that finds any, and which provider that was. A provider that fails, finds nothing or finds only
// listings the core cannot add is passed over for the next. The plugin counts its own limits (sdk.Call.Limit).
func (s *Server) searchInstruments(w http.ResponseWriter, r *http.Request) error {
	q := strings.TrimSpace(r.URL.Query().Get("q"))
	if !prices.CheckQuery(q) {
		return queryError("q", "must have 1 to 100 characters.")
	}
	providers, err := s.marketDataProviders(r.Context())
	if err != nil {
		return err
	}
	ids := make([]string, len(providers))
	for i, p := range providers {
		ids[i] = p.ID
	}
	providerID, items, err := prices.Search(r.Context(), ids, s.callInstallation, q)
	var failed *prices.AllProvidersFailed
	switch {
	case errors.Is(err, prices.ErrNoProvider):
		return newError(http.StatusServiceUnavailable, "no_provider",
			"No market-data provider is enabled, so equities cannot be searched: enable one on the Plugins page.", nil)
	case errors.As(err, &failed):
		return pluginError(http.StatusBadGateway, "plugin_failed", "Every market-data provider failed; the last: "+failed.Last.Error(), failed.PluginID)
	case err != nil:
		return err
	}
	var provider *api.MarketDataProvider
	for i := range providers {
		if providers[i].ID == providerID {
			provider = &providers[i]
		}
	}
	writeJSON(w, http.StatusOK, api.InstrumentSearch{Provider: provider, Items: items})
	return nil
}

// postInstrument adds the equity a search found for the user: it creates the shared instrument, or answers the one
// with the same ticker, exchange and currency, which the user sees from then on, and queues the prices job,
// which fetches its full history when it has none. Always 200, but the answer can still tell that another user added
// it: an existing equity comes with the name its first adder gave it and an id (UUIDv7) that dates its creation. An
// accepted leak within one household, whose instruments are shared.
func (s *Server) postInstrument(w http.ResponseWriter, r *http.Request) error {
	var req api.InstrumentCandidate
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	i, err := s.ledger.AddEquity(r.Context(), currentUser(r).ID, req.Symbol, req.Exchange, req.Name, req.Currency)
	if err := ledgerError(err); err != nil {
		return err
	}
	s.queuePrices(r.Context())
	writeJSON(w, http.StatusOK, i)
	return nil
}

// deleteInstrument removes the user's addition of an instrument they added from a search and their ledger never named,
// so that it leaves their list alone; the shared instrument stays. One their ledger names answers 409: they
// hide it instead (putInstrumentHidden). Not one they added answers 404.
func (s *Server) deleteInstrument(w http.ResponseWriter, r *http.Request) error {
	id, ok := pathID(r)
	if !ok {
		return errNotFound
	}
	err := s.ledger.RemoveAddition(r.Context(), currentUser(r).ID, id)
	if errors.Is(err, ledger.ErrInstrumentUsed) {
		return conflict("", "Your transactions use this instrument. Hide it instead.")
	}
	if err := ledgerError(err); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// putInstrumentHidden hides an instrument the user sees from their own lists, such as the picker of a buy: 409 while
// they hold units of it, 204 otherwise. No ledger row and no figure changes, and putting it again changes nothing. An
// instrument they do not see answers 404.
func (s *Server) putInstrumentHidden(w http.ResponseWriter, r *http.Request) error {
	id, ok := pathID(r)
	if !ok {
		return errNotFound
	}
	owner := currentUser(r).ID
	if _, err := s.ledger.Instrument(r.Context(), owner, id); err != nil {
		return ledgerError(err)
	}
	held, err := ledger.Held(r.Context(), s.db, owner)
	if err != nil {
		return err
	}
	if quantity, ok := held[id]; ok && quantity.IsPositive() {
		return conflict("", "You still hold this instrument. Sell it first; then you can hide it.")
	}
	if err := ledgerError(s.ledger.SetHidden(r.Context(), owner, id, true)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// deleteInstrumentHidden shows an instrument the user hid again, 204; an instrument they do not see answers 404, and
// one they had not hidden is 204 too.
func (s *Server) deleteInstrumentHidden(w http.ResponseWriter, r *http.Request) error {
	id, ok := pathID(r)
	if !ok {
		return errNotFound
	}
	if err := ledgerError(s.ledger.SetHidden(r.Context(), currentUser(r).ID, id, false)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
