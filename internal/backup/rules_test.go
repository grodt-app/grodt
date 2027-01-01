package backup

import (
	"errors"
	"maps"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/sdk"
)

func TestCheckSettings(t *testing.T) {
	t.Parallel()
	daily := func() api.BackupSettingsUpdate {
		return api.BackupSettingsUpdate{Enabled: true, Frequency: "daily", Time: "04:00", TimeZone: "Europe/Budapest",
			Locations: map[string]api.BackupDestinationUpdate{"local": {On: true, Keep: 7}}}
	}
	keep := func(n int) map[string]api.BackupDestinationUpdate {
		return map[string]api.BackupDestinationUpdate{"local": {On: true, Keep: n}}
	}
	known := []string{LocalID, "vault.folder"}
	stored := []Location{{ID: LocalID, On: true, Keep: 7}, {ID: "gone.folder", On: true, Keep: 7}}
	for _, c := range []struct {
		name string
		edit func(*api.BackupSettingsUpdate)
		want map[string]string
	}{
		{"the accepted settings", func(*api.BackupSettingsUpdate) {}, nil},
		{"weekly on Sunday at 23:59 keeping 365", func(s *api.BackupSettingsUpdate) {
			s.Frequency, s.Weekday, s.Time, s.TimeZone = "weekly", new(7), "23:59", "UTC"
			s.Locations = keep(365)
		}, nil},
		{"a weekday with daily", func(s *api.BackupSettingsUpdate) { s.Weekday = new(1) },
			map[string]string{"weekday": "A daily backup has no weekday: leave it out."}},
		{"weekly without a weekday", func(s *api.BackupSettingsUpdate) { s.Frequency = "weekly" },
			map[string]string{"weekday": "Choose a weekday from 1 (Monday) to 7 (Sunday)."}},
		{"weekday 0", func(s *api.BackupSettingsUpdate) { s.Frequency, s.Weekday = "weekly", new(0) },
			map[string]string{"weekday": "Choose a weekday from 1 (Monday) to 7 (Sunday)."}},
		{"weekday 8", func(s *api.BackupSettingsUpdate) { s.Frequency, s.Weekday = "weekly", new(8) },
			map[string]string{"weekday": "Choose a weekday from 1 (Monday) to 7 (Sunday)."}},
		{"monthly", func(s *api.BackupSettingsUpdate) { s.Frequency = "monthly" },
			map[string]string{"frequency": `Choose "daily" or "weekly".`}},
		{"no frequency", func(s *api.BackupSettingsUpdate) { s.Frequency = "" },
			map[string]string{"frequency": `Choose "daily" or "weekly".`}},
		{"24:00", func(s *api.BackupSettingsUpdate) { s.Time = "24:00" },
			map[string]string{"time": "Use a time of day as HH:MM, from 00:00 to 23:59."}},
		{"4:00", func(s *api.BackupSettingsUpdate) { s.Time = "4:00" },
			map[string]string{"time": "Use a time of day as HH:MM, from 00:00 to 23:59."}},
		{"03:60", func(s *api.BackupSettingsUpdate) { s.Time = "03:60" },
			map[string]string{"time": "Use a time of day as HH:MM, from 00:00 to 23:59."}},
		{"noon", func(s *api.BackupSettingsUpdate) { s.Time = "noon" },
			map[string]string{"time": "Use a time of day as HH:MM, from 00:00 to 23:59."}},
		{"an unknown time zone", func(s *api.BackupSettingsUpdate) { s.TimeZone = "Mars/Olympus_Mons" },
			map[string]string{"timeZone": "Use an IANA time zone name, such as Europe/Budapest."}},
		{"no time zone", func(s *api.BackupSettingsUpdate) { s.TimeZone = "" },
			map[string]string{"timeZone": "Use an IANA time zone name, such as Europe/Budapest."}},
		{"keep 0", func(s *api.BackupSettingsUpdate) { s.Locations = keep(0) },
			map[string]string{"locations.local.keep": "Keep from 1 to 365 backups."}},
		{"keep 366", func(s *api.BackupSettingsUpdate) { s.Locations = keep(366) },
			map[string]string{"locations.local.keep": "Keep from 1 to 365 backups."}},
		{"an unknown destination", func(s *api.BackupSettingsUpdate) {
			s.Locations = map[string]api.BackupDestinationUpdate{"s3.s3": {On: false, Keep: 7}}
		}, map[string]string{"locations.s3.s3": "There is no such backup destination."}},
		{"a disabled plugin's destination on", func(s *api.BackupSettingsUpdate) {
			s.Locations = map[string]api.BackupDestinationUpdate{"gone.folder": {On: true, Keep: 7}}
		}, map[string]string{"locations.gone.folder.on": "Its plugin is disabled or not installed: enable it on the Plugins page first."}},
		{"a destination off this server on without a passphrase", func(s *api.BackupSettingsUpdate) {
			s.Locations = map[string]api.BackupDestinationUpdate{"vault.folder": {On: true, Keep: 7}}
		}, map[string]string{"locations.vault.folder.on": PassphraseFirst}},
		{"a destination off this server off without a passphrase", func(s *api.BackupSettingsUpdate) {
			s.Locations = map[string]api.BackupDestinationUpdate{"vault.folder": {On: false, Keep: 7}}
		}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			req := daily()
			c.edit(&req)
			got := CheckSettings(req, known, stored, false)
			if !maps.Equal(got, c.want) {
				t.Errorf("CheckSettings(%+v) = %v, want %v", req, got, c.want)
			}
		})
	}

	// With a passphrase set, a destination off this server can be on.
	req := daily()
	req.Locations = map[string]api.BackupDestinationUpdate{"vault.folder": {On: true, Keep: 7}}
	if got := CheckSettings(req, known, stored, true); len(got) > 0 {
		t.Errorf("CheckSettings with a passphrase set = %v, want no field refused", got)
	}

	// The settings saved are the request's, parsed: the weekday only when weekly, and the time from its text.
	for _, c := range []struct {
		name string
		req  api.BackupSettingsUpdate
		want Settings
	}{
		{"weekly", api.BackupSettingsUpdate{Enabled: true, Frequency: "weekly", Weekday: new(3), Time: "02:15",
			TimeZone: "Europe/Budapest"}, Settings{Enabled: true, Weekly: true, Weekday: 3, Hour: 2, Minute: 15,
			TimeZone: "Europe/Budapest"}},
		{"daily ignores a weekday", api.BackupSettingsUpdate{Enabled: true, Frequency: "daily", Weekday: new(3),
			Time: "23:59", TimeZone: "UTC"}, Settings{Enabled: true, Hour: 23, Minute: 59, TimeZone: "UTC"}},
	} {
		t.Run("saved "+c.name, func(t *testing.T) {
			t.Parallel()
			if got := SettingsFrom(c.req); got != c.want {
				t.Errorf("SettingsFrom(%+v) = %+v, want %+v", c.req, got, c.want)
			}
		})
	}
}

