package installs

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// TestListing checks what listing makes of a repository's manifest: its name, description, id and group.
func TestListing(t *testing.T) {
	t.Parallel()
	r := FoundRepo{FullName: "acme/tool", Name: "tool-repo", Description: "From the repository."}
	for _, tc := range []struct {
		name     string
		manifest string
		want     api.PluginListing
	}{
		{
			name:     "marketDataProviders makes it a prices plugin",
			manifest: `{"id":"tool","name":"Tool","description":"Prices.","marketDataProviders":{"p":{"name":"P"}}}`,
			want:     api.PluginListing{Repo: "acme/tool", ID: "tool", Name: "Tool", Description: "Prices.", Group: "prices"},
		},
		{
			name: "a YAML manifest with marketDataProviders makes it a prices plugin",
			manifest: "id: yahoo\nname: Yahoo Finance\ndescription: Quotes.\n" +
				"marketDataProviders:\n  yahoo:\n    name: Yahoo\n",
			want: api.PluginListing{Repo: "acme/tool", ID: "yahoo", Name: "Yahoo Finance", Description: "Quotes.",
				Group: "prices"},
		},
		{
			name:     "backupDestinations makes it a backups plugin",
			manifest: `{"id":"tool","name":"Tool","description":"Backups.","backupDestinations":{"b":{"name":"B"}}}`,
			want:     api.PluginListing{Repo: "acme/tool", ID: "tool", Name: "Tool", Description: "Backups.", Group: "backups"},
		},
		{
			name:     "instrumentKinds makes it an accounts plugin",
			manifest: `{"id":"tool","name":"Tool","description":"Kinds.","instrumentKinds":{"k":{"valuation":"plugin"}}}`,
			want:     api.PluginListing{Repo: "acme/tool", ID: "tool", Name: "Tool", Description: "Kinds.", Group: "accounts"},
		},
		{
			name:     "accountPanel alone makes it an accounts plugin",
			manifest: `{"id":"tool","name":"Tool","description":"Panel.","accountPanel":"panel"}`,
			want:     api.PluginListing{Repo: "acme/tool", ID: "tool", Name: "Tool", Description: "Panel.", Group: "accounts"},
		},
		{
			name:     "none of them makes it an other plugin",
			manifest: `{"id":"tool","name":"Tool","description":"Other."}`,
			want:     api.PluginListing{Repo: "acme/tool", ID: "tool", Name: "Tool", Description: "Other.", Group: "other"},
		},
		{
			name:     "an empty manifest name takes the repository's",
			manifest: `{"id":"tool","name":"","description":"Tool."}`,
			want:     api.PluginListing{Repo: "acme/tool", ID: "tool", Name: "tool-repo", Description: "Tool.", Group: "other"},
		},
		{
			name:     "an invalid manifest lists the repository with no id and group other",
			manifest: `not json`,
			want: api.PluginListing{Repo: "acme/tool", ID: "", Name: "tool-repo", Description: "From the repository.",
				Group: "other"},
		},
		{
			name:     "a manifest with a type error is treated as no manifest",
			manifest: "id: tool\nname: Tool\ndescription: Prices.\nmarketDataProviders: 5\n",
			want: api.PluginListing{Repo: "acme/tool", ID: "", Name: "tool-repo", Description: "From the repository.",
				Group: "other"},
		},
		{
			name:     "a nil manifest lists the repository with no id and group other",
			manifest: "",
			want: api.PluginListing{Repo: "acme/tool", ID: "", Name: "tool-repo", Description: "From the repository.",
				Group: "other"},
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			var manifest []byte
			if tc.manifest != "" {
				manifest = []byte(tc.manifest)
			}
			if got := listing(r, manifest); got != tc.want {
				t.Errorf("listing = %+v, want %+v", got, tc.want)
			}
		})
	}
}

// directoryServer is a fake GitHub for the plugin directory: a sorted list of repositories, their manifests, and the
// count of searches it answered.
type directoryServer struct {
	srv       *httptest.Server
	repos     []string
	archived  map[string]bool
	manifests map[string]string
	searches  atomic.Int32
	fail      atomic.Bool
}

func newDirectoryServer(t *testing.T, repos []string, archived map[string]bool, manifests map[string]string) *directoryServer {
	t.Helper()
	d := &directoryServer{repos: repos, archived: archived, manifests: manifests}
	d.srv = httptest.NewServer(http.HandlerFunc(d.serve))
	t.Cleanup(d.srv.Close)
	return d
}

