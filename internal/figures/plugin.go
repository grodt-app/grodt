package figures

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"log/slog"
	"maps"
	"slices"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/sdk"
)

// Valuer asks the plugin plugin, which owns the instrument kind kind, to value req for owner, and returns its answer,
// or an error that says, naming the plugin, why there is none: it is not enabled, not running, did not answer in
// time, or failed.
type Valuer func(ctx context.Context, owner uuid.UUID, plugin, kind string, req sdk.ValuationRequest) (sdk.ValuationResult, error)

// pluginValues are what a book's calls to the plugin of one kind answered: the dates it was asked for, and on each,
// the value of each position, or why it has none.
type pluginValues struct {
	dates   map[string]bool
	results map[positionOn]valueOrWhy
}

type positionOn struct {
	Key
	date string
}

type valueOrWhy struct {
	value decimal.Decimal
	why   string
}

// Ask says that the book will be asked for figures on dates too, such as a chart's, besides its own date, so that its
// one call to the plugin of each plugin-valued kind it holds asks for them all. A date asked for later costs a call
// of its own.
func (b *Book) Ask(dates ...string) { b.asked = append(b.asked, dates...) }

// Unvalued says why the plugin of the instrument id's kind gave it no value in a figure the book computed, "" when it
// gave one or values no kind of it, or b is nil.
func (b *Book) Unvalued(id uuid.UUID) string {
	if b == nil {
		return ""
	}
	return b.why[id]
}

// pluginValue is the value of the position k of an instrument of kind, valued by plugin, at the end of date, in its
// instrument's currency, or why it has none. The first value it needs of a kind asks the plugin for every position of
// the kind in the book, on every date asked for (Ask), the book's date and date, in one call; a date not asked for
// before costs another.
func (b *Book) pluginValue(kind, plugin string, k Key, date string) (decimal.Decimal, string) {
	pv := b.valued[kind]
	if pv == nil {
		pv = &pluginValues{dates: map[string]bool{}, results: map[positionOn]valueOrWhy{}}
		if b.valued == nil {
			b.valued = map[string]*pluginValues{}
		}
		b.valued[kind] = pv
	}
	if !pv.dates[date] {
		b.callPlugin(kind, plugin, pv, date)
	}
	r, ok := pv.results[positionOn{k, date}]
	if !ok { // a position with no lot, which has no units to value
		return decimal.Zero, ""
	}
	return r.value, r.why
}

// callPlugin asks plugin to value every position of kind in the book on date and on each date asked for that pv has
// not been asked, and records its answer in pv.
func (b *Book) callPlugin(kind, plugin string, pv *pluginValues, date string) {
	dates := []string{date}
	pv.dates[date] = true
	for _, d := range append([]string{b.Date}, b.asked...) {
		if !pv.dates[d] && d <= b.Date {
			pv.dates[d] = true
			dates = append(dates, d)
		}
	}
	slices.Sort(dates)
	var keys []Key
	for k, p := range b.state.Positions {
		if i, ok := b.byID[k.Instrument]; ok && i.Kind == kind && len(p.history) > 0 {
			keys = append(keys, k)
		}
	}
	slices.SortFunc(keys, byPosition)
	req := sdk.ValuationRequest{Dates: dates, Positions: make([]sdk.Position, len(keys))}
	histories := make([][]*lotRecord, len(keys))
	for n, k := range keys {
		histories[n] = b.state.Positions[k].sortedHistory()
	}
	created, err := creationKeys(b.keys, plugin, slices.Concat(histories...))
	var res sdk.ValuationResult
	if err == nil {
		for n, k := range keys {
			req.Positions[n] = position(b.byID[k.Instrument], k, histories[n], created)
		}
		res, err = b.value(b.ctx, b.owner, plugin, kind, req)
	}
	fits := err == nil && len(res.Values) == len(keys) && (res.Errors == nil || len(res.Errors) == len(keys))
	for n := 0; fits && n < len(keys); n++ {
		fits = len(res.Values[n]) == len(dates)
	}
	for n, k := range keys {
		logged := false
		for j, d := range dates {
			var r valueOrWhy
			switch {
			case err != nil:
				r.why = err.Error()
			case !fits:
				r.why = plugin + " answered values that do not fit what it was asked"
			case res.Values[n][j] == nil:
				r.why = plugin + " cannot value it"
				if res.Errors != nil && res.Errors[n] != "" {
					r.why += " (" + res.Errors[n] + ")"
				}
			case res.Values[n][j].IsNegative(): // malformed: a holding is worth zero at worst
				r.why = plugin + " answered a value below zero"
				if !logged {
					slog.Warn("a plugin answered a value below zero", "plugin", plugin, "kind", kind,
						"instrument", k.Instrument.String(), "date", d, "value", res.Values[n][j].String())
					logged = true
				}
			default:
				r.value = *res.Values[n][j]
			}
			pv.results[positionOn{k, d}] = r
		}
	}
}

