package updater

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

var fakeNow = time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)

func strptr(s string) *string { return &s }

// shortDir makes a directory with a short path, for a Unix socket (whose path length is limited).
func shortDir(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "upd")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

// fakeDocker is a fake Docker Engine on a Unix socket.
type fakeDocker struct {
	mu      sync.Mutex
	running string
	compose bool
	image   string
}

func (f *fakeDocker) setRunning(v string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.running = v
}

func (f *fakeDocker) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		f.mu.Lock()
		running, compose, image := f.running, f.compose, f.image
		f.mu.Unlock()
		if image == "" {
			image = "ghcr.io/grodt-app/grodt:latest"
		}
		switch {
		case r.URL.Path == "/containers/grodt/json":
			c := Container{ID: "abc", Name: "/grodt", Image: "sha256:img1"}
			c.Config.Image = image
			c.Config.Labels = map[string]string{}
			if compose {
				c.Config.Labels["com.docker.compose.project"] = "grodt"
			}
			json.NewEncoder(w).Encode(c)
		case r.URL.Path == "/images/sha256:img1/json":
			im := Image{ID: "sha256:img1"}
			im.Config.Labels = map[string]string{"org.opencontainers.image.version": running}
			json.NewEncoder(w).Encode(im)
		default:
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusNotFound)
			json.NewEncoder(w).Encode(map[string]string{"message": "No such container: grodt"})
		}
	})
}

