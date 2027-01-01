package figures

import (
	"cmp"
	"context"
	"slices"
	"sort"
	"strings"
	"unicode"
	"uuid"

	"github.com/shopspring/decimal"
	"golang.org/x/text/runes"
	"golang.org/x/text/transform"
	"golang.org/x/text/unicode/norm"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/figures/q"
	"github.com/grodt-app/grodt/internal/fx"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/splits"
)

// Reader reads figures from one database's facts: the steps of "Reading a figure" in the design, for one date.
type Reader struct {
	DB     *db.DB
	Ledger *ledger.Ledger
	Memo   *Memo // the server's: the quote and rate series it holds
	Value  Valuer
	// AssetClass is the asset class the manifest of the plugin plugin gives its kind kind, one of sdk.AssetClasses:
	// "other" when it gives none or the plugin is not in the plugin folder. Nil counts every plugin's kind as other.
	AssetClass func(plugin, kind string) string
}

// Valued is a holding of a scope, with its instrument as the owner sees it, valued. CheckSplit says that
// one of the instrument's listed splits waits for the owner.
type Valued struct {
	Instrument api.Instrument
	Holding    *Holding
	Valuation
	CheckSplit bool
}

// Scope picks the places of a ledger that figures are computed for, a place being a Key without an instrument: an
// account and a portfolio label. Everything, a brokerage, an account and a portfolio are each a set of places.
type Scope func(Key) bool

// Book is an owner's ledger replayed to the end of one date, with the market data that values it. A screen reads it
// once and asks it for the figures and the holdings of each scope it shows.
type Book struct {
	Date        string
	rows        []api.Transaction // in replay order, up to the date
	state       State
	in          map[Key]bool // the places where the scope Read was given has a row
	instruments []api.Instrument
	quotes      map[uuid.UUID][]Quote
	rates       fx.Rates
	found       map[[3]string]found // rate's answers, by from, to and date
	splits      map[uuid.UUID]splits.History
	splitRows   map[uuid.UUID][]splits.Row
	// The plugin valuation of kinds valued by their plugin (plugin.go), which a book of one request asks for with the
	// request's context, for its owner.
	ctx         context.Context
	owner       uuid.UUID
	value       Valuer
	keys        keysOf                           // the creation keys of the rows that opened lots, for the plugin valuing them
	kinds       map[string]string                // the plugin of each plugin-valued kind of the book's instruments
	class       func(plugin, kind string) string // Reader.AssetClass
	byID        map[uuid.UUID]api.Instrument     // the book's instruments of those kinds
	asked       []string                         // Ask's dates
	valued      map[string]*pluginValues         // by kind
	why         map[uuid.UUID]string             // Unvalued's, by instrument
	sums        map[sumsKey]sums                 // Holding.Value's memo
	splitChecks map[uuid.UUID]bool               // Valued.CheckSplit's memo, by instrument
}

type found struct {
	rate decimal.Decimal
	date string
	err  error
}

// rate is b.rates.Rate, each pair and date looked up once: a chart converts every open lot, sale and income on each
// of its dates, almost all at a rate already found. Not safe for concurrent use, as a book is one request's.
func (b *Book) rate(from, to, on string) (decimal.Decimal, string, error) {
	k := [3]string{from, to, on}
	f, ok := b.found[k]
	if !ok {
		f.rate, f.date, f.err = b.rates.Rate(from, to, on)
		if b.found == nil {
			b.found = map[[3]string]found{}
		}
		b.found[k] = f
	}
	return f.rate, f.date, f.err
}

