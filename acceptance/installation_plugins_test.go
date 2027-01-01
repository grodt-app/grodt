package acceptance

import (
	"net/http"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
)

// An installation plugin serves everyone, and every user may call it: its routes, views and actions answer
// every user, and its places, such as a navigation entry, are shown to every user.

// installationWithNavigation installs the probe as the installation plugin prices, with a navigation entry calling its
// view panel, and returns the plugin folder.
func installationWithNavigation(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	folder := installProbe(t, dir, "prices")
	editManifest(t, folder, func(m map[string]any) {
		m["navigation"] = map[string]any{"prices": navEntry("Prices", "panel")}
	})
	return folder
}

func TestEveryUserCallsAnInstallationPlugin(t *testing.T) {
	t.Parallel()
	installationWithNavigation(t)
	srv, adam := start(t)
	eve := user(t, srv, "Eve")
	if p := enable(t, adam, "prices"); p.Status != "running" {
		t.Fatalf("enabling prices answered %+v, want running", p)
	}
	waitForPlugin(t, adam, "prices", 5*time.Second, func(p api.Plugin) bool { return p.Status == "running" })

	// Eve still sees the plugin, and that a user enables it for everyone.
	if p := pluginStatus(t, eve, "prices"); !p.Installation {
		t.Errorf("Eve sees prices as %+v, want it for the installation", p)
	}
	// Its route, view and navigation entry are every user's, as Adam's are below.
	if w := callWhoami(t, eve, "prices", nil); w.Owner != nil {
		t.Errorf("Eve's call of the installation plugin is for owner %s, want none", *w.Owner)
	}
	if status, out := callView(eve, "prices", "panel", nil); status != http.StatusOK {
		t.Errorf("Eve calling a view of the installation plugin = %d %s, want 200", status, out)
	}
	got, _ := navigation(t, eve)
	if len(got) != 1 || got[0].PluginID != "prices" || got[0].Entry != "prices" {
		t.Errorf("Eve's navigation is %+v, want the installation plugin's entry", got)
	}

	if w := callWhoami(t, adam, "prices", nil); w.Owner != nil {
		t.Errorf("Adam's call of the installation plugin is for owner %s, want none", *w.Owner)
	}
	if status, out := callView(adam, "prices", "panel", nil); status != http.StatusOK {
		t.Errorf("Adam calling a view of the installation plugin = %d %s, want 200", status, out)
	}
	got, _ = navigation(t, adam)
	if len(got) != 1 || got[0].PluginID != "prices" || got[0].Entry != "prices" {
		t.Errorf("Adam's navigation is %+v, want the installation plugin's entry", got)
	}
}
