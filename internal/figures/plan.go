package figures

import (
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/ledger"
)

// PlanLine is what PlanMonth needs of a plan line: its portfolio (uuid.Nil for money without a portfolio), its period
// (one of api.PlanPeriods: weekly, everyTwoWeeks, twiceAMonth, monthly, every2Months, every3Months, every6Months,
// yearly) and the day it was made, YYYY-MM-DD in the user's time zone, which anchors two-week slots and periods longer
// than a month.
type PlanLine struct {
	Portfolio uuid.UUID
	Period    string
	Made      string
}

// LineMonth is where a plan line stands in the book's month: Shown when the month's checklist lists it, Done when its
// current slot has a buy, and SoFar, for a line that comes round more than once a month, how many of this month's slots
// have one.
type LineMonth struct {
	Shown, Done bool
	SoFar       int
}

// planDate parses a calendar date, YYYY-MM-DD, in UTC.
func planDate(date string) (time.Time, bool) {
	d, err := time.Parse(time.DateOnly, date)
	return d, err == nil
}

// planBuy reports whether t is a buy that fills a slot for portfolio p.
func planBuy(t api.Transaction, p uuid.UUID) bool {
	return t.Type == ledger.Buy && t.Amount.Amount.IsPositive() && place(t).Portfolio == p
}

// planBuys are the dates of the rows of b that fill a slot for portfolio p.
func (b *Book) planBuys(p uuid.UUID) []time.Time {
	var out []time.Time
	for _, t := range b.rows {
		if !planBuy(t, p) {
			continue
		}
		if d, ok := planDate(t.Date); ok {
			out = append(out, d)
		}
	}
	return out
}

// floorDiv is the quotient of a by n rounded down, for n above zero.
func floorDiv(a, n int) int {
	q := a / n
	if a%n != 0 && a < 0 {
		q--
	}
	return q
}

// mondayOf is the Monday of d's Monday–Sunday week.
func mondayOf(d time.Time) time.Time {
	return d.AddDate(0, 0, -((int(d.Weekday()) + 6) % 7))
}

// PlanMonth says where each plan line stands in the book's month, today being b.Date (YYYY-MM-DD), one result per line,
// in order. A buy that fills a slot is a buy of an amount above zero in the line's portfolio, in any account, of any
// instrument and any amount, dated inside the slot with both ends included.
func (b *Book) PlanMonth(lines []PlanLine) []LineMonth {
	out := make([]LineMonth, len(lines))
	today, ok := planDate(b.Date)
	if !ok {
		return out
	}
	for i, line := range lines {
		out[i] = b.lineMonth(line, today)
	}
	return out
}

func (b *Book) lineMonth(line PlanLine, today time.Time) LineMonth {
	buys := b.planBuys(line.Portfolio)
	switch line.Period {
	case "monthly":
		done := false
		for _, d := range buys {
			if d.Year() == today.Year() && d.Month() == today.Month() {
				done = true
				break
			}
		}
		return LineMonth{Shown: true, Done: done}
	case "every2Months", "every3Months", "every6Months", "yearly":
		n := map[string]int{"every2Months": 2, "every3Months": 3, "every6Months": 6, "yearly": 12}[line.Period]
		made, ok := planDate(line.Made)
		if !ok {
			return LineMonth{}
		}
		diff := (today.Year()-made.Year())*12 + int(today.Month()-made.Month())
		k := floorDiv(diff, n)
		start := time.Date(made.Year(), made.Month()+time.Month(k*n), 1, 0, 0, 0, 0, time.UTC)
		end := start.AddDate(0, n, 0)
		done := false
		for _, d := range buys {
			if !d.Before(start) && d.Before(end) {
				done = true
				break
			}
		}
		firstMonth := start.Year() == today.Year() && start.Month() == today.Month()
		return LineMonth{Shown: firstMonth || !done, Done: done}
	case "weekly":
		todayWeek := mondayOf(today)
		done := false
		weeks := map[time.Time]bool{}
		for _, d := range buys {
			week := mondayOf(d)
			if week.Equal(todayWeek) {
				done = true
			}
			if d.Year() == today.Year() && d.Month() == today.Month() {
				weeks[week] = true
			}
		}
		return LineMonth{Shown: true, Done: done, SoFar: len(weeks)}
	case "everyTwoWeeks":
		made, ok := planDate(line.Made)
		if !ok {
			return LineMonth{}
		}
		madeMonday := mondayOf(made)
		runOf := func(d time.Time) time.Time {
			days := int(d.Sub(madeMonday) / (24 * time.Hour))
			return madeMonday.AddDate(0, 0, floorDiv(days, 14)*14)
		}
		todayRun := runOf(today)
		done := false
		runs := map[time.Time]bool{}
		for _, d := range buys {
			run := runOf(d)
			if run.Equal(todayRun) {
				done = true
			}
			if d.Year() == today.Year() && d.Month() == today.Month() {
				runs[run] = true
			}
		}
		return LineMonth{Shown: true, Done: done, SoFar: len(runs)}
	case "twiceAMonth":
		half := func(d time.Time) int {
			if d.Day() <= 15 {
				return 0
			}
			return 1
		}
		type halfKey struct {
			year  int
			month time.Month
			half  int
		}
		todayHalf := half(today)
		done := false
		halves := map[halfKey]bool{}
		for _, d := range buys {
			if d.Year() == today.Year() && d.Month() == today.Month() {
				halves[halfKey{d.Year(), d.Month(), half(d)}] = true
				if half(d) == todayHalf {
					done = true
				}
			}
		}
		return LineMonth{Shown: true, Done: done, SoFar: len(halves)}
	default:
		return LineMonth{}
	}
}
