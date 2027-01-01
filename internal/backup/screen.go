package backup

import (
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/format"
	"github.com/grodt-app/grodt/internal/jobs"
)

// ScreenLocation is a backup location the handler read for the Backups screen: its identity and state, its settings,
// and the files it listed, before the screen formats them.
type ScreenLocation struct {
	ID              string
	Name            string
	DestinationID   string
	DestinationName string
	PluginID        *string
	Removable       bool
	Settings        []api.PluginSetting
	State           string
	StateReason     *string
	On              bool
	Keep            int
	Files           []File // as the destination listed them, unfiltered
	FilesError      error  // why they could not be listed
}

// ScreenResult is one location's newest result of the last run that has any, read from backup_results, with when the
// run was created, or its newest result's time for one a restore kept while its run is gone.
type ScreenResult struct {
	Destination string
	Error       *string
	CreatedAt   time.Time
}

// ScreenInput is what the handler read for the Backups screen of a user: the settings, the locations, and the last
// run's results, and the user's locale and time zone.
type ScreenInput struct {
	Settings              Settings
	Zone                  string // the settings' time zone, which the schedule is described in
	PassphraseSet         bool
	PassphraseConfirmedAt *time.Time
	RestoredUnencrypted   bool
	Job                   *api.Job // the backup job's row, nil when it has none
	Locations             []ScreenLocation
	AddableDestinations   []api.BackupAddable // the destinations a user can add a location of
	Results               []ScreenResult
	Names                 map[string]string // the destinations' names by id, for the results
	LocalDir              string            // the local folder's path, the server's BACKUP_DIR
	Locale                string
	TimeZone              *string // the user's, nil while they have none
	Now                   time.Time
}

// Screen is the Backups screen for in: the settings its form starts from, the schedule, the last backup and the next,
// the backups summed by kind and every backup any location holds, merged by name, the locations, formatted in in's
// locale and time zone (UTC while they have none). It is busy while a run is due or running, so that the client asks
// again soon.
func Screen(in ScreenInput) api.BackupsScreen {
	loc := time.UTC
	if in.TimeZone != nil {
		if l, err := time.LoadLocation(*in.TimeZone); err == nil {
			loc = l
		}
	}
	f := format.For(in.Locale)
	settings := in.Settings
	out := api.BackupsScreen{Settings: api.BackupSettings{Enabled: settings.Enabled, Frequency: "daily",
		Time: fmt.Sprintf("%02d:%02d", settings.Hour, settings.Minute), TimeZone: in.Zone, PassphraseSet: in.PassphraseSet,
		RestoredUnencrypted: in.RestoredUnencrypted},
		Kinds: []api.BackupKindSummary{}, Backups: []api.BackupItem{}, Locations: []api.BackupLocation{},
		AddableDestinations: in.AddableDestinations}
	if in.PassphraseConfirmedAt != nil {
		out.Settings.PassphraseConfirmedAt = new(f.Date(in.PassphraseConfirmedAt.In(loc).Format(time.DateOnly)))
	}
	if out.AddableDestinations == nil {
		out.AddableDestinations = []api.BackupAddable{}
	}
	if settings.Weekly {
		out.Settings.Frequency, out.Settings.Weekday = "weekly", new(settings.Weekday)
	}
	out.Schedule = "Off: backups run only when started with Run now."
	if settings.Enabled {
		out.Schedule = settings.Describe(in.Zone) + "."
		if in.Job != nil && in.Job.NextRunAt != nil {
			out.Schedule += " Next backup " + f.DateTime(*in.Job.NextRunAt, loc) + "."
		}
	}
	if in.Job != nil && in.Job.Active != nil {
		a := in.Job.Active
		out.Busy = a.State == jobs.StateRunning || !a.RunAt.After(in.Now)
	}
	for _, d := range in.Locations {
		out.Locations = append(out.Locations, screenLocation(d, in.LocalDir))
	}
	merged := mergeBackups(in.Locations)
	out.Backups = screenBackups(merged, f, loc, in.Now)
	out.Kinds = screenKinds(merged, f, loc, in.Now)
	out.Last = screenLast(in, f, loc)
	out.Next = screenNext(in, f, loc)
	return out
}

// screenLocation formats a location: its identity and state, its settings, and why its files could not be listed. The
// local folder carries localDir, the server's BACKUP_DIR, as its path.
func screenLocation(d ScreenLocation, localDir string) api.BackupLocation {
	row := api.BackupLocation{ID: d.ID, Name: d.Name, DestinationID: d.DestinationID, DestinationName: d.DestinationName,
		PluginID: d.PluginID, Removable: d.Removable, Settings: d.Settings, State: d.State, StateReason: d.StateReason,
		On: d.On, Keep: d.Keep}
	if row.Settings == nil {
		row.Settings = []api.PluginSetting{}
	}
	if d.ID == LocalID && localDir != "" {
		row.Folder = new(localDir)
	}
	if d.FilesError != nil {
		row.FilesError = new(d.FilesError.Error())
	}
	return row
}