func TestLocationName(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		in   string
		want *string
	}{
		{"a name", "Off-site", new("Off-site")},
		{"a name with spaces", "  Off-site ", new("Off-site")},
		{"an empty name", "", nil},
		{"only spaces", "   ", nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := LocationName(c.in)
			if c.want == nil {
				if got != nil {
					t.Errorf("LocationName(%q) = %q, want nil", c.in, *got)
				}
				return
			}
			if got == nil || *got != *c.want {
				t.Errorf("LocationName(%q) = %v, want %q", c.in, got, *c.want)
			}
		})
	}
}

func TestCheckNewLocation(t *testing.T) {
	t.Parallel()
	addable := []api.BackupAddable{{ID: "vault.folder", Name: "Probe folder", PluginID: "vault",
		Settings: []api.PluginSetting{{Key: "bucket", Label: "Bucket", Required: true},
			{Key: "secretKey", Label: "Secret key", Secret: true, Required: true},
			{Key: "region", Label: "Region"}}}}
	locations := []Location{{ID: "id-a", Destination: "vault.folder", Name: new("Main")},
		{ID: "id-b", Destination: "other.folder", Name: new("Backup")},
		{ID: "id-c", Destination: "vault.folder"}, {ID: LocalID, Destination: LocalID}}
	names := map[string]string{"vault.folder": "Probe folder", "other.folder": "Other folder", LocalID: LocalName}
	create := func() api.BackupLocationCreate {
		return api.BackupLocationCreate{Destination: "vault.folder", Name: "Off-site", Keep: 7,
			Settings: map[string]string{"bucket": "probe", "secretKey": "hunter2"}}
	}
	for _, c := range []struct {
		name string
		edit func(*api.BackupLocationCreate)
		want map[string]string
	}{
		{"the accepted location", func(*api.BackupLocationCreate) {}, nil},
		{"an unnamed location", func(l *api.BackupLocationCreate) { l.Name = "" }, nil},
		{"a destination that takes one location", func(l *api.BackupLocationCreate) { l.Destination = "vault.single" },
			map[string]string{"destination": "Choose a destination that takes several locations."}},
		{"a name another location has", func(l *api.BackupLocationCreate) { l.Name = " main " },
			map[string]string{"name": "Another location has this name."}},
		{"a name another destination's location has", func(l *api.BackupLocationCreate) { l.Name = "backup" },
			map[string]string{"name": "Another location has this name."}},
		{"the name a location without one takes from its destination", func(l *api.BackupLocationCreate) {
			l.Name = "probe folder"
		}, map[string]string{"name": "Another location has this name."}},
		{"the local folder's name", func(l *api.BackupLocationCreate) { l.Name = "local folder" },
			map[string]string{"name": "Another location has this name."}},
		{"a long name", func(l *api.BackupLocationCreate) { l.Name = strings.Repeat("x", 201) },
			map[string]string{"name": "must be at most 200 characters, not 201"}},
		{"keep 0", func(l *api.BackupLocationCreate) { l.Keep = 0 },
			map[string]string{"keep": "Keep from 1 to 365 backups."}},
		{"keep 366", func(l *api.BackupLocationCreate) { l.Keep = 366 },
			map[string]string{"keep": "Keep from 1 to 365 backups."}},
		{"a required setting missing", func(l *api.BackupLocationCreate) { delete(l.Settings, "bucket") },
			map[string]string{"settings.bucket": "Enter this setting."}},
		{"a required setting empty", func(l *api.BackupLocationCreate) { l.Settings["secretKey"] = " " },
			map[string]string{"settings.secretKey": "Enter this setting."}},
		{"a setting the destination does not have", func(l *api.BackupLocationCreate) { l.Settings["nope"] = "x" },
			map[string]string{"settings.nope": "Not a setting of this destination."}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			req := create()
			c.edit(&req)
			got := CheckNewLocation(req, addable, locations, names)
			if !maps.Equal(got, c.want) {
				t.Errorf("CheckNewLocation(%+v) = %v, want %v", req, got, c.want)
			}
		})
	}
}

