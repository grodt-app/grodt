package acceptance

import (
	"context"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/dbtest"
)

func TestHealthAndMeta(t *testing.T) {
	t.Parallel()
	c := apitest.NewClient(t, startServer(t, dbtest.New(t)).URL)

	health := apitest.Must[struct{ Status string }](c, "GET", "/api/v1/health", nil, http.StatusOK)
	apitest.Equal(t, "GET /api/v1/health: status", health.Status, "ok")

	// Decoded into a map, because encoding/json would accept wrongly cased keys into a struct.
	meta := apitest.Must[map[string]any](c, "GET", "/api/v1/meta", nil, http.StatusOK)
	apitest.Equal(t, "GET /api/v1/meta: keys", slices.Sorted(maps.Keys(meta)), []string{"apiVersions", "oldestClientVersion", "serverVersion"})
	if meta["serverVersion"] == "" || meta["oldestClientVersion"] == "" || !slices.Contains(meta["apiVersions"].([]any), any("v1")) {
		t.Errorf("GET /api/v1/meta = %v, want a server version, API version v1 and an oldest client version", meta)
	}
}

func TestAnUnknownAPIAddressIsAJSONNotFound(t *testing.T) {
	t.Parallel()
	s := startServer(t, dbtest.New(t))
	resp, err := http.Get(s.URL + "/api/v1/no-such-thing")
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(resp.Body)
	var e struct {
		Error map[string]any `json:"error"`
	}
	if resp.StatusCode != http.StatusNotFound || resp.Header.Get("Content-Type") != "application/json" || json.Unmarshal(body, &e) != nil {
		t.Fatalf("got %d %q %s", resp.StatusCode, resp.Header.Get("Content-Type"), body)
	}
	if keys := slices.Sorted(maps.Keys(e.Error)); !slices.Equal(keys, []string{"code", "fields", "message", "pluginId", "shortfall"}) ||
		e.Error["code"] != "not_found" || e.Error["fields"] != nil || e.Error["pluginId"] != nil || e.Error["shortfall"] != nil {
		t.Fatalf("got %s", body)
	}
}

func TestRoutesListsEveryRouteWithWhoMayCallIt(t *testing.T) {
	t.Parallel()
	out, err := runGrodt(t, "", "routes")
	if err != nil {
		t.Fatalf("grodt routes: %v\n%s", err, out)
	}
	for _, line := range []string{
		"anyone  GET /api/v1/meta", "anyone  GET /api/v1/health", "anyone  GET /api/v1/setup", "anyone  POST /api/v1/setup",
		"anyone  POST /api/v1/session", "user    DELETE /api/v1/session", "user    GET /api/v1/me", "anyone  /api/", "anyone  /",
	} {
		if !slices.Contains(strings.Split(out, "\n"), line) {
			t.Errorf("grodt routes has no line %q:\n%s", line, out)
		}
	}
}

func TestMigrateThenServeAndASecondServeIsRefused(t *testing.T) {
	t.Parallel()
	database := dbtest.New(t)
	if out, err := runGrodt(t, database, "migrate"); err != nil {
		t.Fatalf("grodt migrate: %v\n%s", err, out)
	}
	srv := startServer(t, database)

	// A second serve on the same data folder is refused at once; the limit keeps a wrongly started one from hanging.
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary(t), "serve")
	cmd.Env = append(cmd.Environ(), "DATA_DIR="+srv.DataDir, "HOST=127.0.0.1", "PORT=0")
	cmd.Env = append(cmd.Env, envFor(t)...)
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil || err == nil || !strings.Contains(string(out), "another Grodt is already running on this data") {
		t.Errorf("a second grodt serve on a data folder in use = %v, want it to exit non-zero at once, saying another Grodt is already running; output:\n%s", err, out)
	}

	// migrate refuses while a server runs.
	if out, err := runGrodt(t, database, "migrate"); err == nil || !strings.Contains(out, "stop the server first") {
		t.Errorf("grodt migrate while a server runs = %v, want it to fail saying to stop the server first; output:\n%s", err, out)
	}

	// setup-code runs beside a server.
	if out, err := runGrodt(t, database, "setup-code"); err != nil {
		t.Errorf("grodt setup-code while a server runs: %v\n%s", err, out)
	}
}

func TestGrodtHealthAsksTheRunningServer(t *testing.T) {
	t.Parallel()
	srv := startServer(t, dbtest.New(t))
	setEnv(t, "PORT", srv.URL[strings.LastIndex(srv.URL, ":")+1:])
	// The image listens on 0.0.0.0; grodt health then asks 127.0.0.1.
	for _, host := range []string{"127.0.0.1", "0.0.0.0"} {
		setEnv(t, "HOST", host)
		if out, err := runGrodt(t, "", "health"); err != nil {
			t.Errorf("grodt health with HOST=%s against a healthy server: %v\n%s", host, err, out)
		}
	}

	setEnv(t, "HOST", "127.0.0.1")
	sick := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusServiceUnavailable)
		w.Write([]byte(`{"status":"database unreachable"}`))
	}))
	setEnv(t, "PORT", sick.URL[strings.LastIndex(sick.URL, ":")+1:])
	if out, err := runGrodt(t, "", "health"); err == nil || !strings.Contains(out, "503") || !strings.Contains(out, "database unreachable") {
		t.Errorf("grodt health against a server answering 503 = %v, want a failure naming the answer:\n%s", err, out)
	}
	sick.Close() // nothing listens on its port now
	if out, err := runGrodt(t, "", "health"); err == nil || !strings.Contains(out, "grodt health:") {
		t.Errorf("grodt health with no server = %v, want a failure:\n%s", err, out)
	}
}
