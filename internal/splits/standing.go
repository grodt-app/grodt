package splits

import (
	"math/big"
	"math/bits"
	"sort"
	"time"
	"uuid"

	"github.com/shopspring/decimal"
)

// Row is a row that moves units, all of one owner and one instrument, in replay order. Change is signed; Portfolio is
// the zero UUID for none; Transfer is a transfer of units, either side.
type Row struct {
	ID                 uuid.UUID
	Account, Portfolio uuid.UUID
	Date               string
	Change             decimal.Decimal
	Price              *decimal.Decimal
	Transfer           bool
}

// Standing is how a split stands for an owner.
type Standing string

// The standings of a split.
const (
	Counts   Standing = "counts"
	Adjusted Standing = "adjusted"
	Added    Standing = "added"
	Conflict Standing = "conflict"
)

// Trade is an adjusted row and the product of the ratios of the splits it was adjusted for, reduced.
type Trade struct {
	Row      uuid.UUID
	New, Old int64
}

// Entered returns the quantity and price the trade was entered with before the split: quantity times Old over New and
// price times New over Old, each rounded to 8 decimals.
func (t Trade) Entered(quantity, price decimal.Decimal) (decimal.Decimal, decimal.Decimal) {
	return quantity.Mul(decimal.NewFromInt(t.Old)).DivRound(decimal.NewFromInt(t.New), 8),
		price.Mul(decimal.NewFromInt(t.New)).DivRound(decimal.NewFromInt(t.Old), 8)
}

// Shortfall is the units short of a position at the end of Date; Quantity is positive.
type Shortfall struct {
	Account, Portfolio uuid.UUID
	Date               string
	Quantity           decimal.Decimal
}

// Decision is how the applied splits stand for an owner: Standing by split id; Adjusted every row that looks adjusted,
// in row order, whether or not its split waits; Added the rows of the splits that stand as added; Short nil when the
// chosen standing leaves nothing below zero.
type Decision struct {
	Standing map[uuid.UUID]Standing
	Adjusted []Trade
	Added    []uuid.UUID
	Short    *Shortfall
}

type position struct {
	account, portfolio uuid.UUID
}

// walkPosition replays one position's days: at the start of a day its counting splits multiply its units, then the
// day's changes are added. rows are those of the position and splits only the counting ones; both are already limited
// to whatever dates the caller wants. each, when not nil, sees each day's end units and returns whether to go on.
func walkPosition(rows []Row, splits []Split, each func(day string, units decimal.Decimal) bool) decimal.Decimal {
	changes := map[string]decimal.Decimal{}
	days := map[string]bool{}
	for _, r := range rows {
		days[r.Date] = true
		if c, ok := changes[r.Date]; ok {
			changes[r.Date] = c.Add(r.Change)
		} else {
			changes[r.Date] = r.Change
		}
	}
	splitsByDay := map[string][]Split{}
	for _, s := range splits {
		days[s.Date] = true
		splitsByDay[s.Date] = append(splitsByDay[s.Date], s)
	}
	orderedDays := make([]string, 0, len(days))
	for day := range days {
		orderedDays = append(orderedDays, day)
	}
	sort.Strings(orderedDays)
	units := decimal.Zero
	for _, day := range orderedDays {
		for _, s := range splitsByDay[day] {
			units = s.Units(units)
		}
		if c, ok := changes[day]; ok {
			units = units.Add(c)
		}
		if each != nil && !each(day, units) {
			return units
		}
	}
	return units
}

// Short walks each position (account, portfolio) day by day. At the start of a split's day its units become
// split.Units(total), then the day's changes are summed; it returns the first day whose end is below zero, then
// account, then portfolio as text, none first. Splits with no rows after them matter too but cannot be short.
func Short(splits []Split, rows []Row, counts func(id uuid.UUID) bool) *Shortfall {
	byPosition := map[position][]Row{}
	for _, r := range rows {
		p := position{account: r.Account, portfolio: r.Portfolio}
		byPosition[p] = append(byPosition[p], r)
	}
	if len(byPosition) == 0 {
		return nil
	}
	var counting []Split
	for _, s := range splits {
		if counts != nil && counts(s.ID) {
			counting = append(counting, s)
		}
	}
	sort.SliceStable(counting, func(i, j int) bool { return counting[i].Date < counting[j].Date })

	var first *Shortfall
	for p, rs := range byPosition {
		walkPosition(rs, counting, func(day string, units decimal.Decimal) bool {
			if !units.IsNegative() {
				return true
			}
			sf := &Shortfall{Account: p.account, Portfolio: p.portfolio, Date: day, Quantity: units.Neg()}
			if first == nil || lessShortfall(sf, first) {
				first = sf
			}
			return false
		})
	}
	return first
}