func TestCheckLocationChange(t *testing.T) {
	t.Parallel()
	declared := map[string]sdk.Setting{"bucket": {Label: "Bucket", Required: new(true)},
		"secretKey": {Label: "Secret key", Secret: new(true), Required: new(true)}, "region": {Label: "Region"}}
	loc := Location{ID: "id-a", Destination: "vault.folder", Name: new("Off-site")}
	locations := []Location{loc, {ID: "id-b", Destination: "vault.folder", Name: new("Main")},
		{ID: "id-c", Destination: "other.folder", Name: new("Backup")}, {ID: "id-d", Destination: "vault.folder"}}
	names := map[string]string{"vault.folder": "Probe folder", "other.folder": "Other folder", LocalID: LocalName}
	local := Location{ID: LocalID, Destination: LocalID, Name: nil}
	for _, c := range []struct {
		name          string
		loc           Location
		removable     bool
		passphraseSet bool
		edit          func(*api.BackupLocationChange)
		want          map[string]string
	}{
		{"no change", loc, true, false, func(*api.BackupLocationChange) {}, nil},
		{"its own name", loc, true, false, func(c *api.BackupLocationChange) { c.Name = new("off-site") }, nil},
		{"another location's name", loc, true, false, func(c *api.BackupLocationChange) { c.Name = new(" main ") },
			map[string]string{"name": "Another location has this name."}},
		{"another destination's location's name", loc, true, false, func(c *api.BackupLocationChange) { c.Name = new("backup") },
			map[string]string{"name": "Another location has this name."}},
		{"the name a location without one takes from its destination", loc, true, false,
			func(c *api.BackupLocationChange) { c.Name = new("probe folder") },
			map[string]string{"name": "Another location has this name."}},
		{"a long name", loc, true, false, func(c *api.BackupLocationChange) { c.Name = new(strings.Repeat("x", 201)) },
			map[string]string{"name": "must be at most 200 characters, not 201"}},
		{"the name of a location that keeps its destination's", loc, false, false,
			func(c *api.BackupLocationChange) { c.Name = new("Off-site") },
			map[string]string{"name": "This location keeps its destination's name."}},
		{"keep 0", loc, true, false, func(c *api.BackupLocationChange) { c.Keep = new(0) },
			map[string]string{"keep": "Keep from 1 to 365 backups."}},
		{"keep 366", loc, true, false, func(c *api.BackupLocationChange) { c.Keep = new(366) },
			map[string]string{"keep": "Keep from 1 to 365 backups."}},
		{"turning on without a passphrase", loc, true, false, func(c *api.BackupLocationChange) { c.On = new(true) },
			map[string]string{"on": PassphraseFirst}},
		{"turning on with a passphrase", loc, true, true, func(c *api.BackupLocationChange) { c.On = new(true) }, nil},
		{"turning the local folder on without a passphrase", local, false, false,
			func(c *api.BackupLocationChange) { c.On = new(true) }, nil},
		{"turning off without a passphrase", loc, true, false, func(c *api.BackupLocationChange) { c.On = new(false) }, nil},
		{"settings of a location that keeps its destination's", loc, false, false,
			func(c *api.BackupLocationChange) { c.Settings = map[string]string{"bucket": "probe"} },
			map[string]string{"settings": "This location uses its plugin's settings."}},
		{"a setting the destination does not have", loc, true, false,
			func(c *api.BackupLocationChange) { c.Settings = map[string]string{"nope": "x"} },
			map[string]string{"settings.nope": "Not a setting of this destination."}},
		{"the accepted change", loc, true, true, func(c *api.BackupLocationChange) {
			c.Name, c.On, c.Keep = new("Off-site"), new(true), new(3)
			c.Settings = map[string]string{"bucket": "probe", "secretKey": "hunter2"}
		}, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			req := api.BackupLocationChange{}
			c.edit(&req)
			got := CheckLocationChange(req, c.loc, c.removable, declared, locations, names, c.passphraseSet)
			if !maps.Equal(got, c.want) {
				t.Errorf("CheckLocationChange(%+v) = %v, want %v", req, got, c.want)
			}
		})
	}
}

