// Package prices is the core's quotes store and its prices job: the prices of equities, fetched
// from the market-data providers in the user's order and stored per instrument and day with the provider that
// delivered them, and the provider codes a user sets. It is the only writer of quotes, instrument_prices
// and provider_codes. The job stores the stock splits a provider reports, and marks an equity's quotes as traded
// (as_traded) when a provider that reports splits stored them as traded: one whose stored quotes are not known to be
// as traded is asked again for its whole history, and its stored quotes are dropped when a reported split is after
// their oldest day.
package prices

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/jobs"
	"github.com/grodt-app/grodt/internal/prices/q"
	"github.com/grodt-app/grodt/internal/splits"
	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/wire"
)

// Schedule and TimeZone of the prices job: weekdays after the markets close, New York's included.
const (
	Schedule = "0 22 * * 1-5"
	TimeZone = "UTC"
)

// NewOnly is the arguments of a run queued for the equities never looked at yet, such as one just added: it leaves
// the others alone, whose prices a run asked for not long ago.
var NewOnly = json.RawMessage(`{"new":true}`)

// held is the condition that the instrument i is an equity the prices job fetches: one any user's ledger names, or any
// user added. Whether anyone still holds a positive quantity of it is not asked. Codes builds its own statement with it,
// as sqlc's parser refuses the ordered JSON array it builds; queries.sql writes the same condition out for NextEquity and
// EquitySummary.
const held = `i.kind = 'equity' AND (EXISTS (SELECT 1 FROM transactions t WHERE t.instrument_id = i.id)
	OR EXISTS (SELECT 1 FROM instrument_additions a WHERE a.instrument_id = i.id))`

// Job is the core's prices job. Each call takes one held equity the run has not looked at, and asks the market-data
// providers, in the user's order, for its prices from 10 days before its last stored quote, or from any day when it has
// none (all they have for one with none). The days stored are the last quote's day when it was fetched on or before
// that day, else the day after; quotes of earlier days in the answer are dropped, so that they neither fail the check
// nor replace another provider's price. The first provider whose code for it (a user's, or the provider's own) is
// known answers, falling back to the next when one fails. An answer that reports splits stores them and marks the
// equity's quotes as traded, storing quotes from such a provider only when they are as traded: when the equity's
// stored quotes are not known to be as traded but it has some, the same provider is asked again for everything (from
// ""), and all its stored quotes are dropped first when a reported split is dated after their oldest day. An answer
// with no quotes at all only marks the equity checked, leaving as_traded as it is.
// A run looks at every held equity not looked at since the run was created, or, with NewOnly, never.
type Job struct {
	DB *db.DB
	// Now is the clock the job decides by; nil means time.Now. Tests fix it.
	Now func() time.Time
	// Providers are the enabled market-data providers, in the user's order.
	Providers func(ctx context.Context) ([]api.MarketDataProvider, error)
	// Call calls the handler of the plugin, for the whole installation, and returns its JSON answer.
	Call func(ctx context.Context, plugin, handler string, body []byte) ([]byte, error)
}

// now is the time the job decides by: Now, or the real clock without it.
func (j *Job) now() time.Time {
	if j.Now != nil {
		return j.Now()
	}
	return time.Now()
}

// equity is the held equity a call looks at.
type equity struct {
	id                               uuid.UUID
	symbol, exchange, currency, name string
	last                             *time.Time // its last stored quote's date
	oldest                           string     // its oldest stored quote's date ("" without one)
	open                             bool       // that quote was fetched on or before its date (UTC), maybe before the close
	failed                           bool       // every provider failed for it already in this run
	asTraded                         bool       // its stored quotes came from a provider that reports splits
}

