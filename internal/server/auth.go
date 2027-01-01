package server

import (
	"context"
	"errors"
	"net/http"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/auth"
	"github.com/grodt-app/grodt/internal/backup"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/format"
)

const sessionCookie = "grodt_session"

// user is the logged-in user of a request to a user route. A handler gets it with currentUser(r).
type user struct {
	ID           uuid.UUID
	Username     string
	HomeCurrency *string
	TimeZone     *string
	Locale       string
}

type userKey struct{}

// currentUser returns the logged-in user. Call it only in a handler of a user route.
func currentUser(r *http.Request) user { return r.Context().Value(userKey{}).(user) }

func (u user) me() api.Me {
	return api.Me{Username: u.Username, HomeCurrency: u.HomeCurrency, TimeZone: u.TimeZone, Locale: u.Locale}
}

// me is the user as api.Me, with BackupNotice: true while a restore brought back a backup with no
// passphrase, until one is confirmed.
func (s *Server) me(ctx context.Context, u user) (api.Me, error) {
	out := u.me()
	restored, err := backup.RestoredUnencrypted(ctx, s.db)
	if err != nil {
		return api.Me{}, err
	}
	out.BackupNotice = restored
	return out, nil
}

// authenticate returns the user of the request's session; its error is the reply, which handle writes. When it renews
// the session's cookie, it has set it on w.
func (s *Server) authenticate(w http.ResponseWriter, r *http.Request) (user, error) {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return user{}, newError(http.StatusUnauthorized, "unauthenticated", "Log in first.", nil)
	}
	found, renewed, err := auth.Session(r.Context(), s.db, c.Value, s.now())
	if errors.Is(err, auth.ErrNoSession) {
		return user{}, newError(http.StatusUnauthorized, "unauthenticated", "Log in first.", nil)
	} else if errors.Is(err, auth.ErrSessionExpired) {
		return user{}, newError(http.StatusUnauthorized, "unauthenticated", "Your session has ended; log in again.", nil)
	} else if err != nil {
		return user{}, err
	}
	if renewed {
		s.setSessionCookie(w, r, c.Value, int(auth.SessionLifetime.Seconds()))
	}
	return userFrom(found), nil
}

// userFrom returns a user of internal/auth as this package's user.
func userFrom(u auth.User) user {
	return user{ID: u.ID, Username: u.Username,
		HomeCurrency: u.HomeCurrency, TimeZone: u.TimeZone, Locale: u.Locale}
}

// startSession stores a new session for userID and sets its cookie.
func (s *Server) startSession(ctx context.Context, w http.ResponseWriter, r *http.Request, userID uuid.UUID) error {
	token, err := auth.StartSession(ctx, s.db, userID, s.now())
	if err != nil {
		return err
	}
	s.setSessionCookie(w, r, token, int(auth.SessionLifetime.Seconds()))
	return nil
}

// setSessionCookie sets the session cookie; maxAge -1 removes it.
func (s *Server) setSessionCookie(w http.ResponseWriter, r *http.Request, token string, maxAge int) {
	http.SetCookie(w, &http.Cookie{
		Name:     sessionCookie,
		Value:    token,
		Path:     "/",
		MaxAge:   maxAge,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
		Secure:   s.overHTTPS(r),
	})
}

func (s *Server) getSetup(w http.ResponseWriter, r *http.Request) error {
	n, err := auth.UsersExist(r.Context(), s.db)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.SetupStatus{Needed: n == 0})
	return nil
}

func (s *Server) postSetup(w http.ResponseWriter, r *http.Request) error {
	if err := s.limit(w, r, "setup-address:"+limitAddr(s.clientAddr(r)), setupRequestsPerAddress, time.Minute, s.now()); err != nil {
		return err
	}
	var req api.SetupRequest
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	ctx := r.Context()
	// A request with no user is formatted in the locale its Accept-Language asks for; the first user starts
	// with it.
	u, token, err := auth.SetUp(ctx, s.db, s.hasher, req.SetupCode, req.Username, req.Password,
		format.FromAcceptLanguage(r.Header.Get("Accept-Language")), s.now())
	var refused *auth.SetUpInvalid
	if errors.As(err, &refused) {
		return invalid(refused.Fields)
	} else if errors.Is(err, auth.ErrSetUpDone) {
		return conflict("", "Setup is done already; log in instead.")
	} else if err != nil {
		return err
	}
	s.setSessionCookie(w, r, token, int(auth.SessionLifetime.Seconds()))
	me, err := s.me(ctx, userFrom(u))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, me)
	return nil
}

