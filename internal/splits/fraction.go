package splits

import (
	"sort"
	"uuid"

	"github.com/shopspring/decimal"
)

// Fraction returns the newest counting reverse split of h that leaves one of the owner's accounts holding a fraction
// the owner has not kept: the split, the first account by id whose portfolios together held a whole number before the
// split and still hold the same fraction part now with no unit row of the account changing it since, the portfolio with
// the largest position there (none first on equal), and the fraction part now. ok is false when no split does.
func Fraction(h History, rows []Row) (split uuid.UUID, account, portfolio uuid.UUID, quantity decimal.Decimal, ok bool) {
	var counting []Split
	for _, s := range h.Splits {
		if h.Decision.Standing[s.ID] == Counts {
			counting = append(counting, s)
		}
	}
	sort.SliceStable(counting, func(i, j int) bool { return counting[i].Date < counting[j].Date })
	byAccount := map[uuid.UUID][]Row{}
	var accounts []uuid.UUID
	for _, r := range rows {
		if _, ok := byAccount[r.Account]; !ok {
			accounts = append(accounts, r.Account)
		}
		byAccount[r.Account] = append(byAccount[r.Account], r)
	}
	sort.Slice(accounts, func(i, j int) bool { return accounts[i].String() < accounts[j].String() })
	for i := len(counting) - 1; i >= 0; i-- {
		s := counting[i]
		if s.New >= s.Old || h.Kept[s.ID] {
			continue
		}
		for _, a := range accounts {
			accountRows := byAccount[a]
			positions := fractionPositionsBefore(counting, accountRows, s.Date)
			before := decimal.Zero
			for _, q := range positions {
				before = before.Add(q)
			}
			if !before.IsPositive() || !before.IsInteger() {
				continue
			}
			if s.Units(before).IsInteger() {
				continue // the account's whole number converted at once is whole: no fraction came of it
			}
			afterPositions := map[uuid.UUID]decimal.Decimal{}
			after := decimal.Zero
			for p, q := range positions {
				v := s.Units(q)
				afterPositions[p] = v
				after = after.Add(v)
			}
			fraction := fracPart(after)
			if !fraction.IsPositive() {
				continue
			}
			nowPositions, changed := fractionSince(counting, accountRows, s, afterPositions)
			now := decimal.Zero
			for _, q := range nowPositions {
				now = now.Add(q)
			}
			if changed || !now.IsPositive() || !fracPart(now).Equal(fraction) {
				continue
			}
			best, bestQuantity, have := uuid.UUID{}, decimal.Zero, false
			for p, q := range nowPositions {
				if !have || q.GreaterThan(bestQuantity) || q.Equal(bestQuantity) && lessPortfolioID(p, best) {
					best, bestQuantity, have = p, q, true
				}
			}
			if !have || bestQuantity.LessThan(fraction) {
				continue // a sale is recorded in one portfolio: the largest must hold at least the fraction
			}
			return s.ID, a, best, fraction, true
		}
	}
	return uuid.UUID{}, uuid.UUID{}, uuid.UUID{}, decimal.Zero, false
}

// fractionPositionsBefore returns the quantity of each portfolio of one account at the end of the day before before,
// the counting splits dated before it applied.
func fractionPositionsBefore(counting []Split, rows []Row, before string) map[uuid.UUID]decimal.Decimal {
	byPortfolio := map[uuid.UUID][]Row{}
	for _, r := range rows {
		byPortfolio[r.Portfolio] = append(byPortfolio[r.Portfolio], r)
	}
	var up []Split
	for _, s := range counting {
		if s.Date < before {
			up = append(up, s)
		}
	}
	out := map[uuid.UUID]decimal.Decimal{}
	for p, rs := range byPortfolio {
		var earlier []Row
		for _, r := range rs {
			if r.Date < before {
				earlier = append(earlier, r)
			}
		}
		out[p] = walkPosition(earlier, up, nil)
	}
	return out
}

// fractionSince replays the account's positions from just after split s through its rows since the split and any later
// counting split, and returns the positions now and whether any unit row changed the account's fraction part.
func fractionSince(counting []Split, rows []Row, s Split, start map[uuid.UUID]decimal.Decimal) (map[uuid.UUID]decimal.Decimal, bool) {
	positions := map[uuid.UUID]decimal.Decimal{}
	for p, q := range start {
		positions[p] = q
	}
	var since []Row
	for _, r := range rows {
		if r.Date >= s.Date {
			since = append(since, r)
		}
	}
	sort.SliceStable(since, func(i, j int) bool { return since[i].Date < since[j].Date })
	var later []Split
	for _, c := range counting {
		if c.Date > s.Date {
			later = append(later, c)
		}
	}
	total := func() decimal.Decimal {
		t := decimal.Zero
		for _, q := range positions {
			t = t.Add(q)
		}
		return t
	}
	ri, si, changed := 0, 0, false
	for ri < len(since) || si < len(later) {
		day := ""
		if ri < len(since) {
			day = since[ri].Date
		}
		if si < len(later) && (day == "" || later[si].Date < day) {
			day = later[si].Date
		}
		for si < len(later) && later[si].Date == day {
			sp := later[si]
			for p, q := range positions {
				positions[p] = sp.Units(q)
			}
			si++
		}
		before := fracPart(total())
		for ri < len(since) && since[ri].Date == day {
			r := since[ri]
			positions[r.Portfolio] = positions[r.Portfolio].Add(r.Change)
			ri++
		}
		if !fracPart(total()).Equal(before) {
			changed = true
		}
	}
	return positions, changed
}

// fracPart is the fractional part of d, d minus its whole part.
func fracPart(d decimal.Decimal) decimal.Decimal {
	return d.Sub(d.Truncate(0))
}

// lessPortfolioID orders portfolio ids for an equal largest position: none first, then by id as text.
func lessPortfolioID(a, b uuid.UUID) bool {
	az, bz := a == (uuid.UUID{}), b == (uuid.UUID{})
	if az != bz {
		return az
	}
	return a.String() < b.String()
}
