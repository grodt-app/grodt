package figures

import (
	"context"
	"sync"
	"uuid"

	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/figures/q"
	"github.com/grodt-app/grodt/internal/fx"
)

// Memo holds the quote series of instruments and the rate series of currencies in a server process's memory, each with
// the revision it was read at: quotesRev, raised
// with every write of an instrument's quotes, and fxRev, of a currency's rates. A request reads the revisions it needs
// in one query and reads again only the series whose revision changed, so the memo is never stale. It holds shared
// market data only. Safe for concurrent use; the zero Memo is empty.
//
// shortcut: never drops a series, so it holds at most every quoted instrument and every currency of the database;
// drop the least recently used when that outgrows the memory of a Pi.
type Memo struct {
	mu     sync.Mutex
	quotes map[uuid.UUID]memoed[[]Quote]
	rates  map[string]memoed[[]fx.Rate]
}

type memoed[T any] struct {
	rev    int64
	series T
}

// load returns every stored quote of the instruments ids, each ascending by date, and the stored rates of currencies.
// An instrument without quotesRev, or a currency without fxRev, has none: the prices and fx jobs, their only writers,
// write the revision with the first.
func (m *Memo) load(ctx context.Context, d *db.DB, ids []uuid.UUID, currencies []string) (map[uuid.UUID][]Quote, fx.Rates, error) {
	quoteRevs, rateRevs := map[uuid.UUID]int64{}, map[string]int64{}
	revs, err := q.New().QuoteRevisions(ctx, d, q.QuoteRevisionsParams{Currencies: currencies, Ids: ids})
	if err != nil {
		return nil, nil, err
	}
	for _, rev := range revs {
		if id, err := uuid.Parse(rev.Key); err == nil {
			quoteRevs[id] = rev.Rev
		} else {
			rateRevs[rev.Key] = rev.Rev
		}
	}

	m.mu.Lock()
	var staleIDs []uuid.UUID
	var staleCurrencies []string
	for id, rev := range quoteRevs {
		if q, ok := m.quotes[id]; !ok || q.rev != rev {
			staleIDs = append(staleIDs, id)
		}
	}
	for c, rev := range rateRevs {
		if r, ok := m.rates[c]; !ok || r.rev != rev {
			staleCurrencies = append(staleCurrencies, c)
		}
	}
	m.mu.Unlock()

	// Read outside the lock. A series written after its revision was read is kept under the older revision, so the
	// next request reads it again.
	var quotes map[uuid.UUID][]Quote
	var rates fx.Rates
	if len(staleIDs) > 0 {
		if quotes, err = loadQuotes(ctx, d, staleIDs); err != nil {
			return nil, nil, err
		}
	}
	if len(staleCurrencies) > 0 {
		if rates, err = fx.Load(ctx, d, staleCurrencies); err != nil {
			return nil, nil, err
		}
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.quotes == nil {
		m.quotes, m.rates = map[uuid.UUID]memoed[[]Quote]{}, map[string]memoed[[]fx.Rate]{}
	}
	// A request that read an older revision than another one stored keeps the newer series.
	for _, id := range staleIDs {
		if cur, ok := m.quotes[id]; !ok || cur.rev <= quoteRevs[id] {
			m.quotes[id] = memoed[[]Quote]{quoteRevs[id], quotes[id]}
		}
	}
	for _, c := range staleCurrencies {
		if cur, ok := m.rates[c]; !ok || cur.rev <= rateRevs[c] {
			m.rates[c] = memoed[[]fx.Rate]{rateRevs[c], rates[c]}
		}
	}
	outQuotes, outRates := map[uuid.UUID][]Quote{}, fx.Rates{}
	for id := range quoteRevs {
		outQuotes[id] = m.quotes[id].series
	}
	for c := range rateRevs {
		outRates[c] = m.rates[c].series
	}
	return outQuotes, outRates, nil
}
