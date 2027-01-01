package backup

import (
	"context"
	"testing"

	"github.com/grodt-app/grodt/internal/plugins"
	"github.com/grodt-app/grodt/sdk"
)

// stubDestination is a destination of a test, identified by its marker.
type stubDestination struct{ marker string }

func (s *stubDestination) Put(context.Context, string, string) error { return nil }
func (s *stubDestination) List(context.Context) ([]File, error)      { return nil, nil }
func (s *stubDestination) Get(context.Context, string, string) error { return nil }
func (s *stubDestination) Delete(context.Context, string) error      { return nil }

func TestState(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name                string
		needsSetup, running bool
		reason              *string
		state, why          string
	}{
		{"a plugin that is ready", false, true, nil, "ready", ""},
		{"a plugin whose required setting is not set", true, true, nil, "needs_setup",
			"a setting its plugin requires is not set: set it on the Plugins page"},
		{"a plugin that is not running", false, false, nil, "not_running",
			"its plugin is not running on this server"},
		{"a plugin that is not running, as the host says why", false, false, new("its process exited"),
			"not_running", "its plugin is not running on this server: its process exited"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			state, why := State(c.needsSetup, c.running, c.reason)
			if state != c.state {
				t.Errorf("%s: the state = %q, want %q", c.name, state, c.state)
			}
			if c.why == "" && why != nil || c.why != "" && (why == nil || why.Error() != c.why) {
				t.Errorf("%s: the reason = %v, want %q", c.name, why, c.why)
			}
		})
	}
}

