package server

import (
	"errors"
	"net/http"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/splits"
)

// splitAnswer is s as the API sends it.
func splitAnswer(s splits.Split) api.Split {
	return api.Split{
		ID:           s.ID,
		InstrumentID: s.InstrumentID,
		Date:         s.Date,
		NewUnits:     s.New,
		OldUnits:     s.Old,
		Status:       s.Status,
		Source:       s.Source,
	}
}

// loadSplit returns the split of the path when the logged-in user sees its instrument; errNotFound otherwise.
func (s *Server) loadSplit(r *http.Request) (splits.Split, error) {
	id, ok := pathID(r)
	if !ok {
		return splits.Split{}, errNotFound
	}
	sp, err := splits.Get(r.Context(), s.db, id)
	if errors.Is(err, db.ErrNoRows) {
		return splits.Split{}, errNotFound
	}
	if err != nil {
		return splits.Split{}, err
	}
	if _, err := s.ledger.Instrument(r.Context(), currentUser(r).ID, sp.InstrumentID); err != nil {
		return splits.Split{}, ledgerError(err)
	}
	return sp, nil
}

// splitToday is the logged-in user's today, or the API's answer when they have no time zone.
func (s *Server) splitToday(r *http.Request) (string, error) {
	today, ok := currentUser(r).today(s.now())
	if !ok {
		return "", newError(http.StatusUnprocessableEntity, "validation_failed", noTimeZone, map[string]string{"date": noTimeZone})
	}
	return today, nil
}

// postInstrumentSplit adds a split to an instrument the user sees. Any other instrument answers not_found, whatever
// the body.
func (s *Server) postInstrumentSplit(w http.ResponseWriter, r *http.Request) error {
	id, ok := pathID(r)
	if !ok {
		return errNotFound
	}
	owner := currentUser(r).ID
	if _, err := s.ledger.Instrument(r.Context(), owner, id); err != nil {
		return ledgerError(err)
	}
	var req api.SplitWrite
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	today, err := s.splitToday(r)
	if err != nil {
		return err
	}
	split, err := s.ledger.AddSplit(r.Context(), owner, id, req.Date, req.NewUnits, req.OldUnits, today)
	if err := ledgerError(err); err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, splitAnswer(split))
	return nil
}

// putSplit changes a split whose instrument the user sees. Any other split answers not_found, whatever the body.
func (s *Server) putSplit(w http.ResponseWriter, r *http.Request) error {
	sp, err := s.loadSplit(r)
	if err != nil {
		return err
	}
	var req api.SplitWrite
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	today, err := s.splitToday(r)
	if err != nil {
		return err
	}
	changed, err := s.ledger.ChangeSplit(r.Context(), currentUser(r).ID, sp.ID, req.Date, req.NewUnits, req.OldUnits, today)
	if err := ledgerError(err); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, splitAnswer(changed))
	return nil
}

// deleteSplit removes a split whose instrument the user sees: a user's split is deleted, a reported one kept as
// unchanged.
func (s *Server) deleteSplit(w http.ResponseWriter, r *http.Request) error {
	sp, err := s.loadSplit(r)
	if err != nil {
		return err
	}
	if err := ledgerError(s.ledger.RemoveSplit(r.Context(), currentUser(r).ID, sp.ID)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// postSplitFix fixes the user's transactions for a split whose instrument they see, and answers how many changed.
func (s *Server) postSplitFix(w http.ResponseWriter, r *http.Request) error {
	sp, err := s.loadSplit(r)
	if err != nil {
		return err
	}
	today, err := s.splitToday(r)
	if err != nil {
		return err
	}
	n, err := s.ledger.FixSplit(r.Context(), currentUser(r).ID, sp.ID, today)
	if err := ledgerError(err); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.SplitFix{Changed: n})
	return nil
}

// postSplitKeep keeps a split whose instrument the user sees for them: their transactions are right as entered. Keeping
// one that would leave their position short answers 422 insufficient_quantity.
func (s *Server) postSplitKeep(w http.ResponseWriter, r *http.Request) error {
	sp, err := s.loadSplit(r)
	if err != nil {
		return err
	}
	if err := ledgerError(s.ledger.KeepSplit(r.Context(), currentUser(r).ID, sp.ID)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
