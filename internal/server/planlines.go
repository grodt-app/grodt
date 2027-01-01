package server

import (
	"net/http"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/places"
)

func (s *Server) getPlanLines(w http.ResponseWriter, r *http.Request) error {
	items, err := places.PlanLines(r.Context(), s.db, currentUser(r).ID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.PlanLine]{Items: items})
	return nil
}

func (s *Server) postPlanLine(w http.ResponseWriter, r *http.Request) error {
	var req api.PlanLineCreate
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	line, err := places.CreatePlanLine(r.Context(), s.db, currentUser(r).ID, req)
	if err := placeError(err); err != nil {
		return err
	}
	s.queueFX(r.Context())
	writeJSON(w, http.StatusCreated, line)
	return nil
}

func (s *Server) patchPlanLine(w http.ResponseWriter, r *http.Request) error {
	id, ok := pathID(r)
	if !ok {
		return errNotFound
	}
	var req api.PlanLineUpdate
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	line, err := places.UpdatePlanLine(r.Context(), s.db, currentUser(r).ID, id, req, s.now())
	if err := placeError(err); err != nil {
		return err
	}
	s.queueFX(r.Context())
	writeJSON(w, http.StatusOK, line)
	return nil
}

func (s *Server) deletePlanLine(w http.ResponseWriter, r *http.Request) error {
	id, ok := pathID(r)
	if !ok {
		return errNotFound
	}
	deleted, err := places.DeletePlanLine(r.Context(), s.db, currentUser(r).ID, id)
	if err := placeError(err); err != nil {
		return err
	}
	if !deleted {
		return errNotFound
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// putPlanLineOrder stores the order of the user's plan lines and answers the list in it. The ids must be the user's
// plan lines, each once; otherwise nothing changes, and another user's id is refused like an unknown one.
func (s *Server) putPlanLineOrder(w http.ResponseWriter, r *http.Request) error {
	var req api.PortfolioOrder
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	ids, fields := places.CheckPlanLineOrder(req.IDs)
	if len(fields) > 0 {
		return invalid(fields)
	}
	items, err := places.ReorderPlanLines(r.Context(), s.db, currentUser(r).ID, ids)
	if err := placeError(err); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.PlanLine]{Items: items})
	return nil
}
