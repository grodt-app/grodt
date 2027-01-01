package plugins

import (
	"encoding/json"
	"errors"
	"slices"
	"testing"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/sdk"
)

// item is the part of an api.Plugin the tests of Items check, with its asks as JSON, which cannot live in a comparable
// struct.
type item struct {
	ID, Name, Version, Description, Revision, Status, Error, Kind, Repo, Tag, Asks string
	Installation, PerUserSettings, SDK, Added                                      bool
}

// asksOf returns what the manifest m asks for, as Items sets it, in JSON.
func asksOf(m *sdk.Manifest) string {
	asks := Asks(m)
	b, _ := json.Marshal(&asks)
	return string(b)
}

// itemsOf makes the items of Items' answer, as the tables below write them.
func itemsOf(plugins []api.Plugin) []item {
	out := make([]item, len(plugins))
	for i, p := range plugins {
		out[i] = item{ID: p.ID, Status: p.Status, Revision: p.Revision, Installation: p.Installation,
			PerUserSettings: p.PerUserSettings, Kind: p.Source.Kind, SDK: p.SDKVersion != nil, Added: p.Added != nil}
		if p.Asks != nil {
			b, _ := json.Marshal(p.Asks)
			out[i].Asks = string(b)
		}
		for _, s := range []struct {
			to   *string
			from *string
		}{{&out[i].Name, p.Name}, {&out[i].Version, p.Version}, {&out[i].Description, p.Description},
			{&out[i].Error, p.Error}, {&out[i].Repo, p.Source.Repo}, {&out[i].Tag, p.Source.Tag}} {
			if s.from != nil {
				*s.to = *s.from
			}
		}
	}
	return out
}

// manifestOf returns a valid manifest of the plugin named id, which asks only for its name.
func manifestOf(id string) *sdk.Manifest {
	return &sdk.Manifest{ID: id, Name: "Name " + id, Version: "1.0.0", Description: "D"}
}

// enabledBy returns the enablement of the plugin f for owner, confirming what its manifest asks for now.
func enabledBy(owner *uuid.UUID, f Found) Enablement {
	return Enablement{Plugin: f.Folder, Owner: owner, Confirmed: Asks(f.Manifest)}
}

