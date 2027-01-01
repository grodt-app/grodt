package prices

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/jobs"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/prices/q"
	"github.com/grodt-app/grodt/sdk"
)

// staleAfter is how many days older than the user's today the latest rate or a held instrument's last quote may be
// before it is stale.
const staleAfter = 5

// Window returns the day from to ask a market-data provider for and the day keep from which its quotes are stored,
// for the equity whose last stored quote is the day last ("" for none) fetched on or before its day when open is true:
// from is 10 days before last, so that a split listed late, or the price jump across it, is in the answer; keep is
// last when it was open, else the day after; both are "" without a quote.
func Window(last string, open bool) (from, keep string) {
	if last == "" {
		return "", ""
	}
	d, err := time.Parse(time.DateOnly, last)
	if err != nil {
		return "", ""
	}
	from = d.AddDate(0, 0, -10).Format(time.DateOnly)
	if open {
		return from, last
	}
	return from, d.AddDate(0, 0, 1).Format(time.DateOnly)
}

// DataStatus returns how fresh the stored market data is, over the rows a handler loaded: latest is the latest stored
// rate date, fresh each instrument's freshness, instruments the user's instruments, and jobList the jobs they see.
// timeZone is the user's IANA time zone (nil for none), and now the time the status is for.
func DataStatus(latest *string, fresh map[uuid.UUID]Freshness, instruments []api.Instrument, jobList []api.Job,
	timeZone *string, now time.Time) api.DataStatus {
	cutoff := "" // every date is after it while the user has no time zone
	if timeZone != nil {
		if loc, err := time.LoadLocation(*timeZone); err == nil {
			today := now.In(loc).Format(time.DateOnly)
			d, _ := time.Parse(time.DateOnly, today)
			cutoff = d.AddDate(0, 0, -staleAfter).Format(time.DateOnly)
		}
	}
	status := api.DataStatus{FXDate: latest, Quotes: []api.KindQuotes{}, Stale: latest != nil && *latest < cutoff}
	kinds := map[string]int{} // index in status.Quotes
	for _, in := range instruments {
		f := fresh[in.ID]
		k, seen := kinds[in.Kind]
		if !seen {
			k, kinds[in.Kind] = len(status.Quotes), len(status.Quotes)
			status.Quotes = append(status.Quotes, api.KindQuotes{Kind: in.Kind, NeedsSymbol: []api.Instrument{}})
		}
		q := &status.Quotes[k]
		if f.Held && f.Last != nil && (q.OldestDate == nil || *f.Last < *q.OldestDate) {
			q.OldestDate = f.Last
		}
		if f.NeedsSymbol {
			q.NeedsSymbol = append(q.NeedsSymbol, in)
		}
		if in.Kind == ledger.Equity { // the flat fields of every equity the user sees, held or not
			if f.NeedsSymbol {
				status.NeedsSymbol++
			}
			if f.Last != nil && (status.QuoteDate == nil || *f.Last < *status.QuoteDate) {
				status.QuoteDate = f.Last
			}
		}
	}
	slices.SortFunc(status.Quotes, func(a, b api.KindQuotes) int { return strings.Compare(a.Kind, b.Kind) })
	for _, q := range status.Quotes {
		status.Stale = status.Stale || q.OldestDate != nil && *q.OldestDate < cutoff
	}
	for _, j := range jobList {
		if j.Active == nil && j.Last != nil && j.Last.State == jobs.StateFailed { // its newest run failed, as /health counts
			status.FailedJobs++
		}
	}
	return status
}

// CodeTarget returns the instrument that id names and whether it is an equity: false when it names none. It is the read
// behind PUT /provider-codes.
func CodeTarget(ctx context.Context, d db.Querier, id string) (uuid.UUID, bool, error) {
	parsed, err := uuid.Parse(id)
	if err != nil {
		return uuid.UUID{}, false, nil
	}
	ok, err := q.New().IsEquity(ctx, d, parsed)
	if err != nil {
		return uuid.UUID{}, false, err
	}
	return parsed, ok != 0, nil
}