// The rule of a location whose destination's plugin is disabled or not installed: it can be turned off, keep 1 to 365
// backups, and be sent its own name as the screen lists it, but anything that needs the plugin is refused.
func TestCheckUnavailableLocationChange(t *testing.T) {
	t.Parallel()
	named := Location{ID: "id-a", Destination: "vault.folder", Name: new("Off-site")}
	unnamed := Location{ID: "id-b", Destination: "vault.folder"}
	names := map[string]string{"vault.folder": "Probe folder", LocalID: LocalName}
	for _, c := range []struct {
		name        string
		loc         Location
		edit        func(*api.BackupLocationChange)
		needsPlugin bool
		want        map[string]string
	}{
		{"no change", named, func(*api.BackupLocationChange) {}, false, nil},
		{"its listed name", named, func(c *api.BackupLocationChange) { c.Name = new("Off-site") }, false, nil},
		{"its listed name, with spaces", named, func(c *api.BackupLocationChange) { c.Name = new(" Off-site ") },
			false, nil},
		{"the destination's name a location without one is listed by", unnamed,
			func(c *api.BackupLocationChange) { c.Name = new("Probe folder") }, false, nil},
		{"a name it does not have", named, func(c *api.BackupLocationChange) { c.Name = new("Main") }, true, nil},
		{"turning it off", named, func(c *api.BackupLocationChange) { c.On = new(false) }, false, nil},
		{"turning it on", named, func(c *api.BackupLocationChange) { c.On = new(true) }, true, nil},
		{"its settings", named, func(c *api.BackupLocationChange) { c.Settings = map[string]string{"bucket": "probe"} },
			true, nil},
		{"empty settings", named, func(c *api.BackupLocationChange) { c.Settings = map[string]string{} }, true, nil},
		{"keep 0", named, func(c *api.BackupLocationChange) { c.Keep = new(0) }, false,
			map[string]string{"keep": keepMessage}},
		{"keep 1", named, func(c *api.BackupLocationChange) { c.Keep = new(1) }, false, nil},
		{"keep 365", named, func(c *api.BackupLocationChange) { c.Keep = new(365) }, false, nil},
		{"keep 366", named, func(c *api.BackupLocationChange) { c.Keep = new(366) }, false,
			map[string]string{"keep": keepMessage}},
		{"the screen's body", named, func(c *api.BackupLocationChange) {
			c.Name, c.On, c.Keep = new("Off-site"), new(false), new(3)
		}, false, nil},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			req := api.BackupLocationChange{}
			c.edit(&req)
			needsPlugin, got := CheckUnavailableLocationChange(req, c.loc, names)
			if needsPlugin != c.needsPlugin || !maps.Equal(got, c.want) {
				t.Errorf("CheckUnavailableLocationChange(%+v) = %v, %v, want %v, %v", req, needsPlugin, got,
					c.needsPlugin, c.want)
			}
		})
	}
}

func TestDownloadable(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name                  string
		backup                string
		passphraseSet, sealed bool
		want                  error
	}{
		{"a plain backup before a passphrase is set", "grodt-backup-20261127T210000Z.db.gz", false, false, nil},
		{"a plain backup after a passphrase is set", "grodt-backup-20261127T210000Z.db.gz", true, false, ErrNotSealed},
		{"a sealed backup after a passphrase is set", "grodt-backup-20261127T210000Z.db.gz.age", true, true, nil},
		{"a file that is not a backup's", "notes.txt", false, false, ErrNoBackup},
		{"a file that is not a backup's, sealed", "notes.txt.age", true, true, ErrNoBackup},
		{"no name", "", false, false, ErrNoBackup},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			err := Downloadable(c.backup, c.passphraseSet, c.sealed)
			if !errors.Is(err, c.want) {
				t.Errorf("Downloadable(%q, %v, %v) = %v, want %v", c.backup, c.passphraseSet, c.sealed, err, c.want)
			}
		})
	}
}
