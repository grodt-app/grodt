package splits

import (
	"context"
	"errors"
	"sort"
	"time"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/splits/q"
)

// ErrSameDay is returned by Add when a split other than an Unchanged one already exists on that day, and by Change when
// another split, whatever its status, has that day.
var ErrSameDay = errors.New("a split exists on that day")

// splitOf makes a Split from a row of a splits query.
func splitOf(row q.SplitsOfRow) Split {
	return Split{
		ID:           row.ID,
		InstrumentID: row.InstrumentID,
		Date:         row.Date,
		New:          row.NewUnits,
		Old:          row.OldUnits,
		ReportedNew:  row.ReportedNew,
		ReportedOld:  row.ReportedOld,
		ReportedDate: row.ReportedDate,
		Source:       row.Source,
		Status:       row.Status,
	}
}

// Of returns the splits of the instruments, by instrument id, each ascending by date.
func Of(ctx context.Context, querier db.Querier, instruments []uuid.UUID) (map[uuid.UUID][]Split, error) {
	out := map[uuid.UUID][]Split{}
	if len(instruments) == 0 {
		return out, nil
	}
	rows, err := q.New().SplitsOf(ctx, querier, instruments)
	if err != nil {
		return nil, err
	}
	for _, row := range rows {
		out[row.InstrumentID] = append(out[row.InstrumentID], splitOf(row))
	}
	return out, nil
}

// Get returns the split id, or db.ErrNoRows when there is none.
func Get(ctx context.Context, querier db.Querier, id uuid.UUID) (Split, error) {
	row, err := q.New().GetSplit(ctx, querier, id)
	if err != nil {
		return Split{}, err
	}
	return splitOf(q.SplitsOfRow(row)), nil
}

// Kept returns the splits owner kept, by split id.
func Kept(ctx context.Context, querier db.Querier, owner uuid.UUID) (map[uuid.UUID]bool, error) {
	rows, err := q.New().KeptFor(ctx, querier, owner)
	if err != nil {
		return nil, err
	}
	out := map[uuid.UUID]bool{}
	for _, row := range rows {
		out[row.SplitID] = true
	}
	return out, nil
}

// Keep marks the split as kept by the owner; keeping it twice is fine.
func Keep(ctx context.Context, querier db.Querier, owner, split uuid.UUID) error {
	return q.New().KeepSplit(ctx, querier, q.KeepSplitParams{OwnerID: owner, SplitID: split})
}

// Unkeep removes the split from every owner's kept splits.
func Unkeep(ctx context.Context, querier db.Querier, split uuid.UUID) error {
	return q.New().UnkeepSplit(ctx, querier, split)
}

// Quotes reads the instrument's quotes, ascending, when its instrument_prices as_traded is 1, and none otherwise, and
// returns a function that answers the latest quote on or before a date, at most 7 days before it.
func Quotes(ctx context.Context, querier db.Querier, instrument uuid.UUID) (func(date string) (decimal.Decimal, bool), error) {
	rows, err := q.New().QuotesFor(ctx, querier, instrument)
	if err != nil {
		return nil, err
	}
	dates := make([]string, len(rows))
	prices := make([]decimal.Decimal, len(rows))
	for i, row := range rows {
		dates[i] = row.Date
		prices[i] = row.Price.Decimal
	}
	return QuoteFunc(dates, prices), nil
}

// QuoteFunc returns a function that answers the latest quote in dates on or before a date, at most 7 days before it;
// dates are ascending and match prices.
func QuoteFunc(dates []string, prices []decimal.Decimal) func(date string) (decimal.Decimal, bool) {
	n := len(dates)
	if len(prices) < n {
		n = len(prices)
	}
	dates = dates[:n]
	prices = prices[:n]
	return func(date string) (decimal.Decimal, bool) {
		i := sort.Search(len(dates), func(i int) bool { return dates[i] > date })
		if i == 0 {
			return decimal.Zero, false
		}
		quoteDate, quotePrice := dates[i-1], prices[i-1]
		day, err := time.Parse(time.DateOnly, date)
		if err != nil {
			return decimal.Zero, false
		}
		quoted, err := time.Parse(time.DateOnly, quoteDate)
		if err != nil {
			return decimal.Zero, false
		}
		if day.Sub(quoted) > 7*24*time.Hour {
			return decimal.Zero, false
		}
		return quotePrice, true
	}
}

// isDay says whether s is a calendar date as YYYY-MM-DD.
func isDay(s string) bool {
	d, err := time.Parse(time.DateOnly, s)
	return err == nil && d.Format(time.DateOnly) == s
}

// Reduce returns n:o in lowest terms.
func Reduce(n, o int64) (int64, int64) {
	a, b := n, o
	if a < 0 {
		a = -a
	}
	if b < 0 {
		b = -b
	}
	for b != 0 {
		a, b = b, a%b
	}
	if a == 0 {
		return n, o
	}
	return n / a, o / a
}

