package backup_test

import (
	"context"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// bucketsID is the probe's destination with several locations, on the API.
const bucketsID = "buckets.bucket"

// bucketsManifest is the manifest of the plugin the location tests install: its destination "Probe bucket" declares the
// location settings bucket and secretKey, so it takes several locations.
const bucketsManifest = `{
  "id": "buckets",
  "name": "Probe buckets",
  "version": "1.0.0",
  "description": "The test plugin as a backup destination with several locations, each its own bucket.",
  "apiVersion": 2,
  "backupDestinations": {
    "bucket": {
      "name": "Probe bucket",
      "locationSettings": {
        "bucket": { "label": "Bucket", "required": true },
        "secretKey": { "label": "Secret key", "secret": true, "required": true }
      }
    }
  }
}`

// writeBuckets writes the plugin buckets into the plugin folder root.
func writeBuckets(t *testing.T, root string) {
	t.Helper()
	dir := filepath.Join(root, "buckets")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(bucketsManifest), 0o644); err != nil {
		t.Fatal(err)
	}
}

// startBuckets starts a Grodt with the buckets plugin enabled, and returns its client and the local folder.
func startBuckets(t *testing.T) (*apitest.Server, *apitest.Client, string) {
	t.Helper()
	plugins := t.TempDir()
	writeBuckets(t, plugins)
	s, c, dir := start(t, func(cfg *apitest.Config) { cfg.PluginsDir = plugins })
	c.Want("POST", "/api/v1/plugins/buckets/enable", api.PluginEnable{Acknowledged: new(true)}, http.StatusOK)
	return s, c, dir
}

// addBucketLocation adds a location named name of the buckets destination, with its settings, and returns the screen.
func addBucketLocation(t *testing.T, c *apitest.Client, name, bucket, secret string, status int) api.BackupsScreen {
	t.Helper()
	return apitest.Must[api.BackupsScreen](c, "POST", "/api/v1/backup/locations", api.BackupLocationCreate{
		Destination: bucketsID, Name: name, Keep: 5, Settings: map[string]string{"bucket": bucket, "secretKey": secret}}, status)
}

// locationNamed returns the location named name of the screen s.
func locationNamed(t *testing.T, s api.BackupsScreen, name string) api.BackupLocation {
	t.Helper()
	i := slices.IndexFunc(s.Locations, func(d api.BackupLocation) bool { return d.Name == name })
	if i < 0 {
		t.Fatalf("the screen's locations = %+v, want one named %q", s.Locations, name)
	}
	return s.Locations[i]
}

// settingOf returns the location setting key of d.
func settingOf(t *testing.T, d api.BackupLocation, key string) api.PluginSetting {
	t.Helper()
	i := slices.IndexFunc(d.Settings, func(s api.PluginSetting) bool { return s.Key == key })
	if i < 0 {
		t.Fatalf("the location's settings = %+v, want %q", d.Settings, key)
	}
	return d.Settings[i]
}

// A user adds a location of a destination that declares location settings, and the screen lists it as a removable
// place of it, with its plain value and its secret set but never sent.
func TestAUserAddsALocationOfADestinationWithLocationSettings(t *testing.T) {
	t.Parallel()
	_, c, _ := startBuckets(t)
	before := apitest.BackupsScreen(t, c)
	i := slices.IndexFunc(before.AddableDestinations, func(a api.BackupAddable) bool { return a.ID == bucketsID })
	if i < 0 {
		t.Fatalf("the addable destinations = %+v, want %s", before.AddableDestinations, bucketsID)
	}
	if a := before.AddableDestinations[i]; a.Name != "Probe bucket" || a.PluginID != "buckets" || len(a.Settings) != 2 ||
		a.Settings[0].Set || a.Settings[1].Set {
		t.Errorf("the addable destination = %+v, want Probe bucket of buckets, its two settings unset", a)
	}

	s := addBucketLocation(t, c, "Off-site", "probe", "hunter2", http.StatusCreated)
	d := locationNamed(t, s, "Off-site")
	if d.ID == "" || d.DestinationID != bucketsID || d.DestinationName != "Probe bucket" || !d.Removable {
		t.Errorf("the added location = %+v, want a removable place of Probe bucket", d)
	}
	if d.On {
		t.Errorf("the added location is on without a passphrase, want it off")
	}
	if b := settingOf(t, d, "bucket"); !b.Set || b.Value == nil || *b.Value != "probe" {
		t.Errorf("the location's bucket = %+v, want its value", b)
	}
	if k := settingOf(t, d, "secretKey"); !k.Secret || !k.Set || k.Value != nil {
		t.Errorf("the location's secret key = %+v, want it set and its value never sent", k)
	}
}