// Run is the job's handler. It looks at one held equity the run has not looked at and asks the market-data providers
// in the user's order for its prices, storing what the first that answers delivers (Job says what is asked, stored
// and reported). It returns Continue after one equity, Done with a summary when none remain, and NotReady while a
// provider throttles it. Nothing is stored from a call that fails or waits.
func (j *Job) Run(ctx context.Context, c jobs.Call) (jobs.Result, error) {
	providers, err := j.Providers(ctx)
	if err != nil {
		return jobs.Result{}, err
	}
	if len(providers) == 0 {
		return jobs.Done("No market-data provider is enabled."), nil
	}
	var args struct {
		New bool `json:"new"`
	}
	if len(c.Args) > 0 {
		if err := json.Unmarshal(c.Args, &args); err != nil {
			return jobs.Result{}, err
		}
	}
	var e equity
	// One that failed last comes after the others, so that it does not hold them up.
	next, err := q.New().NextEquity(ctx, j.DB, q.NextEquityParams{Created: &db.Time{Time: c.Created}, NewOnly: args.New})
	if errors.Is(err, db.ErrNoRows) {
		return j.done(ctx, c.Created)
	} else if err != nil {
		return jobs.Result{}, err
	}
	e.id, e.symbol, e.currency, e.name = next.ID, next.Symbol, next.Currency, next.Name
	if next.Exchange != nil {
		e.exchange = *next.Exchange
	}
	if next.Date != nil {
		last, err := time.Parse(time.DateOnly, *next.Date)
		if err != nil {
			return jobs.Result{}, err
		}
		e.last = &last
	}
	e.oldest, e.open, e.failed, e.asTraded = next.Oldest, next.Open != 0, next.Failed != 0, next.AsTraded != 0
	codes := map[string]string{}
	codeRows, err := q.New().ProviderCodes(ctx, j.DB, e.id)
	if err != nil {
		return jobs.Result{}, err
	}
	for _, row := range codeRows {
		codes[row.ProviderID] = row.Code
	}
	last := ""
	if e.last != nil {
		last = e.last.Format(time.DateOnly)
	}
	from, windowKeep := Window(last, e.open)
	var failures []string
	for _, p := range providers {
		keep := windowKeep
		key := strings.TrimPrefix(p.ID, p.PluginID+".")
		code, ok := codes[p.ID]
		if !ok {
			if code, ok, err = j.code(ctx, p, key, e); err != nil {
				failures = append(failures, p.Name+": "+err.Error())
				continue
			}
		}
		if !ok {
			continue
		}
		h, err := j.history(ctx, p, key, code, from)
		if err != nil {
			failures = append(failures, p.Name+": "+err.Error())
			continue
		}
		if h.RetryAt != nil {
			return jobs.NotReady(*h.RetryAt, p.Name+": "+h.Reason), nil
		}
		deleteFirst := false
		if h.Splits != nil && !e.asTraded && e.last != nil {
			h, deleteFirst, err = j.refetch(ctx, p, key, code, h, e.oldest)
			if err != nil {
				failures = append(failures, p.Name+": "+err.Error())
				continue
			}
			if h.RetryAt != nil {
				return jobs.NotReady(*h.RetryAt, p.Name+": "+h.Reason), nil
			}
			keep = ""
		}
		dates, prices, err := checkQuotes(kept(h.Quotes, keep), keep, j.now())
		if err != nil {
			failures = append(failures, p.Name+": "+err.Error())
			continue
		}
		if err := j.put(ctx, putParams{ID: e.id, Provider: p.ID, Dates: dates, Prices: prices,
			Delete: deleteFirst, Splits: reported(h.Splits), AsTraded: h.Splits != nil}); err != nil {
			return jobs.Result{}, err
		}
		return jobs.Continue(nil, 0), nil
	}
	listing := e.symbol + " on " + e.exchange
	if len(failures) > 0 && e.failed {
		// Its one retry in this run failed too: the run goes on, and says so when it is done.
		if err := q.New().CheckEquity(ctx, j.DB, q.CheckEquityParams{CheckedAt: &db.Time{Time: j.now()}, InstrumentID: e.id}); err != nil {
			return jobs.Result{}, err
		}
		return jobs.Continue(nil, 0), nil
	}
	if len(failures) > 0 {
		// The scheduler retries after its backoff; the others are looked at first.
		if err := q.New().FailEquity(ctx, j.DB, q.FailEquityParams{InstrumentID: e.id, FailedAt: &db.Time{Time: j.now()}}); err != nil {
			return jobs.Result{}, err
		}
		return jobs.Result{}, fmt.Errorf("no provider delivered the prices of %s: %s", listing, strings.Join(failures, "; "))
	}
	// No provider can map it: it needs a symbol, and is skipped until a user sets a code or a run finds one that can.
	if err := q.New().NeedSymbol(ctx, j.DB, q.NeedSymbolParams{InstrumentID: e.id, CheckedAt: &db.Time{Time: j.now()}}); err != nil {
		return jobs.Result{}, err
	}
	return jobs.Continue(nil, 0), nil
}

