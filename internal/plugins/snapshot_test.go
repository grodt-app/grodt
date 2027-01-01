package plugins_test

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/plugins"
	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/manifest"
)

func TestSnapshotSaysWhatIsEnabledForWhomAndWhatNeedsSetup(t *testing.T) {
	found := func(body string) plugins.Found {
		m, err := manifest.Read("p", []byte(body))
		if err != nil {
			t.Fatal(err)
		}
		return plugins.Found{Folder: "p", Manifest: m}
	}
	// perUser asks for one job; perUserMore, its update, for a second one too. installation serves market data and
	// requires a setting.
	perUser := found(`{"apiVersion":2,"id":"p","name":"P","version":"1","description":"D","jobs":{"a":{"scope":"owner"}}}`)
	perUserMore := found(`{"apiVersion":2,"id":"p","name":"P","version":"2","description":"D",
		"jobs":{"a":{"scope":"owner"},"b":{"scope":"owner"}}}`)
	installation := found(`{"apiVersion":2,"id":"p","name":"P","version":"1","description":"D",
		"settings":{"apiKey":{"label":"API key","required":true}},"marketDataProviders":{"x":{"name":"X"}}}`)
	invalid := plugins.Found{Folder: "p", Err: errors.New("manifest.json is not valid")}
	alice, bob := uuid.NewV7(), uuid.NewV7()
	row := func(owner *uuid.UUID, f plugins.Found) plugins.Enablement {
		e := plugins.Enablement{Plugin: "p", Owner: owner}
		if f.Manifest != nil {
			e.Confirmed = plugins.Asks(f.Manifest)
		}
		return e
	}
	apiKey := map[string][]string{"p": {"apiKey"}}
	for _, c := range []struct {
		name       string
		found      []plugins.Found
		all        []plugins.Enablement
		set        map[string][]string
		enabled    bool // in Enabled, and by Owners
		everyone   bool
		owners     []uuid.UUID
		needsSetup bool
		alice, bob string // For: "enabled", "disabled", or the added asks as JSON
	}{
		{name: "nobody enabled it", found: []plugins.Found{perUser}, alice: "disabled", bob: "disabled"},
		{name: "a per-user plugin is enabled for those who enabled it", found: []plugins.Found{perUser},
			all: []plugins.Enablement{row(&alice, perUser)}, enabled: true, owners: []uuid.UUID{alice},
			alice: "enabled", bob: "disabled"},
		{name: "after an update that asks for more, only for those who confirmed it again", found: []plugins.Found{perUserMore},
			all: []plugins.Enablement{row(&alice, perUser), row(&bob, perUserMore)}, enabled: true, owners: []uuid.UUID{bob},
			alice: `{"jobs":["b"],"providers":[],"settings":[],"marketDataProviders":[],"collections":[],"instrumentKinds":[],"backupDestinations":[],"privateNetwork":false}`, bob: "enabled"},
		{name: "nobody confirmed the update", found: []plugins.Found{perUserMore}, all: []plugins.Enablement{row(&alice, perUser)},
			alice: `{"jobs":["b"],"providers":[],"settings":[],"marketDataProviders":[],"collections":[],"instrumentKinds":[],"backupDestinations":[],"privateNetwork":false}`, bob: "disabled"},
		{name: "an installation plugin is enabled for everyone, and needs its required setting", found: []plugins.Found{installation},
			all: []plugins.Enablement{row(nil, installation)}, enabled: true, everyone: true, needsSetup: true,
			alice: "enabled", bob: "enabled"},
		{name: "an installation plugin with its required setting set", found: []plugins.Found{installation},
			all: []plugins.Enablement{row(nil, installation)}, set: apiKey, enabled: true, everyone: true,
			alice: "enabled", bob: "enabled"},
		{name: "an installation plugin is not enabled by a user's row", found: []plugins.Found{installation},
			all: []plugins.Enablement{row(&alice, installation)}, needsSetup: true, alice: "disabled", bob: "disabled"},
		{name: "a per-user plugin is not enabled by an installation row", found: []plugins.Found{perUser},
			all: []plugins.Enablement{row(nil, perUser)}, alice: "disabled", bob: "disabled"},
		{name: "an installation plugin enabled before it asked for anything", found: []plugins.Found{installation},
			all: []plugins.Enablement{{Plugin: "p"}}, needsSetup: true,
			alice: `{"jobs":[],"providers":[],"settings":["apiKey"],"marketDataProviders":["x"],"collections":[],"instrumentKinds":[],"backupDestinations":[],"privateNetwork":false}`,
			bob:   `{"jobs":[],"providers":[],"settings":["apiKey"],"marketDataProviders":["x"],"collections":[],"instrumentKinds":[],"backupDestinations":[],"privateNetwork":false}`},
		{name: "an invalid manifest is enabled for nobody", found: []plugins.Found{invalid},
			all: []plugins.Enablement{row(&alice, invalid)}, alice: "disabled", bob: "disabled"},
		{name: "a removed folder is enabled for nobody", all: []plugins.Enablement{row(&alice, perUser)}, set: apiKey},
	} {
		s := plugins.NewSnapshot(c.found, c.all, c.set, nil)
		enabled := slices.ContainsFunc(s.Enabled(), func(f plugins.Found) bool { return f.Folder == "p" })
		ownersEnabled, everyone, owners := s.Owners("p")
		if enabled != c.enabled || ownersEnabled != c.enabled || everyone != c.everyone || !slices.Equal(owners, c.owners) {
			t.Errorf("%s: Enabled has it %v, Owners = %v, %v, %v; want %v, %v, %v", c.name, enabled, ownersEnabled, everyone,
				owners, c.enabled, c.everyone, c.owners)
		}
		if got := s.NeedsSetup("p"); got != c.needsSetup {
			t.Errorf("%s: NeedsSetup = %v, want %v", c.name, got, c.needsSetup)
		}
		for _, f := range c.found {
			for u, want := range map[uuid.UUID]string{alice: c.alice, bob: c.bob} {
				if got := status(s.For(f, u)); got != want {
					t.Errorf("%s: For = %s, want %s", c.name, got, want)
				}
			}
		}
	}
}