// A location added while a passphrase is set is on from the start.
func TestALocationAddedAfterThePassphraseIsOn(t *testing.T) {
	t.Parallel()
	_, c, _ := startBuckets(t)
	apitest.MustSetPassphrase(t, c)
	d := locationNamed(t, addBucketLocation(t, c, "Off-site", "probe", "hunter2", http.StatusCreated), "Off-site")
	if !d.On {
		t.Errorf("the location added with a passphrase set is off, want it on")
	}
}

// Two locations of a destination cannot have the same name, whatever its case.
func TestTwoLocationsCannotShareAName(t *testing.T) {
	t.Parallel()
	_, c, _ := startBuckets(t)
	addBucketLocation(t, c, "Main", "probe", "hunter2", http.StatusCreated)
	c.WantInvalid(t, "POST", "/api/v1/backup/locations", api.BackupLocationCreate{Destination: bucketsID,
		Name: " main ", Keep: 5, Settings: map[string]string{"bucket": "other", "secretKey": "hunter3"}},
		"name", "Another location has this name.")
}

// A location cannot be added without the settings its destination requires.
func TestALocationNeedsItsRequiredSettings(t *testing.T) {
	t.Parallel()
	_, c, _ := startBuckets(t)
	c.WantInvalid(t, "POST", "/api/v1/backup/locations", api.BackupLocationCreate{Destination: bucketsID,
		Name: "Off-site", Keep: 5, Settings: map[string]string{"secretKey": "hunter2"}},
		"settings.bucket", "Enter this setting.")
}

// The local folder is not a location a user added, so it cannot be removed.
func TestTheLocalFolderCannotBeRemoved(t *testing.T) {
	t.Parallel()
	_, c, _ := startBuckets(t)
	c.WantError(t, "DELETE", "/api/v1/backup/locations/local", nil, http.StatusConflict, "conflict", "",
		"Only a location you added can be removed.")
}

// A removed location is gone from the screen, and its settings with it.
func TestARemovedLocationIsGone(t *testing.T) {
	t.Parallel()
	_, c, _ := startBuckets(t)
	added := locationNamed(t, addBucketLocation(t, c, "Off-site", "probe", "hunter2", http.StatusCreated), "Off-site")
	s := apitest.Must[api.BackupsScreen](c, "DELETE", "/api/v1/backup/locations/"+added.ID, nil, http.StatusOK)
	if slices.ContainsFunc(s.Locations, func(d api.BackupLocation) bool { return d.ID == added.ID }) {
		t.Errorf("after the delete the screen still lists %s", added.ID)
	}
}

// A change that leaves the secret key out keeps it: a secret is write-only.
func TestChangingALocationsSettingsKeepsAnUnsentSecret(t *testing.T) {
	t.Parallel()
	_, c, _ := startBuckets(t)
	added := locationNamed(t, addBucketLocation(t, c, "Off-site", "probe", "hunter2", http.StatusCreated), "Off-site")
	s := apitest.Must[api.BackupsScreen](c, "PUT", "/api/v1/backup/locations/"+added.ID,
		api.BackupLocationChange{Settings: map[string]string{"bucket": "other"}}, http.StatusOK)
	d := locationNamed(t, s, "Off-site")
	if b := settingOf(t, d, "bucket"); !b.Set || b.Value == nil || *b.Value != "other" {
		t.Errorf("after the change the bucket = %+v, want other", b)
	}
	if k := settingOf(t, d, "secretKey"); !k.Set || k.Value != nil {
		t.Errorf("after the change the secret key = %+v, want it still set and its value never sent", k)
	}
}

