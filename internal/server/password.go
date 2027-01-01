package server

import (
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/grodt-app/grodt/internal/auth"
	"github.com/grodt-app/grodt/internal/limits"
)

const (
	passwordNeeded = "Enter your password to confirm: this deletes transactions and cannot be undone."
	passwordWrong  = "This is not your password."
)

// passwordAttempt counts an attempt with a password for username against the login failures of that user name: five a
// minute from the request's address, and fifty an hour from anywhere, before check runs, so that parallel guesses
// cannot pass the limit and a refused one costs no hash, and gives both back when check says the password matches. Any
// name counts, known or not, so the limit tells nothing about which exist; the name is hashed into the key, so that
// any text a client sends makes a short key. check hashes a password and so takes its own turn of the hasher. Its error
// is the reply: a refused take is limit's 429, and a failure of check is its own; otherwise ok is what check answered.
func (s *Server) passwordAttempt(w http.ResponseWriter, r *http.Request, username string, check func() (ok bool, err error)) (bool, error) {
	now := s.now()
	ctx := r.Context()
	sum := auth.TokenHash(strings.ToLower(username))
	minute := fmt.Sprintf("login-failures:%x:%s", sum, limitAddr(s.clientAddr(r)))
	hour := fmt.Sprintf("login-failures-hour:%x", sum)
	if err := s.limit(w, r, minute, loginFailuresPerUsername, time.Minute, now); err != nil {
		return false, err
	}
	if err := s.limit(w, r, hour, loginFailuresPerUsernameHour, time.Hour, now); err != nil {
		return false, err
	}
	ok, err := check()
	if err != nil {
		return false, err
	}
	if ok {
		if err := limits.GiveBackLimit(ctx, s.db, minute, time.Minute, now); err != nil {
			return false, err
		}
		if err := limits.GiveBackLimit(ctx, s.db, hour, time.Hour, now); err != nil {
			return false, err
		}
	}
	return ok, nil
}

// confirm checks password, nil when the request sent none, against the password of r's user, as postPassword checks
// the current one, and adds its error to fields, the other errors of the request. Its error is the reply: a
// validation error when fields is not empty after it, or the error of the check. A wrong password counts as a login
// failure of the user's name (passwordAttempt). When the client went away while waiting its turn it returns
// auth.ErrGone, which writeErr answers with nothing.
func (s *Server) confirm(w http.ResponseWriter, r *http.Request, password *string, fields map[string]string) error {
	if password == nil {
		fields["password"] = passwordNeeded
	} else {
		u := currentUser(r)
		ok, err := s.passwordAttempt(w, r, u.Username, func() (ok bool, err error) {
			err = s.hasher.Do(r.Context(), func() (err error) {
				stored, err := auth.PasswordHash(r.Context(), s.db, u.ID)
				if err != nil {
					return err
				}
				ok, err = auth.PasswordMatches(stored, *password)
				return err
			})
			return ok, err
		})
		if err != nil {
			return err
		}
		if !ok {
			fields["password"] = passwordWrong
		}
	}
	if len(fields) > 0 {
		return invalid(fields)
	}
	return nil
}