func TestLookupAndCallOwner(t *testing.T) {
	found := []plugins.Found{{Folder: "a", Dir: "/plugins/a"}, {Folder: "b", Dir: "/plugins/b"}}
	if f, ok := plugins.Lookup(found, "b"); !ok || f.Folder != "b" || f.Dir != "/plugins/b" {
		t.Errorf("Lookup = %+v, %v, want b", f, ok)
	}
	if f, ok := plugins.Lookup(found, "c"); ok || f.Folder != "" {
		t.Errorf("Lookup = %+v, %v, want none", f, ok)
	}
	if f, ok := plugins.NewSnapshot(found, nil, nil, nil).Lookup("a"); !ok || f.Folder != "a" {
		t.Errorf("Snapshot.Lookup = %+v, %v, want a", f, ok)
	}
	u := uuid.NewV7()
	if got := plugins.CallOwner(&sdk.Manifest{}, u); got == nil || *got != u {
		t.Errorf("CallOwner = %v, want %v", got, u)
	}
	wide := &sdk.Manifest{MarketDataProviders: map[string]sdk.MarketDataProvider{"x": {}}}
	if got := plugins.CallOwner(wide, u); got != nil {
		t.Errorf("CallOwner = %v, want nil", got)
	}
}

// A plugin whose manifest cannot be read is not installation-wide: only a manifest that declares a provider or a
// destination makes it so.
func TestInstallationWideNeedsAReadableManifest(t *testing.T) {
	u := uuid.NewV7()
	if plugins.InstallationWide(nil) {
		t.Error("InstallationWide(nil) = true, want false")
	}
	if got := plugins.CallOwner(nil, u); got == nil || *got != u {
		t.Errorf("CallOwner(nil) = %v, want %v: a plugin without a manifest is owned by the caller", got, u)
	}
	if !plugins.InstallationWide(&sdk.Manifest{MarketDataProviders: map[string]sdk.MarketDataProvider{"x": {}}}) {
		t.Error("InstallationWide with a market-data provider = false, want true")
	}
}

// status writes an answer of Snapshot.For as the table above does.
func status(enabled bool, added *api.PluginAsks) string {
	if added != nil {
		b, _ := json.Marshal(added)
		return string(b)
	}
	if enabled {
		return "enabled"
	}
	return "disabled"
}
