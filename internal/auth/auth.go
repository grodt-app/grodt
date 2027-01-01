// Package auth is the rules of the server's users: their sessions and passwords, and the setup code the first one is
// made with. It is the only writer of the users, sessions and setup_code tables.
package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"errors"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"
	"uuid"

	"github.com/grodt-app/grodt/internal/auth/q"
	"github.com/grodt-app/grodt/internal/db"
)

const (
	// A session ends this long after its last use.
	SessionLifetime = 30 * 24 * time.Hour
	// A session's last use is written at most this often, and the cookie's lifetime renewed with it.
	SessionTouchEvery = time.Hour
)

// User is a user of the server, as the routes that read one name it.
type User struct {
	ID           uuid.UUID
	Username     string
	HomeCurrency *string
	TimeZone     *string
	Locale       string
}

// Errors of a session, which internal/server maps to its replies.
var (
	// ErrNoSession is a token that no session has: never one, or one ended since.
	ErrNoSession = errors.New("no such session")
	// ErrSessionExpired is a session last used too long ago, which SessionLifetime has ended.
	ErrSessionExpired = errors.New("the session has expired")
)

// Session returns the user of the session token, and whether it wrote the session's last use and so renewed it. A
// token with no session is ErrNoSession; one whose session has ended is ErrSessionExpired, and neither renews it.
func Session(ctx context.Context, d *db.DB, token string, now time.Time) (user User, renewed bool, err error) {
	hash := TokenHash(token)
	row, err := q.New().SessionUser(ctx, d, hash)
	if errors.Is(err, db.ErrNoRows) {
		return User{}, false, ErrNoSession
	} else if err != nil {
		return User{}, false, err
	}
	user = User{ID: row.ID, Username: row.Username,
		HomeCurrency: row.HomeCurrency, TimeZone: row.TimeZone, Locale: row.Locale}
	expired, touch := SessionAge(row.LastUsedAt.Time, now)
	if expired {
		return User{}, false, ErrSessionExpired
	}
	if !touch {
		return user, false, nil
	}
	if err := q.New().TouchSession(ctx, d, q.TouchSessionParams{LastUsedAt: db.Time{Time: now}, TokenHash: hash}); err != nil {
		return User{}, false, err
	}
	return user, true, nil
}

// SessionAge says whether a session last used at lastUsed has expired at now, and whether its last use is old enough
// to be written again.
func SessionAge(lastUsed, now time.Time) (expired, touch bool) {
	age := now.Sub(lastUsed)
	return age >= SessionLifetime, age >= SessionTouchEvery
}

// TokenHash is what is stored of a session token or a setup code: only a hash, never the value.
func TokenHash(token string) []byte {
	h := sha256.Sum256([]byte(token))
	return h[:]
}

// StartSession makes a session token for userID and stores its hash, last used at now: the token and the row, which
// SetUp and a login both make.
func StartSession(ctx context.Context, d db.Querier, userID uuid.UUID, now time.Time) (token string, err error) {
	token = rand.Text() // 26 characters, 130 random bits
	if err := q.New().CreateSession(ctx, d, q.CreateSessionParams{
		TokenHash: TokenHash(token), UserID: userID, LastUsedAt: db.Time{Time: now}}); err != nil {
		return "", err
	}
	return token, nil
}

// UsernamePattern is what a username may hold.
var UsernamePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,32}$`)

// The username and password rules, as told to a client whose input breaks them.
const (
	UsernameRule = "Use 1 to 32 letters, digits, dots, dashes or underscores."
	PasswordRule = "Use 8 to 128 characters."
)

// SetupCodeRule is the rule of a setup code, as told to a client that sent an older one.
const SetupCodeRule = "This is not the newest setup code in the server's console."

// PasswordValid says whether password is the length the rules allow.
func PasswordValid(password string) bool {
	n := utf8.RuneCountInString(password)
	return n >= 8 && n <= 128
}

// CredentialErrors returns the input errors of a new username and password, keyed by field; empty when both are
// valid.
func CredentialErrors(username, password string) map[string]string {
	fields := map[string]string{}
	if !UsernamePattern.MatchString(username) {
		fields["username"] = UsernameRule
	}
	if !PasswordValid(password) {
		fields["password"] = PasswordRule
	}
	return fields
}

// setupAlphabet has 32 symbols, none of them easily mistaken for another: no 0, 1, I or O.
const setupAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"

// NewSetupCode makes a new setup code and stores its hash, replacing an older one, when no user exists yet. It returns
// "" when a user exists. The code is three groups of four symbols, 60 random bits.
func NewSetupCode(ctx context.Context, d *db.DB) (string, error) {
	b := make([]byte, 12)
	rand.Read(b)
	for i := range b {
		b[i] = setupAlphabet[b[i]%32] // 256 is a multiple of 32, so every symbol is equally likely
	}
	code := string(b[0:4]) + "-" + string(b[4:8]) + "-" + string(b[8:12])
	n, err := q.New().InsertSetupCode(ctx, d, SetupCodeHash(code))
	if err != nil || n == 0 {
		return "", err
	}
	return code, nil
}

// SetupCodeHash hashes a setup code as typed: capitals, dashes and spaces do not matter.
func SetupCodeHash(code string) []byte {
	return TokenHash(strings.ToUpper(strings.NewReplacer("-", "", " ", "").Replace(code)))
}
