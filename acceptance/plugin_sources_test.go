package acceptance

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// The two plugin sources: the plugin folder (PLUGINS_DIR), read only when set, and the plugin cache
// (PLUGIN_CACHE_DIR), where a later ticket unpacks the plugins installed from GitHub. Both are scanned and run alike,
// each item says its source, and a plugin installed twice runs neither.

// A plugin the user enabled that moves from the folder to the cache restarts from there, still enabled, from another
// process; in the folder before the move, it says its source is the folder.
func TestAPluginMovedToTheCacheRestarts(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	cache := backupFolder(t)
	setEnv(t, "PLUGIN_CACHE_DIR", cache)
	folder := installProbe(t, dir, "probe")
	_, c := start(t)
	apitest.Equal(t, "probe's source in the plugin folder", pluginStatus(t, c, "probe").Source.Kind, "folder")
	enable(t, c, "probe")
	before := callWhoami(t, c, "probe", nil)

	// Moved from the folder to the cache: its folder changed, so the host runs it from there, still enabled.
	if err := os.Rename(folder, filepath.Join(cache, "probe")); err != nil {
		installProbe(t, cache, "probe")
		if err := os.RemoveAll(folder); err != nil {
			t.Fatal(err)
		}
	}
	waitUntilGone(t, before.PID, "its folder moved to the plugin cache")
	p := waitForPlugin(t, c, "probe", 5*time.Second, func(p api.Plugin) bool {
		return p.Status == "running" && p.Source.Kind == "cache"
	})
	if p.Status != "running" || p.Source.Kind != "cache" {
		t.Fatalf("probe after it moved to the cache = %+v (error %v), want running from the cache", p, p.Error)
	}
	if after := callWhoami(t, c, "probe", nil); after.PID == before.PID {
		t.Errorf("the probe still answers from process %d, want a new process after the move", before.PID)
	}
}

func TestAPluginInBothRunsNeither(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	cache := backupFolder(t)
	setEnv(t, "PLUGIN_CACHE_DIR", cache)
	folder := installProbe(t, dir, "probe")
	installProbe(t, cache, "probe")
	_, c := start(t)

	p := pluginStatus(t, c, "probe")
	if p.Status != "invalid" || p.Error == nil || *p.Error != "Installed twice: remove one." {
		t.Fatalf("probe in both = %+v (error %v), want invalid, installed twice", p, p.Error)
	}
	apitest.Equal(t, "probe's source in both roots", p.Source.Kind, "both")
	acknowledged := true
	c.Want("POST", "/api/v1/plugins/probe/enable", api.PluginEnable{Acknowledged: &acknowledged}, http.StatusConflict)

	// One copy goes: the other is the plugin again, and runs when enabled.
	if err := os.RemoveAll(folder); err != nil {
		t.Fatal(err)
	}
	if p := waitForPlugin(t, c, "probe", 5*time.Second, func(p api.Plugin) bool { return p.Status == "disabled" }); p.Source.Kind != "cache" {
		t.Errorf("probe after its folder copy went = %+v, want disabled from the cache", p)
	}
	enable(t, c, "probe")
	callWhoami(t, c, "probe", nil)
}
