package acceptance

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// Removing an installed plugin ("Remove"): a user removes a plugin installed from GitHub with their
// password; its install, token and this instance's cached copy go and it stops, and its data stays and comes back
// with a new install. With "Also delete its data" the plugin's own data goes too, never the ledger.

// probeRemovalManifest adds what the removal tests store to the probe's manifest: a collection, a setting, a job and
// an instrument kind, which its storage, settings, job and instrument routes write.
func probeRemovalManifest(m map[string]any) {
	m["collections"] = map[string]any{"purchases": purchases}
	m["settings"] = map[string]any{"region": map[string]any{"label": "Region"}}
	m["jobs"] = map[string]any{"work": map[string]any{"scope": "system"}}
	m["instrumentKinds"] = probeBond
}

// removedSetup starts a server whose plugin cache is new and empty, and installs the probe from the fake GitHub at
// v1.0.0 with its manifest edited by edit. It returns the fake, the cache, the server and the user's client.
func removedSetup(t *testing.T, edit func(map[string]any)) (g *gitHub, cache string, srv *server, adam *client) {
	t.Helper()
	apitest.WithTestJobs(t, envSetter(t)) // a scheduler that polls every second, so that a job's run finishes in a test
	setEnv(t, "PLUGINS_DIR", "")
	cache = backupFolder(t)
	setEnv(t, "PLUGIN_CACHE_DIR", cache)
	g = fakeGitHub(t)
	g.release("grodt-app/plugin-probe", "v1.0.0", false, asset{"probe-v1.0.0.tar.gz", probeArchiveEdited(t, "probe", "1.0.0", edit)})
	srv = startServer(t, dbtest.New(t))
	adam = apitest.NewClient(t, srv.URL)
	setUp(t, srv, adam)
	installFromGitHub(t, adam, g, "grodt-app/plugin-probe", "v1.0.0")
	waitForPlugin(t, adam, "probe", 10*time.Second, func(p api.Plugin) bool { return p.Status == "disabled" })
	return g, cache, srv, adam
}

// settingSet says whether the setting key of the plugin id is set, as the user of c sees it.
func settingSet(t *testing.T, c *client, id, key string) bool {
	t.Helper()
	s := apitest.Must[api.PluginSettings](c, "GET", "/api/v1/plugins/"+id+"/settings", nil, http.StatusOK)
	for _, setting := range s.Settings {
		if setting.Key == key {
			return setting.Set
		}
	}
	t.Fatalf("the settings of %s do not name %s: %+v", id, key, s.Settings)
	return false
}

func TestRemovingAPluginKeepsItsData(t *testing.T) {
	t.Parallel()
	g, cache, _, adam := removedSetup(t, probeRemovalManifest)
	if p := enable(t, adam, "probe"); p.Status != "running" {
		t.Fatalf("enabling the installed probe = %+v, want running", p)
	}
	doc := `{"series": "2030/I", "amount": "1", "settled": "2026-11-20"}`
	putDocument(t, adam, "probe", "purchases", "t1", doc)

	adam.Want("DELETE", "/api/v1/plugin-installs/probe", api.PluginRemoveRequest{Password: apitest.Password}, http.StatusNoContent)
	apitest.Eventually(t, 10*time.Second, "probe to be gone from the list and the cache after its removal", func() (bool, string) {
		listed := false
		for _, p := range listPlugins(t, adam) {
			listed = listed || p.ID == "probe"
		}
		_, err := os.Stat(filepath.Join(cache, "probe"))
		return !listed && os.IsNotExist(err), fmt.Sprintf("it is listed %v and its cache folder is there %v", listed, err == nil)
	})

	// Installing it again brings its document back, and the plugin starts disabled; enabling it reads the document.
	installFromGitHub(t, adam, g, "grodt-app/plugin-probe", "v1.0.0")
	waitForPlugin(t, adam, "probe", 10*time.Second, func(p api.Plugin) bool { return p.Status == "disabled" })
	if p := enable(t, adam, "probe"); p.Status != "running" {
		t.Fatalf("enabling the reinstalled probe = %+v, want running", p)
	}
	if got := getDocument(t, adam, "probe", "purchases", "t1"); !got.Found || !sameJSON(t, got.Document, []byte(doc)) {
		t.Errorf("after installing again, the document = %+v, want %s", got, doc)
	}
}

