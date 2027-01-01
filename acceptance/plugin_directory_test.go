package acceptance

import (
	"net/http"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

func TestThePluginDirectory(t *testing.T) {
	t.Parallel()
	setEnv(t, "PLUGINS_DIR", "")
	setEnv(t, "PLUGIN_CACHE_DIR", backupFolder(t))
	g := fakeGitHub(t)
	g.list("grodt-app/plugin-probe",
		`{"id":"probe","name":"Probe","description":"A test plugin.","marketDataProviders":{"probe":{"name":"Probe"}}}`)
	g.list("acme/plugin-other", "")
	_, adam := start(t)

	answer := apitest.Must[api.PluginDirectory](adam, "GET", "/api/v1/plugin-directory", nil, http.StatusOK)
	want := []api.PluginListing{
		{Repo: "grodt-app/plugin-probe", ID: "probe", Name: "Probe", Description: "A test plugin.", Group: "prices"},
		{Repo: "acme/plugin-other", ID: "", Name: "plugin-other", Description: "", Group: "other"},
	}
	if len(answer.Items) != len(want) {
		t.Fatalf("plugin directory = %+v, want %+v", answer.Items, want)
	}
	for i := range want {
		if answer.Items[i] != want[i] {
			t.Errorf("plugin directory[%d] = %+v, want %+v", i, answer.Items[i], want[i])
		}
	}
}
