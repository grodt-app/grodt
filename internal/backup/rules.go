package backup

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/auth"
	"github.com/grodt-app/grodt/sdk"
)

// clockPattern is a time of day as HH:MM, from 00:00 to 23:59.
var clockPattern = regexp.MustCompile(`^([01][0-9]|2[0-3]):([0-5][0-9])$`)

// PassphraseFirst is why a destination off this server cannot be on without a passphrase.
const PassphraseFirst = "Set a passphrase first: a backup holds password hashes and plugins' secrets, and leaves this server."

// keepMessage is what a keep count outside 1 to 365 is refused with.
const keepMessage = "Keep from 1 to 365 backups."

// validKeep says whether keep, a location's keep count, is one 1 to 365.
func validKeep(keep int) bool { return keep >= 1 && keep <= 365 }

// UnavailableLocation is why a change of a location whose destination's plugin is disabled or not installed is
// refused: turning it on, renaming it or setting its settings needs that plugin.
const UnavailableLocation = "This location's plugin is not available."

// CheckSettings returns the message for each field of an update of the backup settings that breaks a rule, keyed as the
// request's fields are: empty when they are all valid. known are the ids of the locations the installation has, stored
// are the locations it has as they are saved, and passphraseSet says whether backups are sealed with a passphrase.
func CheckSettings(req api.BackupSettingsUpdate, known []string, stored []Location, passphraseSet bool) map[string]string {
	fields := map[string]string{}
	weekly := req.Frequency == "weekly"
	switch {
	case req.Frequency != "daily" && !weekly:
		fields["frequency"] = `Choose "daily" or "weekly".`
	case weekly && (req.Weekday == nil || *req.Weekday < 1 || *req.Weekday > 7):
		fields["weekday"] = "Choose a weekday from 1 (Monday) to 7 (Sunday)."
	case !weekly && req.Weekday != nil:
		fields["weekday"] = "A daily backup has no weekday: leave it out."
	}
	if !clockPattern.MatchString(req.Time) {
		fields["time"] = "Use a time of day as HH:MM, from 00:00 to 23:59."
	}
	if !auth.ValidTimeZone(req.TimeZone) {
		fields["timeZone"] = "Use an IANA time zone name, such as Europe/Budapest."
	}
	for id, d := range req.Locations {
		key := "locations." + id
		isStored := slices.ContainsFunc(stored, func(l Location) bool { return l.ID == id })
		isKnown := slices.Contains(known, id)
		switch {
		case !isKnown && !isStored:
			fields[key] = "There is no such backup destination."
		case !validKeep(d.Keep):
			fields[key+".keep"] = keepMessage
		case !isKnown && d.On:
			fields[key+".on"] = "Its plugin is disabled or not installed: enable it on the Plugins page first."
		case d.On && id != LocalID && !passphraseSet:
			fields[key+".on"] = PassphraseFirst
		}
	}
	return fields
}

// labelMessage is what is wrong with name as a label, as the SDK's manifest rules say it, or "" when it is valid: it
// has at most sdk.MaxLabel characters. The core cannot import sdk/internal/rules, which holds that message.
func labelMessage(name string) string {
	if n := utf8.RuneCountInString(name); n > sdk.MaxLabel {
		return fmt.Sprintf("must be at most %d characters, not %d", sdk.MaxLabel, n)
	}
	return ""
}

// LocationName returns name trimmed, as a location's own name: nil when it is empty, so that the location keeps its
// destination's name.
func LocationName(name string) *string {
	name = strings.TrimSpace(name)
	if name == "" {
		return nil
	}
	return &name
}

// ListedName is the name the screen lists a location by: its own, else its destination's, and LocalName for the local
// folder; the destination id when no found plugin declares the destination. destinationNames are the destinations'
// names by id.
func ListedName(l Location, destinationNames map[string]string) string {
	if l.Name != nil && *l.Name != "" {
		return *l.Name
	}
	if l.Destination == LocalID {
		return LocalName
	}
	if name := destinationNames[l.Destination]; name != "" {
		return name
	}
	return l.Destination
}

// locationNameTaken says whether a listed location has name, ignoring case, across every destination: the location
// exceptID is left out.
func locationNameTaken(name, exceptID string, locations []Location, destinationNames map[string]string) bool {
	for _, l := range locations {
		if l.ID == exceptID {
			continue
		}
		if strings.EqualFold(ListedName(l, destinationNames), name) {
			return true
		}
	}
	return false
}

