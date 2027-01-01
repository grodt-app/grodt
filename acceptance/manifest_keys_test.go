package acceptance

import (
	"net/http"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/plugins"
	"github.com/grodt-app/grodt/sdk"
)

// A manifest says the lowest Grodt it runs on; an older core lists it as invalid, and a newer one runs it.
func TestAPluginNeedingANewerGrodtIsInvalid(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	folder := installProbe(t, dir, "probe")
	_, c := start(t)
	meta := apitest.Must[api.Meta](c, "GET", "/api/v1/meta", nil, http.StatusOK)
	// A development build, or a version that is not semantic, is newest: it refuses no plugin, so only the 999.0.0
	// half is skipped then.
	tooNew := "999.0.0"
	newest := plugins.MinVersionError(&sdk.Manifest{MinGrodtVersion: &tooNew}, meta.ServerVersion) == nil

	editManifest(t, folder, func(m map[string]any) { m["minGrodtVersion"] = tooNew })
	if newest {
		t.Logf("this Grodt's version %q is newest, so it refuses no plugin: the 999.0.0 case is skipped", meta.ServerVersion)
	} else {
		want := "This plugin needs Grodt 999.0.0 or later; this is " + meta.ServerVersion + "."
		waitForPlugin(t, c, "probe", 5*time.Second, func(p api.Plugin) bool {
			return p.Status == "invalid" && p.Error != nil && *p.Error == want
		})
	}

	editManifest(t, folder, func(m map[string]any) { m["minGrodtVersion"] = "0.0.1" })
	waitForPlugin(t, c, "probe", 5*time.Second, func(p api.Plugin) bool { return p.Status == "disabled" })
	if p := enable(t, c, "probe"); p.Status != "running" {
		t.Errorf("enabling the plugin that needs Grodt 0.0.1 answered %+v (error %v), want running", p, p.Error)
	}
}
