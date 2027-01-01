package auth

import (
	"context"
	"crypto/subtle"
	"errors"
	"fmt"
	"strings"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/auth/q"
	"github.com/grodt-app/grodt/internal/db"
)

// The user commands of the grodt binary (create-user, reset-password) work on the database directly, with the web
// app's rules and hashing. Their errors are one line each, for a person at the server's console.

// Errors of the first user, which internal/server maps to its replies.
var (
	// ErrSetUpDone is a setup request once a user exists or the setup code is gone: setup was done already.
	ErrSetUpDone = errors.New("setup is done already")
)

// SetUpInvalid is SetUp's refusal of a request whose fields or setup code break a rule: a message for each field that
// is not valid, keyed as the server's fields are.
type SetUpInvalid struct {
	Fields map[string]string
}

// Error returns the fields and their messages, for a log line.
func (e *SetUpInvalid) Error() string { return fmt.Sprintf("invalid fields: %v", e.Fields) }

// CredentialError returns the web app's rules that username and password break, as one line; nil when both are valid.
func CredentialError(username, password string) error {
	fields := CredentialErrors(username, password)
	var msgs []string
	if rule, ok := fields["username"]; ok {
		msgs = append(msgs, "the username is not valid. "+rule)
	}
	if rule, ok := fields["password"]; ok {
		msgs = append(msgs, "the password is not valid. "+rule)
	}
	if len(msgs) == 0 {
		return nil
	}
	return errors.New(strings.Join(msgs, " "))
}

// CreateUser creates a user, and the setup code stops working. It returns whether the new user is the first.
func CreateUser(ctx context.Context, d *db.DB, username, password string) (first bool, err error) {
	if err := CredentialError(username, password); err != nil {
		return false, err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return false, err
	}
	err = db.BeginFunc(ctx, d, func(tx *db.Tx) error {
		// A write transaction runs alone, so a setup in progress and another create-user wait for this one: only one of
		// them finds no user and makes the first user.
		exists, err := q.New().UsersExist(ctx, tx)
		if err != nil {
			return err
		}
		first = exists == 0
		err = insertUser(ctx, tx, uuid.NewV7(), username, hash, "en-GB")
		if db.IsUniqueViolation(err) {
			return fmt.Errorf("another user is named %s already (usernames are compared without regard to capitals)", username)
		} else if err != nil {
			return err
		}
		return q.New().DeleteSetupCode(ctx, tx)
	})
	if err != nil {
		return false, err
	}
	return first, nil
}

// SetUp makes the first user with the newest setup code, and starts their session: it returns the user and the session
// token, last used at now. A user that exists or a code that is gone is ErrSetUpDone; a request whose fields or code
// break a rule is *SetUpInvalid, and writes nothing.
func SetUp(ctx context.Context, d *db.DB, h *Hasher, code, username, password, locale string,
	now time.Time) (user User, token string, err error) {
	// A write transaction runs alone, so a second, concurrent setup waits, then finds the code gone.
	err = db.BeginFunc(ctx, d, func(tx *db.Tx) error {
		stored, err := q.New().SetupCodeHash(ctx, tx)
		if err != nil && !errors.Is(err, db.ErrNoRows) {
			return err
		}
		userExists, err := q.New().UsersExist(ctx, tx)
		if err != nil {
			return err
		}
		if userExists != 0 || stored == nil {
			return ErrSetUpDone
		}
		fields := CredentialErrors(username, password)
		if subtle.ConstantTimeCompare(SetupCodeHash(code), stored) != 1 {
			fields["setupCode"] = SetupCodeRule
		}
		if len(fields) > 0 {
			return &SetUpInvalid{Fields: fields}
		}
		var hash string
		if err := h.Do(ctx, func() (err error) {
			hash, err = HashPassword(password)
			return err
		}); err != nil {
			return err
		}
		user = User{ID: uuid.NewV7(), Username: username, Locale: locale}
		if err := insertUser(ctx, tx, user.ID, user.Username, hash, locale); err != nil {
			return err
		}
		if err := q.New().DeleteSetupCode(ctx, tx); err != nil {
			return err
		}
		token, err = StartSession(ctx, tx, user.ID, now)
		return err
	})
	if err != nil {
		return User{}, "", err
	}
	return user, token, nil
}

// insertUser stores a user with the locale its request asked for.
func insertUser(ctx context.Context, d db.Querier, id uuid.UUID, username, passwordHash string, locale string) error {
	return q.New().CreateUser(ctx, d, q.CreateUserParams{
		ID: id, Username: username, PasswordHash: passwordHash, Locale: locale})
}

// ResetPassword sets the password of the user named username, without regard to capitals, and ends all their
// sessions.
func ResetPassword(ctx context.Context, d *db.DB, username, password string) error {
	if err := CredentialError(username, password); err != nil {
		return err
	}
	hash, err := HashPassword(password)
	if err != nil {
		return err
	}
	return db.BeginFunc(ctx, d, func(tx *db.Tx) error {
		rawID, err := q.New().ResetPassword(ctx, tx, q.ResetPasswordParams{PasswordHash: hash, Username: username})
		if errors.Is(err, db.ErrNoRows) {
			return fmt.Errorf("no user is named %s", username)
		} else if err != nil {
			return err
		}
		// sqlc names the generated method's handle db, hiding the package: the id comes back as text, parsed here.
		id, err := uuid.Parse(rawID)
		if err != nil {
			return err
		}
		return q.New().DeleteUserSessions(ctx, tx, id)
	})
}
