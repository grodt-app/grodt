package backup

import (
	"context"
	"testing"

	"github.com/grodt-app/grodt/internal/dbtest"
)

// A new database has one location, the local folder, on and keeping 7, with no name of its own.
func TestTheSeedHasTheLocalLocation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	locations, err := LoadLocations(ctx, dbtest.Seed(t))
	if err != nil {
		t.Fatalf("LoadLocations: %v", err)
	}
	if len(locations) != 1 {
		t.Fatalf("the seeded locations = %+v, want the local folder only", locations)
	}
	l := locations[0]
	if l.ID != LocalID || l.Destination != LocalID || l.Name != nil || !l.On || l.Keep != DefaultKeep {
		t.Errorf("the seeded location = %+v, want local, its destination, no name, on, keeping %d", l, DefaultKeep)
	}
}

// A location with its settings is saved, read back, and gone with its settings when deleted.
func TestALocationAndItsSettingsAreSavedAndDeleted(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	name := "Off-site"
	l := Location{ID: "vault.folder.1", Destination: "vault.folder", Name: &name, On: true, Keep: 3}
	if err := SaveLocation(ctx, d, l); err != nil {
		t.Fatalf("SaveLocation: %v", err)
	}
	if err := SaveLocationSetting(ctx, d, l.ID, "bucket", "probe", false); err != nil {
		t.Fatalf("saving a plain setting: %v", err)
	}
	if err := SaveLocationSetting(ctx, d, l.ID, "secretKey", "hunter2", true); err != nil {
		t.Fatalf("saving a secret setting: %v", err)
	}

	locations, err := LoadLocations(ctx, d)
	if err != nil {
		t.Fatalf("LoadLocations: %v", err)
	}
	if len(locations) != 2 || locations[1].ID != l.ID || locations[1].Destination != l.Destination ||
		locations[1].Name == nil || *locations[1].Name != name || locations[1].On != l.On || locations[1].Keep != l.Keep {
		t.Errorf("the locations = %+v, want the local folder and %+v", locations, l)
	}
	settings, err := LoadLocationSettings(ctx, d)
	if err != nil {
		t.Fatalf("LoadLocationSettings: %v", err)
	}
	want := map[string]LocationSetting{"bucket": {Value: "probe"}, "secretKey": {Value: "hunter2", Secret: true}}
	if len(settings[l.ID]) != len(want) || settings[l.ID]["bucket"] != want["bucket"] ||
		settings[l.ID]["secretKey"] != want["secretKey"] {
		t.Errorf("the location's settings = %+v, want %+v", settings[l.ID], want)
	}

	if err := DeleteLocation(ctx, d, l.ID); err != nil {
		t.Fatalf("DeleteLocation: %v", err)
	}
	if locations, err := LoadLocations(ctx, d); err != nil || len(locations) != 1 || locations[0].ID != LocalID {
		t.Errorf("after the delete the locations = %+v (%v), want the local folder only", locations, err)
	}
	if settings, err := LoadLocationSettings(ctx, d); err != nil || len(settings[l.ID]) != 0 {
		t.Errorf("after the delete the location's settings = %+v (%v), want none", settings[l.ID], err)
	}
}

// A location's setting is deleted when it is saved empty, as a plugin's is.
func TestALocationSettingIsUnsetWhenEmpty(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	if err := SaveLocationSetting(ctx, d, LocalID, "bucket", "probe", false); err != nil {
		t.Fatalf("saving a setting: %v", err)
	}
	if err := DeleteLocationSetting(ctx, d, LocalID, "bucket"); err != nil {
		t.Fatalf("DeleteLocationSetting: %v", err)
	}
	settings, err := LoadLocationSettings(ctx, d)
	if err != nil {
		t.Fatalf("LoadLocationSettings: %v", err)
	}
	if len(settings[LocalID]) != 0 {
		t.Errorf("the local folder's settings = %+v, want none", settings[LocalID])
	}
}