// code asks the provider p (key, in its plugin) for its code for e: ok false when it cannot serve it.
func (j *Job) code(ctx context.Context, p api.MarketDataProvider, key string, e equity) (string, bool, error) {
	body, _ := json.Marshal(sdk.Instrument{Symbol: e.symbol, Exchange: e.exchange, Currency: e.currency, Name: e.name})
	out, err := j.Call(ctx, p.PluginID, "market-data/"+key+"/code", body)
	if err != nil {
		return "", false, err
	}
	var code *string
	if err := json.Unmarshal(out, &code); err != nil {
		return "", false, fmt.Errorf("its code is not a string: %w", err)
	}
	if code == nil || *code == "" {
		return "", false, nil
	}
	return *code, true, nil
}

// history asks the provider p (key, in its plugin) for the prices of code from the day from ("" for all).
func (j *Job) history(ctx context.Context, p api.MarketDataProvider, key, code, from string) (wire.History, error) {
	var h wire.History
	body, _ := json.Marshal(wire.HistoryRequest{Code: code, From: from})
	out, err := j.Call(ctx, p.PluginID, "market-data/"+key+"/history", body)
	if err != nil {
		return h, err
	}
	if err := json.Unmarshal(out, &h); err != nil {
		return h, fmt.Errorf("its answer is not a history: %w", err)
	}
	return h, nil
}

// putParams is what put stores of one equity: its id, the provider whose answer these are, the quote days and their
// prices, whether to delete its stored quotes first, the splits the provider reported (nil when it reports none), and
// whether the quotes are as traded.
type putParams struct {
	ID       uuid.UUID
	Provider string
	Dates    []string
	Prices   []decimal.Decimal
	Delete   bool
	Splits   []splits.Reported
	AsTraded bool
}

// put stores the quotes (dates and prices) of the instrument id from the provider: each replaces that day's price when
// it or its provider differs. When Delete it deletes all the instrument's stored quotes first, raising its quotesRev
// like a changed quote. When the answer reported splits (Splits not nil) it reports them in the same transaction,
// skipping any the split store skips, and sets as_traded when AsTraded. The instrument is looked at now, needs no
// symbol and has not failed; its quotesRev is raised when any quote was written. One transaction.
func (j *Job) put(ctx context.Context, p putParams) error {
	return db.BeginFunc(ctx, j.DB, func(tx *db.Tx) error {
		now := j.now()
		var changed int64
		if p.Delete {
			n, err := q.New().DeleteQuotes(ctx, tx, p.ID)
			if err != nil {
				return err
			}
			changed += n
		}
		for i, date := range p.Dates {
			n, err := q.New().UpsertQuote(ctx, tx, q.UpsertQuoteParams{InstrumentID: p.ID, Date: date,
				Price: db.Decimal{Decimal: p.Prices[i]}, ProviderID: p.Provider, FetchedAt: db.Time{Time: now}})
			if err != nil {
				return err
			}
			changed += n
		}
		if p.Splits != nil {
			if _, err := splits.Report(ctx, tx, p.ID, p.Provider, p.Splits, now); err != nil {
				return err
			}
		}
		rev := int64(0)
		if changed > 0 {
			rev = 1
		}
		asTraded := int64(0)
		if p.AsTraded {
			asTraded = 1
		}
		return q.New().StoreQuotes(ctx, tx, q.StoreQuotesParams{InstrumentID: p.ID, Rev: rev,
			CheckedAt: &db.Time{Time: now}, AsTraded: asTraded})
	})
}