func TestDestinations(t *testing.T) {
	t.Parallel()
	call := func(context.Context, string, string, []byte) ([]byte, error) { return nil, nil }
	ready := func(string) (bool, bool, *string) { return false, true, nil }
	vault := plugins.Found{Folder: "vault", Manifest: &sdk.Manifest{ID: "vault",
		BackupDestinations: map[string]sdk.BackupDestinationInfo{"folder": {Name: "Probe folder"}}}}
	vaulter := func(dest sdk.BackupDestinationInfo) plugins.Found {
		return plugins.Found{Folder: "vault", Manifest: &sdk.Manifest{ID: "vault",
			BackupDestinations: map[string]sdk.BackupDestinationInfo{"folder": dest}}}
	}
	name := func(s string) *string { return &s }

	t.Run("the local folder only", func(t *testing.T) {
		t.Parallel()
		dir := t.TempDir()
		got := Destinations(Local{Dir: dir}, nil, nil, nil, ready, call)
		if len(got) != 1 {
			t.Fatalf("Destinations = %+v, want the local folder only", got)
		}
		d := got[0]
		if d.ID != LocalID || d.Name != LocalName || d.DestinationID != LocalID || d.DestinationName != LocalName ||
			d.PluginID != nil || d.On || d.Keep != DefaultKeep || d.Removable || d.Declared != nil || d.Values != nil {
			t.Errorf("the local folder = %+v, want it named %q, off, keeping %d", d, LocalName, DefaultKeep)
		}
		if state, why := d.State(); state != "ready" || why != nil {
			t.Errorf("the local folder's state = %q (%v), want ready", state, why)
		}
	})

	t.Run("the local folder from its row", func(t *testing.T) {
		t.Parallel()
		got := Destinations(Local{Dir: t.TempDir()}, nil,
			[]Location{{ID: LocalID, Destination: LocalID, Name: name("Here"), On: true, Keep: 3}}, nil, ready, call)
		if len(got) != 1 {
			t.Fatalf("Destinations = %+v, want the local folder only", got)
		}
		if d := got[0]; d.Name != "Here" || !d.On || d.Keep != 3 {
			t.Errorf("the local folder = %+v, want Here, on, keeping 3", d)
		}
	})

	t.Run("a plugin destination without location settings, from its row", func(t *testing.T) {
		t.Parallel()
		var handler string
		call := func(_ context.Context, plugin, h string, _ []byte) ([]byte, error) {
			if plugin != "vault" {
				t.Errorf("the call is for %q, want vault", plugin)
			}
			handler = h
			return nil, nil
		}
		got := Destinations(Local{Dir: t.TempDir()}, []plugins.Found{vault},
			[]Location{{ID: "vault.folder", Destination: "vault.folder", On: true, Keep: 3}}, nil, ready, call)
		if len(got) != 2 {
			t.Fatalf("Destinations = %+v, want the local folder and the plugin's", got)
		}
		d := got[1]
		if d.ID != "vault.folder" || d.Name != "Probe folder" || d.DestinationID != "vault.folder" ||
			d.DestinationName != "Probe folder" || d.PluginID == nil || *d.PluginID != "vault" || !d.On || d.Keep != 3 ||
			d.Removable || d.Declared != nil || d.Values != nil {
			t.Errorf("the plugin's location = %+v, want vault.folder, Probe folder, its plugin, on, keeping 3", d)
		}
		if state, why := d.State(); state != "ready" || why != nil {
			t.Errorf("the plugin's location's state = %q (%v), want ready", state, why)
		}
		if pd, ok := d.Destination.(PluginDestination); !ok || pd.Location != nil {
			t.Errorf("the plugin's destination = %+v, want one without a location", d.Destination)
		}
		if err := d.Put(context.Background(), "grodt-backup-20260101T000000Z.db.gz", "/tmp/sent"); err != nil {
			t.Fatalf("Put: %v", err)
		}
		if handler != "backup-destinations/folder/put" {
			t.Errorf("Put called %q, want backup-destinations/folder/put", handler)
		}
	})

	t.Run("a plugin destination without location settings and without a row", func(t *testing.T) {
		t.Parallel()
		got := Destinations(Local{Dir: t.TempDir()}, []plugins.Found{vault}, nil, nil, ready, call)
		if len(got) != 2 {
			t.Fatalf("Destinations = %+v, want the local folder and the plugin's", got)
		}
		if d := got[1]; d.ID != "vault.folder" || d.On || d.Keep != DefaultKeep {
			t.Errorf("the plugin's location = %+v, want vault.folder, off, keeping %d", d, DefaultKeep)
		}
	})

	t.Run("a plugin destination that is unavailable: its plugin is not running", func(t *testing.T) {
		t.Parallel()
		state := func(string) (bool, bool, *string) { return false, false, new("its process exited") }
		got := Destinations(Local{Dir: t.TempDir()}, []plugins.Found{vault},
			[]Location{{ID: "vault.folder", Destination: "vault.folder", On: true, Keep: 7}}, nil, state, call)
		if len(got) != 2 {
			t.Fatalf("Destinations = %+v, want the local folder and the plugin's", got)
		}
		d := got[1]
		want := "its plugin is not running on this server: its process exited"
		if state, why := d.State(); state != "not_running" || why == nil || why.Error() != want {
			t.Errorf("the plugin's location's state = %q (%v), want not running with %q", state, why, want)
		}
		if err := d.Put(context.Background(), "grodt-backup-20260101T000000Z.db.gz", "/tmp/sent"); err == nil || err.Error() != want {
			t.Errorf("Put on an unavailable location = %v, want %q", err, want)
		}
	})

	t.Run("a destination with location settings and two rows, by name", func(t *testing.T) {
		t.Parallel()
		found := vaulter(sdk.BackupDestinationInfo{Name: "Probe folder", LocationSettings: map[string]sdk.Setting{
			"bucket": {Label: "Bucket", Required: new(true)}, "secretKey": {Label: "Secret key", Secret: new(true)}}})
		locations := []Location{
			{ID: "id-b", Destination: "vault.folder", Name: name("Off-site"), On: true, Keep: 5},
			{ID: "id-a", Destination: "vault.folder", Name: name("Bucket B"), On: false, Keep: 2}}
		settings := map[string]map[string]LocationSetting{
			"id-b": {"bucket": {Value: "probe"}, "secretKey": {Value: "hunter2", Secret: true}},
			"id-a": {"bucket": {Value: "second"}}}
		got := Destinations(Local{Dir: t.TempDir()}, []plugins.Found{found}, locations, settings, ready, call)
		if len(got) != 3 {
			t.Fatalf("Destinations = %+v, want the local folder and two locations", got)
		}
		first, second := got[1], got[2]
		if first.ID != "id-a" || first.Name != "Bucket B" || second.ID != "id-b" || second.Name != "Off-site" {
			t.Errorf("the locations = %+v, %+v, want Bucket B then Off-site", first, second)
		}
		if d := second; d.DestinationID != "vault.folder" || d.DestinationName != "Probe folder" || !d.Removable ||
			d.PluginID == nil || *d.PluginID != "vault" || !d.On || d.Keep != 5 {
			t.Errorf("the off-site location = %+v, want a removable place of vault.folder", d)
		}
		if len(second.Declared) != 2 || second.Values["bucket"] != "probe" || second.Values["secretKey"] != "hunter2" {
			t.Errorf("the off-site location's settings = %+v, values %+v, want the declared ones and its values", second.Declared, second.Values)
		}
		if pd, ok := second.Destination.(PluginDestination); !ok || pd.Location["bucket"] != "probe" {
			t.Errorf("the off-site destination = %+v, want the location's values", second.Destination)
		}
		if d := first; d.On || d.Keep != 2 || d.Values["bucket"] != "second" {
			t.Errorf("Bucket B = %+v, want off, keeping 2, with its bucket", d)
		}
	})

	t.Run("a destination with location settings and no rows", func(t *testing.T) {
		t.Parallel()
		found := vaulter(sdk.BackupDestinationInfo{Name: "Probe folder", LocationSettings: map[string]sdk.Setting{
			"bucket": {Label: "Bucket", Required: new(true)}}})
		got := Destinations(Local{Dir: t.TempDir()}, []plugins.Found{found}, nil, nil, ready, call)
		if len(got) != 1 {
			t.Errorf("Destinations = %+v, want the local folder only", got)
		}
	})

	t.Run("a required location setting that is unset", func(t *testing.T) {
		t.Parallel()
		found := vaulter(sdk.BackupDestinationInfo{Name: "Probe folder", LocationSettings: map[string]sdk.Setting{
			"bucket": {Label: "Bucket", Required: new(true)}}})
		got := Destinations(Local{Dir: t.TempDir()}, []plugins.Found{found},
			[]Location{{ID: "id-a", Destination: "vault.folder", Name: name("Off-site")}}, nil, ready, call)
		if len(got) != 2 {
			t.Fatalf("Destinations = %+v, want the local folder and the location", got)
		}
		want := "a setting this location requires is not set: set it on the Backups screen"
		if state, why := got[1].State(); state != "needs_setup" || why == nil || why.Error() != want {
			t.Errorf("the location's state = %q (%v), want needs_setup with %q", state, why, want)
		}
	})

	t.Run("a location without a name keeps its destination's", func(t *testing.T) {
		t.Parallel()
		found := vaulter(sdk.BackupDestinationInfo{Name: "Probe folder", LocationSettings: map[string]sdk.Setting{
			"bucket": {Label: "Bucket"}}})
		got := Destinations(Local{Dir: t.TempDir()}, []plugins.Found{found},
			[]Location{{ID: "id-a", Destination: "vault.folder"}}, nil, ready, call)
		if len(got) != 2 {
			t.Fatalf("Destinations = %+v, want the local folder and the location", got)
		}
		if d := got[1]; d.Name != "Probe folder" {
			t.Errorf("the location's name = %q, want Probe folder", d.Name)
		}
	})
}

