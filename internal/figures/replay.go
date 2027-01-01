// Package figures computes the figures from the stored facts, on every request: it replays a ledger into positions
// and lots, pausing at the dates asked for, and values holdings from quotes, trades and exchange rates. Nothing here
// is stored. All arithmetic is exact decimal; the API rounds at its edge.
package figures

import (
	"bytes"
	"cmp"
	"iter"
	"maps"
	"slices"
	"sort"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/splits"
)

// Key names a position: an instrument in an account under a portfolio label, the zero UUID for none.
type Key struct{ Account, Portfolio, Instrument uuid.UUID }

// keyOf is the position of the row t.
func keyOf(t api.Transaction) Key {
	k := Key{Account: t.AccountID}
	if t.PortfolioID != nil {
		k.Portfolio = *t.PortfolioID
	}
	if t.InstrumentID != nil {
		k.Instrument = *t.InstrumentID
	}
	return k
}

// PortfolioID is the portfolio of k, nil for none.
func (k Key) PortfolioID() *uuid.UUID {
	if k.Portfolio == (uuid.UUID{}) {
		return nil
	}
	return &k.Portfolio
}

// byPosition orders positions by instrument, then account, then portfolio: the order a plugin is sent them and the
// SDK answers them in.
func byPosition(a, b Key) int {
	return cmp.Or(bytes.Compare(a.Instrument[:], b.Instrument[:]), bytes.Compare(a.Account[:], b.Account[:]),
		bytes.Compare(a.Portfolio[:], b.Portfolio[:]))
}

// Lot is the units one buy or transfer in opened that are still open.
type Lot struct {
	Opened   string          // the date of the row that opened it, kept when a transfer moves it
	Price    decimal.Decimal // the unit price paid
	Quantity decimal.Decimal // the units still open
	Cost     decimal.Decimal // what they cost, fees included, in the instrument's currency
	seq      int             // the replay order of the row that opened it: after Opened, the order lots close in
	opener   uuid.UUID       // the row that opened it
	rec      *lotRecord      // its record in the position it is in
	// reinvested is the part of Cost that income of the position paidBy paid: of a buy from cash on the day of income
	// in cash from its instrument in its account and portfolio, up to that income. A part of the lot keeps
	// its share of it.
	reinvested decimal.Decimal
	paidBy     Key
}

// reinvestment is income put back into the holding that paid it (Lot.reinvested): the amount, in the instrument's
// currency, that income of the position paidBy paid of a lot opened on date, the day of that income; minus when a
// transfer took that part of the lot out of a position.
type reinvestment struct {
	date   string
	amount decimal.Decimal
	paidBy Key
}

// lotRecord is a lot as it came into a position, on since, and what closed it there: what a plugin that values the
// position is sent (Position.history).
type lotRecord struct {
	Lot    // as it came
	since  string
	closes []lotClose
}

// lotClose is the units a sale or a transfer out took from a lot on date.
type lotClose struct {
	date     string
	quantity decimal.Decimal
}

// Flow is an amount of money with the date whose exchange rate converts it.
type Flow struct {
	Date   string
	Amount api.Money
}

// Position is one instrument in one account under one portfolio label, as replayed.
type Position struct {
	Key
	Lots []Lot // the open lots, oldest first
	// Realised is each sale's proceeds, dated by the sale, and minus the cost of each part of a lot it closed, dated by
	// that lot's opening: their sum is the realised gain, in any currency.
	Realised []Flow
	Income   []Flow // the income rows that name the instrument
	// reinvested are the reinvestments of the lots that came into it or left it, in order: those paid by a position a
	// holding has add up to the part of its lots' cost that its own income paid.
	reinvested []reinvestment
	// changes are every lot opened and, negated, every part of one closed, in order: they add up to the open lots, so
	// that a chart adds only those since its last date (sums).
	changes  []Lot
	quantity decimal.Decimal // of the open lots
	history  []*lotRecord    // every lot that came into it, in the order they came
}

// Quantity is the units p holds.
func (p *Position) Quantity() decimal.Decimal { return p.quantity }