// sortedHistory is every lot that came into p, the oldest first: by opening date, then in the order of the rows that
// opened them.
func (p *Position) sortedHistory() []*lotRecord {
	history := slices.Clone(p.history)
	slices.SortStableFunc(history, func(a, b *lotRecord) int { return cmp.Or(cmp.Compare(a.Opened, b.Opened), cmp.Compare(a.seq, b.seq)) })
	return history
}

// keysOf reads the creation keys of rows ids that plugin's batches created (ledger.Ledger.CreationKeys, for the
// book's owner).
type keysOf func(plugin string, ids []uuid.UUID) (map[uuid.UUID]string, error)

// creationKeys are the keys that plugin's batches created the rows that opened records under, by row, read with read;
// none when read is nil.
func creationKeys(read keysOf, plugin string, records []*lotRecord) (map[uuid.UUID]string, error) {
	if read == nil || len(records) == 0 {
		return nil, nil
	}
	ids := make([]uuid.UUID, len(records))
	for n, r := range records {
		ids[n] = r.opener
	}
	slices.SortFunc(ids, func(a, b uuid.UUID) int { return bytes.Compare(a[:], b[:]) })
	keys, err := read(plugin, slices.Compact(ids))
	if err != nil {
		slog.Error("the creation keys of a plugin's lots could not be read", "plugin", plugin, "err", err)
		return nil, errors.New("the core could not read the lots of " + plugin)
	}
	return keys, nil
}

// position is the position k of the instrument i, as its plugin is sent it, with the lots of records, in their order:
// each with the key its row was created under, from keys, "" for none.
func position(i api.Instrument, k Key, records []*lotRecord, keys map[uuid.UUID]string) sdk.Position {
	out := sdk.Position{InstrumentID: i.ID.String(), Symbol: i.Symbol, Currency: i.Currency, AccountID: k.Account.String(),
		Lots: make([]sdk.Lot, 0, len(records))}
	if id := k.PortfolioID(); id != nil {
		out.PortfolioID = id.String()
	}
	for _, r := range records {
		lot := sdk.Lot{Transaction: r.opener.String(), Key: keys[r.opener], Opened: r.Opened, Since: r.since, Quantity: r.Quantity,
			Price: r.Price, Cost: r.Cost, Closes: make([]sdk.LotClose, len(r.closes))}
		for n, c := range r.closes {
			lot.Closes[n] = sdk.LotClose{Date: c.date, Quantity: c.quantity}
		}
		out.Lots = append(out.Lots, lot)
	}
	return out
}

// pluginKinds are the kinds valued by their plugin among instruments, with that plugin, by kind, read with read when
// any instrument is of a kind other than the core's own.
func pluginKinds(instruments []api.Instrument, read func() (map[string]string, error)) (map[string]string, error) {
	if !slices.ContainsFunc(instruments, func(i api.Instrument) bool { return i.Kind != "equity" }) {
		return nil, nil
	}
	kinds, err := read()
	maps.DeleteFunc(kinds, func(kind, _ string) bool {
		return !slices.ContainsFunc(instruments, func(i api.Instrument) bool { return i.Kind == kind })
	})
	return kinds, err
}