func TestRemovingAPluginWithItsDataDeletesOnlyItsOwn(t *testing.T) {
	t.Parallel()
	g, cache, srv, adam := removedSetup(t, probeRemovalManifest)
	if p := enable(t, adam, "probe"); p.Status != "running" {
		t.Fatalf("enabling the installed probe = %+v, want running", p)
	}
	// Another plugin, under another id and from its own repository, whose documents and settings the removal must
	// leave alone.
	g.release("grodt-app/plugin-rival", "v1.0.0", false, asset{"rival-v1.0.0.tar.gz", probeArchiveEdited(t, "rival", "1.0.0", probeRemovalManifest)})
	installFromGitHub(t, adam, g, "grodt-app/plugin-rival", "v1.0.0")
	waitForPlugin(t, adam, "rival", 10*time.Second, func(p api.Plugin) bool { return p.Status == "disabled" })
	if p := enable(t, adam, "rival"); p.Status != "running" {
		t.Fatalf("enabling the installed rival = %+v, want running", p)
	}
	eve := user(t, srv, "Eve")
	enable(t, eve, "probe")

	// Two owners, a document each; a batch's document and one of its updates' keys; settings; a job's run; and an
	// instrument of the probe's kind with a transaction on it.
	putDocument(t, adam, "probe", "purchases", "t1", `{"series": "2030/I", "amount": "1", "settled": "2026-11-20"}`)
	putDocument(t, eve, "probe", "purchases", "t1", `{"series": "2031/J", "amount": "2", "settled": "2026-11-21"}`)
	putDocument(t, adam, "rival", "purchases", "r1", `{"series": "2040/K", "amount": "3", "settled": "2026-11-22"}`)
	setSettingBody := api.PluginSettingsUpdate{Settings: map[string]string{"region": "eu"}}
	adam.Want("PUT", "/api/v1/plugins/probe/settings", setSettingBody, http.StatusOK)
	adam.Want("PUT", "/api/v1/plugins/rival/settings", setSettingBody, http.StatusOK)
	mustCommit(t, adam, "probe", false, putOp("purchases", "b1", `{"series": "2032/L", "amount": "4", "settled": "2026-11-23"}`))
	run := apitest.RunNow(t, adam, "probe.work", http.StatusCreated)
	apitest.WaitForRun(t, adam, "probe.work", run.ID, "finished", apitest.Finished)
	apitest.SetTimeZone(t, adam, "Europe/Budapest")
	main := apitest.AddAccount(t, adam, apitest.AddBrokerage(t, adam, "Erste"), "Main", "EUR")
	bonds := apitest.AddPortfolio(t, adam, "Bonds", "EUR")
	bond := kindInstrument(t, adam, "probe", "probe-bond", "PB2030", "EUR", "Probe Bond 2030")
	buy := apitest.With(apitest.Trade("buy", main, &bonds, "2026-11-20", bond, "10", "100", "external"),
		map[string]any{"amount": map[string]any{"amount": "1000", "currency": "EUR"}})
	apitest.Must[apitest.Txn](adam, "POST", "/api/v1/transactions", buy, http.StatusCreated)
	probeRow := mustCommit(t, adam, "probe", false,
		createOp("probe-row", apitest.Entry("deposit", main, nil, "2026-11-19", "10", "EUR", ""))).Results[0].Transaction
	updated := apitest.Entry("deposit", main, nil, "2026-11-19", "11", "EUR", "")
	mustCommit(t, adam, "probe", false, updateOp("batch-key", probeRow.ID, updated))
	before := apitest.Transactions(t, adam, "/api/v1/transactions")

	data := apitest.Must[api.PluginData](adam, "GET", "/api/v1/plugin-installs/probe/data", nil, http.StatusOK)
	if data.Documents != 3 || data.Owners != 2 || data.SharedDocuments != 0 || data.Settings < 1 || data.Enablings != 2 {
		t.Errorf("GET data = %+v, want 3 documents of 2 owners, no shared ones, its settings and 2 enablings", data)
	}

	adam.Want("DELETE", "/api/v1/plugin-installs/probe",
		api.PluginRemoveRequest{Password: apitest.Password, DeleteData: true, ConfirmID: "probe"}, http.StatusNoContent)
	apitest.Eventually(t, 10*time.Second, "probe to be gone from the list and the cache after its removal", func() (bool, string) {
		listed := false
		for _, p := range listPlugins(t, adam) {
			listed = listed || p.ID == "probe"
		}
		_, err := os.Stat(filepath.Join(cache, "probe"))
		return !listed && os.IsNotExist(err), fmt.Sprintf("it is listed %v and its cache folder is there %v", listed, err == nil)
	})

	// Installing it again: nobody has it enabled, and its setting is unset.
	installFromGitHub(t, adam, g, "grodt-app/plugin-probe", "v1.0.0")
	waitForPlugin(t, adam, "probe", 10*time.Second, func(p api.Plugin) bool { return p.Status == "disabled" })
	for _, c := range []*client{adam, eve} {
		if p := pluginStatus(t, c, "probe"); p.Status != "disabled" {
			t.Errorf("after installing again, probe = %+v, want disabled", p)
		}
	}
	if settingSet(t, adam, "probe", "region") {
		t.Error("after installing again, the probe's setting is still set")
	}

	// It holds no documents, and the other plugin's are all still there.
	if p := enable(t, adam, "probe"); p.Status != "running" {
		t.Fatalf("enabling the installed probe again = %+v, want running", p)
	}
	if got := getDocument(t, adam, "probe", "purchases", "t1"); got.Found {
		t.Errorf("after deleting its data, the document is still there: %s", got.Document)
	}
	if n := count(t, adam, "probe", "purchases"); n != 0 {
		t.Errorf("after deleting its data, the plugin counts %d documents, want none", n)
	}
	if got := getDocument(t, adam, "rival", "purchases", "r1"); !got.Found {
		t.Error("after deleting another plugin's data, rival's document is gone")
	}
	if !settingSet(t, adam, "rival", "region") {
		t.Error("after deleting another plugin's data, rival's setting is unset")
	}

	// The ledger is untouched: the instrument and its transaction stay.
	adam.Want("GET", "/api/v1/instruments/"+bond, nil, http.StatusOK)
	apitest.Equal(t, "the transactions after deleting its plugin's data", len(apitest.Transactions(t, adam, "/api/v1/transactions")), len(before))

	// The plugin's job and its run went with its data: the job is declared again with no runs.
	apitest.Equal(t, "the job's runs after deleting its plugin's data", len(apitest.Runs(t, adam, "probe.work")), 0)
	// So did its batch key: the same update is not a duplicate now, and writes again.
	if a := commit(t, adam, "probe", updateOp("batch-key", probeRow.ID, updated)); a.Refused != nil ||
		len(a.Results) != 1 || a.Results[0].Duplicate {
		t.Errorf("after deleting its plugin's data, its batch key is still kept: %+v", a)
	}
}

