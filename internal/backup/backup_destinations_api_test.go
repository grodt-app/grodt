package backup_test

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// A destination that is on when its plugin is disabled stays listed, as unavailable, so that a user can turn it off
// there: while it is on, it takes no backups, and its Test answers 404.
func TestADestinationOfADisabledPluginIsListedAsUnavailableAndCanBeTurnedOff(t *testing.T) {
	t.Parallel()
	plugins := t.TempDir()
	writeVault(t, plugins)
	stored := t.TempDir()
	_, c, _ := start(t, func(cfg *apitest.Config) { cfg.PluginsDir = plugins })
	c.Want("POST", "/api/v1/plugins/vault/enable", api.PluginEnable{Acknowledged: new(true)}, http.StatusOK)
	c.Want("PUT", "/api/v1/plugins/vault/settings",
		api.PluginSettingsUpdate{Settings: map[string]string{"backupDir": stored}}, http.StatusOK)
	apitest.MustSetPassphrase(t, c)
	apitest.SaveBackupSettings(t, c, apitest.VaultOn(true, 7))
	c.Want("POST", "/api/v1/plugins/vault/disable", nil, http.StatusOK)

	d := apitest.Location(t, apitest.BackupsScreen(t, c), apitest.VaultID)
	if d.State != "unavailable" || !d.On || d.Name != "Probe folder" || d.StateReason == nil ||
		!strings.Contains(*d.StateReason, "Plugins page") {
		t.Errorf("the destination of a disabled plugin = %+v (reason %q), want unavailable, on, Probe folder, saying to enable its plugin on the Plugins page", d, apitest.Text(d.StateReason))
	}

	c.WantError(t, "POST", "/api/v1/backup/locations/"+apitest.VaultID+"/test", nil, http.StatusNotFound, "not_found", "")
	c.WantInvalid(t, "PUT", "/api/v1/backup/settings", apitest.VaultOn(true, 7), "locations.vault.folder.on")
	// Its destination takes one place, so its row is not one a user added: it cannot be removed.
	c.WantError(t, "DELETE", "/api/v1/backup/locations/"+apitest.VaultID, nil, http.StatusConflict, "conflict", "",
		"Only a location you added can be removed.")

	apitest.NextSecond()
	if run := apitest.RunBackup(t, c); run.State != "succeeded" {
		t.Errorf("the backup run with an unavailable destination = %+v (error %q), want it succeeded without it", run, apitest.Text(run.Error))
	}

	if s := apitest.SaveBackupSettings(t, c, apitest.VaultOn(false, 7)); slices.ContainsFunc(s.Locations, func(d api.BackupLocation) bool { return d.ID == apitest.VaultID }) {
		t.Errorf("after turning the unavailable destination off the screen still lists it")
	}
}

// vaultManifest is the manifest of the plugin the test installs: it declares the backup destination "Probe folder",
// which stores in the folder its setting backupDir names.
const vaultManifest = `{
  "id": "vault",
  "name": "Probe Vault",
  "version": "1.0.0",
  "description": "The test plugin as a backup destination, which serves the whole installation and stores backups in the folder its setting names.",
  "apiVersion": 2,
  "settings": {
    "backupDir": { "label": "Folder", "required": true }
  },
  "backupDestinations": {
    "folder": { "name": "Probe folder" }
  }
}`

// writeVault writes the plugin vault into the plugin folder root.
func writeVault(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, "vault")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(vaultManifest), 0o644); err != nil {
		t.Fatal(err)
	}
}
