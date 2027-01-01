package plugins

import (
	"context"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// pluginFolder writes a plugin p whose manifest is body into a new plugin folder, and returns the folder: the scanner
// a test needs, and no plugin process.
func pluginFolder(t *testing.T, body string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.MkdirAll(filepath.Join(dir, "p"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "p", "manifest.json"), []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

// testManager returns a Manager of the plugin folder and an empty cache, whose dependencies above this package are
// values of the test: no plugin process and no install runs.
func testManager(t *testing.T, d *db.DB, folder string) *Manager {
	t.Helper()
	return NewManager(Config{
		DB:     d,
		Host:   NewHost(nil),
		Folder: NewScanner(folder, "folder", "1.0.0"),
		Cache:  NewScanner(t.TempDir(), "cache", "1.0.0"),
		Revisions: func(context.Context) (map[string]string, error) {
			return nil, nil
		},
		Installs: func(context.Context) ([]Install, error) {
			return nil, nil
		},
		Failure: func(string) (string, bool) {
			return "", false
		},
		Users: func(context.Context) ([]uuid.UUID, error) {
			return []uuid.UUID{dbtest.Adam, dbtest.Eve}, nil
		},
		SyncJobs: func(context.Context, []Found) error {
			return nil
		},
		ClaimKinds: func(context.Context, []Found) error {
			return nil
		},
	})
}

// perUser and installation are the manifests the owners test enables: installation serves market data, so it is
// enabled once for everyone.
const (
	perUser      = `{"apiVersion":2,"id":"p","name":"P","version":"1.0.0","description":"D"}`
	installation = `{"apiVersion":2,"id":"p","name":"P","version":"1.0.0","description":"D",
		"marketDataProviders":{"x":{"name":"X"}}}`
)

func TestManagerOwnersAndSnapshot(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, c := range []struct {
		about     string
		manifest  string
		enable    bool
		owner     *uuid.UUID
		also      *uuid.UUID // a second user who enables it too
		want      bool
		wantOwner []uuid.UUID
	}{
		{"nobody enabled it", perUser, false, nil, nil, false, nil},
		{"a user enabled a per-user plugin", perUser, true, &dbtest.Adam, nil, true, []uuid.UUID{dbtest.Adam}},
		{"another user enabled a per-user plugin", perUser, true, &dbtest.Eve, nil, true, []uuid.UUID{dbtest.Eve}},
		{"two users enabled a per-user plugin", perUser, true, &dbtest.Adam, &dbtest.Eve, true, []uuid.UUID{dbtest.Adam, dbtest.Eve}},
		{"an installation plugin is enabled for everyone", installation, true, nil, nil, true, []uuid.UUID{dbtest.Adam, dbtest.Eve}},
		{"a per-user plugin is not enabled for everyone by an installation row", perUser, true, nil, nil, false, nil},
	} {
		t.Run(c.about, func(t *testing.T) {
			t.Parallel()
			d := dbtest.Seed(t)
			m := testManager(t, d, pluginFolder(t, c.manifest))
			found, err := m.Scan()
			if err != nil {
				t.Fatal(err)
			}
			m.found.Store(&found)
			if len(found) != 1 || found[0].Err != nil || found[0].Folder != "p" {
				t.Fatalf("Scan = %+v, want the one valid plugin p", found)
			}
			if got := m.Plugins(); len(got) != 1 || got[0].Folder != "p" {
				t.Fatalf("Plugins = %+v, want the one plugin p", got)
			}
			if !c.enable {
				if err := m.Refresh(ctx); err != nil {
					t.Fatal(err)
				}
			} else {
				if err := Enable(ctx, d, "p", c.owner, Asks(found[0].Manifest)); err != nil {
					t.Fatal(err)
				}
				if c.also != nil {
					if err := Enable(ctx, d, "p", c.also, Asks(found[0].Manifest)); err != nil {
						t.Fatal(err)
					}
				}
				if enabled, _, err := m.Owners(ctx, m.Snapshot(), "p"); err != nil || enabled {
					t.Errorf("the snapshot before Refresh = %v, %v; want it to see no enablement yet", enabled, err)
				}
				if err := m.Refresh(ctx); err != nil {
					t.Fatal(err)
				}
			}
			enabled, owners, err := m.Owners(ctx, m.Snapshot(), "p")
			if err != nil {
				t.Fatal(err)
			}
			if enabled != c.want || !slices.Equal(owners, c.wantOwner) {
				t.Errorf("owners = %v, %v; want %v, %v", enabled, owners, c.want, c.wantOwner)
			}
		})
	}
}

func TestASnapshotNeverPairsANewInstallWithOldEnablings(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	if err := Enable(ctx, d, "p", &dbtest.Adam, api.PluginAsks{}); err != nil {
		t.Fatal(err)
	}
	m := testManager(t, d, pluginFolder(t, perUser))
	m.revisions = func(ctx context.Context) (map[string]string, error) {
		if err := DeleteEnablements(ctx, d, "p"); err != nil {
			return nil, err
		}
		return map[string]string{"p": "rev"}, nil
	}
	found, err := m.Scan()
	if err != nil {
		t.Fatal(err)
	}
	m.found.Store(&found)
	if err := m.Refresh(ctx); err != nil {
		t.Fatal(err)
	}
	enabled, _, err := m.Owners(ctx, m.Snapshot(), "p")
	if err != nil {
		t.Fatal(err)
	}
	if enabled {
		t.Error("the snapshot says p is enabled, want not enabled")
	}
}

func TestSyncFlagsASecretThatChangedPerUser(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, c := range []struct {
		name     string
		manifest string
		table    string
		save     func(t *testing.T, d *db.DB)
	}{
		{
			name: "a setting now per user",
			manifest: `{"apiVersion":2,"id":"p","name":"P","version":"1.0.0","description":"D",` +
				`"settings":{"token":{"label":"Token","secret":true,"perUser":true}}}`,
			table: "plugin_settings",
			save: func(t *testing.T, d *db.DB) {
				if err := SetSetting(ctx, d, "p", "token", "secret", 0); err != nil {
					t.Fatal(err)
				}
			},
		},
		{
			name: "a setting no longer per user",
			manifest: `{"apiVersion":2,"id":"p","name":"P","version":"1.0.0","description":"D",` +
				`"settings":{"token":{"label":"Token","secret":true}}}`,
			table: "plugin_user_settings",
			save: func(t *testing.T, d *db.DB) {
				if err := SetUserSetting(ctx, d, "p", dbtest.Adam, "token", "secret", 0); err != nil {
					t.Fatal(err)
				}
			},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			d := dbtest.Seed(t)
			c.save(t, d)
			m := testManager(t, d, pluginFolder(t, c.manifest))
			found, err := m.Scan()
			if err != nil {
				t.Fatal(err)
			}
			m.found.Store(&found)
			if err := m.Sync(ctx); err != nil {
				t.Fatal(err)
			}
			if got := settings(t, d, c.table, "p"); !maps.Equal(got, map[string]string{"token": "secret:1"}) {
				t.Errorf("the rows = %v, want token marked secret", got)
			}
		})
	}
}
