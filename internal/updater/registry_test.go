package updater

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
)

// registryServer is a fake registry: a token endpoint answering "t0k" and a tags list.
func registryServer(t *testing.T, tags []string, tokenStatus, tagsStatus int, wantBasic string, paginate bool) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			if r.URL.Query().Get("scope") != "repository:grodt-app/grodt:pull" {
				t.Errorf("scope = %q; want repository:grodt-app/grodt:pull", r.URL.Query().Get("scope"))
			}
			if r.URL.Query().Get("service") != "ghcr.io" {
				t.Errorf("service = %q; want ghcr.io", r.URL.Query().Get("service"))
			}
			user, pass, hasBasic := r.BasicAuth()
			got := ""
			if hasBasic {
				got = user + ":" + pass
			}
			if got != wantBasic {
				t.Errorf("basic auth = %q; want %q", got, wantBasic)
			}
			if tokenStatus != 0 && tokenStatus != http.StatusOK {
				w.WriteHeader(tokenStatus)
				return
			}
			io.WriteString(w, `{"token":"t0k"}`)
		case "/v2/grodt-app/grodt/tags/list":
			if got := r.Header.Get("Authorization"); got != "Bearer t0k" {
				t.Errorf("Authorization = %q; want Bearer t0k", got)
			}
			if tagsStatus != 0 && tagsStatus != http.StatusOK {
				w.WriteHeader(tagsStatus)
				return
			}
			if paginate && r.URL.Query().Get("last") == "" {
				w.Header().Set("Link", `</v2/grodt-app/grodt/tags/list?n=1000&last=0.9.0>; rel="next"`)
				json.NewEncoder(w).Encode(map[string]any{"tags": []string{"0.9.0", "0.10.0"}})
				return
			}
			json.NewEncoder(w).Encode(map[string]any{"tags": tags})
		default:
			t.Errorf("unexpected request %s", r.URL.String())
			http.NotFound(w, r)
		}
	}))
}

