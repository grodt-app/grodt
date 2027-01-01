package plugins_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// pricesManifest is the manifest of an installation plugin, as its market-data provider makes it, that waits for a
// newer Grodt than the server's.
const pricesManifest = `{
  "id": "prices",
  "name": "Prices",
  "version": "1.0.0",
  "description": "A test plugin that waits for a newer Grodt.",
  "apiVersion": 2,
  "minGrodtVersion": "999.0.0",
  "marketDataProviders": { "quotes": { "name": "Quotes" } }
}`

// A plugin that asks for a newer Grodt is invalid when it serves the whole installation, so no user
// can enable it, and no enabling is written: after the update it must not run for everyone unconfirmed.
func TestAPluginWaitingForANewerGrodtCannotBeEnabled(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	folder := filepath.Join(dir, "prices")
	if err := os.MkdirAll(folder, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(folder, "manifest.json"), []byte(pricesManifest), 0o644); err != nil {
		t.Fatal(err)
	}
	s, adam := apitest.Start(t, func(c *apitest.Config) { c.Version = "0.5.0"; c.PluginsDir = dir })
	eve := s.User(t, "Eve")

	listed := apitest.Must[api.List[api.Plugin]](adam, "GET", "/api/v1/plugins", nil, http.StatusOK)
	found := false
	for _, p := range listed.Items {
		if p.ID == "prices" {
			found = true
			if p.Status != "invalid" {
				t.Errorf("prices = %+v (error %q), want invalid for asking for a newer Grodt", p, apitest.Text(p.Error))
			}
		}
	}
	if !found {
		t.Fatal("GET /api/v1/plugins does not list prices")
	}

	acknowledged := true
	want := "This plugin's manifest is not valid, so it cannot be enabled."
	for _, c := range []*apitest.Client{eve, adam} {
		c.WantError(t, "POST", "/api/v1/plugins/prices/enable", api.PluginEnable{Acknowledged: &acknowledged},
			http.StatusConflict, "conflict", "", want)
	}
	var rows int
	if err := s.DB.QueryRowContext(context.Background(), "SELECT count(*) FROM plugin_enablements WHERE plugin_id = 'prices'").Scan(&rows); err != nil || rows != 0 {
		t.Errorf("the invalid plugin has %d enabling rows (%v), want none", rows, err)
	}
}
