// Package places is where a user's money is held and what it is for: brokerages, accounts and portfolios. It is the
// only writer of brokerages and of accounts, except the ledger's deletes with their transactions.
package places

import (
	"errors"
	"fmt"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Errors of the rules of a place, which internal/server maps to its replies.
var (
	// ErrNotFound is a place that the user has not got: another user's, a malformed id and one deleted since it was
	// read alike.
	ErrNotFound = errors.New("no such place")
	// ErrNameTaken is a name that another place of the user already has; its message says what is taken, and is the
	// API's reply.
	ErrNameTaken = errors.New("name taken")
	// ErrNoSuchBrokerage is a brokerage that is not one of the user's, which an account names.
	ErrNoSuchBrokerage = errors.New("no such brokerage")
)

// Invalid holds a message for each field of a request that is not valid, keyed by the request field's path.
type Invalid map[string]string

// Error returns the fields and their messages, for a log line.
func (e Invalid) Error() string { return fmt.Sprintf("invalid fields: %v", map[string]string(e)) }

// NameRule is the rule of a place's name, as told to a client whose name breaks it.
const NameRule = "Use 1 to 64 characters."

// CleanName returns name trimmed, and whether that is a valid name: 1 to 64 characters, none of them a control
// character.
func CleanName(name string) (string, bool) {
	name = strings.TrimSpace(name)
	n := utf8.RuneCountInString(name)
	return name, n >= 1 && n <= 64 && !strings.ContainsFunc(name, unicode.IsControl)
}

// nameKey returns name in lower case, which places compare by.
func nameKey(name string) string { return strings.ToLower(name) }

// nameKeyOf returns name in lower case, or nil when name is nil.
func nameKeyOf(name *string) *string {
	if name == nil {
		return nil
	}
	return new(nameKey(*name))
}

// taken is ErrNameTaken with the message of the resource whose name is taken, which is the API's reply.
type taken string

// Error returns the API's message.
func (e taken) Error() string { return string(e) }

// Is reports whether target is ErrNameTaken.
func (e taken) Is(target error) bool { return target == ErrNameTaken }