func TestItems(t *testing.T) {
	t.Parallel()
	valid := func(id, source, revision string) Found {
		return Found{Folder: id, Source: source, Revision: revision, Manifest: manifestOf(id)}
	}
	required := manifestOf("p")
	required.Settings = map[string]sdk.Setting{"apiKey": {Label: "API key", Required: new(true)}}
	more := manifestOf("p")
	more.Jobs = map[string]sdk.Job{"a": {}}
	perUser := manifestOf("p")
	perUser.Settings = map[string]sdk.Setting{"region": {Label: "Region", PerUser: new(true)}}
	installation := manifestOf("p")
	installation.MarketDataProviders = map[string]sdk.MarketDataProvider{"x": {Name: "X"}}
	newer := manifestOf("p")
	newer.MinGrodtVersion = new("999.0.0")
	for _, c := range []struct {
		about    string
		u        uuid.UUID // the user who reads the list; dbtest.Adam when zero
		found    []Found
		all      []Enablement
		set      map[string][]string
		installs []Install
		failing  map[string]string
		host     map[string]HostState
		want     []item
	}{
		{about: "a plugin nobody enabled", found: []Found{valid("p", "folder", "r")},
			want: []item{{ID: "p", Name: "Name p", Version: "1.0.0", Description: "D", Revision: "r", Status: "disabled",
				Kind: "folder", Asks: asksOf(manifestOf("p"))}}},
		{about: "an invalid manifest says why",
			found: []Found{{Folder: "p", Source: "folder", Err: errors.New("manifest.json is not valid")}},
			want:  []item{{ID: "p", Status: "invalid", Error: "manifest.json is not valid", Kind: "folder"}}},
		{about: "a plugin that needs a newer Grodt is invalid",
			found: []Found{{Folder: "p", Source: "folder", Revision: "r", Manifest: newer, Err: MinVersionError(newer, "1.0.0")}},
			want: []item{{ID: "p", Revision: "r", Status: "invalid", Kind: "folder",
				Error: "This plugin needs Grodt 999.0.0 or later; this is 1.0.0."}}},
		{about: "an enabled plugin shows its process", found: []Found{valid("p", "folder", "r")},
			all:  []Enablement{enabledBy(new(dbtest.Adam), valid("p", "folder", "r"))},
			host: map[string]HostState{"p": {Status: "running", SDKVersion: new("1.2.0")}},
			want: []item{{ID: "p", Name: "Name p", Version: "1.0.0", Description: "D", Revision: "r", Status: "running",
				Kind: "folder", SDK: true, Asks: asksOf(manifestOf("p"))}}},
		{about: "an enabled plugin that failed says why", found: []Found{valid("p", "folder", "r")},
			all:  []Enablement{enabledBy(new(dbtest.Adam), valid("p", "folder", "r"))},
			host: map[string]HostState{"p": {Status: "failed", Error: new("no binary for this platform")}},
			want: []item{{ID: "p", Name: "Name p", Version: "1.0.0", Description: "D", Revision: "r", Status: "failed",
				Error: "no binary for this platform", Kind: "folder", Asks: asksOf(manifestOf("p"))}}},
		{about: "a required setting that is unset needs setup",
			found: []Found{{Folder: "p", Source: "folder", Revision: "r", Manifest: required}},
			all:   []Enablement{enabledBy(new(dbtest.Adam), Found{Folder: "p", Manifest: required})},
			host:  map[string]HostState{"p": {Status: "running"}},
			want: []item{{ID: "p", Name: "Name p", Version: "1.0.0", Description: "D", Revision: "r", Status: "needs_setup",
				Kind: "folder", Asks: asksOf(required)}}},
		{about: "a required setting that is set runs",
			found: []Found{{Folder: "p", Source: "folder", Revision: "r", Manifest: required}},
			all:   []Enablement{enabledBy(new(dbtest.Adam), Found{Folder: "p", Manifest: required})},
			set:   map[string][]string{"p": {"apiKey"}},
			host:  map[string]HostState{"p": {Status: "running"}},
			want: []item{{ID: "p", Name: "Name p", Version: "1.0.0", Description: "D", Revision: "r", Status: "running",
				Kind: "folder", Asks: asksOf(required)}}},
		{about: "another user's enablement leaves a per-user plugin disabled", u: dbtest.Eve,
			found: []Found{valid("p", "folder", "r")},
			all:   []Enablement{enabledBy(new(dbtest.Adam), valid("p", "folder", "r"))},
			host:  map[string]HostState{"p": {Status: "running"}},
			want: []item{{ID: "p", Name: "Name p", Version: "1.0.0", Description: "D", Revision: "r", Status: "disabled",
				Kind: "folder", Asks: asksOf(manifestOf("p"))}}},
		{about: "an installation enablement is enabled for every user", u: dbtest.Eve,
			found: []Found{{Folder: "p", Source: "folder", Revision: "r", Manifest: installation}},
			all:   []Enablement{{Plugin: "p", Confirmed: Asks(installation)}},
			host:  map[string]HostState{"p": {Status: "running"}},
			want: []item{{ID: "p", Name: "Name p", Version: "1.0.0", Description: "D", Revision: "r", Status: "running",
				Kind: "folder", Installation: true, Asks: asksOf(installation)}}},
		{about: "an update that asks for more is unconfirmed",
			found: []Found{{Folder: "p", Source: "folder", Revision: "r", Manifest: more}},
			all:   []Enablement{{Plugin: "p", Owner: new(dbtest.Adam)}},
			want: []item{{ID: "p", Name: "Name p", Version: "1.0.0", Description: "D", Revision: "r", Status: "unconfirmed",
				Kind: "folder", Added: true, Asks: asksOf(more)}}},
		{about: "an installation plugin is enabled once for everyone",
			found: []Found{{Folder: "p", Source: "folder", Revision: "r", Manifest: installation}},
			all:   []Enablement{{Plugin: "p", Confirmed: Asks(installation)}},
			host:  map[string]HostState{"p": {Status: "running"}},
			want: []item{{ID: "p", Name: "Name p", Version: "1.0.0", Description: "D", Revision: "r", Status: "running",
				Kind: "folder", Installation: true, Asks: asksOf(installation)}}},
		{about: "a plugin with per-user settings says so",
			found: []Found{{Folder: "p", Source: "folder", Revision: "r", Manifest: perUser}},
			want: []item{{ID: "p", Name: "Name p", Version: "1.0.0", Description: "D", Revision: "r", Status: "disabled",
				Kind: "folder", PerUserSettings: true, Asks: asksOf(perUser)}}},
		{about: "a copy in the cache shows its install's source", found: []Found{valid("p", "cache", "r")},
			installs: []Install{{ID: "p", Version: "2.0.0", Source: api.PluginSource{Kind: "github", Repo: new("a/b"), Tag: new("v2.0.0")}}},
			want: []item{{ID: "p", Name: "Name p", Version: "1.0.0", Description: "D", Revision: "r", Status: "disabled",
				Kind: "github", Repo: "a/b", Tag: "v2.0.0", Asks: asksOf(manifestOf("p"))}}},
		{about: "a copy in the cache that could not be filled is unavailable", found: []Found{valid("p", "cache", "r")},
			failing: map[string]string{"p": "Not available on this server: it could not be unpacked."},
			want: []item{{ID: "p", Name: "Name p", Version: "1.0.0", Description: "D", Revision: "r", Status: "unavailable",
				Error: "Not available on this server: it could not be unpacked.", Kind: "cache", Asks: asksOf(manifestOf("p"))}}},
		{about: "an install that is not in the cache yet", installs: []Install{{ID: "p", Version: "1.0.0",
			Source: api.PluginSource{Kind: "github", Repo: new("a/b"), Tag: new("v1.0.0")}}},
			want: []item{{ID: "p", Version: "1.0.0", Status: "unavailable", Kind: "github", Repo: "a/b", Tag: "v1.0.0",
				Error: "Not on this server yet: it is being downloaded."}}},
		{about: "an install that could not be filled is unavailable", installs: []Install{{ID: "p", Version: "1.0.0",
			Source: api.PluginSource{Kind: "github"}}},
			failing: map[string]string{"p": "Not available on this server: the release's file changed since it was installed: update or remove the plugin."},
			want: []item{{ID: "p", Version: "1.0.0", Status: "unavailable", Kind: "github",
				Error: "Not available on this server: the release's file changed since it was installed: update or remove the plugin."}}},
		{about: "items are in the order of their ids", found: []Found{valid("z", "folder", "r"), valid("a", "folder", "r")},
			want: []item{{ID: "a", Name: "Name a", Version: "1.0.0", Description: "D", Revision: "r", Status: "disabled",
				Kind: "folder", Asks: asksOf(manifestOf("a"))},
				{ID: "z", Name: "Name z", Version: "1.0.0", Description: "D", Revision: "r", Status: "disabled",
					Kind: "folder", Asks: asksOf(manifestOf("z"))}}},
	} {
		t.Run(c.about, func(t *testing.T) {
			t.Parallel()
			u := c.u
			if u == uuid.Nil() {
				u = dbtest.Adam
			}
			snap := NewSnapshot(c.found, c.all, c.set, nil)
			got := itemsOf(Items(snap, c.found, u, c.installs, c.failing, c.host))
			if !slices.Equal(got, c.want) {
				t.Errorf("Items = %+v, want %+v", got, c.want)
			}
		})
	}
}