func (d *directoryServer) serve(w http.ResponseWriter, r *http.Request) {
	if d.fail.Load() {
		http.Error(w, `{"message":"Internal Server Error"}`, http.StatusInternalServerError)
		return
	}
	if r.URL.Path == "/search/repositories" {
		d.searches.Add(1)
		items := []map[string]any{}
		for _, repo := range d.repos {
			_, name, _ := strings.Cut(repo, "/")
			items = append(items, map[string]any{"full_name": repo, "name": name, "description": "", "archived": d.archived[repo]})
		}
		w.Header().Set("Content-Type", "application/json")
		json.NewEncoder(w).Encode(map[string]any{"total_count": len(items), "items": items})
		return
	}
	if strings.HasPrefix(r.URL.Path, "/repos/") {
		rest := strings.TrimPrefix(r.URL.Path, "/repos/")
		if repo, file, ok := strings.Cut(rest, "/contents/"); ok {
			if manifest, ok := d.manifests[repo+"/"+file]; ok {
				io.WriteString(w, manifest)
				return
			}
		}
	}
	http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
}

// TestDirectory checks the Manager's plugin directory: sorting, skipping archived repositories, a missing manifest,
// the hour's cache, and the cached listings returned when GitHub fails.
func TestDirectory(t *testing.T) {
	t.Parallel()
	d := newDirectoryServer(t, []string{"acme/zeta", "acme/gone", "acme/alpha", "acme/archived", "acme/legacy"},
		map[string]bool{"acme/archived": true}, map[string]string{
			"acme/alpha/grodt-plugin.yaml":    `{"id":"alpha","name":"alpha","description":"Alpha.","marketDataProviders":{"p":{"name":"P"}}}`,
			"acme/zeta/grodt-plugin.yaml":     `{"id":"zeta","name":"Zeta","description":"Zeta.","backupDestinations":{"b":{"name":"B"}}}`,
			"acme/archived/grodt-plugin.yaml": `{"id":"archived","name":"Archived","description":"Archived.","marketDataProviders":{"p":{"name":"P"}}}`,
			"acme/legacy/manifest.json":       `{"id":"legacy","name":"Legacy","description":"Legacy.","instrumentKinds":{"k":{"valuation":"plugin"}}}`,
		})
	now := time.Date(2027, 1, 1, 12, 0, 0, 0, time.UTC)
	m := NewManager(Config{DB: dbtest.Seed(t), Client: NewClient(d.srv.URL, "test"), Now: func() time.Time { return now }})

	got, err := m.Directory(context.Background())
	if err != nil {
		t.Fatalf("Directory: %v", err)
	}
	want := []api.PluginListing{
		{Repo: "acme/alpha", ID: "alpha", Name: "alpha", Description: "Alpha.", Group: "prices"},
		{Repo: "acme/zeta", ID: "zeta", Name: "Zeta", Description: "Zeta.", Group: "backups"},
		{Repo: "acme/legacy", ID: "legacy", Name: "Legacy", Description: "Legacy.", Group: "accounts"},
		{Repo: "acme/gone", ID: "", Name: "gone", Description: "", Group: "other"},
	}
	if len(got) != len(want) {
		t.Fatalf("Directory = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("Directory[%d] = %+v, want %+v", i, got[i], want[i])
		}
	}
	if n := d.searches.Load(); n != 1 {
		t.Errorf("searches = %d, want 1", n)
	}

	// Within the hour the cache answers, with no request.
	now = now.Add(30 * time.Minute)
	again, err := m.Directory(context.Background())
	if err != nil {
		t.Fatalf("Directory cached: %v", err)
	}
	if len(again) != len(want) {
		t.Errorf("cached Directory = %+v, want %+v", again, want)
	}
	if n := d.searches.Load(); n != 1 {
		t.Errorf("searches after a cached call = %d, want 1", n)
	}

	// After 61 minutes it searches again.
	now = now.Add(61 * time.Minute)
	if _, err := m.Directory(context.Background()); err != nil {
		t.Fatalf("Directory after the hour: %v", err)
	}
	if n := d.searches.Load(); n != 2 {
		t.Errorf("searches after the hour = %d, want 2", n)
	}

	// When the search fails, the last listings are returned, however old.
	now = now.Add(61 * time.Minute)
	d.fail.Store(true)
	stale, err := m.Directory(context.Background())
	if err != nil {
		t.Fatalf("Directory with a failing search and a cache: %v", err)
	}
	if len(stale) != len(got) {
		t.Fatalf("stale Directory = %+v, want the first call's %+v", stale, got)
	}
	for i := range got {
		if stale[i] != got[i] {
			t.Errorf("stale Directory[%d] = %+v, want the first call's %+v", i, stale[i], got[i])
		}
	}

	// With no cache, a failing search is an error.
	fresh := NewManager(Config{DB: dbtest.Seed(t), Client: NewClient(d.srv.URL, "test"), Now: func() time.Time { return now }})
	if _, err := fresh.Directory(context.Background()); err == nil {
		t.Error("Directory with no cache and a failing search answered no error")
	}
}
