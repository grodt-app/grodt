package backup

import (
	"errors"
	"maps"
	"slices"
	"strings"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/plugins"
	"github.com/grodt-app/grodt/sdk"
)

// DestinationEntry is one backup location the installation has: a place of the local folder or of a plugin's
// destination, with the settings stored for it. Its ID is the location's own id; DestinationID is the kind of
// destination it is a place of, "local" or "<plugin>.<destination>".
type DestinationEntry struct {
	ID, Name        string
	DestinationID   string
	DestinationName string
	PluginID        *string
	On              bool                   // it takes backups
	Keep            int                    // how many backups it keeps
	Removable       bool                   // its destination takes several locations
	Declared        map[string]sdk.Setting // the destination's location settings, nil when it declares none
	Values          map[string]string      // its stored values, secrets included, for calls
	Destination
	// State says whether it can take a backup now: "ready", or "needs_setup", "not_running" or "not_writable" with why.
	State func() (string, error)
}

// Destinations returns the installation's backup locations and their settings: the local folder first, then those of the
// plugins enabled, as their manifests are now, by plugin and destination id. A plugin destination's locations
// are "<plugin>.<destination>" itself without location settings, otherwise one per stored row, by name. locations are
// the stored rows, and settings their settings by location id; state says, for an enabled plugin, whether one of its
// required settings is not set, whether it runs, and the host's reason when it does not; call calls its destination.
func Destinations(local Local, enabled []plugins.Found, locations []Location,
	settings map[string]map[string]LocationSetting,
	state func(plugin string) (needsSetup, running bool, reason *string), call Call) []DestinationEntry {
	localState := func() (string, error) {
		if err := local.Check(); err != nil {
			return "not_writable", err
		}
		return "ready", nil
	}
	localName := LocalName
	localOn, localKeep := false, DefaultKeep
	if row, ok := LocationByID(locations, LocalID); ok {
		if row.Name != nil {
			localName = *row.Name
		}
		localOn, localKeep = row.On, row.Keep
	}
	all := []DestinationEntry{{ID: LocalID, Name: localName, DestinationID: LocalID, DestinationName: LocalName,
		On: localOn, Keep: localKeep, Destination: local, State: localState}}
	for _, f := range enabled { // only installation plugins declare destinations
		plugin := f.Folder
		pluginState := func() (string, error) {
			needsSetup, running, reason := state(plugin)
			return State(needsSetup, running, reason)
		}
		for _, id := range slices.Sorted(maps.Keys(f.Manifest.BackupDestinations)) {
			dest := f.Manifest.BackupDestinations[id]
			destinationID := plugin + "." + id
			declared := dest.LocationSettings
			if len(declared) == 0 {
				declared = nil
			}
			var rows []Location
			if declared == nil {
				row, ok := LocationByID(locations, destinationID)
				if !ok {
					row = Location{ID: destinationID, Destination: destinationID, Keep: DefaultKeep}
				}
				rows = []Location{row}
			} else {
				for _, row := range locations {
					if row.Destination == destinationID {
						rows = append(rows, row)
					}
				}
				slices.SortFunc(rows, func(a, b Location) int {
					if nameA, nameB := locationDisplayName(a, dest.Name), locationDisplayName(b, dest.Name); nameA != nameB {
						return strings.Compare(nameA, nameB)
					}
					return strings.Compare(a.ID, b.ID)
				})
			}
			for _, row := range rows {
				values := map[string]string(nil)
				if len(declared) > 0 {
					values = map[string]string{}
					for key, setting := range settings[row.ID] {
						values[key] = setting.Value
					}
				}
				entryState := locationState(pluginState, declared, values)
				name := locationDisplayName(row, dest.Name)
				pluginID := plugin
				all = append(all, DestinationEntry{ID: row.ID, Name: name, DestinationID: destinationID,
					DestinationName: dest.Name, PluginID: &pluginID, On: row.On, Keep: row.Keep,
					Removable: len(declared) > 0, Declared: declared, Values: values,
					Destination: PluginDestination{Plugin: plugin, ID: id, Name: dest.Name, Location: values,
						State: entryState, Call: call}, State: entryState})
			}
		}
	}
	return all
}

