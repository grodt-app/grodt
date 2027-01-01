package backup

import (
	"context"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	backupq "github.com/grodt-app/grodt/internal/backup/q"
	"github.com/grodt-app/grodt/internal/jobs"
	"github.com/grodt-app/grodt/internal/plugins"
)

// unavailableReason is why a destination that is on is listed as unavailable.
const unavailableReason = "Its plugin is disabled or not installed. Turn this destination off, or enable its plugin on the Plugins page."

// LoadScreen reads the Backups screen for the user userID, in their locale and time zone (UTC while they have none):
// the settings and when their passphrase was confirmed, the locations all with their files and stored settings, the
// locations that are on but unavailable among found, and the last run that has results.
func LoadScreen(ctx context.Context, q Querier, scheduler *jobs.Scheduler, found []plugins.Found,
	all []DestinationEntry, locations []Location, addable []api.BackupAddable,
	userID uuid.UUID, locale string, timeZone *string, now time.Time) (ScreenInput, error) {
	settings, err := LoadSettings(ctx, q)
	if err != nil {
		return ScreenInput{}, err
	}
	zone, err := settings.Zone(ctx, q)
	if err != nil {
		return ScreenInput{}, err
	}
	set, err := PassphraseSet(ctx, q)
	if err != nil {
		return ScreenInput{}, err
	}
	_, confirmedAt, err := LoadConfirmed(ctx, q)
	if err != nil {
		return ScreenInput{}, err
	}
	restored, err := RestoredUnencrypted(ctx, q)
	if err != nil {
		return ScreenInput{}, err
	}
	list, err := scheduler.List(ctx, userID)
	if err != nil {
		return ScreenInput{}, err
	}
	var job *api.Job
	if i := slices.IndexFunc(list, func(j api.Job) bool { return j.ID == "backup" }); i >= 0 {
		job = &list[i]
	}
	names := map[string]string{}
	screenLocations := []ScreenLocation{}
	for _, d := range all {
		names[d.ID] = d.Name
		row := ScreenLocation{ID: d.ID, Name: d.Name, DestinationID: d.DestinationID,
			DestinationName: d.DestinationName, PluginID: d.PluginID, Removable: d.Removable,
			Settings: pluginSettings(d.Declared, d.Values), On: d.On, Keep: d.Keep}
		state, why := d.State()
		row.State = state
		if why != nil {
			row.StateReason = new(why.Error())
		}
		if files, err := d.List(ctx); err != nil {
			row.FilesError = err
		} else {
			row.Files = files
		}
		screenLocations = append(screenLocations, row)
	}
	unavailable, err := unavailableLocations(ctx, found, locations, all)
	if err != nil {
		return ScreenInput{}, err
	}
	screenLocations = append(screenLocations, unavailable...)

	results, err := backupq.New().LastResults(ctx, q)
	if err != nil {
		return ScreenInput{}, err
	}
	runResults := make([]ScreenResult, len(results))
	for i, res := range results {
		runResults[i] = ScreenResult{Destination: res.Destination, Error: res.Error, CreatedAt: res.CreatedAt.Time}
	}
	return ScreenInput{Settings: settings, Zone: zone, PassphraseSet: set, PassphraseConfirmedAt: confirmedAt,
		RestoredUnencrypted: restored, Job: job, Locations: screenLocations, AddableDestinations: addable,
		Results: runResults, Names: names, Locale: locale, TimeZone: timeZone, Now: now}, nil
}

// unavailableLocations are the locations that are on but whose destination's plugin is disabled or not installed
// after the enabled ones and by id: the screen lists them so that a user can turn them off, though the
// backup job ignores them and their Test is 404. all are the enabled destinations, and locations every stored location;
// a location takes its own name, else the name of its destination when its plugin is still in the plugin folder, one of
// found, and otherwise the destination id.
func unavailableLocations(ctx context.Context, found []plugins.Found,
	locations []Location, all []DestinationEntry) ([]ScreenLocation, error) {
	var rows []Location
	for _, l := range locations {
		if l.On && !slices.ContainsFunc(all, func(d DestinationEntry) bool { return d.ID == l.ID }) {
			rows = append(rows, l)
		}
	}
	slices.SortFunc(rows, func(a, b Location) int { return strings.Compare(a.ID, b.ID) })
	out := []ScreenLocation{}
	for _, l := range rows {
		name, destinationName := l.Destination, l.Destination
		var pluginID *string
		if l.Destination == LocalID {
			name, destinationName = LocalName, LocalName
		} else if id, dest, ok := strings.Cut(l.Destination, "."); ok {
			pluginID = &id
			if f, ok := plugins.Lookup(found, id); ok && f.Err == nil && f.Manifest != nil {
				if d, ok := f.Manifest.BackupDestinations[dest]; ok {
					destinationName = d.Name
					if l.Name == nil {
						name = d.Name
					}
				}
			}
		}
		if l.Name != nil {
			name = *l.Name
		}
		row := ScreenLocation{ID: l.ID, Name: name, DestinationID: l.Destination, DestinationName: destinationName,
			PluginID: pluginID, Removable: Removable(found, l), State: "unavailable", StateReason: new(unavailableReason),
			On: true, Keep: l.Keep}
		out = append(out, row)
	}
	return out, nil
}