func fakeEngine(t *testing.T, running string, compose bool) (*fakeDocker, *Engine) {
	t.Helper()
	f := &fakeDocker{running: running, compose: compose}
	dir := shortDir(t)
	socket := filepath.Join(dir, "docker.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewUnstartedServer(f.handler())
	srv.Listener = listener
	srv.Start()
	t.Cleanup(srv.Close)
	return f, NewEngine(socket)
}

// fakeSwapper records its calls and returns a fixed Result.
type fakeSwapper struct {
	mu     sync.Mutex
	result Result
	calls  []string
	onSwap func()
}

func (s *fakeSwapper) Swap(ctx context.Context, to string) Result {
	s.mu.Lock()
	s.calls = append(s.calls, to)
	s.mu.Unlock()
	if s.onSwap != nil {
		s.onSwap()
	}
	return s.result
}

func newUpdater(engine *Engine, registry Registry, store Store, swapper Swapper) *Updater {
	return &Updater{
		Engine:   engine,
		Registry: registry,
		Store:    store,
		Swapper:  swapper,
		Now:      func() time.Time { return fakeNow },
	}
}

func post(t *testing.T, h http.Handler, path string) *httptest.ResponseRecorder {
	t.Helper()
	req := httptest.NewRequest(http.MethodPost, path, nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestStoreRoundTrip(t *testing.T) {
	store := Store{Dir: t.TempDir()}
	st, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if st.Running != "" || st.Latest != nil || st.Updating {
		t.Errorf("missing file Load = %+v; want zero Status", st)
	}
	want := Status{Running: "v0.18.0", Latest: strptr("0.18.1"), CheckedAt: &fakeNow, Updating: true,
		Last: &Result{From: "v0.17.0", To: "0.18.0", At: fakeNow, Outcome: Updated, Message: "done"}}
	if err := store.Save(want); err != nil {
		t.Fatal(err)
	}
	got, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if got.Running != want.Running || got.Latest == nil || *got.Latest != *want.Latest || !got.Updating ||
		got.Last == nil || *got.Last != *want.Last || got.CheckedAt == nil || !got.CheckedAt.Equal(fakeNow) {
		t.Errorf("Load after Save = %+v; want %+v", got, want)
	}
	entries, err := os.ReadDir(store.Dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasSuffix(e.Name(), ".tmp") {
			t.Errorf("Save left %s behind", e.Name())
		}
	}
}

func TestInspectContainerNotFound(t *testing.T) {
	_, engine := fakeEngine(t, "v0.17.0", false)
	_, err := engine.InspectContainer(context.Background(), "missing")
	if !errors.Is(err, ErrNotFound) {
		t.Errorf("InspectContainer(missing) error = %v; want ErrNotFound", err)
	}
}

func TestStatus(t *testing.T) {
	_, engine := fakeEngine(t, "v0.17.0", true)
	store := Store{Dir: t.TempDir()}
	if err := store.Save(Status{Latest: strptr("0.18.0")}); err != nil {
		t.Fatal(err)
	}
	u := newUpdater(engine, Registry{}, store, &fakeSwapper{})
	st, err := u.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.Running != "v0.17.0" || !st.Compose || st.Latest == nil || *st.Latest != "0.18.0" {
		t.Errorf("Status = %+v; want Running v0.17.0, Compose true, Latest 0.18.0", st)
	}
}

func TestStatusClearsLatestWhenRunningCaughtUp(t *testing.T) {
	_, engine := fakeEngine(t, "v0.18.0", false)
	store := Store{Dir: t.TempDir()}
	if err := store.Save(Status{Latest: strptr("0.18.0")}); err != nil {
		t.Fatal(err)
	}
	u := newUpdater(engine, Registry{}, store, &fakeSwapper{})
	st, err := u.Status(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.Latest != nil {
		t.Errorf("Status Latest = %q; want nil once Running is v0.18.0", *st.Latest)
	}
}

func TestCheck(t *testing.T) {
	srv := registryServer(t, []string{"0.17.0", "0.18.0", "latest"}, 0, 0, "", false)
	defer srv.Close()
	_, engine := fakeEngine(t, "v0.17.0", false)
	store := Store{Dir: t.TempDir()}
	u := newUpdater(engine, Registry{BaseURL: srv.URL, HTTP: srv.Client()}, store, &fakeSwapper{})
	st, err := u.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.Latest == nil || *st.Latest != "0.18.0" || st.CheckError != nil || st.CheckedAt == nil || !st.CheckedAt.Equal(fakeNow) {
		t.Errorf("Check = %+v (Latest %v); want Latest 0.18.0, no error, CheckedAt the fake now", st, st.Latest)
	}
	stored, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if stored.Latest == nil || *stored.Latest != "0.18.0" {
		t.Errorf("stored Latest = %v; want 0.18.0", stored.Latest)
	}
}

func TestCheckNoNewer(t *testing.T) {
	srv := registryServer(t, []string{"0.17.0", "0.18.0"}, 0, 0, "", false)
	defer srv.Close()
	_, engine := fakeEngine(t, "v0.18.0", false)
	store := Store{Dir: t.TempDir()}
	if err := store.Save(Status{Latest: strptr("0.18.0")}); err != nil {
		t.Fatal(err)
	}
	u := newUpdater(engine, Registry{BaseURL: srv.URL, HTTP: srv.Client()}, store, &fakeSwapper{})
	st, err := u.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.Latest != nil {
		t.Errorf("Check Latest = %q; want nil when Running is v0.18.0", *st.Latest)
	}
}

func TestCheckRegistryFailureKeepsLatest(t *testing.T) {
	srv := registryServer(t, nil, 0, http.StatusInternalServerError, "", false)
	defer srv.Close()
	_, engine := fakeEngine(t, "v0.17.0", false)
	store := Store{Dir: t.TempDir()}
	if err := store.Save(Status{Latest: strptr("0.18.0")}); err != nil {
		t.Fatal(err)
	}
	u := newUpdater(engine, Registry{BaseURL: srv.URL, HTTP: srv.Client()}, store, &fakeSwapper{})
	st, err := u.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if st.Latest == nil || *st.Latest != "0.18.0" {
		t.Errorf("Check Latest = %v; want the kept 0.18.0", st.Latest)
	}
	if st.CheckError == nil || *st.CheckError != "the registry answered 500" {
		t.Errorf("CheckError = %v; want \"the registry answered 500\"", st.CheckError)
	}
}

func TestCheckUnparseableRunning(t *testing.T) {
	_, engine := fakeEngine(t, "dev", false)
	store := Store{Dir: t.TempDir()}
	if err := store.Save(Status{Latest: strptr("0.18.0")}); err != nil {
		t.Fatal(err)
	}
	u := newUpdater(engine, Registry{}, store, &fakeSwapper{})
	st, err := u.Check(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	want := "This Grodt's version, dev, is not a release."
	if st.CheckError == nil || *st.CheckError != want || st.Latest != nil {
		t.Errorf("Check = %+v; want CheckError %q and no Latest", st, want)
	}
}

func TestUpdateRefusals(t *testing.T) {
	for _, c := range []struct {
		name    string
		compose bool
		stored  Status
		want    string
	}{
		{"compose", true, Status{Latest: strptr("0.18.0")},
			"Grodt runs with Docker Compose: update it with docker compose pull and docker compose up -d."},
		{"updating", false, Status{Latest: strptr("0.18.0"), Updating: true},
			"An update is already running."},
		{"no newer release", false, Status{}, "There is no newer release."},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, engine := fakeEngine(t, "v0.17.0", c.compose)
			store := Store{Dir: t.TempDir()}
			if err := store.Save(c.stored); err != nil {
				t.Fatal(err)
			}
			u := newUpdater(engine, Registry{}, store, &fakeSwapper{})
			rec := post(t, u.Handler(), "/v1/update")
			if rec.Code != http.StatusConflict {
				t.Fatalf("POST /v1/update = %d; want 409 (body %s)", rec.Code, rec.Body.String())
			}
			if ct := rec.Header().Get("Content-Type"); ct != "application/json" {
				t.Errorf("Content-Type = %q; want application/json", ct)
			}
			var refusal Refusal
			if err := json.NewDecoder(rec.Body).Decode(&refusal); err != nil {
				t.Fatal(err)
			}
			if refusal.Message != c.want {
				t.Errorf("message = %q; want %q", refusal.Message, c.want)
			}
		})
	}
}

func TestUpdateAccepted(t *testing.T) {
	docker, engine := fakeEngine(t, "v0.17.0", false)
	store := Store{Dir: t.TempDir()}
	if err := store.Save(Status{Latest: strptr("0.18.0")}); err != nil {
		t.Fatal(err)
	}
	result := Result{From: "v0.17.0", To: "0.18.0", At: fakeNow, Outcome: Updated, Message: "done", Logs: "pulled"}
	swapper := &fakeSwapper{result: result, onSwap: func() { docker.setRunning("v0.18.0") }}
	u := newUpdater(engine, Registry{}, store, swapper)

	rec := post(t, u.Handler(), "/v1/update")
	if rec.Code != http.StatusAccepted {
		t.Fatalf("POST /v1/update = %d; want 202 (body %s)", rec.Code, rec.Body.String())
	}
	var st Status
	if err := json.NewDecoder(rec.Body).Decode(&st); err != nil {
		t.Fatal(err)
	}
	if !st.Updating {
		t.Errorf("202 Status Updating = false; want true (%+v)", st)
	}

	deadline := time.Now().Add(2 * time.Second)
	for {
		stored, err := store.Load()
		if err == nil && !stored.Updating && stored.Last != nil && *stored.Last == result {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("stored status after the swap = %+v; want Last %+v and Updating false", stored, result)
		}
		time.Sleep(10 * time.Millisecond)
	}
	swapper.mu.Lock()
	defer swapper.mu.Unlock()
	if len(swapper.calls) != 1 || swapper.calls[0] != "0.18.0" {
		t.Errorf("swapper calls = %v; want [0.18.0]", swapper.calls)
	}
}

func TestRunClearsStaleUpdating(t *testing.T) {
	_, engine := fakeEngine(t, "v0.17.0", false)
	dir := shortDir(t)
	store := Store{Dir: dir}
	if err := store.Save(Status{Updating: true, Latest: strptr("0.18.0")}); err != nil {
		t.Fatal(err)
	}
	u := newUpdater(engine, Registry{}, store, &fakeSwapper{})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := u.Run(ctx, dir, time.Hour); err != nil {
		t.Fatalf("Run: %v", err)
	}
	stored, err := store.Load()
	if err != nil {
		t.Fatal(err)
	}
	if stored.Updating {
		t.Error("stored Updating is still true after Run")
	}
	if stored.Last == nil || stored.Last.Outcome != Failed ||
		stored.Last.Message != "The updater stopped during the update." || !stored.Last.At.Equal(fakeNow) {
		t.Errorf("stored Last = %+v; want the failed stale Result at the fake now", stored.Last)
	}
	if _, err := os.Stat(filepath.Join(dir, SocketName)); !os.IsNotExist(err) {
		t.Errorf("socket file after Run: stat error = %v; want not exist", err)
	}
}

func TestRepository(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"ghcr.io/grodt-app/grodt:latest", "ghcr.io/grodt-app/grodt"},
		{"ghcr.io/grodt-app/grodt@sha256:abc", "ghcr.io/grodt-app/grodt"},
		{"localhost:5000/x/y:1.0", "localhost:5000/x/y"},
		{"localhost:5000/x/y", "localhost:5000/x/y"},
		{"grodt:latest", "grodt"},
	} {
		if got := repository(c.in); got != c.want {
			t.Errorf("repository(%q) = %q; want %q", c.in, got, c.want)
		}
	}
}
