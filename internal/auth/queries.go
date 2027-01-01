package auth

import (
	"context"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/auth/q"
	"github.com/grodt-app/grodt/internal/db"
)

// The statements internal/server runs itself: each is one query of queries.sql, with plain values, so that the
// package q stays internal to this package.

// UsersExist says whether any user exists.
func UsersExist(ctx context.Context, d db.Querier) (int64, error) {
	return q.New().UsersExist(ctx, d)
}

// UserByUsername reads a user by their name, without regard to capitals, and their password hash.
func UserByUsername(ctx context.Context, d db.Querier, username string) (User, string, error) {
	row, err := q.New().UserByUsername(ctx, d, username)
	if err != nil {
		return User{}, "", err
	}
	return User{ID: row.ID, Username: row.Username,
		HomeCurrency: row.HomeCurrency, TimeZone: row.TimeZone, Locale: row.Locale}, row.PasswordHash, nil
}

// DeleteSession ends the session of tokenHash.
func DeleteSession(ctx context.Context, d db.Querier, tokenHash []byte) error {
	return q.New().DeleteSession(ctx, d, tokenHash)
}

// UpdateMe writes the account settings a request sent, nil leaving one as it is, and returns them as they are now.
func UpdateMe(ctx context.Context, d db.Querier, id uuid.UUID, username, homeCurrency, timeZone, locale *string) (api.Me, error) {
	row, err := q.New().UpdateMe(ctx, d, q.UpdateMeParams{
		Username: username, HomeCurrency: homeCurrency, TimeZone: timeZone, Locale: locale, ID: id})
	if err != nil {
		return api.Me{}, err
	}
	return api.Me{Username: row.Username, HomeCurrency: row.HomeCurrency, TimeZone: row.TimeZone, Locale: row.Locale}, nil
}

// PasswordHash returns the password hash of the user id.
func PasswordHash(ctx context.Context, d db.Querier, id uuid.UUID) (string, error) {
	return q.New().PasswordHash(ctx, d, id)
}

// SetPassword writes the password hash of the user id.
func SetPassword(ctx context.Context, d db.Querier, id uuid.UUID, passwordHash string) error {
	return q.New().SetPassword(ctx, d, q.SetPasswordParams{PasswordHash: passwordHash, ID: id})
}

// DeleteOtherSessions ends every session of userID other than the one of tokenHash.
func DeleteOtherSessions(ctx context.Context, d db.Querier, userID uuid.UUID, tokenHash []byte) error {
	return q.New().DeleteOtherSessions(ctx, d, q.DeleteOtherSessionsParams{UserID: userID, TokenHash: tokenHash})
}

// DeleteExpiredSessions removes the sessions last used before now, and returns how many it removed.
func DeleteExpiredSessions(ctx context.Context, d db.Querier, now time.Time) (int64, error) {
	return q.New().DeleteExpiredSessions(ctx, d, db.Time{Time: now})
}

// UserLocale returns the locale of the user id.
func UserLocale(ctx context.Context, d db.Querier, id uuid.UUID) (string, error) {
	return q.New().UserLocale(ctx, d, id)
}

// UserTimeZone returns the time zone of the user id, nil while they have none.
func UserTimeZone(ctx context.Context, d db.Querier, id uuid.UUID) (*string, error) {
	return q.New().UserTimeZone(ctx, d, id)
}

// UserIDs returns the id, as text, of every user.
func UserIDs(ctx context.Context, d db.Querier) ([]string, error) {
	return q.New().UserIDs(ctx, d)
}
