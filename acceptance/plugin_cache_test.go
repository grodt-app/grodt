package acceptance

import (
	"bytes"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// openToServer makes every file and folder under dir writable for everyone, as `chmod -R a+rwX` does, so that Grodt's
// user, which is not the test's, can remove a folder the test put into the cache itself.
func openToServer(t testing.TB, dir string) {
	t.Helper()
	err := filepath.WalkDir(dir, func(name string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		perm := info.Mode().Perm()
		mode := perm | 0o666
		if info.IsDir() || perm&0o111 != 0 {
			mode |= 0o111
		}
		if mode == perm {
			return nil
		}
		return os.Chmod(name, mode)
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestAServerStartedWithAnEmptyCacheFillsIt(t *testing.T) {
	t.Parallel()
	setEnv(t, "PLUGINS_DIR", "")
	cache := backupFolder(t)
	setEnv(t, "PLUGIN_CACHE_DIR", cache)
	g := fakeGitHub(t)
	g.release("grodt-app/plugin-probe", "v1.0.0", false, asset{"probe-v1.0.0.tar.gz", probeArchive(t, "1.0.0")})
	db := dbtest.New(t)

	a := startServer(t, db)
	adam := apitest.NewClient(t, a.URL)
	setUp(t, a, adam)
	installFromGitHub(t, adam, g, "grodt-app/plugin-probe", "v1.0.0")
	waitForPlugin(t, adam, "probe", 10*time.Second, func(p api.Plugin) bool { return p.Status == "disabled" })

	// Emptied while no server runs: the next start downloads it again, and runs it from the refilled cache.
	a.stop()
	asServerUser(t, cache, fmt.Sprintf("rm -rf %s", filepath.Join(cache, "probe")))
	b := startServer(t, db)
	eve := newClientAs(t, b, "Adam", apitest.Password)
	item := waitForPlugin(t, eve, "probe", 10*time.Second, func(p api.Plugin) bool { return p.Status == "disabled" })
	apitest.Equal(t, "the restarted server's probe source", item.Source.Kind, "github")
	if _, err := os.Stat(filepath.Join(cache, "probe", "manifest.json")); err != nil {
		t.Errorf("the restarted server's cache has no probe after 10s: %v", err)
	}
	enable(t, eve, "probe")
	callWhoami(t, eve, "probe", nil)
}

func TestADamagedCopyIsRefilled(t *testing.T) {
	t.Parallel()
	setEnv(t, "PLUGINS_DIR", "")
	cache := backupFolder(t)
	setEnv(t, "PLUGIN_CACHE_DIR", cache)
	g := fakeGitHub(t)
	g.release("grodt-app/plugin-probe", "v1.0.0", false, asset{"probe-v1.0.0.tar.gz", probeArchive(t, "1.0.0")})
	_, adam := start(t)
	installFromGitHub(t, adam, g, "grodt-app/plugin-probe", "v1.0.0")
	waitForPlugin(t, adam, "probe", 10*time.Second, func(p api.Plugin) bool { return p.Status == "disabled" })

	original, err := os.ReadFile(probeBinary(t))
	if err != nil {
		t.Fatal(err)
	}
	bin := filepath.Join(cache, "probe", "bin", runtime.GOOS+"-"+runtime.GOARCH)
	asServerUser(t, cache, fmt.Sprintf("printf junk > %s", bin))
	apitest.Eventually(t, 10*time.Second, "the damaged binary to be refilled", func() (bool, string) {
		got, err := os.ReadFile(bin)
		return err == nil && bytes.Equal(got, original), fmt.Sprintf("the binary holds %d bytes (error %v), want the original", len(got), err)
	})
}

func TestWithoutGitHubAnInstalledPluginIsUnavailable(t *testing.T) {
	t.Parallel()
	setEnv(t, "PLUGINS_DIR", "")
	cache := backupFolder(t)
	setEnv(t, "PLUGIN_CACHE_DIR", cache)
	g := fakeGitHub(t)
	g.release("grodt-app/plugin-probe", "v1.0.0", false, asset{"probe-v1.0.0.tar.gz", probeArchive(t, "1.0.0")})
	db := dbtest.New(t)
	first := startServer(t, db)
	adam := apitest.NewClient(t, first.URL)
	setUp(t, first, adam)
	installFromGitHub(t, adam, g, "grodt-app/plugin-probe", "v1.0.0")
	waitForPlugin(t, adam, "probe", 10*time.Second, func(p api.Plugin) bool { return p.Status == "disabled" })

	first.stop()
	asServerUser(t, cache, fmt.Sprintf("rm -rf %s", filepath.Join(cache, "probe")))
	g.down()
	second := startServer(t, db)
	adam = newClientAs(t, second, "Adam", apitest.Password)
	waitForPlugin(t, adam, "probe", 10*time.Second, func(p api.Plugin) bool {
		return p.Status == "unavailable" && p.Error != nil && strings.HasPrefix(*p.Error, "Not available on this server: ")
	})
	health := apitest.Must[api.Health](adam, "GET", "/api/v1/health", nil, http.StatusOK)
	if health.Status != "ok" || health.UnavailablePlugins != 1 {
		t.Errorf("health = %+v, want ok with one unavailable plugin", health)
	}
}

func TestAChangedFileIsNeverUnpacked(t *testing.T) {
	t.Parallel()
	setEnv(t, "PLUGINS_DIR", "")
	cache := backupFolder(t)
	setEnv(t, "PLUGIN_CACHE_DIR", cache)
	g := fakeGitHub(t)
	g.release("grodt-app/plugin-probe", "v1.0.0", false, asset{"probe-v1.0.0.tar.gz", probeArchive(t, "1.0.0")})
	db := dbtest.New(t)
	first := startServer(t, db)
	adam := apitest.NewClient(t, first.URL)
	setUp(t, first, adam)
	installFromGitHub(t, adam, g, "grodt-app/plugin-probe", "v1.0.0")
	waitForPlugin(t, adam, "probe", 10*time.Second, func(p api.Plugin) bool { return p.Status == "disabled" })

	first.stop()
	asServerUser(t, cache, fmt.Sprintf("rm -rf %s", filepath.Join(cache, "probe")))
	changed := withExtraFile(t, probeArchive(t, "1.0.0"), "probe/extra.txt", []byte("other bytes"))
	g.replace("grodt-app/plugin-probe", "v1.0.0", "probe-v1.0.0.tar.gz", changed)
	second := startServer(t, db)
	adam = newClientAs(t, second, "Adam", apitest.Password)
	want := "The release's file changed since it was installed: update or remove the plugin."
	waitForPlugin(t, adam, "probe", 10*time.Second, func(p api.Plugin) bool {
		return p.Status == "unavailable" && p.Error != nil && strings.HasPrefix(*p.Error, want)
	})
	if _, err := os.Stat(filepath.Join(cache, "probe")); !os.IsNotExist(err) {
		t.Errorf("the cache holds probe, though its file changed: %v", err)
	}
}

func TestAMismatchedCopyInTheCacheDoesNotRun(t *testing.T) {
	t.Parallel()
	setEnv(t, "PLUGINS_DIR", "")
	cache := backupFolder(t)
	setEnv(t, "PLUGIN_CACHE_DIR", cache)
	g := fakeGitHub(t)
	g.release("grodt-app/plugin-probe", "v1.0.0", false, asset{"probe-v1.0.0.tar.gz", probeArchive(t, "1.0.0")})
	db := dbtest.New(t)
	first := startServer(t, db)
	adam := apitest.NewClient(t, first.URL)
	setUp(t, first, adam)
	installFromGitHub(t, adam, g, "grodt-app/plugin-probe", "v1.0.0")
	waitForPlugin(t, adam, "probe", 10*time.Second, func(p api.Plugin) bool { return p.Status == "disabled" })
	enable(t, adam, "probe")
	callWhoami(t, adam, "probe", nil)

	// The cache copy is not the installed one: its manifest changed while the server was stopped, so it must not run, and
	// without GitHub the sync cannot refill it.
	first.stop()
	asServerUser(t, cache, fmt.Sprintf(`sed -i 's/"1.0.0"/"9.9.9"/' %s`, filepath.Join(cache, "probe", "manifest.json")))
	g.down()
	second := startServer(t, db)
	adam = newClientAs(t, second, "Adam", apitest.Password)
	waitForPlugin(t, adam, "probe", 10*time.Second, func(p api.Plugin) bool {
		return p.Status == "unavailable" && p.Error != nil && strings.HasPrefix(*p.Error, "Not available on this server: ")
	})

	// No process answers for it: the route says what it says for a plugin that is enabled but not running.
	adam.WantError(t, "POST", "/api/v1/plugins/probe/routes/whoami", nil, http.StatusServiceUnavailable, "plugin_unavailable", "")
}

func TestAnInstallAlsoInThePluginFolderIsNotDownloadedAgain(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	cache := backupFolder(t)
	setEnv(t, "PLUGIN_CACHE_DIR", cache)
	g := fakeGitHub(t)
	g.release("grodt-app/plugin-probe", "v1.0.0", false, asset{"probe-v1.0.0.tar.gz", probeArchive(t, "1.0.0")})
	_, adam := start(t)
	installFromGitHub(t, adam, g, "grodt-app/plugin-probe", "v1.0.0")
	waitForPlugin(t, adam, "probe", 10*time.Second, func(p api.Plugin) bool { return p.Status == "disabled" })
	before := g.downloads("grodt-app/plugin-probe", "v1.0.0")

	// The folder was empty at first, and gets a copy of the plugin after the install: the install is still present, so
	// the sync must not download it again.
	installProbe(t, dir, "probe")
	item := waitForPlugin(t, adam, "probe", 10*time.Second, func(p api.Plugin) bool {
		return p.Status == "invalid" && p.Error != nil && strings.HasPrefix(*p.Error, "Installed twice: remove one.")
	})
	apitest.Equal(t, "probe in both roots", item.Source.Kind, "both")
	time.Sleep(3 * time.Second) // several syncs
	if after := g.downloads("grodt-app/plugin-probe", "v1.0.0"); after != before {
		t.Errorf("the install was downloaded %d times after the folder copy appeared, want the %d of the install", after, before)
	}
}

func TestAPluginNoLongerInstalledLeavesTheCache(t *testing.T) {
	t.Parallel()
	setEnv(t, "PLUGINS_DIR", "")
	cache := backupFolder(t)
	setEnv(t, "PLUGIN_CACHE_DIR", cache)
	installProbe(t, cache, "probe")
	openToServer(t, filepath.Join(cache, "probe"))
	if err := os.WriteFile(filepath.Join(cache, "probe", ".grodt-install"), nil, 0o644); err != nil {
		t.Fatal(err)
	}
	_, adam := start(t)
	apitest.Eventually(t, 10*time.Second, "the cache to lose the folder no install names", func() (bool, string) {
		_, err := os.Stat(filepath.Join(cache, "probe"))
		return os.IsNotExist(err), fmt.Sprintf("its folder is still there (error %v)", err)
	})

	// A folder someone put in the cache by hand has no marker and is left alone.
	installProbe(t, cache, "probe")
	openToServer(t, filepath.Join(cache, "probe"))
	item := waitForPlugin(t, adam, "probe", 10*time.Second, func(p api.Plugin) bool { return p.Status == "disabled" })
	apitest.Equal(t, "the hand-made probe's source", item.Source.Kind, "cache")
	time.Sleep(3 * time.Second) // several syncs
	if _, err := os.Stat(filepath.Join(cache, "probe", "manifest.json")); err != nil {
		t.Errorf("the hand-made probe was removed from the cache: %v", err)
	}
}
