package auth

import (
	"context"
	"errors"
)

// ErrGone says the client went away while its request waited its turn: there is no one to answer.
var ErrGone = errors.New("the client went away")

// Hasher runs the password hashes of one server, at most n at a time.
type Hasher struct {
	slots chan struct{}
}

// NewHasher returns a Hasher that runs at most n hashes at once.
func NewHasher(n int) *Hasher { return &Hasher{slots: make(chan struct{}, n)} }

// Do runs f, which hashes a password, when fewer than n others are running; until then it waits. When ctx ends first,
// as when the client goes away, it returns ErrGone without running f.
func (h *Hasher) Do(ctx context.Context, f func() error) error {
	if ctx.Err() != nil {
		return ErrGone
	}
	select {
	case h.slots <- struct{}{}:
	case <-ctx.Done():
		return ErrGone
	}
	defer func() { <-h.slots }()
	return f()
}
