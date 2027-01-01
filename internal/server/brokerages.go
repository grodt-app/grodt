package server

import (
	"context"
	"net/http"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/places"
)

func (s *Server) getBrokerages(w http.ResponseWriter, r *http.Request) error {
	// shortcut: no paging, a user has a handful of these; add the cursor when a list can grow long
	items, err := places.Brokerages(r.Context(), s.db, currentUser(r).ID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.Brokerage]{Items: items})
	return nil
}

// ownedBrokerage reads the path's brokerage, owned by the logged-in user.
func (s *Server) ownedBrokerage(ctx context.Context, id, owner uuid.UUID) (api.Brokerage, error) {
	b, err := places.Brokerage(ctx, s.db, owner, id)
	return b, placeError(err)
}

// loadBrokerageRow reads the path's brokerage, owned by the logged-in user.
func (s *Server) loadBrokerageRow(r *http.Request) (api.Brokerage, error) {
	return owned(r, s.ownedBrokerage)
}

func (s *Server) getBrokerage(w http.ResponseWriter, r *http.Request) error {
	b, err := s.loadBrokerageRow(r)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, b)
	return nil
}

func (s *Server) postBrokerage(w http.ResponseWriter, r *http.Request) error {
	var req api.BrokerageCreate
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	b, err := places.CreateBrokerage(r.Context(), s.db, currentUser(r).ID, req.Name)
	if err := placeError(err); err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, b)
	return nil
}

func (s *Server) patchBrokerage(w http.ResponseWriter, r *http.Request) error {
	b, err := s.loadBrokerageRow(r)
	if err != nil {
		return err
	}
	var req api.BrokerageUpdate
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	b, err = places.RenameBrokerage(r.Context(), s.db, currentUser(r).ID, b.ID, req.Name, s.now())
	if err := placeError(err); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, b)
	return nil
}

func (s *Server) deleteBrokerage(w http.ResponseWriter, r *http.Request) error {
	id, ok := pathID(r)
	if !ok {
		return errNotFound
	}
	deleted, err := places.DeleteBrokerage(r.Context(), s.db, currentUser(r).ID, id)
	switch {
	case db.IsForeignKeyViolation(err):
		return conflict("", "This brokerage still has accounts. Delete them or move them to another brokerage first.")
	case err != nil:
		return err
	case !deleted:
		return errNotFound
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
