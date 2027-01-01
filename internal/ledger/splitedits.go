package ledger

import (
	"context"
	"errors"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/splits"
)

var (
	// ErrSplitThatDay: a split is already on that day.
	ErrSplitThatDay = errors.New("there is already a split on this day")
	// ErrSplitNeeded: another owner's transactions recorded after the split depend on it.
	ErrSplitNeeded = errors.New("transactions recorded after this split depend on it, so it stays as it is")
)

// splitSeen returns the instrument id as owner sees it, or ErrNotFound when owner's ledger has not used it or owner
// added it.
func splitSeen(ctx context.Context, q db.Querier, owner, instrument uuid.UUID) (api.Instrument, error) {
	i, err := scanInstrument(q.QueryRow(ctx, selectInstruments+" WHERE "+seenBy+" AND i.id = $2", owner, instrument))
	if errors.Is(err, db.ErrNoRows) {
		return i, ErrNotFound
	}
	return i, err
}

// checkSplitWrite checks a split's date, ratio and today, returning Invalid for each field that breaks a rule.
func checkSplitWrite(date string, n, o int64, today string) Invalid {
	fields := Invalid{}
	if !api.IsDate(date) {
		fields["date"] = "Use a date like 2024-06-10."
	} else if date > today {
		fields["date"] = "The date is in the future."
	}
	valid := true
	if n < 1 || n > 1000000 {
		fields["newUnits"] = "Use a whole number above 0."
		valid = false
	}
	if o < 1 || o > 1000000 {
		fields["oldUnits"] = "Use a whole number above 0."
		valid = false
	}
	if valid && n == o {
		fields["newUnits"] = "The two numbers are the same, so nothing changes."
	}
	if len(fields) == 0 {
		return nil
	}
	return fields
}

// splitOwner is one owner's unit rows of the instrument and how the splits stood for them before the edit.
type splitOwner struct {
	owner  uuid.UUID
	rows   []splits.Row
	before splits.Decision
}

// splitOwnersOf returns the owners with unit rows of the instrument, in no particular order.
func splitOwnersOf(ctx context.Context, q db.Querier, instrument uuid.UUID) ([]uuid.UUID, error) {
	rows, err := q.Query(ctx, "SELECT DISTINCT owner_id FROM transactions WHERE instrument_id = $1 AND "+UnitRows, instrument)
	if err != nil {
		return nil, err
	}
	return db.CollectRows(rows, func(row db.CollectableRow) (uuid.UUID, error) {
		var id uuid.UUID
		err := row.Scan(&id)
		return id, err
	})
}

// splitStanding reads instrument's splits and decides how they stand for owner of rows.
func splitStanding(ctx context.Context, q db.Querier, owner, instrument uuid.UUID, rows []splits.Row) ([]splits.Split, splits.Decision, error) {
	histories, err := splits.Decided(ctx, q, owner, map[uuid.UUID][]splits.Row{instrument: rows})
	if err != nil {
		return nil, splits.Decision{}, err
	}
	h, ok := histories[instrument]
	if !ok { // Decided leaves out an instrument with no splits; its rows still stand with none counting.
		return nil, splits.Decide(nil, rows, nil, nil), nil
	}
	return h.Splits, h.Decision, nil
}

// seenSplit returns split id when the writer's owner sees its instrument, or ErrNotFound when it does not exist or the
// owner does not see it.
func (w *Writer) seenSplit(ctx context.Context, id uuid.UUID) (splits.Split, error) {
	s, err := splits.Get(ctx, w.tx, id)
	if errors.Is(err, db.ErrNoRows) {
		return splits.Split{}, ErrNotFound
	}
	if err != nil {
		return splits.Split{}, err
	}
	if _, err := splitSeen(ctx, w.tx, w.owner, s.InstrumentID); err != nil {
		return splits.Split{}, err
	}
	return s, nil
}

// readSplitOwners reads every owner with unit rows of the instrument and how the splits stand for them before an edit.
func readSplitOwners(ctx context.Context, q db.Querier, instrument uuid.UUID) ([]splitOwner, error) {
	ids, err := splitOwnersOf(ctx, q, instrument)
	if err != nil {
		return nil, err
	}
	out := make([]splitOwner, 0, len(ids))
	for _, id := range ids {
		rows, err := readSplitRows(ctx, q, id, instrument)
		if err != nil {
			return nil, err
		}
		_, before, err := splitStanding(ctx, q, id, instrument, rows)
		if err != nil {
			return nil, err
		}
		out = append(out, splitOwner{owner: id, rows: rows, before: before})
	}
	return out, nil
}

// checkSplitEdit decides how the splits stand for every owner of instrument's unit rows after the edit of splitID. On
// an addition or a change it returns a *Shortfall named for the caller when the caller's decision has the edited split
// Conflict or a Short; on a removal it returns ErrSplitNeeded when the caller is short; and on any edit it returns
// ErrSplitNeeded when another owner is newly short.
func checkSplitEdit(ctx context.Context, tx *db.Tx, caller, instrument, splitID uuid.UUID, owners []splitOwner, removing bool) error {
	for _, o := range owners {
		list, after, err := splitStanding(ctx, tx, o.owner, instrument, o.rows)
		if err != nil {
			return err
		}
		if o.owner == caller && !removing {
			var sf *splits.Shortfall
			if after.Standing[splitID] == splits.Conflict {
				sf = splits.Short(list, o.rows, func(id uuid.UUID) bool {
					return after.Standing[id] == splits.Counts || id == splitID
				})
			} else {
				sf = after.Short
			}
			if sf != nil {
				s := splitShortfall(instrument, sf)
				s.SplitEdit = true
				if err := nameShortfall(ctx, tx, caller, s); err != nil {
					return err
				}
				return s
			}
			continue
		}
		if o.owner == caller {
			if after.Short != nil {
				return ErrSplitNeeded
			}
			continue
		}
		if after.Short != nil && o.before.Short == nil {
			return ErrSplitNeeded
		}
	}
	return nil
}

