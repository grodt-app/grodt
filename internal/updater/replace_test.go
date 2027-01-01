package updater

import (
	"context"
	"errors"
	"net/http"
	"sync"
	"testing"
	"time"
)

// fakeReplacer records its calls and, at call time, what the Store held.
type fakeReplacer struct {
	mu         sync.Mutex
	calls      []string
	err        error
	store      Store
	lastAtCall *Result
}

func (r *fakeReplacer) ReplaceSelf(ctx context.Context, to string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.calls = append(r.calls, to)
	if st, err := r.store.Load(); err == nil && st.Last != nil {
		last := *st.Last
		r.lastAtCall = &last
	}
	return r.err
}

func (r *fakeReplacer) callCount() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.calls)
}

func waitUntil(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(2 * time.Second)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func storedWithLast(store Store, result Result) func() bool {
	return func() bool {
		st, err := store.Load()
		return err == nil && !st.Updating && st.Last != nil && *st.Last == result
	}
}

func TestUpdateUpdatedReplacesSelfAfterSavingLast(t *testing.T) {
	docker, engine := fakeEngine(t, "v0.17.0", false)
	store := Store{Dir: t.TempDir()}
	if err := store.Save(Status{Latest: strptr("0.18.0")}); err != nil {
		t.Fatal(err)
	}
	result := Result{From: "v0.17.0", To: "0.18.0", At: fakeNow, Outcome: Updated, Message: "Updated to v0.18.0."}
	swapper := &fakeSwapper{result: result, onSwap: func() { docker.setRunning("v0.18.0") }}
	replacer := &fakeReplacer{store: store}
	u := newUpdater(engine, Registry{}, store, swapper)
	u.Replacer = replacer
	u.Self = "grodt-updater"

	rec := post(t, u.Handler(), "/v1/update")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("POST /v1/update = %d; want 202 (body %s)", rec.Code, rec.Body.String())
	}
	waitUntil(t, "ReplaceSelf to be called", func() bool { return replacer.callCount() == 1 })
	replacer.mu.Lock()
	calls := append([]string(nil), replacer.calls...)
	lastAtCall := replacer.lastAtCall
	replacer.mu.Unlock()
	if len(calls) != 1 || calls[0] != "0.18.0" {
		t.Errorf("ReplaceSelf calls = %v; want [0.18.0]", calls)
	}
	if lastAtCall == nil || *lastAtCall != result {
		t.Errorf("stored Last at ReplaceSelf time = %+v; want %+v already saved", lastAtCall, result)
	}
}

func TestUpdateRolledBackDoesNotReplaceSelf(t *testing.T) {
	_, engine := fakeEngine(t, "v0.17.0", false)
	store := Store{Dir: t.TempDir()}
	if err := store.Save(Status{Latest: strptr("0.18.0")}); err != nil {
		t.Fatal(err)
	}
	result := Result{From: "v0.17.0", To: "0.18.0", At: fakeNow, Outcome: RolledBack, Message: "back on v0.17.0"}
	swapper := &fakeSwapper{result: result}
	replacer := &fakeReplacer{store: store}
	u := newUpdater(engine, Registry{}, store, swapper)
	u.Replacer = replacer
	u.Self = "grodt-updater"

	rec := post(t, u.Handler(), "/v1/update")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("POST /v1/update = %d; want 202 (body %s)", rec.Code, rec.Body.String())
	}
	waitUntil(t, "the rolled-back result to be stored", storedWithLast(store, result))
	time.Sleep(50 * time.Millisecond)
	if n := replacer.callCount(); n != 0 {
		t.Errorf("ReplaceSelf calls = %d; want 0 after a rollback", n)
	}
}

func TestUpdateReplaceSelfErrorAppendsToLast(t *testing.T) {
	docker, engine := fakeEngine(t, "v0.17.0", false)
	store := Store{Dir: t.TempDir()}
	if err := store.Save(Status{Latest: strptr("0.18.0")}); err != nil {
		t.Fatal(err)
	}
	result := Result{From: "v0.17.0", To: "0.18.0", At: fakeNow, Outcome: Updated, Message: "Updated to v0.18.0."}
	swapper := &fakeSwapper{result: result, onSwap: func() { docker.setRunning("v0.18.0") }}
	replacer := &fakeReplacer{store: store, err: errors.New("boom")}
	u := newUpdater(engine, Registry{}, store, swapper)
	u.Replacer = replacer
	u.Self = "grodt-updater"

	rec := post(t, u.Handler(), "/v1/update")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("POST /v1/update = %d; want 202 (body %s)", rec.Code, rec.Body.String())
	}
	want := result
	want.Message += " The updater stays on the previous version: boom."
	waitUntil(t, "the appended Last message to be stored", storedWithLast(store, want))
	if n := replacer.callCount(); n != 1 {
		t.Errorf("ReplaceSelf calls = %d; want 1", n)
	}
}

func TestRunRemovesPreviousSelf(t *testing.T) {
	registry := registryServer(t, []string{"0.17.0"}, 0, 0, "", false)
	defer registry.Close()
	f := newSwapFake()
	engine := swapEngine(t, f)
	dir := shortDir(t)
	store := Store{Dir: dir}
	u := newUpdater(engine, Registry{BaseURL: registry.URL, HTTP: registry.Client()}, store, &fakeSwapper{})
	u.Self = "grodt-updater"

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- u.Run(ctx, dir, time.Hour) }()
	waitUntil(t, "Run to remove grodt-updater-previous", func() bool {
		for _, call := range f.recordedCalls() {
			if call == "DELETE /containers/grodt-updater-previous" {
				return true
			}
		}
		return false
	})
	cancel()
	if err := <-done; err != nil {
		t.Fatalf("Run: %v", err)
	}
}