// Report stores the splits a provider reported for the instrument, in date order. It skips a split whose date is not
// a day or is after today (UTC of now), whose ratio is not a ratio, that is within 7 days of the date or reported date
// of any split of the instrument, whatever its status, or that has the same reduced ratio as one whose date is within
// 31 days. It returns how many it added.
func Report(ctx context.Context, querier db.Querier, instrument uuid.UUID, provider string, reported []Reported, now time.Time) (added int, err error) {
	items := append([]Reported(nil), reported...)
	sort.SliceStable(items, func(i, j int) bool { return items[i].Date < items[j].Date })
	existingMap, err := Of(ctx, querier, []uuid.UUID{instrument})
	if err != nil {
		return 0, err
	}
	existing := existingMap[instrument]
	today := now.UTC().Format(time.DateOnly)
	for _, item := range items {
		if !isDay(item.Date) || item.Date > today {
			continue
		}
		n, o, ok := Ratio(item.New, item.Old)
		if !ok {
			continue
		}
		day, err := time.Parse(time.DateOnly, item.Date)
		if err != nil {
			continue
		}
		within := func(other string, days int) bool {
			d, err := time.Parse(time.DateOnly, other)
			if err != nil {
				return false
			}
			diff := day.Sub(d)
			if diff < 0 {
				diff = -diff
			}
			return diff <= time.Duration(days)*24*time.Hour
		}
		skip := false
		for _, s := range existing {
			if within(s.Date, 7) || (s.ReportedDate != nil && within(*s.ReportedDate, 7)) {
				skip = true
				break
			}
			if within(s.Date, 31) {
				rn, ro := Reduce(s.New, s.Old)
				if rn == n && ro == o {
					skip = true
					break
				}
			}
		}
		if skip {
			continue
		}
		status := Asking
		if Clear(n, o) {
			status = Applied
		}
		reportedNew, reportedOld := n, o
		reportedDate := item.Date
		split := Split{
			ID:           uuid.NewV7(),
			InstrumentID: instrument,
			Date:         item.Date,
			New:          n,
			Old:          o,
			ReportedNew:  &reportedNew,
			ReportedOld:  &reportedOld,
			ReportedDate: &reportedDate,
			Source:       provider,
			Status:       status,
		}
		stamp := db.Time{Time: now}
		if err := q.New().InsertSplit(ctx, querier, q.InsertSplitParams{
			ID:           split.ID,
			InstrumentID: split.InstrumentID,
			Date:         split.Date,
			NewUnits:     split.New,
			OldUnits:     split.Old,
			ReportedNew:  split.ReportedNew,
			ReportedOld:  split.ReportedOld,
			ReportedDate: split.ReportedDate,
			Source:       split.Source,
			Status:       split.Status,
			CreatedAt:    stamp,
			UpdatedAt:    stamp,
		}); err != nil {
			return added, err
		}
		existing = append(existing, split)
		added++
	}
	return added, nil
}

// Add adds a split a user set on date with ratio n:o and status Applied. It returns ErrSameDay when a split other
// than an Unchanged one already exists that day; an Unchanged one is changed to Applied with the new ratio.
func Add(ctx context.Context, querier db.Querier, instrument uuid.UUID, date string, n, o int64, now time.Time) (Split, error) {
	var existingID uuid.UUID
	var existingStatus string
	err := querier.QueryRow(ctx,
		"SELECT id, status FROM instrument_splits WHERE instrument_id = $1 AND date = $2",
		instrument, date).Scan(&existingID, &existingStatus)
	switch {
	case err == nil:
		if existingStatus != Unchanged {
			return Split{}, ErrSameDay
		}
		if err := q.New().UpdateSplitApplied(ctx, querier, q.UpdateSplitAppliedParams{
			NewUnits: n, OldUnits: o, UpdatedAt: db.Time{Time: now}, ID: existingID}); err != nil {
			return Split{}, err
		}
		return Get(ctx, querier, existingID)
	case errors.Is(err, db.ErrNoRows):
		id := uuid.NewV7()
		stamp := db.Time{Time: now}
		if err := q.New().InsertSplit(ctx, querier, q.InsertSplitParams{
			ID:           id,
			InstrumentID: instrument,
			Date:         date,
			NewUnits:     n,
			OldUnits:     o,
			Source:       UserSource,
			Status:       Applied,
			CreatedAt:    stamp,
			UpdatedAt:    stamp,
		}); err != nil {
			return Split{}, err
		}
		return Get(ctx, querier, id)
	default:
		return Split{}, err
	}
}

// Change sets the split id's date, ratio and status Applied, and removes it from every owner's kept splits. It
// returns ErrSameDay when another split, whatever its status, has that day.
func Change(ctx context.Context, querier db.Querier, id uuid.UUID, date string, n, o int64, now time.Time) error {
	err := db.BeginFunc(ctx, querier, func(tx *db.Tx) error {
		if err := q.New().ChangeSplit(ctx, tx, q.ChangeSplitParams{
			Date: date, NewUnits: n, OldUnits: o, UpdatedAt: db.Time{Time: now}, ID: id}); err != nil {
			return err
		}
		return q.New().UnkeepSplit(ctx, tx, id)
	})
	if db.IsUniqueViolation(err) {
		return ErrSameDay
	}
	return err
}

// SetUnchanged sets the split id's status Unchanged and removes it from every owner's kept splits.
func SetUnchanged(ctx context.Context, querier db.Querier, id uuid.UUID, now time.Time) error {
	return db.BeginFunc(ctx, querier, func(tx *db.Tx) error {
		if err := q.New().SetSplitUnchanged(ctx, tx, q.SetSplitUnchangedParams{
			UpdatedAt: db.Time{Time: now}, ID: id}); err != nil {
			return err
		}
		return q.New().UnkeepSplit(ctx, tx, id)
	})
}

// Remove deletes the split id when its source is a user, else sets it Unchanged, and removes it from every owner's kept
// splits.
func Remove(ctx context.Context, querier db.Querier, id uuid.UUID, now time.Time) error {
	return db.BeginFunc(ctx, querier, func(tx *db.Tx) error {
		n, err := q.New().DeleteUserSplit(ctx, tx, id)
		if err != nil {
			return err
		}
		if n == 0 {
			if err := q.New().SetSplitUnchanged(ctx, tx, q.SetSplitUnchangedParams{
				UpdatedAt: db.Time{Time: now}, ID: id}); err != nil {
				return err
			}
		}
		return q.New().UnkeepSplit(ctx, tx, id)
	})
}
