package server

import (
	"errors"
	"net/http"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/format"
	"github.com/grodt-app/grodt/internal/screens"
	"github.com/grodt-app/grodt/internal/updater"
)

// versionAnswer is the Version page's answer for the user of r: the updater's status st (or the error err of asking
// it), in their locale and time zone (UTC while they have none).
func (s *Server) versionAnswer(r *http.Request, st updater.Status, err error) api.ServerUpdate {
	u := currentUser(r)
	loc := time.UTC
	if u.TimeZone != nil {
		if l, err := time.LoadLocation(*u.TimeZone); err == nil {
			loc = l
		}
	}
	return screens.Version(st, err, s.version, format.For(u.Locale), loc, s.now())
}

// getServerUpdate answers GET /api/v1/server/update: the updater's status, or how to update without it.
func (s *Server) getServerUpdate(w http.ResponseWriter, r *http.Request) error {
	st, err := s.updater.Status(r.Context())
	writeJSON(w, http.StatusOK, s.versionAnswer(r, st, err))
	return nil
}

// postServerUpdateCheck answers POST /api/v1/server/update/check: it asks the updater to check now, and answers as
// getServerUpdate does.
func (s *Server) postServerUpdateCheck(w http.ResponseWriter, r *http.Request) error {
	st, err := s.updater.Check(r.Context())
	writeJSON(w, http.StatusOK, s.versionAnswer(r, st, err))
	return nil
}

// postServerUpdate answers POST /api/v1/server/update: it asks the updater to update Grodt, and answers 202 with its
// status. An update the updater refuses is a conflict with its message; so is there being no updater to ask.
func (s *Server) postServerUpdate(w http.ResponseWriter, r *http.Request) error {
	st, err := s.updater.Update(r.Context())
	var refused *updater.RefusedError
	switch {
	case errors.As(err, &refused):
		return conflict("", refused.Message)
	case errors.Is(err, updater.ErrUnavailable):
		return conflict("", "The updater is not running: update Grodt with the install line on the server.")
	case err != nil:
		return err
	}
	writeJSON(w, http.StatusAccepted, s.versionAnswer(r, st, nil))
	return nil
}