// close takes quantity units out of p's lots on date, the oldest first, and returns what it took as lots of their own.
// The cost of part of a lot is its share of the lot's cost, rounded to 16 decimals, as a quotient has no exact
// decimal; the part left keeps the rest, so no cost is lost.
func (p *Position) close(date string, quantity decimal.Decimal) []Lot {
	var closed []Lot
	for quantity.IsPositive() && len(p.Lots) > 0 {
		lot := &p.Lots[0]
		if lot.Quantity.LessThanOrEqual(quantity) {
			closed = append(closed, *lot)
			quantity = quantity.Sub(lot.Quantity)
			p.Lots = p.Lots[1:]
			continue
		}
		part := *lot
		part.Quantity, part.Cost = quantity, lot.Cost.Mul(quantity).DivRound(lot.Quantity, 16)
		part.reinvested = lot.reinvested.Mul(quantity).DivRound(lot.Quantity, 16)
		lot.Quantity, lot.Cost = lot.Quantity.Sub(quantity), lot.Cost.Sub(part.Cost)
		lot.reinvested = lot.reinvested.Sub(part.reinvested)
		closed = append(closed, part)
		quantity = decimal.Zero
	}
	for _, lot := range closed {
		p.quantity = p.quantity.Sub(lot.Quantity)
		p.changes = append(p.changes, Lot{Opened: lot.Opened, Quantity: lot.Quantity.Neg(), Cost: lot.Cost.Neg()})
		lot.rec.closes = append(lot.rec.closes, lotClose{date, lot.Quantity})
	}
	return closed
}

// open adds lots to p on since, each in its place among p's: by opening date, then by the order of the rows that
// opened them.
func (p *Position) open(since string, lots ...Lot) {
	for _, lot := range lots {
		// The record keeps the lot as it came, without a record of its own: a lot a transfer moves still points to its
		// record in the position it left, which is not this one's, and a record needs none.
		came := lot
		came.rec = nil
		lot.rec = &lotRecord{Lot: came, since: since}
		p.history = append(p.history, lot.rec)
		i := sort.Search(len(p.Lots), func(i int) bool { // the lots are in that order
			l := p.Lots[i]
			return l.Opened > lot.Opened || l.Opened == lot.Opened && l.seq > lot.seq
		})
		p.Lots = slices.Insert(p.Lots, i, lot)
		p.quantity = p.quantity.Add(lot.Quantity)
		p.changes = append(p.changes, lot)
	}
}

// split applies s to p's open lots: each lot's units and price are split, and any rounding difference between the
// total and the sum of the lots goes to the largest lot, the first of equals. A position with no open lots is left
// alone. Nothing is added to changes (they carry only cost, which stays) or to history (only plugin-valued kinds read
// it, which have no splits).
func (p *Position) split(s splits.Split) {
	if len(p.Lots) == 0 {
		return
	}
	total := s.Units(p.quantity)
	sum, largest := decimal.Zero, 0
	for i := range p.Lots {
		p.Lots[i].Quantity = s.Units(p.Lots[i].Quantity)
		p.Lots[i].Price = p.Lots[i].Price.Mul(decimal.NewFromInt(s.Old)).DivRound(decimal.NewFromInt(s.New), 16)
		sum = sum.Add(p.Lots[i].Quantity)
		if p.Lots[i].Quantity.GreaterThan(p.Lots[largest].Quantity) {
			largest = i
		}
	}
	p.Lots[largest].Quantity = p.Lots[largest].Quantity.Add(total.Sub(sum))
	p.quantity = total
}

// Trade is an instrument's latest row with a unit price: a buy, a sell or a transfer of units.
type Trade struct {
	Date  string
	Price decimal.Decimal
}

// State is a ledger replayed to the end of Date.
type State struct {
	Date      string
	Positions map[Key]*Position
	Trades    map[uuid.UUID]Trade // by instrument, over every position replayed
	// Moved are the lots each transfer row of units replayed moved, by the row's id: those its pair moved from one
	// position to the other, under both rows' ids, and for a row whose other row is gone, those it closed or opened.
	Moved map[uuid.UUID][]Lot
}