// CheckCode returns req with its code trimmed and the message for each field of PUT /provider-codes that breaks a rule,
// keyed as the request's fields are: nil when it may be set. equity says whether the request's instrument is an equity,
// and providers are the enabled market-data providers.
func CheckCode(req api.ProviderCodeSet, equity bool, providers []api.MarketDataProvider) (api.ProviderCodeSet, map[string]string) {
	req.Code = strings.TrimSpace(req.Code)
	fields := map[string]string{}
	if !equity {
		fields["instrumentId"] = "There is no such equity."
	}
	if !slices.ContainsFunc(providers, func(p api.MarketDataProvider) bool { return p.ID == req.ProviderID }) {
		fields["providerId"] = "Choose an enabled market-data provider."
	}
	if utf8.RuneCountInString(req.Code) > 100 || strings.ContainsFunc(req.Code, unicode.IsControl) {
		fields["code"] = "Use at most 100 characters, or none to remove the code."
	}
	if len(fields) == 0 {
		return req, nil
	}
	return req, fields
}

// Order returns providers in the user's order: those position names first, by position, then the rest by id.
func Order(providers []api.MarketDataProvider, position map[string]int) []api.MarketDataProvider {
	slices.SortFunc(providers, func(a, b api.MarketDataProvider) int {
		pa, oka := position[a.ID]
		pb, okb := position[b.ID]
		if oka != okb {
			if oka {
				return -1
			}
			return 1
		}
		return cmp.Or(cmp.Compare(pa, pb), strings.Compare(a.ID, b.ID))
	})
	return providers
}

// providerOrderRule is the rule of a provider order that names a provider twice, one that is not enabled, or not all.
const providerOrderRule = "List each enabled market-data provider exactly once."

// CheckOrder returns the message for ids, the user's new order of the market-data providers, keyed "ids": each
// enabled provider exactly once. nil when it is.
func CheckOrder(ids []string, providers []api.MarketDataProvider) map[string]string {
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] || !slices.ContainsFunc(providers, func(p api.MarketDataProvider) bool { return p.ID == id }) {
			break
		}
		seen[id] = true
	}
	if len(seen) != len(ids) || len(seen) != len(providers) {
		return map[string]string{"ids": providerOrderRule}
	}
	return nil
}

// CheckQuery says whether q, trimmed, has 1 to 100 characters.
func CheckQuery(q string) bool {
	q = strings.TrimSpace(q)
	return q != "" && utf8.RuneCountInString(q) <= 100
}

// ErrNoProvider is Search's error when there is no market-data provider to ask: a handler answers 503.
var ErrNoProvider = errors.New("no market-data provider is enabled")

// AllProvidersFailed is Search's error when every market-data provider failed: Last is the last failure and PluginID
// its plugin.
type AllProvidersFailed struct {
	Last     error
	PluginID string
}

func (e *AllProvidersFailed) Error() string {
	return "every market-data provider failed; the last: " + e.Last.Error()
}

func (e *AllProvidersFailed) Unwrap() error { return e.Last }

// Search asks the market-data providers ids, in the user's order, through call for the equities q finds, and returns
// the candidates of the first that finds any, and its id; none found gives no id and an empty list. ErrNoProvider says
// there is none, and *AllProvidersFailed that every one failed.
func Search(ctx context.Context, ids []string, call func(ctx context.Context, plugin, handler string, body []byte) ([]byte, error),
	q string) (string, []api.InstrumentCandidate, error) {
	if len(ids) == 0 {
		return "", nil, ErrNoProvider
	}
	body, _ := json.Marshal(q)
	answered := false // by any provider, with or without candidates
	var last error
	var lastID string
	for _, id := range ids {
		plugin, key, _ := strings.Cut(id, ".")
		out, err := call(ctx, plugin, "market-data/"+key+"/search", body)
		var found []sdk.Candidate
		if err == nil {
			err = json.Unmarshal(out, &found)
		}
		if err != nil {
			slog.Warn("a market-data provider failed to search", "provider", id, "err", err)
			last, lastID = err, plugin
			continue
		}
		answered = true
		items := []api.InstrumentCandidate{}
		for _, c := range found {
			if candidate, ok := ledger.NormalEquity(api.InstrumentCandidate{Symbol: c.Symbol, Exchange: c.Exchange, Currency: c.Currency, Name: c.Name}); ok {
				items = append(items, candidate)
			}
		}
		if len(items) > 0 {
			return id, items, nil
		}
	}
	if !answered {
		return "", nil, &AllProvidersFailed{Last: last, PluginID: lastID}
	}
	return "", []api.InstrumentCandidate{}, nil
}

// CheckQuoteRange returns "from", "to" or "" for the query parameter of GET /instruments/{id}/quotes that is not a date
// as YYYY-MM-DD; a nil string is an absent parameter.
func CheckQuoteRange(from, to *string) string {
	if from != nil && !api.IsDate(*from) {
		return "from"
	}
	if to != nil && !api.IsDate(*to) {
		return "to"
	}
	return ""
}