func TestEnabledDestinations(t *testing.T) {
	t.Parallel()
	local := &stubDestination{marker: "local"}
	on := &stubDestination{marker: "on"}
	down := &stubDestination{marker: "down"}
	off := &stubDestination{marker: "off"}
	for _, c := range []struct {
		name  string
		entry DestinationEntry
		want  bool
	}{
		{"an on local folder", DestinationEntry{ID: LocalID, Name: LocalName, On: true, Keep: 7, Destination: local}, true},
		{"an on plugin location", DestinationEntry{ID: "vault.folder", Name: "Probe folder", On: true, Keep: 3,
			Destination: on}, true},
		{"an unavailable plugin location", DestinationEntry{ID: "vault.down", Name: "Down folder", On: true, Keep: 2,
			Destination: down}, true},
		{"an off plugin location", DestinationEntry{ID: "vault.off", Name: "Off folder", On: false, Keep: 5,
			Destination: off}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := EnabledDestinations([]DestinationEntry{c.entry})
			if !c.want {
				if len(got) != 0 {
					t.Errorf("%s = %+v, want none", c.name, got)
				}
				return
			}
			if len(got) != 1 {
				t.Fatalf("%s = %+v, want the one location", c.name, got)
			}
			if d := got[0]; d.ID != c.entry.ID || d.Name != c.entry.Name || d.Keep != c.entry.Keep ||
				d.Destination != c.entry.Destination {
				t.Errorf("%s = %+v, want %s, %s, keeping %d, its own destination", c.name, d, c.entry.ID, c.entry.Name, c.entry.Keep)
			}
		})
	}
}