func writeConfig(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.json")
	if content != "" {
		if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return p
}

func TestNewestStable(t *testing.T) {
	srv := registryServer(t, []string{"0.9.0", "0.10.0", "0.10", "latest", "sha-abc1234", "0.11.0-rc.1"}, 0, 0, "", false)
	defer srv.Close()
	r := Registry{BaseURL: srv.URL, ConfigFile: filepath.Join(t.TempDir(), "missing.json"), HTTP: srv.Client()}
	got, err := r.NewestStable(context.Background(), "ghcr.io/grodt-app/grodt")
	if err != nil {
		t.Fatal(err)
	}
	if got != "0.10.0" {
		t.Errorf("NewestStable = %q; want 0.10.0", got)
	}
}

func TestNewestStablePagination(t *testing.T) {
	srv := registryServer(t, []string{"0.9.5", "0.11.0"}, 0, 0, "", true)
	defer srv.Close()
	r := Registry{BaseURL: srv.URL, HTTP: srv.Client()}
	got, err := r.NewestStable(context.Background(), "ghcr.io/grodt-app/grodt")
	if err != nil {
		t.Fatal(err)
	}
	if got != "0.11.0" {
		t.Errorf("NewestStable = %q; want 0.11.0", got)
	}
}

func TestNewestStableCredentials(t *testing.T) {
	auth := base64.StdEncoding.EncodeToString([]byte("user:password"))
	cfg := writeConfig(t, `{"auths":{"ghcr.io":{"auth":"`+auth+`"}}}`)
	srv := registryServer(t, []string{"0.10.0"}, 0, 0, "user:password", false)
	defer srv.Close()
	r := Registry{BaseURL: srv.URL, ConfigFile: cfg, HTTP: srv.Client()}
	got, err := r.NewestStable(context.Background(), "ghcr.io/grodt-app/grodt")
	if err != nil {
		t.Fatal(err)
	}
	if got != "0.10.0" {
		t.Errorf("NewestStable = %q; want 0.10.0", got)
	}
	user, pass, ok := r.Credentials("ghcr.io")
	if !ok || user != "user" || pass != "password" {
		t.Errorf("Credentials = %q, %q, %v; want user, password, true", user, pass, ok)
	}
	if _, _, ok := r.Credentials("other.io"); ok {
		t.Error("Credentials for a missing host is ok")
	}
}

func TestNewestStableCredsStoreIsAnonymous(t *testing.T) {
	cfg := writeConfig(t, `{"auths":{"ghcr.io":{}},"credsStore":"secretservice"}`)
	srv := registryServer(t, []string{"0.10.0"}, 0, 0, "", false)
	defer srv.Close()
	r := Registry{BaseURL: srv.URL, ConfigFile: cfg, HTTP: srv.Client()}
	if _, _, ok := r.Credentials("ghcr.io"); ok {
		t.Error("Credentials with no auth entry is ok")
	}
	got, err := r.NewestStable(context.Background(), "ghcr.io/grodt-app/grodt")
	if err != nil {
		t.Fatal(err)
	}
	if got != "0.10.0" {
		t.Errorf("NewestStable = %q; want 0.10.0", got)
	}
}

func TestNewestStableErrors(t *testing.T) {
	srv := registryServer(t, nil, http.StatusUnauthorized, 0, "", false)
	r := Registry{BaseURL: srv.URL, HTTP: srv.Client()}
	_, err := r.NewestStable(context.Background(), "ghcr.io/grodt-app/grodt")
	srv.Close()
	if err == nil || err.Error() != "the registry refused the Docker login: run docker login ghcr.io on the server" {
		t.Errorf("token 401 error = %v; want the login error", err)
	}

	srv2 := registryServer(t, nil, 0, http.StatusInternalServerError, "", false)
	defer srv2.Close()
	r2 := Registry{BaseURL: srv2.URL, HTTP: srv2.Client()}
	_, err = r2.NewestStable(context.Background(), "ghcr.io/grodt-app/grodt")
	if err == nil || err.Error() != "the registry answered 500" {
		t.Errorf("tags 500 error = %v; want \"the registry answered 500\"", err)
	}
}

func TestNewestStableDoesNotFollowNextLinkToAnotherHost(t *testing.T) {
	var otherRequests atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		otherRequests.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"tags": []string{"0.99.0"}})
	}))
	defer other.Close()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			_, _ = io.WriteString(w, `{"token":"t0k"}`)
		case "/v2/grodt-app/grodt/tags/list":
			w.Header().Set("Link", `<`+other.URL+`/v2/grodt-app/grodt/tags/list?n=1000&last=0.10.0>; rel="next"`)
			_ = json.NewEncoder(w).Encode(map[string]any{"tags": []string{"0.10.0"}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	r := Registry{BaseURL: srv.URL, HTTP: srv.Client()}
	got, err := r.NewestStable(context.Background(), "ghcr.io/grodt-app/grodt")
	if err != nil {
		t.Fatalf("NewestStable: %v", err)
	}
	if got != "0.10.0" {
		t.Errorf("NewestStable = %q; want 0.10.0, keeping what the first page read", got)
	}
	if n := otherRequests.Load(); n != 0 {
		t.Errorf("the other host saw %d requests; want 0", n)
	}
}

func TestNewestStableDoesNotFollowTokenRedirectToAnotherHost(t *testing.T) {
	var otherRequests atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		otherRequests.Add(1)
		_, _ = io.WriteString(w, `{"token":"other"}`)
	}))
	defer other.Close()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			http.Redirect(w, r, other.URL+"/token", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	r := Registry{BaseURL: srv.URL, HTTP: srv.Client()}
	got, err := r.NewestStable(context.Background(), "ghcr.io/grodt-app/grodt")
	if err == nil || !strings.Contains(err.Error(), "the registry redirected to another address") {
		t.Errorf("NewestStable = %q, %v; want the redirect refusal", got, err)
	}
	if n := otherRequests.Load(); n != 0 {
		t.Errorf("the other host saw %d requests; want 0", n)
	}
}

