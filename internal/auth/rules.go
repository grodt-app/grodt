package auth

import (
	"context"
	"errors"
	"fmt"
	"time"
	_ "time/tzdata" // the IANA time zones, so that a bare container without /usr/share/zoneinfo knows them too
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
)

// CheckMe returns the message for each field of a PATCH /me that breaks a rule, keyed as the request's fields are:
// nil when they are all valid or unset.
func CheckMe(u api.MeUpdate) map[string]string {
	fields := map[string]string{}
	if u.Username != nil && !UsernamePattern.MatchString(*u.Username) {
		fields["username"] = UsernameRule
	}
	if u.HomeCurrency != nil {
		if _, ok := api.Currencies[*u.HomeCurrency]; !ok {
			fields["homeCurrency"] = api.CurrencyRule
		}
	}
	if u.TimeZone != nil && !ValidTimeZone(*u.TimeZone) {
		fields["timeZone"] = "Use an IANA time zone name, such as Europe/Budapest."
	}
	if u.Locale != nil && !api.ValidLocale(*u.Locale) {
		fields["locale"] = "Choose a number and date format from the list, such as en-GB."
	}
	return fields
}

// CheckLogin returns the message for each empty field of a login, keyed as the request's fields are: nil when both
// are filled in.
func CheckLogin(username, password string) map[string]string {
	fields := map[string]string{}
	if username == "" {
		fields["username"] = "Enter your username."
	}
	if password == "" {
		fields["password"] = "Enter your password."
	}
	return fields
}

// CheckPassword returns the user named username and whether password is theirs, hashing under h. Only a name
// UsernamePattern allows is looked up; an unknown name costs one hash too, so that a wrong name and a wrong password
// take the same time. It answers true only for a known name and its password.
func CheckPassword(ctx context.Context, q db.Querier, h *Hasher, username, password string) (User, bool, error) {
	var found User
	var hash string
	err := db.ErrNoRows
	if UsernamePattern.MatchString(username) { // any other name cannot exist
		found, hash, err = UserByUsername(ctx, q, username)
	}
	known := err == nil
	if err != nil && !errors.Is(err, db.ErrNoRows) {
		return User{}, false, err
	}
	var ok bool
	if err := h.Do(ctx, func() (err error) {
		if known {
			ok, err = PasswordMatches(hash, password)
			return err
		}
		// The same work as checking a password, so that an unknown username takes as long as a wrong password.
		_, err = HashPassword(password)
		return err
	}); err != nil {
		return User{}, false, err
	}
	return found, ok, nil
}

// PasswordInvalid is ChangePassword's refusal of a change: CurrentPassword says the current password does not match,
// NewPassword that the new one breaks PasswordValid. Nothing is written.
type PasswordInvalid struct {
	CurrentPassword bool
	NewPassword     bool
}

// Error returns which field is not valid, for a log line.
func (e *PasswordInvalid) Error() string {
	return fmt.Sprintf("a password change is not valid: current %v, new %v", e.CurrentPassword, e.NewPassword)
}

// ChangePassword changes the password of userID from current to new: it checks the current one under h, checks the new
// one with PasswordValid, hashes it, then writes it and ends the user's sessions other than the one of keepTokenHash,
// in one transaction. A *PasswordInvalid says which field breaks a rule, and writes nothing.
func ChangePassword(ctx context.Context, d *db.DB, h *Hasher, userID uuid.UUID, current, new string,
	keepTokenHash []byte) error {
	refused := &PasswordInvalid{NewPassword: !PasswordValid(new)}
	var hash string
	if err := h.Do(ctx, func() (err error) {
		stored, err := PasswordHash(ctx, d, userID)
		if err != nil {
			return err
		}
		ok, err := PasswordMatches(stored, current)
		if err != nil {
			return err
		}
		refused.CurrentPassword = !ok
		if !ok || refused.NewPassword {
			return nil
		}
		hash, err = HashPassword(new)
		return err
	}); err != nil {
		return err
	}
	if refused.CurrentPassword || refused.NewPassword {
		return refused
	}
	return writePassword(ctx, d, userID, keepTokenHash, hash)
}

// writePassword writes newHash as the password of userID and ends their sessions other than the one of
// keepTokenHash, in one transaction. It refuses an empty hash: no password is ever set to none.
func writePassword(ctx context.Context, d *db.DB, userID uuid.UUID, keepTokenHash []byte, newHash string) error {
	if newHash == "" {
		return errors.New("auth: a password hash is empty")
	}
	return db.BeginFunc(ctx, d, func(tx *db.Tx) error {
		if err := SetPassword(ctx, tx, userID, newHash); err != nil {
			return err
		}
		return DeleteOtherSessions(ctx, tx, userID, keepTokenHash)
	})
}

// ValidTimeZone says whether name is an IANA time zone name, such as "Europe/Budapest". time.LoadLocation also takes
// "" and "Local", which are not names of a zone.
func ValidTimeZone(name string) bool {
	_, err := time.LoadLocation(name)
	return err == nil && name != "" && name != "Local"
}