// AddSplit adds a split of instrument on date with ratio n:o for owner, in one write transaction, with today
// (YYYY-MM-DD) the owner's today. It returns ErrNotFound when owner does not see the instrument, Invalid when the
// instrument is not an equity or a field is invalid, ErrSplitThatDay when a split is already on that day, *Shortfall
// when the split would leave the caller's position short, or ErrSplitNeeded when another owner's transactions depend on
// it.
func (l *Ledger) AddSplit(ctx context.Context, owner, instrument uuid.UUID, date string, n, o int64, today string) (out splits.Split, err error) {
	err = l.Write(ctx, owner, User, func(w *Writer) error {
		tx := w.tx
		i, err := splitSeen(ctx, tx, owner, instrument)
		if err != nil {
			return err
		}
		if i.Kind != Equity {
			return Invalid{"instrumentId": "Only shares and funds can split."}
		}
		if fields := checkSplitWrite(date, n, o, today); fields != nil {
			return fields
		}
		n, o = splits.Reduce(n, o)
		owners, err := readSplitOwners(ctx, tx, instrument)
		if err != nil {
			return err
		}
		added, err := splits.Add(ctx, tx, instrument, date, n, o, l.now())
		if errors.Is(err, splits.ErrSameDay) {
			return ErrSplitThatDay
		}
		if err != nil {
			return err
		}
		if err := checkSplitEdit(ctx, tx, owner, instrument, added.ID, owners, false); err != nil {
			return err
		}
		out = added
		return nil
	})
	return out, err
}

// ChangeSplit changes split id's date and ratio as owner, in one write transaction, with today (YYYY-MM-DD) the
// owner's today. It returns ErrNotFound when the split does not exist or owner does not see its instrument, Invalid
// for a field that breaks a rule, ErrSplitThatDay when another split is already on that day, *Shortfall when the
// change would leave the caller's position short, or ErrSplitNeeded when another owner's transactions depend on it.
func (l *Ledger) ChangeSplit(ctx context.Context, owner, id uuid.UUID, date string, n, o int64, today string) (out splits.Split, err error) {
	err = l.Write(ctx, owner, User, func(w *Writer) error {
		tx := w.tx
		s, err := w.seenSplit(ctx, id)
		if err != nil {
			return err
		}
		if fields := checkSplitWrite(date, n, o, today); fields != nil {
			return fields
		}
		n, o = splits.Reduce(n, o)
		owners, err := readSplitOwners(ctx, tx, s.InstrumentID)
		if err != nil {
			return err
		}
		if err := splits.Change(ctx, tx, id, date, n, o, l.now()); err != nil {
			if errors.Is(err, splits.ErrSameDay) {
				return ErrSplitThatDay
			}
			return err
		}
		if err := checkSplitEdit(ctx, tx, owner, s.InstrumentID, id, owners, false); err != nil {
			return err
		}
		out, err = splits.Get(ctx, tx, id)
		return err
	})
	return out, err
}

// RemoveSplit removes split id as owner, in one write transaction: a split a user added is deleted, a reported one is
// kept as Unchanged, and an Unchanged one changes nothing. It returns ErrNotFound when the split does not exist or the
// owner does not see its instrument, or ErrSplitNeeded when the removal would leave the caller or another owner short.
func (l *Ledger) RemoveSplit(ctx context.Context, owner, id uuid.UUID) error {
	return l.Write(ctx, owner, User, func(w *Writer) error {
		tx := w.tx
		s, err := w.seenSplit(ctx, id)
		if err != nil {
			return err
		}
		if s.Status == splits.Unchanged {
			return nil
		}
		owners, err := readSplitOwners(ctx, tx, s.InstrumentID)
		if err != nil {
			return err
		}
		if err := splits.Remove(ctx, tx, id, l.now()); err != nil {
			return err
		}
		return checkSplitEdit(ctx, tx, owner, s.InstrumentID, id, owners, true)
	})
}

// KeepSplit keeps split id for owner, in one write transaction: owner's transactions are right as entered, so the split
// counts for them. Keeping a split that is not Applied, or one already kept, changes nothing. It returns ErrNotFound
// when the split does not exist or owner does not see its instrument, or a *Shortfall when keeping the split would
// leave the owner's position short, and then has kept nothing.
func (l *Ledger) KeepSplit(ctx context.Context, owner, id uuid.UUID) error {
	return l.Write(ctx, owner, User, func(w *Writer) error {
		tx := w.tx
		s, err := w.seenSplit(ctx, id)
		if err != nil {
			return err
		}
		if s.Status != splits.Applied {
			return nil
		}
		if err := splits.Keep(ctx, tx, owner, id); err != nil {
			return err
		}
		rows, err := readSplitRows(ctx, tx, owner, s.InstrumentID)
		if err != nil {
			return err
		}
		_, d, err := splitStanding(ctx, tx, owner, s.InstrumentID, rows)
		if err != nil {
			return err
		}
		if d.Short != nil {
			short := splitShortfall(s.InstrumentID, d.Short)
			short.SplitEdit = true
			if err := nameShortfall(ctx, tx, owner, short); err != nil {
				return err
			}
			return short
		}
		return nil
	})
}