// Replay replays rows, in the order of ledger.Replayed (date, then creation), and returns the state at the end of
// each of dates (YYYY-MM-DD, ascending): one pass that pauses at each date. Each buy and each transfer in opens a lot;
// each sale and each transfer out closes the oldest lots first (FIFO, the one cost method of v1). The rows of one day
// that add units are applied before the rows that take them, so that the replay never takes units the guard
// let in later that day. A transfer of units whose two rows are both replayed moves the lots it takes, which keep
// their opening date and cost; a transfer row whose other row is gone (its account was deleted) opens or closes lots
// as units from or to outside, at its own price. splits maps an instrument to its history; only its counting splits
// act, each before the rows of its day.
func Replay(rows []api.Transaction, dates []string, splits map[uuid.UUID]splits.History) []State {
	states := make([]State, 0, len(dates))
	for s := range replayed(rows, dates, splits) {
		states = append(states, s.clone())
	}
	return states
}

// splitEvent is a counting split of an instrument on a day.
type splitEvent struct {
	instrument uuid.UUID
	split      splits.Split
}

// replayed yields the states Replay returns, each the replay itself rather than a copy: valid only until the next is
// asked for, and not to be changed.
func replayed(rows []api.Transaction, dates []string, histories map[uuid.UUID]splits.History) iter.Seq[State] {
	return func(yield func(State) bool) {
		var events []splitEvent
		for instrument, h := range histories {
			for _, s := range h.Splits {
				if h.Decision.Standing[s.ID] == splits.Counts {
					events = append(events, splitEvent{instrument, s})
				}
			}
		}
		sort.SliceStable(events, func(i, j int) bool { return events[i].split.Date < events[j].split.Date })
		r := replay{positions: map[Key]*Position{}, trades: map[uuid.UUID]Trade{}, moved: map[uuid.UUID][]Lot{}}
		i, e := 0, 0
		for _, date := range dates {
			for i < len(rows) && rows[i].Date <= date || e < len(events) && events[e].split.Date <= date {
				rowDay, splitDay := "", ""
				if i < len(rows) && rows[i].Date <= date {
					rowDay = rows[i].Date
				}
				if e < len(events) && events[e].split.Date <= date {
					splitDay = events[e].split.Date
				}
				if splitDay != "" && (rowDay == "" || splitDay <= rowDay) {
					for k, p := range r.positions {
						if k.Instrument == events[e].instrument {
							p.split(events[e].split)
						}
					}
					e++
					continue
				}
				j := i + 1
				for j < len(rows) && rows[j].Date == rows[i].Date {
					j++
				}
				r.day(rows[i:j], i)
				i = j
			}
			if !yield(State{Date: date, Positions: r.positions, Trades: r.trades, Moved: r.moved}) {
				return
			}
		}
	}
}

type replay struct {
	positions map[Key]*Position
	trades    map[uuid.UUID]Trade
	moved     map[uuid.UUID][]Lot
}

func (r *replay) position(k Key) *Position {
	p := r.positions[k]
	if p == nil {
		p = &Position{Key: k}
		r.positions[k] = p
	}
	return p
}

