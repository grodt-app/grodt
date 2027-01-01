package server_test

import (
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/fx"
	"github.com/grodt-app/grodt/internal/server"
	"github.com/grodt-app/grodt/web"
)

// serve answers req with a server on d that also allows the origin https://grodt.example. A test whose routes never
// touch the database passes nil.
func get(t *testing.T, d *db.DB, path string) (*http.Response, string) {
	t.Helper()
	return serve(t, d, httptest.NewRequest(http.MethodGet, path, nil))
}

func serve(t *testing.T, d *db.DB, req *http.Request) (*http.Response, string) {
	t.Helper()
	webApp, err := fs.Sub(web.Dist, "dist")
	if err != nil {
		t.Fatal(err)
	}
	s, err := server.New(server.Config{Version: "1.2.3", Origins: []string{"https://grodt.example"}, WebApp: webApp, DB: d, FX: &fx.Job{}})
	if err != nil {
		t.Fatal(err)
	}
	req.Host = "127.0.0.1" // a name this server answers to; httptest's example.com is not
	rec := httptest.NewRecorder()
	s.ServeHTTP(rec, req)
	body, _ := io.ReadAll(rec.Result().Body)
	return rec.Result(), string(body)
}

func TestHealth(t *testing.T) {
	res, body := get(t, dbtest.Open(t), "/api/v1/health")
	if res.StatusCode != http.StatusOK || strings.TrimSpace(body) != `{"status":"ok","failedJobs":0,"unavailablePlugins":0}` {
		t.Fatalf("got %d %s", res.StatusCode, body)
	}
	if ct := res.Header.Get("Content-Type"); ct != "application/json" {
		t.Fatalf("Content-Type %q", ct)
	}
}

// TestHealthFailsWithoutTheDatabase answers with a database that is closed: every read of it fails.
func TestHealthFailsWithoutTheDatabase(t *testing.T) {
	d := dbtest.Open(t)
	if err := d.Close(); err != nil {
		t.Fatal(err)
	}
	res, body := get(t, d, "/api/v1/health")
	if res.StatusCode != http.StatusServiceUnavailable || strings.TrimSpace(body) != `{"status":"database unreachable","failedJobs":0,"unavailablePlugins":0}` {
		t.Fatalf("got %d %s", res.StatusCode, body)
	}
}

func TestMeta(t *testing.T) {
	res, body := get(t, nil, "/api/v1/meta")
	if res.StatusCode != http.StatusOK || strings.TrimSpace(body) != `{"serverVersion":"1.2.3","apiVersions":["v1"],"oldestClientVersion":"0.0.0"}` {
		t.Fatalf("got %d %s", res.StatusCode, body)
	}
}

func TestRootServesTheEmbeddedPage(t *testing.T) {
	res, body := get(t, nil, "/")
	if res.StatusCode != http.StatusOK || !strings.Contains(body, "<title>Grodt</title>") {
		t.Fatalf("got %d %s", res.StatusCode, body)
	}
}

func TestEveryAddressOfTheWebAppServesThePage(t *testing.T) {
	for _, p := range []string{"/settings", "/accounts/42", "/no/such/page"} {
		res, body := get(t, nil, p)
		if res.StatusCode != http.StatusOK || !strings.Contains(body, "<title>Grodt</title>") {
			t.Errorf("%s: got %d %s", p, res.StatusCode, body)
		}
	}
}

func TestAMissingFileIsNotFound(t *testing.T) {
	res, body := get(t, nil, "/assets/missing.js")
	if res.StatusCode != http.StatusNotFound || strings.Contains(body, "<title>") {
		t.Fatalf("got %d %s", res.StatusCode, body)
	}
}

func TestUnknownAPIAddressIsNotFound(t *testing.T) {
	for _, req := range []*http.Request{
		httptest.NewRequest(http.MethodGet, "/api/v1/nothing", nil),
		jsonRequest(http.MethodPost, "/api/v1/meta", ""),
	} {
		res, body := serve(t, nil, req)
		if res.StatusCode != http.StatusNotFound || !strings.Contains(body, `"code":"not_found"`) {
			t.Errorf("%s %s: got %d %s", req.Method, req.URL, res.StatusCode, body)
		}
	}
}