func TestRemovingNeedsThePasswordAndTheID(t *testing.T) {
	t.Parallel()
	_, _, _, adam := removedSetup(t, probeRemovalManifest)
	enable(t, adam, "probe")
	doc := `{"series": "2030/I", "amount": "1", "settled": "2026-11-20"}`
	putDocument(t, adam, "probe", "purchases", "t1", doc)
	adam.Want("PUT", "/api/v1/plugins/probe/settings", api.PluginSettingsUpdate{Settings: map[string]string{"region": "eu"}}, http.StatusOK)
	intact := func(what string) {
		t.Helper()
		if got := getDocument(t, adam, "probe", "purchases", "t1"); !got.Found || !sameJSON(t, got.Document, []byte(doc)) {
			t.Errorf("after %s, the document = %+v, want %s", what, got, doc)
		}
		if !settingSet(t, adam, "probe", "region") {
			t.Errorf("after %s, the setting is unset", what)
		}
	}

	adam.WantInvalid(t, "DELETE", "/api/v1/plugin-installs/probe",
		api.PluginRemoveRequest{Password: "not-the-password"}, "password", "This is not your password.")
	intact("a wrong password")

	adam.WantInvalid(t, "DELETE", "/api/v1/plugin-installs/probe",
		api.PluginRemoveRequest{Password: apitest.Password, DeleteData: true, ConfirmID: "prob"}, "confirmId", "Type probe to delete its data.")
	intact("the wrong id typed")
}

// Nothing but an install is removable: an id that is no plugin, and a plugin only in the plugin folder, answer 404.
func TestRemovingAnIDThatIsNoInstallIsNotFound(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	installProbe(t, dir, "probe")
	_, adam := start(t)

	for _, tc := range []struct {
		method, id string
		body       any
	}{
		{"GET", "probe", nil},
		{"DELETE", "probe", api.PluginRemoveRequest{Password: apitest.Password}},
		{"GET", "nowhere", nil},
		{"DELETE", "nowhere", api.PluginRemoveRequest{Password: apitest.Password}},
	} {
		path := "/api/v1/plugin-installs/" + tc.id + "/data"
		if tc.method == "DELETE" {
			path = "/api/v1/plugin-installs/" + tc.id
		}
		adam.WantError(t, tc.method, path, tc.body, http.StatusNotFound, "not_found", "")
	}
}

// A folder in the plugin cache without its install's marker is someone's by hand, so the sync leaves it, and removing
// the install leaves it too.
func TestRemovingLeavesAFolderWithoutTheInstallMarker(t *testing.T) {
	t.Parallel()
	_, cache, _, adam := removedSetup(t, probeRemovalManifest)
	folder := filepath.Join(cache, "probe")
	asServerUser(t, cache, "rm "+filepath.Join(folder, ".grodt-install"))
	adam.Want("DELETE", "/api/v1/plugin-installs/probe", api.PluginRemoveRequest{Password: apitest.Password}, http.StatusNoContent)
	apitest.Never(t, 3*time.Second, "the folder without its install marker removed", func() bool {
		_, err := os.Stat(folder)
		return err != nil
	})
}