// Read reads owner's ledger, only the rows naming instrument when it is not nil, replays it to the end of date
// (YYYY-MM-DD), and loads what values it in any of reporting: the quotes of each instrument it has a position in and
// the rates of every currency it names. Book.In is then the scope s.
func (r Reader) Read(ctx context.Context, owner uuid.UUID, s ledger.Scope, instrument *uuid.UUID, date string, reporting ...string) (*Book, error) {
	var rows []api.Transaction
	var picked []bool
	var err error
	// The whole ledger, as a screen reads it, is replayAll; a book of a scope, or of one instrument, replays its rows
	// with the scope's answer, as the empty scope picks every row.
	if s == (ledger.Scope{}) && instrument == nil {
		rows, picked, err = r.replayAll(ctx, owner)
	} else {
		rows, picked, err = r.Ledger.Replayed(ctx, owner, s, instrument)
	}
	if err != nil {
		return nil, err
	}
	b := &Book{Date: date, in: map[Key]bool{}}
	currencies := slices.Clone(reporting)
	for i, t := range rows {
		if t.Date > date {
			break
		}
		b.rows = rows[:i+1]
		if picked[i] {
			b.in[place(t)] = true
		}
		currencies = append(currencies, t.Amount.Currency)
	}
	if b.instruments, err = r.Ledger.Instruments(ctx, owner); err != nil {
		return nil, err
	}
	b.ctx, b.owner, b.value, b.class = ctx, owner, r.Value, r.AssetClass
	b.byID, b.why = map[uuid.UUID]api.Instrument{}, map[uuid.UUID]string{}
	b.keys = r.creationKeysOf(ctx, owner)
	if b.kinds, err = pluginKinds(b.instruments, func() (map[string]string, error) { return r.Ledger.PluginKinds(ctx) }); err != nil {
		return nil, err
	}
	b.splitRows = ledger.SplitRows(rows)
	for _, i := range b.instruments {
		if _, ok := b.kinds[i.Kind]; ok {
			delete(b.splitRows, i.ID)
		}
	}
	if b.splits, err = splits.Decided(ctx, r.DB, owner, b.splitRows); err != nil {
		return nil, err
	}
	b.state = Replay(b.rows, []string{date}, b.splits)[0]
	var ids []uuid.UUID
	for _, i := range b.instruments {
		if _, ok := b.kinds[i.Kind]; ok {
			b.byID[i.ID] = i
		}
		if _, traded := b.state.Trades[i.ID]; traded { // it has a position with units, or had
			ids = append(ids, i.ID)
			currencies = append(currencies, i.Currency)
		}
	}
	b.quotes, b.rates, err = r.Memo.load(ctx, r.DB, ids, currencies)
	return b, err
}

// In says whether the scope the book was read with picks the place k: whether it has a row there.
func (b *Book) In(k Key) bool { return b.in[k] }

// Splits returns the history of the instrument id: its splits, how the applied ones stand for the book's owner, and
// which of them the owner kept.
func (b *Book) Splits(id uuid.UUID) splits.History { return b.splits[id] }

// SplitRows returns the unit rows of the instrument id on every date, as the splits were decided on.
func (b *Book) SplitRows(id uuid.UUID) []splits.Row { return b.splitRows[id] }

// SplitCheck returns what waits for the owner on split s of h, "" when nothing does: "asking" for a split that asks;
// "adjusted", "added" or "conflict" for an applied one as it stands; and "adjusted" for one that counts with some
// adjusted rows dated before it that the owner has not kept.
func SplitCheck(h splits.History, rows []splits.Row, s splits.Split) string {
	if s.Status == splits.Asking {
		return "asking"
	}
	if s.Status != splits.Applied {
		return ""
	}
	switch h.Decision.Standing[s.ID] {
	case splits.Adjusted:
		return "adjusted"
	case splits.Added:
		return "added"
	case splits.Conflict:
		return "conflict"
	case splits.Counts:
		if !h.Kept[s.ID] && len(AdjustedBefore(h, rows, s)) > 0 {
			return "adjusted"
		}
	}
	return ""
}

// AdjustedBefore returns the trades of h's decision whose rows are dated before s, oldest first.
func AdjustedBefore(h splits.History, rows []splits.Row, s splits.Split) []splits.Trade {
	byID := make(map[uuid.UUID]splits.Row, len(rows))
	for _, r := range rows {
		byID[r.ID] = r
	}
	var out []splits.Trade
	dates := map[uuid.UUID]string{}
	for _, t := range h.Decision.Adjusted {
		r, ok := byID[t.Row]
		if !ok || r.Date >= s.Date {
			continue
		}
		out = append(out, t)
		dates[t.Row] = r.Date
	}
	sort.SliceStable(out, func(i, j int) bool { return dates[out[i].Row] < dates[out[j].Row] })
	return out
}

