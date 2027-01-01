package server

import (
	"context"
	"net/http"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/places"
)

const noSuchBrokerage = "There is no such brokerage."

// errNoSuchBrokerage answers not_found for a brokerageId that names none of the user's brokerages.
var errNoSuchBrokerage = newError(http.StatusNotFound, "not_found", noSuchBrokerage, map[string]string{"brokerageId": noSuchBrokerage})

func (s *Server) getAccounts(w http.ResponseWriter, r *http.Request) error {
	var brokerageID *uuid.UUID
	if q := r.URL.Query(); q.Has("brokerageId") {
		id, err := uuid.Parse(q.Get("brokerageId"))
		if err != nil {
			return newError(http.StatusBadRequest, "bad_request", "brokerageId is not an id.", map[string]string{"brokerageId": "Is not an id."})
		}
		brokerageID = &id
	}
	// shortcut: no paging, a user has a handful of these; add the cursor when a list can grow long
	items, err := places.Accounts(r.Context(), s.db, currentUser(r).ID, brokerageID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.Account]{Items: items})
	return nil
}

// ownedAccount reads the path's account, owned by the logged-in user.
func (s *Server) ownedAccount(ctx context.Context, id, owner uuid.UUID) (api.Account, error) {
	a, err := places.Account(ctx, s.db, owner, id)
	return a, placeError(err)
}

// loadAccountRow reads the path's account, owned by the logged-in user.
func (s *Server) loadAccountRow(r *http.Request) (api.Account, error) {
	return owned(r, s.ownedAccount)
}

func (s *Server) getAccount(w http.ResponseWriter, r *http.Request) error {
	a, err := s.loadAccountRow(r)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, a)
	return nil
}

func (s *Server) postAccount(w http.ResponseWriter, r *http.Request) error {
	var req api.AccountCreate
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	a, err := places.CreateAccount(r.Context(), s.db, currentUser(r).ID, req)
	if err := placeError(err); err != nil {
		return err
	}
	s.queueFX(r.Context())
	writeJSON(w, http.StatusCreated, a)
	return nil
}

func (s *Server) patchAccount(w http.ResponseWriter, r *http.Request) error {
	a, err := s.loadAccountRow(r)
	if err != nil {
		return err
	}
	var req api.AccountUpdate
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	a, err = places.UpdateAccount(r.Context(), s.db, currentUser(r).ID, a.ID, req, s.now())
	if err := placeError(err); err != nil {
		return err
	}
	s.queueFX(r.Context())
	writeJSON(w, http.StatusOK, a)
	return nil
}

// deleteAccount deletes an account. One with transactions is deleted with all of them, and only with the password.
func (s *Server) deleteAccount(w http.ResponseWriter, r *http.Request) error {
	a, err := s.loadAccountRow(r)
	if err != nil {
		return err
	}
	var req api.AccountDelete
	if err := decodeOptionalBody(w, r, &req); err != nil {
		return err
	}
	owner := currentUser(r).ID
	if req.Password == nil {
		// Only an account without transactions goes without the password; the foreign key refuses any other.
		deleted, err := places.DeleteAccount(r.Context(), s.db, owner, a.ID)
		switch {
		case db.IsForeignKeyViolation(err):
			return invalid(map[string]string{"password": passwordNeeded})
		case err != nil:
			return err
		case !deleted:
			return errNotFound
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	if err := s.confirm(w, r, req.Password, map[string]string{}); err != nil {
		return err
	}
	if err := ledgerError(s.ledger.DeleteAccount(r.Context(), owner, a.ID)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
