// Package manifest reads a plugin's manifest, grodt-plugin.yaml, strictly. The core reads every
// plugin folder with it and the build tool (cmd/grodt-plugin) checks a plugin with it before it builds, so both refuse
// a manifest with the same message. The manifest of a plugin built before grodt-plugin.yaml is manifest.json, which is
// read the same way: YAML is a superset of JSON, so a JSON manifest converts to itself.
package manifest

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"
	"time"
	_ "time/tzdata" // job time zones are checked in a container without /usr/share/zoneinfo too

	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/cron"
	"github.com/grodt-app/grodt/sdk/internal/manifestfile"
	"github.com/grodt-app/grodt/sdk/internal/rules"
	"github.com/grodt-app/grodt/sdk/strict"
)

// File is the name of a plugin's manifest in its folder.
const File = manifestfile.File

// LegacyFile is the name of a plugin's manifest before File, which a plugin built before it still has.
const LegacyFile = manifestfile.LegacyFile

// Find returns the path of the manifest in dir: File when it exists, else LegacyFile. It returns an error for a folder
// with neither, and any other error of reading the folder.
func Find(dir string) (string, error) { return manifestfile.Find(dir) }

// IDRule is what a plugin's id must match.
const IDRule = rules.NameRule

// versionPattern is what minGrodtVersion must be: a major, minor and patch without leading zeros, and no v.
var versionPattern = regexp.MustCompile(`^(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)$`)

// ValidID says whether id may be a plugin's id, and so the name of the folder it is installed in.
func ValidID(id string) bool { return rules.Name.MatchString(id) }