// Store stores the quotes of the instrument id from provider as the prices job does, in one transaction: for sample data, which no provider fetches.
func (j *Job) Store(ctx context.Context, id uuid.UUID, provider string, dates []string, prices []decimal.Decimal) error {
	return j.put(ctx, putParams{ID: id, Provider: provider, Dates: dates, Prices: prices})
}

// kept returns the quotes of an answer on or after the day keep ("" for all), dropping earlier days before checkQuotes
// so that they neither fail it nor replace another provider's price.
func kept(quotes []wire.Quote, keep string) []wire.Quote {
	if keep == "" {
		return quotes
	}
	out := make([]wire.Quote, 0, len(quotes))
	for _, q := range quotes {
		if q.Date >= keep {
			out = append(out, q)
		}
	}
	return out
}

// refetch asks the provider p (key, in its plugin) again for the whole history of code, after its first answer h
// reported splits for an equity whose stored quotes are not known to be as traded. It returns the answer to store,
// with h's splits when the second has none and an empty answer when the second has no quotes, and whether the equity's
// stored quotes must be deleted first because a reported split is dated after their oldest day, oldest. A throttled
// answer returns its RetryAt.
func (j *Job) refetch(ctx context.Context, p api.MarketDataProvider, key, code string, h wire.History, oldest string) (wire.History, bool, error) {
	all, err := j.history(ctx, p, key, code, "")
	if err != nil {
		return wire.History{}, false, err
	}
	if all.RetryAt != nil {
		return all, false, nil
	}
	if len(all.Quotes) == 0 {
		return wire.History{}, false, nil
	}
	if all.Splits == nil {
		all.Splits = h.Splits
	}
	deleteFirst := false
	for _, s := range *all.Splits {
		if api.IsDate(s.Date) && s.Date > oldest {
			deleteFirst = true
			break
		}
	}
	return all, deleteFirst, nil
}

// reported converts the splits a provider reported to the split store's Reported; nil stays nil.
func reported(in *[]wire.Split) []splits.Reported {
	if in == nil || *in == nil {
		return nil
	}
	out := make([]splits.Reported, len(*in))
	for i, s := range *in {
		out[i] = splits.Reported{Date: s.Date, New: s.New, Old: s.Old}
	}
	return out
}

// done finishes the run created at created with how the held equities stand. When every equity a provider maps
// failed in it, as in a provider outage, the call fails instead, and so does each retry, until the run fails.
func (j *Job) done(ctx context.Context, created time.Time) (jobs.Result, error) {
	counted, err := q.New().EquitySummary(ctx, j.DB, &db.Time{Time: created})
	if err != nil {
		return jobs.Result{}, err
	}
	n, needsSymbol, failed, unfetched := counted.N, counted.NeedsSymbol, counted.Failed, counted.Unfetched
	// The date aggregate is "" without a quote, the day's text otherwise.
	latest := counted.Latest
	summary := fmt.Sprintf("Equities: %d.", n)
	if latest != "" {
		summary += " Prices up to " + latest + "."
	}
	if needsSymbol > 0 {
		summary += fmt.Sprintf(" Needing a symbol: %d.", needsSymbol)
	}
	if failed > 0 {
		summary += fmt.Sprintf(" Failed: %d.", failed)
	}
	if failed > 0 && unfetched == n {
		return jobs.Result{}, fmt.Errorf("no provider delivered any prices: %s", summary)
	}
	return jobs.Done(summary), nil
}
