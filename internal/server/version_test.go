package server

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
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/fx"
	"github.com/grodt-app/grodt/internal/updater"
)

// fakeUpdater is a fake updater container: it answers the socket protocol's routes with status, refusing an update
// with refuse instead when that is set.
type fakeUpdater struct {
	status  updater.Status
	refuse  string
	updated bool
	checked bool
}

func (f *fakeUpdater) handler() http.Handler {
	mux := http.NewServeMux()
	answer := func(w http.ResponseWriter, st updater.Status) {
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(st)
	}
	mux.HandleFunc("/v1/status", func(w http.ResponseWriter, r *http.Request) {
		answer(w, f.status)
	})
	mux.HandleFunc("/v1/check", func(w http.ResponseWriter, r *http.Request) {
		f.checked = true
		answer(w, f.status)
	})
	mux.HandleFunc("/v1/update", func(w http.ResponseWriter, r *http.Request) {
		if f.refuse != "" {
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusConflict)
			_ = json.NewEncoder(w).Encode(updater.Refusal{Message: f.refuse})
			return
		}
		f.updated = true
		st := f.status
		st.Updating = true
		answer(w, st)
	})
	return mux
}

// startFakeUpdater serves fake on a Unix socket in a short temp folder, and returns the socket's path.
func startFakeUpdater(t *testing.T, fake *fakeUpdater) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "upd")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	socket := filepath.Join(dir, "updater.sock")
	listener, err := net.Listen("unix", socket)
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: fake.handler()}
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })
	go func() { _ = srv.Serve(listener) }()
	return socket
}

// versionServer is the whole server, its updater at socket.
func versionServer(t *testing.T, socket string) *Server {
	t.Helper()
	d := dbtest.Seed(t)
	s, err := New(Config{Version: "v0.18.0", DB: d, FX: &fx.Job{DB: d},
		Now: func() time.Time { return fixedNow }, UpdaterSocket: socket})
	if err != nil {
		t.Fatalf("starting the server: %v", err)
	}
	return s
}

// versionCall calls handler as Adam for method and path, and returns its recorder and error.
func versionCall(s *Server, handler func(http.ResponseWriter, *http.Request) error, method, path string) (*httptest.ResponseRecorder, error) {
	r := httptest.NewRequest(method, path, strings.NewReader(""))
	r = asUser(r, adamIn("EUR"))
	rec := httptest.NewRecorder()
	return rec, handler(rec, r)
}

func versionAnswer(t *testing.T, rec *httptest.ResponseRecorder) api.ServerUpdate {
	t.Helper()
	var out api.ServerUpdate
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decoding %q: %v", rec.Body.String(), err)
	}
	return out
}

// TestServerUpdateAnswersTheUpdaterStatus: GET and POST check answer the updater's status, with its newest release.
func TestServerUpdateAnswersTheUpdaterStatus(t *testing.T) {
	fake := &fakeUpdater{status: updater.Status{Running: "0.18.0", Latest: new("99.0.0")}}
	s := versionServer(t, startFakeUpdater(t, fake))
	for _, c := range []struct {
		name    string
		handler func(http.ResponseWriter, *http.Request) error
		method  string
		path    string
	}{
		{"GET", s.getServerUpdate, http.MethodGet, "/api/v1/server/update"},
		{"POST check", s.postServerUpdateCheck, http.MethodPost, "/api/v1/server/update/check"},
	} {
		t.Run(c.name, func(t *testing.T) {
			rec, err := versionCall(s, c.handler, c.method, c.path)
			if err != nil {
				t.Fatalf("%s: %v", c.name, err)
			}
			if rec.Code != http.StatusOK {
				t.Fatalf("%s answered %d, want 200", c.name, rec.Code)
			}
			out := versionAnswer(t, rec)
			if out.Mode != "updater" || out.Running != "v0.18.0" || out.Latest == nil ||
				out.Latest.Tag != "v99.0.0" || out.Latest.URL != "https://github.com/grodt-app/grodt/releases/tag/v99.0.0" {
				t.Errorf("%s answered %+v, want mode updater running v0.18.0 with latest v99.0.0", c.name, out)
			}
		})
	}
	if !fake.checked {
		t.Error("POST check did not reach the fake updater")
	}
}

// TestServerUpdateStartsTheUpdate: POST update answers 202, and the fake updater saw the call.
func TestServerUpdateStartsTheUpdate(t *testing.T) {
	fake := &fakeUpdater{status: updater.Status{Running: "0.18.0", Latest: new("99.0.0")}}
	s := versionServer(t, startFakeUpdater(t, fake))
	rec, err := versionCall(s, s.postServerUpdate, http.MethodPost, "/api/v1/server/update")
	if err != nil {
		t.Fatalf("POST update: %v", err)
	}
	if rec.Code != http.StatusAccepted {
		t.Fatalf("POST update answered %d, want 202", rec.Code)
	}
	if out := versionAnswer(t, rec); out.Mode != "updater" || !out.Updating {
		t.Errorf("POST update answered %+v, want mode updater updating", out)
	}
	if !fake.updated {
		t.Error("the fake updater did not see the update call")
	}
}

// TestServerUpdateRefusalIsAConflict: the fake refusing an update with 409 answers 409 with its message.
func TestServerUpdateRefusalIsAConflict(t *testing.T) {
	fake := &fakeUpdater{status: updater.Status{Latest: new("99.0.0")}, refuse: "There is no newer release."}
	s := versionServer(t, startFakeUpdater(t, fake))
	_, err := versionCall(s, s.postServerUpdate, http.MethodPost, "/api/v1/server/update")
	var apiErr *apiError
	if !errors.As(err, &apiErr) || apiErr.status != http.StatusConflict ||
		apiErr.detail.Message != "There is no newer release." {
		t.Fatalf("POST refused = %v, want 409 \"There is no newer release.\"", err)
	}
}

// TestServerUpdateWithoutAnUpdater: with no socket answering, GET answers mode off with the install line, and POST
// update is a conflict saying the updater is not running.
func TestServerUpdateWithoutAnUpdater(t *testing.T) {
	dir := t.TempDir()
	s := versionServer(t, filepath.Join(dir, "updater.sock"))
	rec, err := versionCall(s, s.getServerUpdate, http.MethodGet, "/api/v1/server/update")
	if err != nil {
		t.Fatalf("GET: %v", err)
	}
	if out := versionAnswer(t, rec); out.Mode != "off" || out.Running != "v0.18.0" ||
		out.Command != "docker run --rm -q --pull always ghcr.io/grodt-app/grodt install | sh" {
		t.Errorf("GET answered %+v, want mode off with the install line", out)
	}
	_, err = versionCall(s, s.postServerUpdate, http.MethodPost, "/api/v1/server/update")
	var apiErr *apiError
	want := "The updater is not running: update Grodt with the install line on the server."
	if !errors.As(err, &apiErr) || apiErr.status != http.StatusConflict || apiErr.detail.Message != want {
		t.Fatalf("POST without an updater = %v, want 409 %q", err, want)
	}
}