// Read reads the manifest b of the plugin in the folder named folder. b is YAML, which every JSON manifest is too. It
// is converted to JSON, whose schema is the Go types. apiVersion is checked before anything else, so that a manifest
// for another plugin API is refused for that reason and not for a key this core does not know.
func Read(folder string, b []byte) (*sdk.Manifest, error) {
	js, err := manifestfile.ToJSON(b)
	if err != nil {
		return nil, err
	}
	var keys map[string]json.RawMessage
	if err := json.Unmarshal(js, &keys); err != nil || keys == nil {
		return nil, errors.New("the manifest must hold one mapping of keys")
	}
	want := fmt.Sprint(sdk.APIVersion)
	if v, ok := keys["apiVersion"]; !ok {
		return nil, fmt.Errorf("apiVersion: is required; this Grodt supports %s", want)
	} else if string(bytes.TrimSpace(v)) != want {
		return nil, fmt.Errorf("apiVersion: must be %s, the plugin API this Grodt supports, not %s", want, bytes.TrimSpace(v))
	}
	var m sdk.Manifest
	if err := strict.Decode(bytes.NewReader(js), &m); err != nil {
		return nil, err
	}
	if err := check(folder, &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// InstallationWide says whether the plugin serves the whole installation: it declares market-data providers or backup
// destinations, so a user enables it once for everyone and it has no per-user settings.
func InstallationWide(m *sdk.Manifest) bool {
	return len(m.MarketDataProviders) > 0 || len(m.BackupDestinations) > 0
}

// check returns the first thing wrong with m that its types do not say, keyed by its path in the manifest.
func check(folder string, m *sdk.Manifest) error {
	switch {
	case !rules.Name.MatchString(m.ID):
		return errors.New("id: " + rules.NameRule)
	case m.ID == "user":
		return errors.New(`id: must not be "user", the source of the owner's own transactions`)
	case m.ID != folder:
		return fmt.Errorf("id: must equal the name of the plugin's folder, %q", folder)
	case strings.TrimSpace(m.Name) == "":
		return errors.New("name: must not be empty")
	case strings.TrimSpace(m.Version) == "":
		return errors.New("version: must not be empty")
	case strings.TrimSpace(m.Description) == "":
		return errors.New("description: must not be empty")
	case m.MinGrodtVersion != nil && !versionPattern.MatchString(*m.MinGrodtVersion):
		return errors.New("minGrodtVersion: must be a version such as 0.5.0")
	}
	for _, name := range slices.Sorted(maps.Keys(m.Jobs)) {
		if err := checkJob(name, m.Jobs[name]); err != nil {
			return fmt.Errorf("jobs.%s%w", name, err)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(m.Providers)) {
		p := m.Providers[name]
		switch {
		case !rules.Name.MatchString(name):
			return fmt.Errorf("providers.%s: %s", name, rules.NameRule)
		case p.PerMinute != nil && *p.PerMinute < 1:
			return fmt.Errorf("providers.%s.perMinute: must be at least 1", name)
		case p.PerDay != nil && *p.PerDay < 1:
			return fmt.Errorf("providers.%s.perDay: must be at least 1", name)
		}
	}
	installationWide := InstallationWide(m)
	for _, key := range slices.Sorted(maps.Keys(m.Settings)) {
		setting := m.Settings[key]
		switch {
		case !rules.Key.MatchString(key):
			return fmt.Errorf("settings.%s: must match ^[a-z][a-zA-Z0-9]{0,47}$", key)
		case strings.TrimSpace(setting.Label) == "":
			return fmt.Errorf("settings.%s.label: must not be empty", key)
		case installationWide && setting.PerUser != nil && *setting.PerUser:
			return fmt.Errorf("settings.%s.perUser: an installation-wide plugin has no per-user settings", key)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(m.MarketDataProviders)) {
		switch {
		case !rules.Name.MatchString(id):
			return fmt.Errorf("marketDataProviders.%s: %s", id, rules.NameRule)
		case strings.TrimSpace(m.MarketDataProviders[id].Name) == "":
			return fmt.Errorf("marketDataProviders.%s.name: must not be empty", id)
		}
	}
	for _, kind := range slices.Sorted(maps.Keys(m.InstrumentKinds)) {
		switch v := m.InstrumentKinds[kind].Valuation; {
		case !rules.Name.MatchString(kind):
			return fmt.Errorf("instrumentKinds.%s: %s", kind, rules.NameRule)
		case kind == "equity":
			return errors.New("instrumentKinds.equity: is the core's own kind")
		case v != "plugin": // "quotes" comes back with the first plugin that writes quotes
			return fmt.Errorf("instrumentKinds.%s.valuation: must be plugin", kind)
		case m.InstrumentKinds[kind].Panel != nil && !rules.Name.MatchString(*m.InstrumentKinds[kind].Panel):
			return fmt.Errorf("instrumentKinds.%s.panel: %s", kind, rules.NameRule)
		case m.InstrumentKinds[kind].AssetClass != nil && !slices.Contains(sdk.AssetClasses, *m.InstrumentKinds[kind].AssetClass):
			return fmt.Errorf(`instrumentKinds.%s.assetClass: must be "stocks", "bonds", "cash" or "other", not %q`, kind, *m.InstrumentKinds[kind].AssetClass)
		}
	}
	for _, name := range slices.Sorted(maps.Keys(m.TransactionEntries)) {
		if err := checkEntry(name, m.TransactionEntries[name].Label, m.TransactionEntries[name].View); err != nil {
			return fmt.Errorf("transactionEntries.%s%w", name, err)
		}
	}
	if m.AccountPanel != nil && !rules.Name.MatchString(*m.AccountPanel) {
		return errors.New("accountPanel: " + rules.NameRule)
	}
	for _, name := range slices.Sorted(maps.Keys(m.Navigation)) {
		if err := checkEntry(name, m.Navigation[name].Label, m.Navigation[name].View); err != nil {
			return fmt.Errorf("navigation.%s%w", name, err)
		}
	}
	for _, id := range slices.Sorted(maps.Keys(m.BackupDestinations)) {
		name := strings.TrimSpace(m.BackupDestinations[id].Name)
		switch {
		case !rules.Name.MatchString(id):
			return fmt.Errorf("backupDestinations.%s: %s", id, rules.NameRule)
		case name == "":
			return fmt.Errorf("backupDestinations.%s.name: must not be empty", id)
		}
		if err := rules.Label(name); err != nil {
			return fmt.Errorf("backupDestinations.%s.name: %w", id, err)
		}
		for _, key := range slices.Sorted(maps.Keys(m.BackupDestinations[id].LocationSettings)) {
			setting := m.BackupDestinations[id].LocationSettings[key]
			switch {
			case !rules.Key.MatchString(key):
				return fmt.Errorf("backupDestinations.%s.locationSettings.%s: must match ^[a-z][a-zA-Z0-9]{0,47}$", id, key)
			case strings.TrimSpace(setting.Label) == "":
				return fmt.Errorf("backupDestinations.%s.locationSettings.%s.label: must not be empty", id, key)
			case setting.PerUser != nil && *setting.PerUser:
				return fmt.Errorf("backupDestinations.%s.locationSettings.%s.perUser: a location setting is the location's, not a user's", id, key)
			}
			if err := rules.Label(setting.Label); err != nil {
				return fmt.Errorf("backupDestinations.%s.locationSettings.%s.label: %w", id, key, err)
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(m.Collections)) {
		if err := checkCollection(name, m.Collections[name]); err != nil {
			return fmt.Errorf("collections.%s%w", name, err)
		}
	}
	return nil
}

// checkEntry returns what is wrong with the entry name, an Add-transaction or a navigation entry, of label and view, as
// the rest of its path (": ..." or ".label: ...").
func checkEntry(name, label, view string) error {
	label = strings.TrimSpace(label)
	switch {
	case !rules.Name.MatchString(name):
		return errors.New(": " + rules.NameRule)
	case label == "":
		return errors.New(".label: must not be empty")
	}
	if err := rules.Label(label); err != nil {
		return fmt.Errorf(".label: %w", err)
	}
	if !rules.Name.MatchString(view) {
		return errors.New(".view: " + rules.NameRule)
	}
	return nil
}

// checkCollection returns what is wrong with the collection c, as the rest of its path (": ..." or ".indexed...").
func checkCollection(name string, c sdk.Collection) error {
	if !rules.Name.MatchString(name) {
		return errors.New(": " + rules.NameRule)
	}
	if len(c.Indexed) > sdk.MaxIndexed {
		return fmt.Errorf(".indexed: must name at most %d fields, not %d", sdk.MaxIndexed, len(c.Indexed))
	}
	for _, field := range slices.Sorted(maps.Keys(c.Indexed)) {
		switch {
		case !rules.Key.MatchString(field):
			return fmt.Errorf(".indexed.%s: must match ^[a-z][a-zA-Z0-9]{0,47}$", field)
		case !slices.Contains([]string{"string", "decimal", "date"}, c.Indexed[field]):
			return fmt.Errorf(".indexed.%s: must be \"string\", \"decimal\" or \"date\", not %q", field, c.Indexed[field])
		}
	}
	return nil
}

// checkJob returns what is wrong with the job j, as the rest of its path (": ..." or ".scope: ...").
func checkJob(name string, j sdk.Job) error {
	if !rules.Name.MatchString(name) {
		return errors.New(": " + rules.NameRule)
	}
	if j.Scope != "system" && j.Scope != "owner" {
		return errors.New(".scope: must be system or owner")
	}
	if j.Schedule != nil {
		if _, err := cron.Parse(*j.Schedule); err != nil {
			return fmt.Errorf(".schedule: must be a cron expression of five fields, such as \"0 22 * * 1-5\": %w", err)
		}
	}
	if j.TimeZone != nil {
		if _, err := time.LoadLocation(*j.TimeZone); err != nil || *j.TimeZone == "" || *j.TimeZone == "Local" {
			return errors.New(".timeZone: must be an IANA time zone, such as \"Europe/Budapest\"")
		}
	}
	if j.Timeout != nil {
		if d, err := time.ParseDuration(*j.Timeout); err != nil || d <= 0 || d > 120*time.Second {
			return errors.New(".timeout: must be a duration above zero and at most 120s, such as \"60s\"")
		}
	}
	return nil
}