// unavailableBucket adds a location of the buckets destination while a passphrase is set, turns it off first when on
// is false, and disables the plugin, so that the location is stored but unavailable, and returns its id.
func unavailableBucket(t *testing.T, c *apitest.Client, on bool) string {
	t.Helper()
	apitest.MustSetPassphrase(t, c)
	d := locationNamed(t, addBucketLocation(t, c, "Off-site", "probe", "hunter2", http.StatusCreated), "Off-site")
	if !on {
		apitest.Must[api.BackupsScreen](c, "PUT", "/api/v1/backup/locations/"+d.ID,
			api.BackupLocationChange{On: new(false)}, http.StatusOK)
	}
	c.Want("POST", "/api/v1/plugins/buckets/disable", nil, http.StatusOK)
	return d.ID
}

// A location whose destination's plugin is disabled can still be turned off, with the body the screen sends: its name
// as listed, its keep count, and off.
func TestAnUnavailableLocationCanBeTurnedOff(t *testing.T) {
	t.Parallel()
	_, c, _ := startBuckets(t)
	id := unavailableBucket(t, c, true)
	d := apitest.Location(t, apitest.BackupsScreen(t, c), id)
	if d.State != "unavailable" {
		t.Errorf("the location's state = %q, want unavailable", d.State)
	}
	s := apitest.Must[api.BackupsScreen](c, "PUT", "/api/v1/backup/locations/"+id,
		api.BackupLocationChange{Name: new(d.Name), On: new(false), Keep: new(d.Keep)}, http.StatusOK)
	if slices.ContainsFunc(s.Locations, func(l api.BackupLocation) bool { return l.ID == id }) {
		t.Errorf("after turning the unavailable location off the screen still lists it")
	}
}

// A migrated location whose id is its destination's, of a destination that takes several locations, is one a user
// added: the found manifest says so, and it can be removed though its plugin is disabled.
func TestAMigratedLocationOfASeveralPlaceDestinationIsRemoved(t *testing.T) {
	t.Parallel()
	s, c, _ := startBuckets(t)
	// Migration 0006 gave a destination's row the destination's id; one whose destination now declares location
	// settings is a location a user added all the same.
	if _, err := s.DB.Exec(context.Background(), "INSERT INTO backup_locations (id, destination, name, enabled, keep) "+
		"VALUES ($1, $1, NULL, 1, 7)", bucketsID); err != nil {
		t.Fatalf("storing a migrated location: %v", err)
	}
	c.Want("POST", "/api/v1/plugins/buckets/disable", nil, http.StatusOK)
	if d := apitest.Location(t, apitest.BackupsScreen(t, c), bucketsID); !d.Removable {
		t.Errorf("the migrated unavailable location = %+v, want it removable", d)
	}
	apitest.Must[api.BackupsScreen](c, "DELETE", "/api/v1/backup/locations/"+bucketsID, nil, http.StatusOK)
	c.WantError(t, "DELETE", "/api/v1/backup/locations/"+bucketsID, nil, http.StatusNotFound, "not_found", "")
}

// A location a user added whose plugin is disabled or not installed can still be removed.
func TestAnUnavailableLocationCanBeRemoved(t *testing.T) {
	t.Parallel()
	_, c, _ := startBuckets(t)
	id := unavailableBucket(t, c, true)
	s := apitest.Must[api.BackupsScreen](c, "DELETE", "/api/v1/backup/locations/"+id, nil, http.StatusOK)
	if slices.ContainsFunc(s.Locations, func(d api.BackupLocation) bool { return d.ID == id }) {
		t.Errorf("after the delete the screen still lists %s", id)
	}
}

// An unavailable location cannot be turned on: no plugin serves it.
func TestAnUnavailableLocationCannotBeTurnedOn(t *testing.T) {
	t.Parallel()
	_, c, _ := startBuckets(t)
	id := unavailableBucket(t, c, false)
	c.WantError(t, "PUT", "/api/v1/backup/locations/"+id, api.BackupLocationChange{On: new(true)},
		http.StatusConflict, "conflict", "", "This location's plugin is not available.")
}