// LocationByID returns the stored location id, and whether there is one.
func LocationByID(locations []Location, id string) (Location, bool) {
	for _, l := range locations {
		if l.ID == id {
			return l, true
		}
	}
	return Location{}, false
}

// Removable says whether the stored location l, whose destination's plugin may be disabled or not installed, is one an
// user added, which is what makes it removable: a found manifest that declares its destination says whether that
// destination takes several locations; with none, a location whose id is its own, not its destination's, is one an
// user added. found are the plugins found, enabled or not, as the screen lists an unavailable location.
func Removable(found []plugins.Found, l Location) bool {
	pluginID, destinationID, ok := strings.Cut(l.Destination, ".")
	if ok {
		if f, ok := plugins.Lookup(found, pluginID); ok && f.Err == nil && f.Manifest != nil {
			if d, ok := f.Manifest.BackupDestinations[destinationID]; ok {
				return len(d.LocationSettings) > 0
			}
		}
	}
	return l.ID != l.Destination
}

// locationDisplayName is the name a location row is shown by: its own, else its destination's.
func locationDisplayName(l Location, destinationName string) string {
	if l.Name != nil && *l.Name != "" {
		return *l.Name
	}
	return destinationName
}

// locationState is the state of a location: the plugin's as it is today, then, when a setting the destination declares
// required has no value, needs_setup with why.
func locationState(pluginState func() (string, error), declared map[string]sdk.Setting, values map[string]string) func() (string, error) {
	if len(declared) == 0 {
		return pluginState
	}
	return func() (string, error) {
		if state, why := pluginState(); state != "ready" {
			return state, why
		}
		for _, key := range slices.Sorted(maps.Keys(declared)) {
			if requiredSetting(declared[key]) && values[key] == "" {
				return "needs_setup", errors.New("a setting this location requires is not set: set it on the Backups screen")
			}
		}
		return "ready", nil
	}
}

// requiredSetting says whether the manifest setting s is one a location must have.
func requiredSetting(s sdk.Setting) bool { return s.Required != nil && *s.Required }

// pluginSettings returns the declared location settings as a user sees them, with the stored values by key: a secret's
// value is never sent, and a setting without a value has Set false.
func pluginSettings(declared map[string]sdk.Setting, values map[string]string) []api.PluginSetting {
	out := []api.PluginSetting{}
	for _, key := range slices.Sorted(maps.Keys(declared)) {
		setting := declared[key]
		value, set := values[key]
		item := api.PluginSetting{Key: key, Label: setting.Label, Secret: plugins.IsSecret(setting),
			Required: requiredSetting(setting), Set: set}
		if set && !item.Secret {
			item.Value = &value
		}
		out = append(out, item)
	}
	return out
}

// AddableDestinations are the destinations a user can add a location of: each destination of an enabled
// plugin that declares location settings, with them unset, by plugin and destination id.
func AddableDestinations(enabled []plugins.Found) []api.BackupAddable {
	out := []api.BackupAddable{}
	for _, f := range enabled {
		if f.Err != nil || f.Manifest == nil {
			continue
		}
		for _, id := range slices.Sorted(maps.Keys(f.Manifest.BackupDestinations)) {
			dest := f.Manifest.BackupDestinations[id]
			if len(dest.LocationSettings) == 0 {
				continue
			}
			out = append(out, api.BackupAddable{ID: f.Folder + "." + id, Name: dest.Name, PluginID: f.Folder,
				Settings: pluginSettings(dest.LocationSettings, nil)})
		}
	}
	return out
}

// EnabledDestinations are the locations of all that are on, each with its keep count, for the backup job.
func EnabledDestinations(all []DestinationEntry) []EnabledDestination {
	enabled := []EnabledDestination{}
	for _, d := range all {
		if d.On {
			enabled = append(enabled, EnabledDestination{ID: d.ID, Name: d.Name, Keep: d.Keep, Destination: d.Destination})
		}
	}
	return enabled
}