// CheckNewLocation returns the message for each field of a new backup location that breaks a rule, keyed as the
// request's fields are: empty when they are all valid. addable are the destinations a user may add a location of,
// locations the ones that are stored, and destinationNames the names of the destinations by id.
func CheckNewLocation(req api.BackupLocationCreate, addable []api.BackupAddable, locations []Location,
	destinationNames map[string]string) map[string]string {
	fields := map[string]string{}
	var destination *api.BackupAddable
	for i := range addable {
		if addable[i].ID == req.Destination {
			destination = &addable[i]
			break
		}
	}
	if destination == nil {
		fields["destination"] = "Choose a destination that takes several locations."
	}
	name := strings.TrimSpace(req.Name)
	if message := labelMessage(name); message != "" {
		fields["name"] = message
	} else if name != "" && locationNameTaken(name, "", locations, destinationNames) {
		fields["name"] = "Another location has this name."
	}
	if !validKeep(req.Keep) {
		fields["keep"] = keepMessage
	}
	if destination != nil {
		for key, value := range req.Settings {
			setting, ok := declaredSetting(destination.Settings, key)
			switch {
			case !ok:
				fields["settings."+key] = "Not a setting of this destination."
			case setting.Required && strings.TrimSpace(value) == "":
				fields["settings."+key] = "Enter this setting."
			}
		}
		for _, setting := range destination.Settings {
			if setting.Required && strings.TrimSpace(req.Settings[setting.Key]) == "" {
				fields["settings."+setting.Key] = "Enter this setting."
			}
		}
	}
	return fields
}

// CheckLocationChange returns the message for each field of a change of the location that breaks a rule, keyed as the
// request's fields are: empty when they are all valid. removable says whether its destination takes several locations,
// declared are its destination's location settings, locations the ones that are stored, destinationNames the names of
// the destinations by id, and passphraseSet says whether backups are sealed with a passphrase.
func CheckLocationChange(req api.BackupLocationChange, loc Location, removable bool, declared map[string]sdk.Setting,
	locations []Location, destinationNames map[string]string, passphraseSet bool) map[string]string {
	fields := map[string]string{}
	if req.Name != nil {
		name := strings.TrimSpace(*req.Name)
		switch {
		case !removable:
			fields["name"] = "This location keeps its destination's name."
		case labelMessage(name) != "":
			fields["name"] = labelMessage(name)
		case name != "" && locationNameTaken(name, loc.ID, locations, destinationNames):
			fields["name"] = "Another location has this name."
		}
	}
	if req.Keep != nil && !validKeep(*req.Keep) {
		fields["keep"] = keepMessage
	}
	if req.On != nil && *req.On && loc.ID != LocalID && !passphraseSet {
		fields["on"] = PassphraseFirst
	}
	if req.Settings != nil {
		if !removable {
			fields["settings"] = "This location uses its plugin's settings."
		} else {
			for key := range req.Settings {
				if _, ok := declared[key]; !ok {
					fields["settings."+key] = "Not a setting of this destination."
				}
			}
		}
	}
	return fields
}

// CheckUnavailableLocationChange says whether a change of the location loc, whose destination's plugin is disabled or
// not installed, is one it cannot make: needsPlugin is true when the change turns it on, renames it, or sets its
// settings, which need that plugin; fields is the message of a keep count outside 1 to 365, keyed as the request's
// fields are. A name the screen lists the location by (ListedName) is not a rename, so that the screen may send its own
// body unchanged. destinationNames are the names of the destinations by id.
func CheckUnavailableLocationChange(req api.BackupLocationChange, loc Location,
	destinationNames map[string]string) (needsPlugin bool, fields map[string]string) {
	renamed := req.Name != nil && strings.TrimSpace(*req.Name) != ListedName(loc, destinationNames)
	needsPlugin = req.On != nil && *req.On || renamed || req.Settings != nil
	fields = map[string]string{}
	if req.Keep != nil && !validKeep(*req.Keep) {
		fields["keep"] = keepMessage
	}
	return needsPlugin, fields
}

// declaredSetting returns the declared setting key of the destination's location settings.
func declaredSetting(settings []api.PluginSetting, key string) (api.PluginSetting, bool) {
	for _, setting := range settings {
		if setting.Key == key {
			return setting, true
		}
	}
	return api.PluginSetting{}, false
}

// SettingsFrom returns the settings a valid update asks for. CheckSettings refuses a time that is not HH:MM, which
// then reads as midnight.
func SettingsFrom(req api.BackupSettingsUpdate) Settings {
	settings := Settings{Enabled: req.Enabled, Weekly: req.Frequency == "weekly", TimeZone: req.TimeZone}
	if settings.Weekly && req.Weekday != nil {
		settings.Weekday = *req.Weekday
	}
	if m := clockPattern.FindStringSubmatch(req.Time); m != nil {
		settings.Hour, _ = strconv.Atoi(m[1])
		settings.Minute, _ = strconv.Atoi(m[2])
	}
	return settings
}

// ErrNoBackup is why a download of a name that is not a Grodt backup's is refused: no such backup is in the folder.
var ErrNoBackup = errors.New("not a Grodt backup's name")

// ErrNotSealed is why a download of a plain backup is refused once a passphrase is set, so that no backup holding
// password hashes and plugins' secrets leaves the server unprotected.
var ErrNotSealed = errors.New("the backup has no passphrase")

// Downloadable says why the backup named name cannot be downloaded, if it cannot: only a Grodt backup's name is let
// through, so that no other file of the folder leaves it, and once a passphrase is set, only a sealed backup.
func Downloadable(name string, passphraseSet, sealed bool) error {
	if !IsName(name) {
		return ErrNoBackup
	}
	if passphraseSet && !sealed {
		return ErrNotSealed
	}
	return nil
}