// lessShortfall orders shortfalls by day, then account, then portfolio as text, none first.
func lessShortfall(a, b *Shortfall) bool {
	if a.Date != b.Date {
		return a.Date < b.Date
	}
	as, bs := a.Account.String(), b.Account.String()
	if as != bs {
		return as < bs
	}
	az, bz := a.Portfolio == (uuid.UUID{}), b.Portfolio == (uuid.UUID{})
	if az != bz {
		return az
	}
	return a.Portfolio.String() < b.Portfolio.String()
}

// rowInfo is what the rules know of a row: whether it has a known quote and price above 0, the splits it was adjusted
// for, and the trade it lists in Decision.Adjusted when it is.
type rowInfo struct {
	row         Row
	eligible    bool
	adjustedFor map[uuid.UUID]bool
	trade       *Trade
}

// analysis is the preferred standing of every applied split under steps 1 to 5, and what the rows showed.
type analysis struct {
	applied   []Split
	rows      []rowInfo
	preferred map[uuid.UUID]Standing
	settled   map[uuid.UUID]bool
	addedRows map[uuid.UUID][]uuid.UUID
	adjusted  []Trade
}

// analyze computes the preferred standing of every applied split for rows under steps 1 to 5.
func analyze(splits []Split, rows []Row, quote func(date string) (decimal.Decimal, bool), kept map[uuid.UUID]bool) analysis {
	a := analysis{
		preferred: map[uuid.UUID]Standing{},
		settled:   map[uuid.UUID]bool{},
		addedRows: map[uuid.UUID][]uuid.UUID{},
	}
	for _, s := range splits {
		if s.Status == Applied {
			a.applied = append(a.applied, s)
		}
	}
	sort.SliceStable(a.applied, func(i, j int) bool { return a.applied[i].Date < a.applied[j].Date })
	if len(a.applied) == 0 {
		return a
	}

	firstDate := ""
	if len(rows) > 0 {
		firstDate = rows[0].Date
	}

	// Rule 2: which rows that are not transfers look adjusted, and for which splits.
	a.rows = make([]rowInfo, len(rows))
	for i, r := range rows {
		info := rowInfo{row: r}
		if !r.Transfer && r.Price != nil && r.Price.IsPositive() && quote != nil {
			if p, ok := quote(r.Date); ok && p.IsPositive() {
				info.eligible = true
				if matched, ok := rowAdjustedFor(r, p, a.applied); ok {
					info.adjustedFor = map[uuid.UUID]bool{}
					for _, s := range matched {
						info.adjustedFor[s.ID] = true
					}
					n, o := tradeRatio(matched)
					info.trade = &Trade{Row: r.ID, New: n, Old: o}
				}
			}
		}
		a.rows[i] = info
	}

	// Rules 1 and 3 to 5.
	for _, s := range a.applied {
		if len(rows) == 0 || s.Date <= firstDate {
			a.preferred[s.ID] = Counts
			a.settled[s.ID] = true
			continue
		}
		if !kept[s.ID] {
			hasEligible, allAdjusted := false, true
			for _, info := range a.rows {
				if info.row.Date >= s.Date || !info.eligible {
					continue
				}
				hasEligible = true
				if !info.adjustedFor[s.ID] {
					allAdjusted = false
					break
				}
			}
			if hasEligible && allAdjusted {
				a.preferred[s.ID] = Adjusted
				continue
			}
			var matched []uuid.UUID
			for _, r := range rows {
				if !s.Records(r) {
					continue
				}
				earlier := s.Date
				if r.Date < earlier {
					earlier = r.Date
				}
				held := heldBefore(rows, a.applied, a.preferred, r.Account, r.Portfolio, earlier)
				if !held.IsPositive() {
					continue
				}
				delta := held.Mul(decimal.NewFromInt(s.New - s.Old))
				diff := r.Change.Mul(decimal.NewFromInt(s.Old)).Mul(decimal.NewFromInt(100)).
					Sub(delta.Mul(decimal.NewFromInt(100))).Abs()
				if diff.LessThanOrEqual(delta.Abs()) {
					matched = append(matched, r.ID)
				}
			}
			if len(matched) > 0 {
				a.preferred[s.ID] = Added
				a.addedRows[s.ID] = matched
				continue
			}
		}
		a.preferred[s.ID] = Counts
	}

	// A transfer follows the applied splits after it that are preferred Adjusted.
	for i := range a.rows {
		r := a.rows[i].row
		if !r.Transfer {
			continue
		}
		var matched []Split
		for _, s := range a.applied {
			if s.Date > r.Date && a.preferred[s.ID] == Adjusted {
				matched = append(matched, s)
			}
		}
		if len(matched) > 0 {
			n, o := tradeRatio(matched)
			a.rows[i].trade = &Trade{Row: r.ID, New: n, Old: o}
		}
	}
	for _, info := range a.rows {
		if info.trade != nil {
			a.adjusted = append(a.adjusted, *info.trade)
		}
	}
	return a
}