// splitCheck says whether one of the instrument id's listed splits waits for the owner, computed once per instrument
// and book.
func (b *Book) splitCheck(id uuid.UUID) bool {
	if v, ok := b.splitChecks[id]; ok {
		return v
	}
	if b.splitChecks == nil {
		b.splitChecks = map[uuid.UUID]bool{}
	}
	h, rows := b.Splits(id), b.SplitRows(id)
	need := false
	for _, s := range h.Listed(rows) {
		if SplitCheck(h, rows, s) != "" {
			need = true
			break
		}
	}
	b.splitChecks[id] = need
	return need
}

// place is the place of the row t: its account and portfolio.
func place(t api.Transaction) Key {
	k := keyOf(t)
	k.Instrument = uuid.UUID{}
	return k
}

// Holdings returns the holdings of the scope in, valued in their instruments' currencies and in reporting: by name
// ignoring case and accents, then symbol. A holding is listed while a position of it in the scope has a row, so one
// sold off is listed with no units.
func (b *Book) Holdings(in Scope, reporting string) []Valued {
	return b.holdings(b.state, in, reporting)
}

// nameKey is s as holdings sort by it: in lower case with its accents removed, so that "iShares" sorts among the I's
// and "Ásványi" among the A's.
func nameKey(s string) string {
	folded, _, _ := transform.String(transform.Chain(norm.NFD, runes.Remove(runes.In(unicode.Mn))), s)
	return strings.ToLower(folded)
}

// holdings are the holdings of the scope in, in the state s, valued at the end of its date, as Book.Holdings lists them.
func (b *Book) holdings(s State, in Scope, reporting string) []Valued {
	holdings := s.Holdings(in)
	out := make([]Valued, 0, len(holdings))
	for _, i := range b.instruments {
		if h := holdings[i.ID]; h != nil {
			out = append(out, b.valueHolding(s, i, h, reporting))
		}
	}
	slices.SortStableFunc(out, func(a, b Valued) int {
		return cmp.Or(cmp.Compare(nameKey(a.Instrument.Name), nameKey(b.Instrument.Name)),
			cmp.Compare(a.Instrument.Name, b.Instrument.Name), cmp.Compare(a.Instrument.Symbol, b.Instrument.Symbol))
	})
	return out
}

// valueHolding is the holding h of the instrument i, in the state s, valued at the end of its date in i's currency and
// in reporting: by its kind's plugin, or for any other kind, from its quotes or its latest trade.
func (b *Book) valueHolding(s State, i api.Instrument, h *Holding, reporting string) Valued {
	if b.sums == nil {
		b.sums = map[sumsKey]sums{}
	}
	if plugin, ok := b.kinds[i.Kind]; ok {
		v := h.valueBy(s.Date, i.Currency, reporting, func(p *Position) (decimal.Decimal, string) {
			return b.pluginValue(i.Kind, plugin, p.Key, s.Date)
		}, b.rate, b.sums)
		v.Plugin = plugin
		if v.Unvalued != "" && b.why[i.ID] == "" {
			b.why[i.ID] = v.Unvalued
		}
		return Valued{Instrument: i, Holding: h, Valuation: v, CheckSplit: b.splitCheck(i.ID)}
	}
	var trade *Trade
	if t, ok := s.Trades[i.ID]; ok {
		trade = &t
	}
	return Valued{Instrument: i, Holding: h,
		Valuation:  h.Value(s.Date, i.Currency, reporting, b.quotes[i.ID], trade, b.Splits(i.ID), b.rate, b.sums),
		CheckSplit: b.splitCheck(i.ID)}
}

// loadQuotes returns the stored quotes of the instruments ids, each ascending by date; Memo holds them.
func loadQuotes(ctx context.Context, d *db.DB, ids []uuid.UUID) (map[uuid.UUID][]Quote, error) {
	rows, err := q.New().Quotes(ctx, d, ids)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID][]Quote{}
	for _, row := range rows {
		out[row.InstrumentID] = append(out[row.InstrumentID], Quote{row.Date, row.Price.Decimal})
	}
	return out, nil
}