func TestEveryRouteDeclaresWhoMayCallIt(t *testing.T) {
	s, err := server.New(server.Config{Version: "1.2.3", FX: &fx.Job{}})
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range s.Routes() {
		if r.Access != server.Anyone && r.Access != server.User {
			t.Errorf("%s declares access %q; declare anyone or user", r.Pattern, r.Access)
		}
	}
}

func jsonRequest(method, path, origin string) *http.Request {
	req := httptest.NewRequest(method, path, strings.NewReader("{}"))
	req.Header.Set("Content-Type", "application/json; charset=utf-8")
	if origin != "" {
		req.Header.Set("Origin", origin)
	}
	return req
}

func TestStateChangingRequestsNeedJSONAndAnAllowedOrigin(t *testing.T) {
	noType := jsonRequest(http.MethodPost, "/api/v1/meta", "")
	noType.Header.Del("Content-Type")
	formType := jsonRequest(http.MethodDelete, "/api/v1/meta", "")
	formType.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	for _, c := range []struct {
		name   string
		req    *http.Request
		status int
		code   string
	}{
		{"no content type", noType, http.StatusBadRequest, "bad_request"},
		{"a form content type", formType, http.StatusBadRequest, "bad_request"},
		{"a foreign origin", jsonRequest(http.MethodPost, "/api/v1/meta", "https://evil.example"), http.StatusForbidden, "bad_origin"},
		{"its own origin", jsonRequest(http.MethodPost, "/api/v1/meta", "http://127.0.0.1"), http.StatusNotFound, "not_found"},
		{"an origin from ORIGINS", jsonRequest(http.MethodPatch, "/api/v1/meta", "https://grodt.example"), http.StatusNotFound, "not_found"},
		{"no origin, as a device", jsonRequest(http.MethodPut, "/api/v1/meta", ""), http.StatusNotFound, "not_found"},
	} {
		t.Run(c.name, func(t *testing.T) {
			res, body := serve(t, nil, c.req)
			if res.StatusCode != c.status || !strings.Contains(body, `"code":"`+c.code+`"`) {
				t.Fatalf("got %d %s, want %d %s", res.StatusCode, body, c.status, c.code)
			}
		})
	}
}

func TestABadOriginIsRefusedAtStart(t *testing.T) {
	if _, err := server.New(server.Config{Version: "1.2.3", Origins: []string{"grodt.example/path"}}); err == nil {
		t.Fatal("New accepted an origin that is not scheme://host")
	}
}

// TestAPatchMeWithATakenUsernameIsAConflict is the handler's mapping of a unique violation to 409, which no lower
// test shows.
func TestAPatchMeWithATakenUsernameIsAConflict(t *testing.T) {
	s, adam := apitest.Start(t)
	s.User(t, "Eve")
	for _, name := range []string{"Eve", "eve", "EVE"} {
		adam.WantError(t, "PATCH", "/api/v1/me", api.MeUpdate{Username: &name}, http.StatusConflict, "conflict", "username")
	}
}

// Vite names every file under /assets/ by its content: a new build has new names, so those are cached for good; any
// other file, index.html first, is revalidated.
func TestAssetsAreCachedForGoodAndPagesRevalidated(t *testing.T) {
	assets, err := fs.ReadDir(web.Dist, "dist/assets")
	if err != nil || len(assets) == 0 {
		t.Fatalf("reading the built web app's assets = %v", err)
	}
	const immutable = "public, max-age=31536000, immutable"
	if resp, _ := get(t, nil, "/assets/"+assets[0].Name()); resp.StatusCode != http.StatusOK || resp.Header.Get("Cache-Control") != immutable {
		t.Errorf("an asset = %d, Cache-Control %q; want 200 and %q", resp.StatusCode, resp.Header.Get("Cache-Control"), immutable)
	}
	for _, path := range []string{"/", "/settings"} {
		if resp, _ := get(t, nil, path); resp.Header.Get("Cache-Control") != "no-cache" {
			t.Errorf("%s = Cache-Control %q, want no-cache", path, resp.Header.Get("Cache-Control"))
		}
	}
}
