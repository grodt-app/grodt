package server

import (
	"context"
	"net/http"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/places"
)

func (s *Server) getPortfolios(w http.ResponseWriter, r *http.Request) error {
	// shortcut: no paging, a user has a handful of these; add the cursor when a list can grow long
	items, err := places.Portfolios(r.Context(), s.db, currentUser(r).ID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.Portfolio]{Items: items})
	return nil
}

// ownedPortfolio reads the path's portfolio, owned by the logged-in user.
func (s *Server) ownedPortfolio(ctx context.Context, id, owner uuid.UUID) (api.Portfolio, error) {
	p, err := places.Portfolio(ctx, s.db, owner, id)
	return p, placeError(err)
}

// loadPortfolioRow reads the path's portfolio, owned by the logged-in user.
func (s *Server) loadPortfolioRow(r *http.Request) (api.Portfolio, error) {
	return owned(r, s.ownedPortfolio)
}

func (s *Server) getPortfolio(w http.ResponseWriter, r *http.Request) error {
	p, err := s.loadPortfolioRow(r)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, p)
	return nil
}

func (s *Server) postPortfolio(w http.ResponseWriter, r *http.Request) error {
	var req api.PortfolioCreate
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	p, err := places.CreatePortfolio(r.Context(), s.db, currentUser(r).ID, req)
	if err := placeError(err); err != nil {
		return err
	}
	s.queueFX(r.Context())
	writeJSON(w, http.StatusCreated, p)
	return nil
}

func (s *Server) patchPortfolio(w http.ResponseWriter, r *http.Request) error {
	p, err := s.loadPortfolioRow(r)
	if err != nil {
		return err
	}
	var req api.PortfolioUpdate
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	p, err = places.UpdatePortfolio(r.Context(), s.db, currentUser(r).ID, p.ID, req, s.now())
	if err := placeError(err); err != nil {
		return err
	}
	s.queueFX(r.Context())
	writeJSON(w, http.StatusOK, p)
	return nil
}

// deletePortfolio deletes a portfolio. One with transactions needs the password and a choice of what becomes of them.
func (s *Server) deletePortfolio(w http.ResponseWriter, r *http.Request) error {
	p, err := s.loadPortfolioRow(r)
	if err != nil {
		return err
	}
	var req api.PortfolioDelete
	if err := decodeOptionalBody(w, r, &req); err != nil {
		return err
	}
	owner := currentUser(r).ID
	if req == (api.PortfolioDelete{}) {
		// Only a portfolio without transactions goes without the password; the foreign key refuses any other.
		deleted, err := places.DeletePortfolio(r.Context(), s.db, owner, p.ID)
		switch {
		case db.IsForeignKeyViolation(err):
			return invalid(map[string]string{"password": passwordNeeded, "transactions": places.ChoiceRule})
		case err != nil:
			return err
		case !deleted:
			return errNotFound
		}
		w.WriteHeader(http.StatusNoContent)
		return nil
	}
	to, fields := places.CheckDeletePortfolio(req, p.ID)
	if err := s.confirm(w, r, req.Password, fields); err != nil {
		return err
	}
	if err := ledgerError(s.ledger.DeletePortfolio(r.Context(), owner, p.ID, *req.Transactions != "delete", to)); err != nil {
		return err
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}

// putPortfolioOrder stores the order of the user's portfolios and answers the list in it. The ids must be the
// user's portfolios, each once; otherwise nothing changes, and another user's id is refused like an unknown one.
func (s *Server) putPortfolioOrder(w http.ResponseWriter, r *http.Request) error {
	var req api.PortfolioOrder
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	ids, fields := places.CheckOrder(req.IDs)
	if len(fields) > 0 {
		return invalid(fields)
	}
	items, err := places.ReorderPortfolios(r.Context(), s.db, currentUser(r).ID, ids)
	if err := placeError(err); err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.Portfolio]{Items: items})
	return nil
}