// day replays rows, all of one day; first is the replay order of the first.
func (r *replay) day(rows []api.Transaction, first int) {
	// The transfer in of each transfer out of units whose two rows are here, by the out's id.
	outs := map[uuid.UUID]bool{}
	for _, t := range rows {
		if t.Type == ledger.TransferOut {
			outs[t.ID] = true
		}
	}
	ins := map[uuid.UUID]api.Transaction{}
	for _, t := range rows {
		if t.Type == ledger.TransferIn && t.InstrumentID != nil && t.Counterpart != nil && outs[t.Counterpart.ID] {
			ins[t.Counterpart.ID] = t
		}
	}
	// The income in cash of each position today, by currency, that its buys from cash today have not put back yet.
	type inCurrency struct {
		Key
		currency string
	}
	income := map[inCurrency]decimal.Decimal{}
	for _, t := range rows {
		if t.Type == ledger.Income && t.InstrumentID != nil && t.Settlement == ledger.SettlementCash {
			k := inCurrency{keyOf(t), t.Amount.Currency}
			income[k] = income[k].Add(t.Amount.Amount)
		}
	}
	var moves, takes []api.Transaction
	for n, t := range rows {
		if t.InstrumentID == nil { // cash only
			continue
		}
		_, moved := ins[t.ID]
		pairedIn := false
		if t.Counterpart != nil {
			_, pairedIn = ins[t.Counterpart.ID]
		}
		switch {
		case t.Type == ledger.Income:
			p := r.position(keyOf(t))
			p.Income = append(p.Income, Flow{t.Date, t.Amount})
		case t.Type == ledger.Buy || t.Type == ledger.TransferIn && !pairedIn:
			lot := Lot{Opened: t.Date, Price: *t.Price, Quantity: *t.Quantity, Cost: t.Amount.Amount, seq: first + n, opener: t.ID}
			p := r.position(keyOf(t))
			if k := (inCurrency{p.Key, t.Amount.Currency}); t.Type == ledger.Buy && t.Settlement == ledger.SettlementCash && income[k].IsPositive() {
				lot.reinvested, lot.paidBy = decimal.Min(income[k], lot.Cost), p.Key
				income[k] = income[k].Sub(lot.reinvested)
				p.reinvested = append(p.reinvested, reinvestment{t.Date, lot.reinvested, p.Key})
			}
			p.open(t.Date, lot)
			if t.Type == ledger.TransferIn {
				r.moved[t.ID] = []Lot{lot}
			}
		case moved:
			moves = append(moves, t)
		case t.Type == ledger.Sell || t.Type == ledger.TransferOut:
			takes = append(takes, t)
		}
		if t.Price != nil {
			r.trades[*t.InstrumentID] = Trade{t.Date, *t.Price}
		}
	}
	// Transfers next, each once its source holds what it moves; a chain of them one day is so applied in its order.
	for len(moves) > 0 {
		k := max(0, slices.IndexFunc(moves, func(t api.Transaction) bool {
			return r.position(keyOf(t)).Quantity().GreaterThanOrEqual(*t.Quantity)
		})) // none ready: only a cycle that the end of the day balances; it moves what each source holds
		out := moves[k]
		moves = slices.Delete(moves, k, k+1)
		from, to := r.position(keyOf(out)), r.position(keyOf(ins[out.ID]))
		closed := from.close(out.Date, *out.Quantity)
		to.open(out.Date, closed...)
		for _, lot := range closed {
			from.moveReinvested(lot, to)
		}
		r.moved[out.ID], r.moved[ins[out.ID].ID] = closed, closed
	}
	for _, t := range takes {
		p := r.position(keyOf(t))
		closed := p.close(t.Date, *t.Quantity)
		if t.Type != ledger.Sell {
			r.moved[t.ID] = closed
			for _, lot := range closed {
				p.moveReinvested(lot, nil)
			}
			continue
		}
		p.Realised = append(p.Realised, Flow{t.Date, t.Amount})
		for _, lot := range closed {
			p.Realised = append(p.Realised, Flow{lot.Opened, api.Money{Amount: lot.Cost.Neg(), Currency: t.Amount.Currency}})
		}
	}
}

// moveReinvested records that a transfer took the part lot out of p, into to (nil for outside): the part of its cost
// that income paid left p and came into to.
func (p *Position) moveReinvested(lot Lot, to *Position) {
	if lot.reinvested.IsZero() {
		return
	}
	p.reinvested = append(p.reinvested, reinvestment{lot.Opened, lot.reinvested.Neg(), lot.paidBy})
	if to != nil {
		to.reinvested = append(to.reinvested, reinvestment{lot.Opened, lot.reinvested, lot.paidBy})
	}
}

// clone is a copy of s that later days of its replay leave as it is.
func (s State) clone() State {
	c := State{Date: s.Date, Positions: make(map[Key]*Position, len(s.Positions)), Trades: maps.Clone(s.Trades),
		Moved: maps.Clone(s.Moved)}
	for k, p := range s.Positions {
		cp := *p
		cp.Lots, cp.Realised, cp.Income, cp.changes = slices.Clone(p.Lots), slices.Clone(p.Realised), slices.Clone(p.Income), slices.Clone(p.changes)
		cp.reinvested = slices.Clone(p.reinvested)
		// Its own records, which later closes leave as they are; each open lot's record is in its position's history.
		recs := make(map[*lotRecord]*lotRecord, len(p.history))
		cp.history = make([]*lotRecord, len(p.history))
		for i, r := range p.history {
			copied := *r
			copied.closes = slices.Clone(r.closes)
			cp.history[i], recs[r] = &copied, &copied
		}
		for i := range cp.Lots {
			cp.Lots[i].rec = recs[cp.Lots[i].rec]
		}
		c.Positions[k] = &cp
	}
	return c
}
