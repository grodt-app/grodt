package auth

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestAtMostMaxHashesRunAtOnce(t *testing.T) {
	ctx := context.Background()
	h := NewHasher(MaxHashes)
	hold, started := make(chan struct{}), make(chan struct{})
	for range MaxHashes {
		go h.Do(ctx, func() error { started <- struct{}{}; <-hold; return nil })
	}
	for range MaxHashes {
		<-started
	}

	// One more waits, and gives up without hashing when its client goes away.
	gone, cancel := context.WithTimeout(ctx, 50*time.Millisecond)
	defer cancel()
	ran := false
	if err := h.Do(gone, func() error { ran = true; return nil }); !errors.Is(err, ErrGone) || ran {
		t.Fatalf("a hash over the cap returned %v and ran %v; want it to wait until its context ended, and not run", err, ran)
	}
	// One more gets its turn when a running hash ends.
	done := make(chan error)
	go func() { done <- h.Do(ctx, func() error { return nil }) }()
	select {
	case <-done:
		t.Fatal("a hash over the cap ran")
	case <-time.After(50 * time.Millisecond):
	}
	hold <- struct{}{}
	if err := <-done; err != nil {
		t.Fatal(err)
	}
	close(hold)
}
