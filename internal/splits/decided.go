package splits

import (
	"context"
	"sort"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/db"
)

// History is an instrument's splits, every status, ascending by date, how the applied ones stand for one owner, and
// which of them the owner said their trades are right for.
type History struct {
	Splits   []Split
	Decision Decision
	Kept     map[uuid.UUID]bool
}

// Decided returns the history of each instrument in rows that has a split, of any status. It reads Of once, Kept once,
// and Quotes for each instrument with an applied split; neither of the last two when no instrument has a split.
func Decided(ctx context.Context, q db.Querier, owner uuid.UUID, rows map[uuid.UUID][]Row) (map[uuid.UUID]History, error) {
	out := map[uuid.UUID]History{}
	instruments := make([]uuid.UUID, 0, len(rows))
	for id := range rows {
		instruments = append(instruments, id)
	}
	if len(instruments) == 0 {
		return out, nil
	}
	sort.Slice(instruments, func(i, j int) bool { return instruments[i].String() < instruments[j].String() })
	all, err := Of(ctx, q, instruments)
	if err != nil {
		return nil, err
	}
	any := false
	for _, list := range all {
		if len(list) > 0 {
			any = true
			break
		}
	}
	if !any {
		return out, nil
	}
	kept, err := Kept(ctx, q, owner)
	if err != nil {
		return nil, err
	}
	for _, id := range instruments {
		splits := all[id]
		if len(splits) == 0 {
			continue
		}
		applied := false
		for _, s := range splits {
			if s.Status == Applied {
				applied = true
				break
			}
		}
		var quote func(date string) (decimal.Decimal, bool)
		if applied {
			if quote, err = Quotes(ctx, q, id); err != nil {
				return nil, err
			}
		}
		hKept := map[uuid.UUID]bool{}
		for _, s := range splits {
			if kept[s.ID] {
				hKept[s.ID] = true
			}
		}
		out[id] = History{Splits: splits, Decision: Decide(splits, rows[id], quote, kept), Kept: hKept}
	}
	return out, nil
}

// Listed returns h's splits whose day the owner held units at the end of the day before, across all their rows, newest
// first.
func (h History) Listed(rows []Row) []Split {
	listed := []Split{}
	for _, s := range h.Splits {
		if h.Total(rows, s.Date).IsPositive() {
			listed = append(listed, s)
		}
	}
	sort.SliceStable(listed, func(i, j int) bool { return listed[i].Date > listed[j].Date })
	return listed
}

// Total is Total with h's splits and decision.
func (h History) Total(rows []Row, before string) decimal.Decimal {
	return Total(h.Splits, rows, h.Decision, before)
}

// Price is Price with h's splits and decision.
func (h History) Price(price decimal.Decimal, priced, on string) decimal.Decimal {
	return Price(price, priced, on, h.Splits, h.Decision)
}

// TradePrice is TradePrice with h's splits and decision.
func (h History) TradePrice(price decimal.Decimal, traded, on string) decimal.Decimal {
	return TradePrice(price, traded, on, h.Splits, h.Decision)
}
