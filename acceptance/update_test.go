package acceptance

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// Installing, updating and removing a plugin while the server runs, and versions across instances. The server rescans
// its plugin folder once a second and reads a changed folder once it is the same in two
// scans in a row, so each change shows within about 2 s.

// editManifest changes the manifest of the plugin in folder with edit, replacing the file in one rename.
func editManifest(t *testing.T, folder string, edit func(m map[string]any)) {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(folder, "manifest.json"))
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(b, &m); err != nil {
		t.Fatal(err)
	}
	edit(m)
	if b, err = json.Marshal(m); err != nil {
		t.Fatal(err)
	}
	replaceFile(t, filepath.Join(folder, "manifest.json"), b)
}

// replaceFile replaces the file path with one holding b, in one rename: a running binary cannot be written over.
func replaceFile(t *testing.T, path string, b []byte) {
	t.Helper()
	tmp := filepath.Join(filepath.Dir(filepath.Dir(path)), ".new-"+filepath.Base(path))
	if err := os.WriteFile(tmp, b, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(tmp, path); err != nil {
		t.Fatal(err)
	}
}

// waitForNewProcess waits up to 5 s until the plugin id answers whoami for c's user from a process other than old,
// and returns its answer.
func waitForNewProcess(t *testing.T, c *client, id string, old int) whoami {
	t.Helper()
	var w whoami
	apitest.Eventually(t, 5*time.Second, fmt.Sprintf("%s to run in a process other than %d", id, old), func() (bool, string) {
		w = whoami{}
		status := c.Do("POST", "/api/v1/plugins/"+id+"/routes/whoami", nil, &w)
		return status == http.StatusOK && w.PID != old, fmt.Sprintf("it answered %d as process %d", status, w.PID)
	})
	return w
}

// routeUnavailable checks that the route whoami of the plugin id answers c's user 503 plugin_unavailable.
func routeUnavailable(t *testing.T, c *client, id, why string) {
	t.Helper()
	wantPluginError(t, c, "POST", "/api/v1/plugins/"+id+"/routes/whoami", nil, http.StatusServiceUnavailable, "plugin_unavailable", id)
}

func TestAPluginInstalledWhileTheServerRunsIsListedOnceItsFolderIsComplete(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	_, c := start(t)
	if got := listPlugins(t, c); len(got) != 0 {
		t.Fatalf("an empty plugin folder lists %+v", got)
	}

	// Copied slowly, as from a slow disk: while the binary still grows, the folder is not read.
	folder := filepath.Join(dir, "probe")
	if err := os.CopyFS(folder, os.DirFS("testdata/probe")); err != nil {
		t.Fatal(err)
	}
	bin, err := os.ReadFile(probeBinary(t))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(folder, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.OpenFile(filepath.Join(folder, "bin", runtime.GOOS+"-"+runtime.GOARCH), os.O_CREATE|os.O_WRONLY, 0o755)
	if err != nil {
		t.Fatal(err)
	}
	const parts = 12 // one every 250 ms: 3 s, three scans
	for i := range parts {
		if _, err := f.Write(bin[i*len(bin)/(parts+1) : (i+1)*len(bin)/(parts+1)]); err != nil {
			t.Fatal(err)
		}
		time.Sleep(250 * time.Millisecond)
		if got := listPlugins(t, c); len(got) != 0 {
			t.Fatalf("a plugin still being copied is listed: %+v", got)
		}
	}
	if _, err := f.Write(bin[parts*len(bin)/(parts+1):]); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	p := waitForPlugin(t, c, "probe", 5*time.Second, func(p api.Plugin) bool { return p.ID != "" })
	if p.Status != "disabled" || p.Version == nil || *p.Version != "1.0.0" {
		t.Fatalf("the installed probe = %+v, want disabled at 1.0.0", p)
	}
	if p := enable(t, c, "probe"); p.Status != "running" {
		t.Fatalf("enabling the installed probe answered %+v (error %v), want running", p, p.Error)
	}
	callWhoami(t, c, "probe", nil)
}

func TestAnUpdatedPluginRestartsAndStaysEnabled(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	folder := installProbe(t, dir, "probe")
	_, c := start(t)
	enable(t, c, "probe")
	before := callWhoami(t, c, "probe", nil)

	// A new version in the manifest: the plugin restarts at it, still enabled.
	editManifest(t, folder, func(m map[string]any) { m["version"] = "1.0.1" })
	waitUntilGone(t, before.PID, "its manifest's version changed")
	updated := waitForNewProcess(t, c, "probe", before.PID)
	if p := pluginStatus(t, c, "probe"); p.Status != "running" || p.Version == nil || *p.Version != "1.0.1" {
		t.Errorf("after the new version, probe = %+v, want running at 1.0.1", p)
	}

	// A new binary with the same manifest restarts it too. A Go binary still runs with bytes after its end.
	bin, err := os.ReadFile(probeBinary(t))
	if err != nil {
		t.Fatal(err)
	}
	replaceFile(t, filepath.Join(folder, "bin", runtime.GOOS+"-"+runtime.GOARCH), append(bin, "another build"...))
	waitUntilGone(t, updated.PID, "its binary changed")
	waitForNewProcess(t, c, "probe", updated.PID)
	if p := pluginStatus(t, c, "probe"); p.Status != "running" {
		t.Errorf("after the new binary, probe = %+v, want running", p)
	}
}

func TestAnUpdateThatAsksForMoreWaitsUntilItIsConfirmed(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	probe := installProbe(t, dir, "probe")
	prices := installProbe(t, dir, "prices")
	srv, adam := start(t)
	eve := user(t, srv, "Eve")
	enable(t, adam, "probe")
	enable(t, eve, "probe")
	enable(t, adam, "prices")
	before := callWhoami(t, adam, "probe", nil)
	pricesBefore := callWhoami(t, adam, "prices", nil)

	// A plugin each user enabled: each user confirms for themselves; it runs for those who did.
	editManifest(t, probe, func(m map[string]any) {
		m["version"] = "1.1.0"
		m["settings"] = map[string]any{"apiKey": map[string]any{"label": "API key", "secret": true}}
		m["jobs"] = map[string]any{"nightly": map[string]any{"scope": "owner", "schedule": "0 22 * * *"}}
		m["providers"] = map[string]any{"example-api": map[string]any{"perDay": 25}}
	})
	for _, c := range []*client{adam, eve} {
		p := waitForPlugin(t, c, "probe", 5*time.Second, func(p api.Plugin) bool { return p.Status == "unconfirmed" })
		if p.Added == nil || !reflect.DeepEqual(p.Added.Jobs, []string{"nightly"}) ||
			!reflect.DeepEqual(p.Added.Providers, []string{"example-api"}) ||
			!reflect.DeepEqual(p.Added.Settings, []string{"apiKey"}) || p.Version == nil || *p.Version != "1.1.0" {
			t.Errorf("the update asks for %+v at %v, want the job nightly, the provider example-api and the setting apiKey at 1.1.0", p.Added, p.Version)
		}
	}
	waitUntilGone(t, before.PID, "its update asked for more")
	routeUnavailable(t, adam, "probe", "before anyone confirmed its update")

	if p := enable(t, adam, "probe"); p.Status != "running" || p.Added != nil {
		t.Fatalf("Adam confirming the update answered %+v, want running", p)
	}
	adamCall := callWhoami(t, adam, "probe", nil)
	if p := pluginStatus(t, eve, "probe"); p.Status != "unconfirmed" {
		t.Errorf("Eve sees probe as %+v after only Adam confirmed, want unconfirmed", p)
	}
	routeUnavailable(t, eve, "probe", "as Eve, who has not confirmed its update")
	enable(t, eve, "probe")
	if w := callWhoami(t, eve, "probe", nil); w.PID != adamCall.PID || w.Owner == nil || *w.Owner != userID(t, srv, "Eve") {
		t.Errorf("Eve's call after she confirmed = owner %v in process %d, want hers in Adam's process %d", w.Owner, w.PID, adamCall.PID)
	}

	// An installation plugin: a user confirms for everyone.
	editManifest(t, prices, func(m map[string]any) {
		m["marketDataProviders"].(map[string]any)["more-prices"] = map[string]any{"name": "More Prices"}
	})
	p := waitForPlugin(t, eve, "prices", 5*time.Second, func(p api.Plugin) bool { return p.Status == "unconfirmed" })
	if p.Added == nil || !reflect.DeepEqual(p.Added.MarketDataProviders, []string{"more-prices"}) {
		t.Errorf("the update of prices asks for %+v, want the market-data provider more-prices", p.Added)
	}
	waitUntilGone(t, pricesBefore.PID, "its update asked for more")
	adam.Want("POST", "/api/v1/plugins/prices/enable", api.PluginEnable{}, http.StatusPreconditionRequired)
	if p := enable(t, adam, "prices"); p.Status != "running" {
		t.Fatalf("confirming prices answered %+v, want running", p)
	}
	if p := pluginStatus(t, eve, "prices"); p.Status != "running" {
		t.Errorf("Eve sees prices as %+v after a user confirmed, want running", p)
	}
}

func TestARemovedPluginStopsAndItsEnablingStays(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	folder := installProbe(t, dir, "probe")
	_, c := start(t)
	enable(t, c, "probe")
	w := callWhoami(t, c, "probe", nil)

	if err := os.RemoveAll(folder); err != nil {
		t.Fatal(err)
	}
	waitUntilGone(t, w.PID, "its folder was removed")
	if got := listPlugins(t, c); len(got) != 0 {
		t.Errorf("a removed plugin is listed: %+v", got)
	}
	// Unpacked again, it runs without being enabled again.
	installProbe(t, dir, "probe")
	waitForPlugin(t, c, "probe", 5*time.Second, func(p api.Plugin) bool { return p.Status == "running" })
	callWhoami(t, c, "probe", nil)
}

// enableAt enables or confirms the plugin id for c's user as shown at revision, and returns the status and answer.
func enableAt(c *client, id, revision string) (int, json.RawMessage) {
	var out json.RawMessage
	status := c.Do("POST", "/api/v1/plugins/"+id+"/enable", api.PluginEnable{Acknowledged: new(true), Revision: new(revision)}, &out)
	return status, out
}

// A confirmation approves exactly what the user was shown: the folder's revision when the item was read.
func TestAConfirmationForAFolderThatChangedSinceIsRefused(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	folder := installProbe(t, dir, "probe")
	_, c := start(t)
	refused := func(why string, status int, out json.RawMessage) {
		t.Helper()
		var e apitest.ErrorBody
		json.Unmarshal(out, &e)
		if status != http.StatusConflict || e.Error.Code != "conflict" || e.Error.PluginID == nil || *e.Error.PluginID != "probe" {
			t.Errorf("%s = %d %s, want 409 conflict naming probe", why, status, out)
		}
	}
	changed := func(before api.Plugin, edit func(m map[string]any)) api.Plugin {
		t.Helper()
		editManifest(t, folder, edit)
		return waitForPlugin(t, c, "probe", 5*time.Second, func(p api.Plugin) bool { return p.Revision != before.Revision })
	}

	// The first enabling: the trust notice was shown for one manifest.
	shown := pluginStatus(t, c, "probe")
	if len(shown.Revision) != 64 {
		t.Fatalf("probe's revision is %q, want a SHA-256", shown.Revision)
	}
	now := changed(shown, func(m map[string]any) { m["settings"] = map[string]any{"apiKey": map[string]any{"label": "API key"}} })
	status, out := enableAt(c, "probe", shown.Revision)
	refused("enabling probe as it was before its folder changed", status, out)
	if p := pluginStatus(t, c, "probe"); p.Status != "disabled" {
		t.Fatalf("after a refused enabling probe is %+v, want disabled", p)
	}
	if status, out := enableAt(c, "probe", now.Revision); status != http.StatusOK {
		t.Fatalf("enabling probe as it is now = %d %s, want 200", status, out)
	}

	// An update asks for more; while it is shown, the folder changes to ask for more again.
	shown = changed(now, func(m map[string]any) {
		m["version"] = "1.1.0"
		m["jobs"] = map[string]any{"nightly": map[string]any{"scope": "owner"}}
	})
	if shown.Status != "unconfirmed" || !reflect.DeepEqual(shown.Added.Jobs, []string{"nightly"}) {
		t.Fatalf("probe after its update = %+v (added %+v), want unconfirmed with the job nightly", shown, shown.Added)
	}
	now = changed(shown, func(m map[string]any) { m["providers"] = map[string]any{"example-api": map[string]any{}} })
	status, out = enableAt(c, "probe", shown.Revision)
	refused("confirming the update as it was shown before the folder changed again", status, out)
	if p := pluginStatus(t, c, "probe"); p.Status != "unconfirmed" || p.Added == nil ||
		!reflect.DeepEqual(p.Added.Jobs, []string{"nightly"}) || !reflect.DeepEqual(p.Added.Providers, []string{"example-api"}) {
		t.Fatalf("after a refused confirmation probe = %+v (added %+v), want unconfirmed with nothing of it confirmed", p, p.Added)
	}
	if status, out := enableAt(c, "probe", now.Revision); status != http.StatusOK {
		t.Fatalf("confirming probe as it is now = %d %s, want 200", status, out)
	}
	if p := pluginStatus(t, c, "probe"); p.Status != "running" {
		t.Fatalf("probe after its confirmation = %+v, want running", p)
	}
	callWhoami(t, c, "probe", nil)
}