// rowAdjustedFor runs rule 2 for one row: whether it looks adjusted, and the splits it was adjusted for.
func rowAdjustedFor(r Row, p decimal.Decimal, applied []Split) ([]Split, bool) {
	var after []Split
	for _, s := range applied {
		if s.Date > r.Date {
			after = append(after, s)
		}
	}
	if len(after) == 0 {
		return nil, false
	}
	price := r.Price.Rat()
	highRatio := big.NewRat(115, 100)
	priceHigh := new(big.Rat).Mul(price, highRatio)
	c := p.Rat()
	if c.Cmp(priceHigh) <= 0 && price.Cmp(new(big.Rat).Mul(c, highRatio)) <= 0 {
		return nil, false
	}
	f := big.NewRat(1, 1)
	for j, s := range after {
		c.Mul(c, big.NewRat(s.Old, s.New))
		f.Mul(f, big.NewRat(s.New, s.Old))
		if c.Cmp(priceHigh) <= 0 && price.Cmp(new(big.Rat).Mul(c, highRatio)) <= 0 {
			if f.Cmp(big.NewRat(13, 10)) < 0 && f.Cmp(big.NewRat(10, 13)) > 0 {
				return nil, false
			}
			return after[:j+1], true
		}
	}
	return nil, false
}

// tradeRatio is the product of the ratios of matched splits, reduced.
func tradeRatio(matched []Split) (int64, int64) {
	num, den := big.NewInt(1), big.NewInt(1)
	for _, s := range matched {
		num.Mul(num, big.NewInt(s.New))
		den.Mul(den, big.NewInt(s.Old))
	}
	var g big.Int
	g.GCD(nil, nil, num, den)
	num.Div(num, &g)
	den.Div(den, &g)
	return num.Int64(), den.Int64()
}

// Records says whether r records s by hand: not a transfer, at price 0, from 1 day before to 14 days after it, a buy
// (Change above 0) for New above Old, a sale (Change below 0) for New below Old.
func (s Split) Records(r Row) bool {
	if r.Transfer || r.Price == nil || !r.Price.IsZero() || !withinAddedWindow(s.Date, r.Date) {
		return false
	}
	switch {
	case s.New > s.Old:
		return r.Change.IsPositive()
	case s.New < s.Old:
		return r.Change.IsNegative()
	}
	return false
}

// withinAddedWindow says whether rowDate is from 1 day before to 14 days after splitDate.
func withinAddedWindow(splitDate, rowDate string) bool {
	sd, err := time.Parse(time.DateOnly, splitDate)
	if err != nil {
		return false
	}
	rd, err := time.Parse(time.DateOnly, rowDate)
	if err != nil {
		return false
	}
	days := int(rd.Sub(sd).Hours() / 24)
	return days >= -1 && days <= 14
}

// heldBefore is the units of the position at the end of the rows dated before date, the applied splits dated before
// date that are preferred Counts multiplying.
func heldBefore(rows []Row, applied []Split, preferred map[uuid.UUID]Standing, account, portfolio uuid.UUID, date string) decimal.Decimal {
	var positionRows []Row
	for _, r := range rows {
		if r.Account == account && r.Portfolio == portfolio && r.Date < date {
			positionRows = append(positionRows, r)
		}
	}
	var counting []Split
	for _, s := range applied {
		if s.Date < date && preferred[s.ID] == Counts {
			counting = append(counting, s)
		}
	}
	return walkPosition(positionRows, counting, nil)
}

