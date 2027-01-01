package acceptance

import (
	"context"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// Grodt updating itself: the Version page's routes ask the updater container over its socket, here a fake
// one in a short temp folder, pointed at with UPDATER_DIR. The fake speaks the updater protocol's JSON by hand, as
// the acceptance tests import nothing of the core but its API types.

// fakeUpdater is the fake updater container: it answers the socket protocol's routes, and remembers the update call.
type fakeUpdater struct {
	updated atomic.Bool
}

const fakeUpdaterStatus = `{"running":"0.18.0","latest":"99.0.0","checkedAt":null,"checkError":null,` +
	`"updating":false,"compose":false,"last":null}`
const fakeUpdaterUpdating = `{"running":"0.18.0","latest":"99.0.0","checkedAt":null,"checkError":null,` +
	`"updating":true,"compose":false,"last":null}`

// start serves the fake on updater.sock in a short temp folder, and returns that folder, for UPDATER_DIR.
func (f *fakeUpdater) start(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "upd")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.RemoveAll(dir) })
	mux := http.NewServeMux()
	answer := func(body string) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(body))
		}
	}
	mux.HandleFunc("/v1/status", answer(fakeUpdaterStatus))
	mux.HandleFunc("/v1/check", answer(fakeUpdaterStatus))
	mux.HandleFunc("/v1/update", func(w http.ResponseWriter, r *http.Request) {
		f.updated.Store(true)
		answer(fakeUpdaterUpdating)(w, r)
	})
	listener, err := net.Listen("unix", filepath.Join(dir, "updater.sock"))
	if err != nil {
		t.Fatal(err)
	}
	srv := &http.Server{Handler: mux}
	t.Cleanup(func() { _ = srv.Shutdown(context.Background()) })
	go func() { _ = srv.Serve(listener) }()
	return dir
}

// TestSelfUpdateShowsTheUpdatersLatestRelease: GET /api/v1/server/update shows the fake updater's newest release,
// and POST update starts the update there.
func TestSelfUpdateShowsTheUpdatersLatestRelease(t *testing.T) {
	t.Parallel()
	inImage(t, "UPDATER_DIR is not passed to the image, so the fake updater's socket cannot reach Grodt there")
	fake := &fakeUpdater{}
	setEnv(t, "UPDATER_DIR", fake.start(t))
	_, adam := start(t)

	out := apitest.Must[api.ServerUpdate](adam, "GET", "/api/v1/server/update", nil, http.StatusOK)
	if out.Mode != "updater" || out.Latest == nil || out.Latest.Tag != "v99.0.0" ||
		out.Latest.URL != "https://github.com/grodt-app/grodt/releases/tag/v99.0.0" {
		t.Errorf("GET update = %+v, want mode updater with latest v99.0.0 and its GitHub page", out)
	}
	apitest.Must[api.ServerUpdate](adam, "POST", "/api/v1/server/update", nil, http.StatusAccepted)
	if !fake.updated.Load() {
		t.Error("the fake updater did not see the update call")
	}
}

// TestSelfUpdateWithoutAnUpdaterShowsTheInstallLine: with no updater answering on UPDATER_DIR, GET answers mode off
// with the line that installs Grodt on the server.
func TestSelfUpdateWithoutAnUpdaterShowsTheInstallLine(t *testing.T) {
	t.Parallel()
	inImage(t, "UPDATER_DIR is not passed to the image")
	setEnv(t, "UPDATER_DIR", t.TempDir())
	_, adam := start(t)

	out := apitest.Must[api.ServerUpdate](adam, "GET", "/api/v1/server/update", nil, http.StatusOK)
	if out.Mode != "off" ||
		out.Command != "docker run --rm -q --pull always ghcr.io/grodt-app/grodt install | sh" {
		t.Errorf("GET update = %+v, want mode off with the install line", out)
	}
}