// nameTime is the UTC time a Grodt backup's name says: grodt-backup-20060102T150405Z... is that time.
func nameTime(name string) time.Time {
	const layout = "20060102T150405Z"
	s := strings.TrimPrefix(name, "grodt-backup-")
	if len(s) < len(layout) {
		return time.Time{}
	}
	t, _ := time.Parse(layout, s[:len(layout)])
	return t
}

// mergedBackup is a Grodt backup file merged across the locations that hold it, before the screen formats it.
type mergedBackup struct {
	Name      string
	Size      int64
	Time      time.Time
	Kind      string
	Version   *string
	Sealed    bool
	Locations []string // the ids of the locations that hold it, in the screen's order
}

// mergeBackups merges the Grodt backup files of the locations into one per name, newest first: a name's first listing
// says its size, and every location that lists it is added, in the locations' order. A location whose listing failed is
// left out.
func mergeBackups(locations []ScreenLocation) []mergedBackup {
	byName := map[string]*mergedBackup{}
	var merged []*mergedBackup
	for _, d := range locations {
		if d.FilesError != nil {
			continue
		}
		for _, file := range d.Files {
			if !IsName(file.Name) {
				continue
			}
			b, ok := byName[file.Name]
			if !ok {
				b = &mergedBackup{Name: file.Name, Size: file.Size, Time: nameTime(file.Name), Kind: Kind(file.Name),
					Version: NameVersion(file.Name), Sealed: strings.HasSuffix(file.Name, SealedSuffix)}
				byName[file.Name] = b
				merged = append(merged, b)
			}
			if !slices.Contains(b.Locations, d.ID) {
				b.Locations = append(b.Locations, d.ID)
			}
		}
	}
	out := make([]mergedBackup, len(merged))
	for i, b := range merged {
		out[i] = *b
	}
	slices.SortFunc(out, func(a, b mergedBackup) int { // newest first
		if c := b.Time.Compare(a.Time); c != 0 {
			return c
		}
		return strings.Compare(b.Name, a.Name)
	})
	return out
}

// screenBackups formats the merged backups as the screen lists them, newest first.
func screenBackups(merged []mergedBackup, f format.Formatter, loc *time.Location, now time.Time) []api.BackupItem {
	out := make([]api.BackupItem, len(merged))
	for i, b := range merged {
		out[i] = api.BackupItem{Name: b.Name, Kind: b.Kind, Version: b.Version,
			Time: f.RelativeDateTime(b.Time, loc, now), Size: f.Bytes(b.Size), Sealed: b.Sealed,
			Locations: b.Locations}
	}
	return out
}

// screenKinds sums the merged backups by kind, automatic first, each only when it has backups.
func screenKinds(merged []mergedBackup, f format.Formatter, loc *time.Location, now time.Time) []api.BackupKindSummary {
	out := []api.BackupKindSummary{}
	for _, kind := range []string{"automatic", "manual"} {
		var count int
		var size int64
		var newest time.Time
		for _, b := range merged {
			if b.Kind != kind {
				continue
			}
			count++
			size += b.Size
			if b.Time.After(newest) {
				newest = b.Time
			}
		}
		if count == 0 {
			continue
		}
		out = append(out, api.BackupKindSummary{Kind: kind, Count: count, Size: f.Bytes(size),
			Newest: f.RelativeDateTime(newest, loc, now)})
	}
	return out
}

// screenLast is the last run that made or tried a file, from its newest result per location, with how many locations
// took it and each one that did not; nil when no run did.
func screenLast(in ScreenInput, f format.Formatter, loc *time.Location) *api.BackupLast {
	if len(in.Results) == 0 {
		return nil
	}
	last := &api.BackupLast{Time: f.RelativeDateTime(in.Results[0].CreatedAt, loc, in.Now), Failed: []api.BackupFailure{}}
	for _, res := range in.Results {
		if res.Error == nil {
			last.Stored++
			continue
		}
		name := in.Names[res.Destination]
		if name == "" {
			name = res.Destination
		}
		last.Failed = append(last.Failed, api.BackupFailure{Location: res.Destination, Name: name, Text: *res.Error})
	}
	return last
}

// screenNext is the next scheduled backup, relative, and nil when automatic backups are off or none is scheduled.
func screenNext(in ScreenInput, f format.Formatter, loc *time.Location) *string {
	if !in.Settings.Enabled || in.Job == nil || in.Job.NextRunAt == nil {
		return nil
	}
	return new(f.RelativeDateTime(*in.Job.NextRunAt, loc, in.Now))
}
