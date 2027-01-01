package acceptance

import (
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// The places a plugin's manifest adds to the web app: a navigation entry,
// each {label, view}, shown as a tab after Home and before Settings, each opening a screen at /plugins/{pluginId}/{entry}
// with the view called with no parameters; an entry in Add transaction, opening its first view; and an accountPanel,
// drawn on the Account screen of each of the user's accounts, called with accountId. The probe's views panel and
// detail serve as all three here (testdata/probe/main.go).

// navEntry is a navigation entry of the manifest, as a transaction entry is too.
func navEntry(label, view string) map[string]any { return map[string]any{"label": label, "view": view} }

// uiPlaces is the part of GET /ui these tests read.
type uiPlaces struct {
	Navigation         json.RawMessage `json:"navigation"`
	TransactionEntries json.RawMessage `json:"transactionEntries"`
}

// navigation returns GET /ui's navigation entries as c's user, and the raw list.
func navigation(t *testing.T, c *client) ([]api.NavigationEntry, string) {
	t.Helper()
	ui := apitest.Must[uiPlaces](c, "GET", "/api/v1/ui", nil, http.StatusOK)
	var entries []api.NavigationEntry
	if err := json.Unmarshal(ui.Navigation, &entries); err != nil {
		t.Fatalf("GET /ui's navigation %s: %v", ui.Navigation, err)
	}
	return entries, string(ui.Navigation)
}

// transactionEntries returns GET /ui's Add-transaction entries, as JSON.
func transactionEntries(t *testing.T, c *client) string {
	t.Helper()
	return string(apitest.Must[uiPlaces](c, "GET", "/api/v1/ui", nil, http.StatusOK).TransactionEntries)
}

// accountPanels returns the panels of the Account screen of account a as c's user, and the raw list.
func accountPanels(t *testing.T, c *client, a api.Account) ([]api.Panel, string) {
	t.Helper()
	var raw struct {
		Panels json.RawMessage `json:"panels"`
	}
	c.Do("GET", "/api/v1/screens/account/"+a.ID.String(), nil, &raw)
	var panels []api.Panel
	if err := json.Unmarshal(raw.Panels, &panels); err != nil {
		t.Fatalf("the Account screen's panels %s: %v", raw.Panels, err)
	}
	return panels, string(raw.Panels)
}

// places are the places a plugin's manifest adds to the web app: its account panel ("" for none), its navigation
// entries and its Add-transaction entries (nil for none).
type places struct {
	panel   string
	nav     map[string]any
	entries map[string]any
}

// probeWithPlaces installs the probe in dir as the plugin id, named name, declaring p's places, and returns its folder.
func probeWithPlaces(t *testing.T, dir, id, name string, p places) string {
	t.Helper()
	folder := probeWithCollections(t, dir, id, map[string]any{})
	editManifest(t, folder, func(m map[string]any) {
		m["name"] = name
		if p.panel != "" {
			m["accountPanel"] = p.panel
		}
		if p.nav != nil {
			m["navigation"] = p.nav
		}
		if p.entries != nil {
			m["transactionEntries"] = p.entries
		}
	})
	return folder
}

// wantPlaces checks, at one step, all three of the places: the panels of the Account screen of account a, the
// navigation entries and the Add-transaction entries, each by the plugins' names and then the entries'. A nil want is
// the empty list, which GET /ui and the screen answer as [].
func wantPlaces(t *testing.T, c *client, a api.Account, panels []api.Panel, nav []api.NavigationEntry, entries []api.TransactionEntry) {
	t.Helper()
	if got, raw := accountPanels(t, c, a); !slices.Equal(got, panels) || (panels == nil && raw != "[]") {
		t.Errorf("the Account panels are %s, want %+v", raw, panels)
	}
	if got, raw := navigation(t, c); !slices.Equal(got, nav) || (nav == nil && raw != "[]") {
		t.Errorf("the navigation is %s, want %+v", raw, nav)
	}
	want := []byte("[]")
	if entries != nil {
		b, err := json.Marshal(entries)
		if err != nil {
			t.Fatal(err)
		}
		want = b
	}
	apitest.Equal(t, "the Add-transaction entries", transactionEntries(t, c), string(want))
}

// GET /ui lists the places of the plugins the user enabled, by the plugins' names: the panels of the Account screen,
// the navigation entries and the Add-transaction entries; and none of a plugin they did not enable, of one without a
// place, or of a manifest the core cannot read.
func TestTheUIListsThePlacesOfThePluginsTheUserEnabled(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	probe := probeWithPlaces(t, dir, "probe", "Probe", places{
		panel: "panel",
		nav: map[string]any{
			"overview": navEntry("Probe overview", "panel"),
			"details":  navEntry("Probe details", "detail"),
		},
		entries: map[string]any{"probe-bond": navEntry("Probe bond", "flow-search")},
	})
	// alpha's folder first, its name last.
	probeWithPlaces(t, dir, "alpha", "Zebra", places{
		panel:   "detail",
		nav:     map[string]any{"zebra": navEntry("Zebra", "panel")},
		entries: map[string]any{"zebra": navEntry("Zebra", "flow-search")},
	})
	probeWithPlaces(t, dir, "plain", "Plain", places{})
	// Only Eve enables aardvark.
	probeWithPlaces(t, dir, "aardvark", "Aardvark", places{
		panel:   "panel",
		nav:     map[string]any{"ants": navEntry("Ants", "panel")},
		entries: map[string]any{"ants": navEntry("Ants", "flow-search")},
	})
	// A manifest the core cannot read adds none of its places beside it.
	probeWithPlaces(t, dir, "bad", "Bad", places{nav: map[string]any{"Overview": navEntry("Overview", "panel")}})
	srv, c := start(t, zone("Europe/Budapest"))
	main := apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "Erste"), "Main", "EUR")

	if p := pluginStatus(t, c, "bad"); p.Status != "invalid" {
		t.Fatalf("the plugin with a bad navigation entry is %+v, want invalid", p)
	}
	wantPlaces(t, c, main, nil, nil, nil)

	for _, id := range []string{"probe", "alpha", "plain"} {
		enable(t, c, id)
	}
	panels := []api.Panel{{PluginID: "probe", Plugin: "Probe", View: "panel"}, {PluginID: "alpha", Plugin: "Zebra", View: "detail"}}
	nav := []api.NavigationEntry{
		{PluginID: "probe", Plugin: "Probe", Entry: "details", Label: "Probe details", View: "detail"},
		{PluginID: "probe", Plugin: "Probe", Entry: "overview", Label: "Probe overview", View: "panel"},
		{PluginID: "alpha", Plugin: "Zebra", Entry: "zebra", Label: "Zebra", View: "panel"},
	}
	entries := []api.TransactionEntry{
		{PluginID: "probe", Plugin: "Probe", Entry: "probe-bond", Label: "Probe bond", View: "flow-search"},
		{PluginID: "alpha", Plugin: "Zebra", Entry: "zebra", Label: "Zebra", View: "flow-search"},
	}
	wantPlaces(t, c, main, panels, nav, entries)

	// The web app calls a panel with the account, and an entry's view with no parameters.
	out := apitest.Must[json.RawMessage](c, "POST", "/api/v1/plugins/probe/views/panel",
		map[string]any{"params": map[string]string{"accountId": main.ID.String()}}, http.StatusOK)
	if !strings.Contains(string(out), `"Params: accountId=`+main.ID.String()+`"`) {
		t.Errorf("the panel called with the account = %s", out)
	}
	out = apitest.Must[json.RawMessage](c, "POST", "/api/v1/plugins/probe/views/panel", map[string]any{"params": nil}, http.StatusOK)
	if !strings.Contains(string(out), `"Params: none"`) {
		t.Errorf("the entry's view called with no parameters = %s", out)
	}

	// Eve sees the places of the plugin she enabled, on her own account, and none of Adam's,
	// nor any of the invalid plugin's.
	eve := user(t, srv, "Eve")
	apitest.SetTimeZone(t, eve, "Europe/Budapest")
	enable(t, eve, "aardvark")
	eves := apitest.AddAccount(t, eve, apitest.AddBrokerage(t, eve, "Revolut"), "Stocks", "USD")
	wantPlaces(t, eve, eves,
		[]api.Panel{{PluginID: "aardvark", Plugin: "Aardvark", View: "panel"}},
		[]api.NavigationEntry{{PluginID: "aardvark", Plugin: "Aardvark", Entry: "ants", Label: "Ants", View: "panel"}},
		[]api.TransactionEntry{{PluginID: "aardvark", Plugin: "Aardvark", Entry: "ants", Label: "Ants", View: "flow-search"}})
	wantPlaces(t, c, main, panels, nav, entries)

	// Disabled, a plugin's places are gone; so are those its manifest no longer names.
	c.Want("POST", "/api/v1/plugins/alpha/disable", nil, http.StatusOK)
	wantPlaces(t, c, main, panels[:1], nav[:2], entries[:1])
	editManifest(t, probe, func(m map[string]any) {
		delete(m, "accountPanel")
		delete(m, "navigation")
		delete(m, "transactionEntries")
	})
	apitest.Eventually(t, 10*time.Second, "the probe's places to be gone once its manifest names none", func() (bool, string) {
		gotPanels, rawPanels := accountPanels(t, c, main)
		gotNav, rawNav := navigation(t, c)
		gotEntries := transactionEntries(t, c)
		return len(gotPanels) == 0 && len(gotNav) == 0 && gotEntries == "[]", rawPanels + " " + rawNav + " " + gotEntries
	})
}