// Decide decides how the applied splits stand for the owner of rows. splits may hold any status; only Applied ones are
// decided on and get a Standing. A kept split always stands Counts.
func Decide(splits []Split, rows []Row, quote func(date string) (decimal.Decimal, bool), kept map[uuid.UUID]bool) Decision {
	a := analyze(splits, rows, quote, kept)
	baseline := map[uuid.UUID]bool{}
	for _, s := range a.applied {
		baseline[s.ID] = a.preferred[s.ID] == Counts
	}
	short := Short(splits, rows, func(id uuid.UUID) bool { return baseline[id] })
	final := map[uuid.UUID]Standing{}
	for id, st := range a.preferred {
		final[id] = st
	}
	if short != nil {
		var relevant []Split
		for _, s := range a.applied {
			if !a.settled[s.ID] && !kept[s.ID] {
				relevant = append(relevant, s)
			}
		}
		if len(relevant) > 8 {
			relevant = relevant[len(relevant)-8:]
		}
		type candidate struct {
			mask int
			pop  int
		}
		var candidates []candidate
		for mask := 1; mask < 1<<len(relevant); mask++ {
			candidates = append(candidates, candidate{mask: mask, pop: bits.OnesCount(uint(mask))})
		}
		sort.Slice(candidates, func(i, j int) bool {
			if candidates[i].pop != candidates[j].pop {
				return candidates[i].pop < candidates[j].pop
			}
			return candidates[i].mask > candidates[j].mask
		})
		for _, cand := range candidates {
			counts := map[uuid.UUID]bool{}
			for id, on := range baseline {
				counts[id] = on
			}
			for i, s := range relevant {
				if cand.mask&(1<<i) != 0 {
					counts[s.ID] = !counts[s.ID]
				}
			}
			if Short(splits, rows, func(id uuid.UUID) bool { return counts[id] }) != nil {
				continue
			}
			for _, s := range a.applied {
				if a.settled[s.ID] {
					final[s.ID] = Counts
					continue
				}
				base := a.preferred[s.ID]
				switch {
				case counts[s.ID] == (base == Counts):
					final[s.ID] = base
				case counts[s.ID]:
					final[s.ID] = Counts
				default:
					final[s.ID] = Conflict
				}
			}
			short = nil
			break
		}
	}
	d := Decision{Standing: final, Adjusted: a.adjusted, Short: short}
	addedIDs := map[uuid.UUID]bool{}
	for id, st := range final {
		if st == Added {
			addedIDs[id] = true
		}
	}
	if len(addedIDs) > 0 {
		rowsAdded := map[uuid.UUID]bool{}
		for id := range addedIDs {
			for _, rowID := range a.addedRows[id] {
				rowsAdded[rowID] = true
			}
		}
		for _, r := range rows {
			if rowsAdded[r.ID] {
				d.Added = append(d.Added, r.ID)
			}
		}
	}
	return d
}

// CheckWrite returns nil when after is never short under the standing preferred for after (steps 1 to 5), and nil too
// when it is never short with the splits counting that Decide(before) says Counts. Otherwise it returns the shortfall
// under the latter.
func CheckWrite(splits []Split, before, after []Row, quote func(date string) (decimal.Decimal, bool), kept map[uuid.UUID]bool) *Shortfall {
	a := analyze(splits, after, quote, kept)
	preferredCounts := map[uuid.UUID]bool{}
	for _, s := range a.applied {
		preferredCounts[s.ID] = a.preferred[s.ID] == Counts
	}
	if Short(splits, after, func(id uuid.UUID) bool { return preferredCounts[id] }) == nil {
		return nil
	}
	decided := Decide(splits, before, quote, kept)
	beforeCounts := map[uuid.UUID]bool{}
	for id, st := range decided.Standing {
		beforeCounts[id] = st == Counts
	}
	return Short(splits, after, func(id uuid.UUID) bool { return beforeCounts[id] })
}

// Total returns the units of all rows at the end of the rows dated before before ("" for all rows), the counting splits
// dated before it applied, per position, summed.
func Total(splits []Split, rows []Row, d Decision, before string) decimal.Decimal {
	var counting []Split
	for _, s := range splits {
		if d.Standing[s.ID] != Counts {
			continue
		}
		if before != "" && s.Date >= before {
			continue
		}
		counting = append(counting, s)
	}
	sort.SliceStable(counting, func(i, j int) bool { return counting[i].Date < counting[j].Date })
	byPosition := map[position][]Row{}
	for _, r := range rows {
		if before != "" && r.Date >= before {
			continue
		}
		p := position{account: r.Account, portfolio: r.Portfolio}
		byPosition[p] = append(byPosition[p], r)
	}
	total := decimal.Zero
	for _, rs := range byPosition {
		total = total.Add(walkPosition(rs, counting, nil))
	}
	return total
}