func (s *Server) postSession(w http.ResponseWriter, r *http.Request) error {
	now := s.now()
	if err := s.limit(w, r, "login-address:"+limitAddr(s.clientAddr(r)), loginRequestsPerAddress, time.Minute, now); err != nil {
		return err
	}
	var req api.LoginRequest
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	if fields := auth.CheckLogin(req.Username, req.Password); len(fields) > 0 {
		return invalid(fields)
	}
	ctx := r.Context()
	var u user
	// The failure is taken, and given back, by passwordAttempt, with the limits of a login.
	ok, err := s.passwordAttempt(w, r, req.Username, func() (bool, error) {
		found, ok, err := auth.CheckPassword(ctx, s.db, s.hasher, req.Username, req.Password)
		if err != nil {
			return false, err
		}
		u = userFrom(found)
		return ok, nil
	})
	if err != nil {
		return err
	}
	if !ok {
		return newError(http.StatusUnauthorized, "unauthenticated", "The username or the password is wrong.", nil)
	}
	if err := s.startSession(ctx, w, r, u.ID); err != nil {
		return err
	}
	me, err := s.me(ctx, u)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusCreated, me)
	return nil
}

func (s *Server) deleteSession(w http.ResponseWriter, r *http.Request) error {
	c, err := r.Cookie(sessionCookie)
	if err != nil { // a user route has a session cookie, so this would be a bug
		return err
	}
	if err := auth.DeleteSession(r.Context(), s.db, auth.TokenHash(c.Value)); err != nil {
		return err
	}
	s.setSessionCookie(w, r, "", -1)
	w.WriteHeader(http.StatusNoContent)
	return nil
}

func (s *Server) getMe(w http.ResponseWriter, r *http.Request) error {
	me, err := s.me(r.Context(), currentUser(r))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, me)
	return nil
}

func (s *Server) patchMe(w http.ResponseWriter, r *http.Request) error {
	var req api.MeUpdate
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	fields := auth.CheckMe(req)
	if len(fields) > 0 {
		return invalid(fields)
	}
	u := currentUser(r)
	saved, err := auth.UpdateMe(r.Context(), s.db, u.ID, req.Username, req.HomeCurrency, req.TimeZone, req.Locale)
	if db.IsUniqueViolation(err) {
		return conflict("username", "Another user has this username.")
	} else if err != nil {
		return err
	}
	u.Username, u.HomeCurrency, u.TimeZone, u.Locale = saved.Username, saved.HomeCurrency, saved.TimeZone, saved.Locale
	s.queueFX(r.Context())
	if req.TimeZone != nil { // the backup job's, until the backup settings are saved, is the first user's
		s.syncBackupScheduleLater(r.Context())
	}
	me, err := s.me(r.Context(), u)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, me)
	return nil
}

// postPassword changes the user's password and ends every other session of theirs; the one it was sent in goes on.
func (s *Server) postPassword(w http.ResponseWriter, r *http.Request) error {
	var req api.PasswordChange
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	c, err := r.Cookie(sessionCookie)
	if err != nil { // a user route has a session cookie, so this would be a bug
		return err
	}
	fields := map[string]string{}
	ctx := r.Context()
	u := currentUser(r)
	// Checking the current password, hashing the new one and writing it take one turn: they are one request's work. A
	// wrong current password counts as a login failure of the user's name.
	ok, err := s.passwordAttempt(w, r, u.Username, func() (bool, error) {
		err := auth.ChangePassword(ctx, s.db, s.hasher, u.ID, req.CurrentPassword, req.NewPassword, auth.TokenHash(c.Value))
		var refused *auth.PasswordInvalid
		if errors.As(err, &refused) {
			if refused.NewPassword {
				fields["newPassword"] = auth.PasswordRule
			}
			return !refused.CurrentPassword, nil
		}
		return err == nil, err
	})
	if err != nil {
		return err
	}
	if !ok {
		fields["currentPassword"] = "This is not your current password."
	}
	if len(fields) > 0 {
		return invalid(fields)
	}
	w.WriteHeader(http.StatusNoContent)
	return nil
}