func TestNewestStableDoesNotFollowTagsRedirectToAnotherHost(t *testing.T) {
	var otherRequests atomic.Int32
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		otherRequests.Add(1)
		_ = json.NewEncoder(w).Encode(map[string]any{"tags": []string{"0.99.0"}})
	}))
	defer other.Close()

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			_, _ = io.WriteString(w, `{"token":"t0k"}`)
		case "/v2/grodt-app/grodt/tags/list":
			http.Redirect(w, r, other.URL+"/v2/grodt-app/grodt/tags/list", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	r := Registry{BaseURL: srv.URL, HTTP: srv.Client()}
	got, err := r.NewestStable(context.Background(), "ghcr.io/grodt-app/grodt")
	if err == nil || !strings.Contains(err.Error(), "the registry redirected to another address") {
		t.Errorf("NewestStable = %q, %v; want the redirect refusal", got, err)
	}
	if n := otherRequests.Load(); n != 0 {
		t.Errorf("the other host saw %d requests; want 0", n)
	}
}

func TestNewestStableFollowsTokenRedirectOnTheSameHost(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			http.Redirect(w, r, "/token2", http.StatusFound)
		case "/token2":
			_, _ = io.WriteString(w, `{"token":"t0k"}`)
		case "/v2/grodt-app/grodt/tags/list":
			if got := r.Header.Get("Authorization"); got != "Bearer t0k" {
				t.Errorf("Authorization = %q; want Bearer t0k", got)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"tags": []string{"0.10.0"}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	r := Registry{BaseURL: srv.URL, HTTP: srv.Client()}
	got, err := r.NewestStable(context.Background(), "ghcr.io/grodt-app/grodt")
	if err != nil {
		t.Fatalf("NewestStable: %v", err)
	}
	if got != "0.10.0" {
		t.Errorf("NewestStable = %q; want 0.10.0", got)
	}
}

func TestNewestStableRefusesAnAnswerOver10MB(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			_, _ = io.WriteString(w, `{"token":"t0k"}`)
		case "/v2/grodt-app/grodt/tags/list":
			_, _ = io.WriteString(w, `{"tags":["`+strings.Repeat("x", (10<<20)+1)+`","1.0.0"]}`)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	r := Registry{BaseURL: srv.URL, HTTP: srv.Client()}
	got, err := r.NewestStable(context.Background(), "ghcr.io/grodt-app/grodt")
	if err == nil || got != "" {
		t.Errorf("NewestStable = %q, %v; want an error and no tag for an answer over 10 MiB", got, err)
	}
}

func TestNewestStableSelfLinkingPageStopsAtFiftyPages(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			_, _ = io.WriteString(w, `{"token":"t0k"}`)
		case "/v2/grodt-app/grodt/tags/list":
			requests.Add(1)
			w.Header().Set("Link", `</v2/grodt-app/grodt/tags/list?n=1000&last=0.10.0>; rel="next"`)
			_ = json.NewEncoder(w).Encode(map[string]any{"tags": []string{"0.10.0"}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	r := Registry{BaseURL: srv.URL, HTTP: srv.Client()}
	_, err := r.NewestStable(context.Background(), "ghcr.io/grodt-app/grodt")
	if err == nil || err.Error() != "the registry lists more than 50 pages of tags" {
		t.Errorf("NewestStable error = %v; want \"the registry lists more than 50 pages of tags\"", err)
	}
	if n := requests.Load(); n != 50 {
		t.Errorf("tags requests = %d; want 50 pages before stopping", n)
	}
}

func TestNewestStableWithoutTokenEndpoint(t *testing.T) {
	var sawAuthorization atomic.Bool
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/token":
			w.WriteHeader(http.StatusNotFound)
		case "/v2/grodt-app/grodt/tags/list":
			if r.Header.Get("Authorization") != "" {
				sawAuthorization.Store(true)
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"tags": []string{"0.10.0", "0.11.0"}})
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	r := Registry{BaseURL: srv.URL, HTTP: srv.Client()}
	got, err := r.NewestStable(context.Background(), "ghcr.io/grodt-app/grodt")
	if err != nil {
		t.Fatalf("NewestStable: %v", err)
	}
	if got != "0.11.0" {
		t.Errorf("NewestStable = %q; want 0.11.0", got)
	}
	if sawAuthorization.Load() {
		t.Error("the tags request carried an Authorization header; want none without a token")
	}
}
