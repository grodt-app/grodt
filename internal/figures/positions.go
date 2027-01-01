package figures

import (
	"cmp"
	"context"
	"slices"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/sdk"
)

// Positions returns owner's positions that hold units at the end of date (YYYY-MM-DD) in the instruments of the kinds
// that belong to plugin, as the SDK's Call.Positions answers them: from the replay of owner's whole ledger that values
// them (Replay), each with only its lots still open then, as a valuation call sends them, by instrument, account and
// portfolio. No instrument of another kind is among them, an equity or another plugin's, nor another owner's.
func (r Reader) Positions(ctx context.Context, owner uuid.UUID, plugin, date string) ([]sdk.OpenPosition, error) {
	own, err := r.ownInstruments(ctx, owner, plugin)
	if err != nil {
		return nil, err
	}
	out := []sdk.OpenPosition{}
	if len(own) == 0 {
		return out, nil
	}
	rows, _, err := r.replayAll(ctx, owner)
	if err != nil {
		return nil, err
	}
	if after := slices.IndexFunc(rows, func(t api.Transaction) bool { return t.Date > date }); after >= 0 {
		rows = rows[:after]
	}
	state := Replay(rows, []string{date}, nil)[0]
	var held []*Position
	for k, p := range state.Positions {
		if _, ok := own[k.Instrument]; ok && p.Quantity().IsPositive() {
			held = append(held, p)
		}
	}
	slices.SortFunc(held, func(a, b *Position) int { return byPosition(a.Key, b.Key) })
	open := make([][]*lotRecord, len(held))
	for n, p := range held {
		for _, l := range p.Lots { // by opening date, then row: sortedHistory's order
			open[n] = append(open[n], l.rec)
		}
	}
	keys, err := creationKeys(r.creationKeysOf(ctx, owner), plugin, slices.Concat(open...))
	if err != nil {
		return nil, err
	}
	for n, p := range held {
		out = append(out, sdk.OpenPosition{Position: position(own[p.Instrument], p.Key, open[n], keys), Quantity: p.Quantity()})
	}
	return out, nil
}

// HeldInstruments returns the instruments of the kinds that belong to plugin that owner ever held, as the SDK's
// Call.HeldInstruments answers them, by symbol, then id: from the replay of owner's whole ledger that Positions reads,
// each with the date units of it first came into one of owner's positions and, once none are held, the date the last
// of them left. An instrument owner only added, or named only in an income, was never held, and is not among them; nor
// an instrument of another kind, an equity or another plugin's, nor another owner's.
func (r Reader) HeldInstruments(ctx context.Context, owner uuid.UUID, plugin string) ([]sdk.HeldInstrument, error) {
	own, err := r.ownInstruments(ctx, owner, plugin)
	if err != nil {
		return nil, err
	}
	out := []sdk.HeldInstrument{}
	if len(own) == 0 {
		return out, nil
	}
	all, _, err := r.replayAll(ctx, owner)
	if err != nil {
		return nil, err
	}
	rows := slices.DeleteFunc(all, func(t api.Transaction) bool {
		if t.InstrumentID == nil {
			return true
		}
		_, ok := own[*t.InstrumentID]
		return !ok
	})
	if len(rows) == 0 {
		return out, nil
	}
	state := Replay(rows, []string{rows[len(rows)-1].Date}, nil)[0]
	type span struct {
		first, last string
		quantity    decimal.Decimal
	}
	spans := map[uuid.UUID]*span{}
	for _, p := range state.Positions {
		for _, rec := range p.history { // every lot that came into the position, with each close of it there
			s := spans[p.Instrument]
			if s == nil {
				s = &span{first: rec.since}
				spans[p.Instrument] = s
			}
			s.first = min(s.first, rec.since)
			for _, c := range rec.closes {
				s.last = max(s.last, c.date)
			}
		}
		if s := spans[p.Instrument]; s != nil {
			s.quantity = s.quantity.Add(p.Quantity())
		}
	}
	for id, s := range spans {
		i := own[id]
		h := sdk.HeldInstrument{InstrumentID: id.String(), Kind: i.Kind, Symbol: i.Symbol, Currency: i.Currency, FirstHeld: s.first}
		if !s.quantity.IsPositive() {
			h.LastHeld = s.last
		}
		out = append(out, h)
	}
	slices.SortFunc(out, func(a, b sdk.HeldInstrument) int {
		return cmp.Or(cmp.Compare(a.Symbol, b.Symbol), cmp.Compare(a.InstrumentID, b.InstrumentID))
	})
	return out, nil
}

// replayAll replays owner's whole ledger, in the order figures replay it, and whether each row is in the empty scope
// (every row): what Positions, HeldInstruments and Read of the whole ledger read.
func (r Reader) replayAll(ctx context.Context, owner uuid.UUID) ([]api.Transaction, []bool, error) {
	return r.Ledger.Replayed(ctx, owner, ledger.Scope{}, nil)
}

// creationKeysOf reads the creation keys of rows through r's ledger, for owner.
func (r Reader) creationKeysOf(ctx context.Context, owner uuid.UUID) keysOf {
	return func(plugin string, ids []uuid.UUID) (map[uuid.UUID]string, error) {
		return r.Ledger.CreationKeys(ctx, owner, plugin, ids)
	}
}

// ownInstruments are the instruments owner's ledger has used or owner added that are of the kinds that belong to
// plugin, by id.
func (r Reader) ownInstruments(ctx context.Context, owner uuid.UUID, plugin string) (map[uuid.UUID]api.Instrument, error) {
	kinds, err := r.Ledger.PluginKinds(ctx)
	if err != nil {
		return nil, err
	}
	instruments, err := r.Ledger.Instruments(ctx, owner)
	if err != nil {
		return nil, err
	}
	own := map[uuid.UUID]api.Instrument{}
	for _, i := range instruments {
		if claimer, ok := kinds[i.Kind]; ok && claimer == plugin {
			own[i.ID] = i
		}
	}
	return own, nil
}
