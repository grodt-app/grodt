package acceptance

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// The daily check for a newer release of a plugin installed from GitHub, and updating to it, with the install's token
// replaced or removed.

func TestTheDailyCheckOffersANewerRelease(t *testing.T) {
	t.Parallel()
	setEnv(t, "PLUGINS_DIR", "")
	setEnv(t, "PLUGIN_CACHE_DIR", backupFolder(t))
	apitest.WithTestJobs(t, envSetter(t))
	g := fakeGitHub(t)
	g.release("grodt-app/plugin-probe", "v1.0.0", false, asset{"probe-v1.0.0.tar.gz", probeArchive(t, "1.0.0")})
	_, adam := start(t)
	installFromGitHub(t, adam, g, "grodt-app/plugin-probe", "v1.0.0")

	g.release("grodt-app/plugin-probe", "v1.1.0", false, asset{"probe-v1.1.0.tar.gz", probeArchive(t, "1.1.0")})
	g.release("grodt-app/plugin-probe", "v1.2.0-rc.1", true, asset{"probe-v1.2.0-rc.1.tar.gz", probeArchive(t, "1.2.0-rc.1")})
	const summary = "Checked 1 plugins: 1 updates available."
	apitest.WaitIdle(t, adam, "plugin-updates")
	apitest.WaitForRun(t, adam, "plugin-updates", apitest.RunNow(t, adam, "plugin-updates", http.StatusCreated).ID, "succeeded",
		func(r api.JobRun) bool { return r.State == "succeeded" && apitest.Text(r.Summary) == summary })

	source := pluginStatus(t, adam, "probe").Source
	if apitest.Text(source.LatestTag) != "v1.1.0" || apitest.Text(source.LatestVersion) != "1.1.0" || source.CheckError != nil {
		t.Errorf("probe's source after the daily check = %+v, want v1.1.0 and no error", source)
	}
}

func TestAnUpdateRunsTheNewVersion(t *testing.T) {
	t.Parallel()
	setEnv(t, "PLUGINS_DIR", "")
	setEnv(t, "PLUGIN_CACHE_DIR", backupFolder(t))
	apitest.WithTestJobs(t, envSetter(t))
	g := fakeGitHub(t)
	g.release("grodt-app/plugin-probe", "v1.0.0", false, asset{"probe-v1.0.0.tar.gz", probeArchive(t, "1.0.0")})
	_, adam := start(t)
	installFromGitHub(t, adam, g, "grodt-app/plugin-probe", "v1.0.0")
	waitForPlugin(t, adam, "probe", 10*time.Second, func(p api.Plugin) bool { return p.Status == "disabled" })
	enable(t, adam, "probe")
	before := callWhoami(t, adam, "probe", nil)
	g.release("grodt-app/plugin-probe", "v1.1.0", false, asset{"probe-v1.1.0.tar.gz", probeArchive(t, "1.1.0")})
	releases := apitest.Must[api.PluginReleases](adam, "POST", "/api/v1/plugin-installs/probe/releases", nil, http.StatusOK)
	if releases.Repo != "grodt-app/plugin-probe" || len(releases.Releases) != 1 || releases.Releases[0].Tag != "v1.1.0" {
		t.Fatalf("probe's newer releases = %+v, want v1.1.0 only", releases)
	}

	p := apitest.Must[api.PluginPreview](adam, "POST", "/api/v1/plugin-installs/probe/preview", api.PluginUpdateRequest{Tag: "v1.1.0"}, http.StatusOK)
	if p.Version != "1.1.0" || p.Added != nil {
		t.Errorf("the preview of probe v1.1.0 = %+v, want 1.1.0 with nothing added", p)
	}
	updated := apitest.Must[api.PluginInstall](adam, "POST", "/api/v1/plugin-installs/probe/update", api.PluginUpdateInstallRequest{Tag: "v1.1.0",
		SHA256: p.SHA256}, http.StatusOK)
	apitest.Equal(t, "the update", updated, api.PluginInstall{ID: "probe", Repo: "grodt-app/plugin-probe", Tag: "v1.1.0", Version: "1.1.0"})

	waitUntilGone(t, before.PID, "its plugin was updated")
	item := waitForPlugin(t, adam, "probe", 5*time.Second, func(p api.Plugin) bool {
		return p.Status == "running" && p.Version != nil && *p.Version == "1.1.0"
	})
	if after := callWhoami(t, adam, "probe", nil); after.PID == before.PID {
		t.Errorf("the probe still answers from process %d, want a new process after the update", before.PID)
	}
	if apitest.Text(item.Source.Tag) != "v1.1.0" || item.Source.LatestTag != nil {
		t.Errorf("probe's source after the update = %+v, want the tag v1.1.0 and no newer release", item.Source)
	}
}

func TestAnUpdateRefusesAnOlderOrTheSameVersion(t *testing.T) {
	t.Parallel()
	setEnv(t, "PLUGINS_DIR", "")
	setEnv(t, "PLUGIN_CACHE_DIR", backupFolder(t))
	apitest.WithTestJobs(t, envSetter(t))
	g := fakeGitHub(t)
	g.release("grodt-app/plugin-probe", "v1.0.0", false, asset{"probe-v1.0.0.tar.gz", probeArchive(t, "1.0.0")})
	g.release("grodt-app/plugin-probe", "v0.9.0", false, asset{"probe-v0.9.0.tar.gz", probeArchive(t, "0.9.0")})
	g.release("grodt-app/plugin-probe", "v1.1.0", false, asset{"other-v1.1.0.tar.gz", probeArchiveAs(t, "other", "1.1.0")})
	_, adam := start(t)
	installFromGitHub(t, adam, g, "grodt-app/plugin-probe", "v1.0.0")

	for _, tag := range []string{"v0.9.0", "v1.0.0"} {
		adam.WantInvalid(t, "POST", "/api/v1/plugin-installs/probe/preview", api.PluginUpdateRequest{Tag: tag},
			"tag", "Choose a version newer than the installed v1.0.0.")
	}
	adam.WantInvalid(t, "POST", "/api/v1/plugin-installs/probe/preview", api.PluginUpdateRequest{Tag: "v1.1.0"},
		"tag", "This release holds the plugin other, not probe.")
}

func TestAnUpdateIsRefusedFromARepositoryThatTookTheName(t *testing.T) {
	t.Parallel()
	setEnv(t, "PLUGINS_DIR", "")
	setEnv(t, "PLUGIN_CACHE_DIR", backupFolder(t))
	apitest.WithTestJobs(t, envSetter(t))
	g := fakeGitHub(t)
	g.release("grodt-app/plugin-probe", "v1.0.0", false, asset{"probe-v1.0.0.tar.gz", probeArchive(t, "1.0.0")})
	_, adam := start(t)
	installFromGitHub(t, adam, g, "grodt-app/plugin-probe", "v1.0.0")
	g.release("grodt-app/plugin-probe", "v1.1.0", false, asset{"probe-v1.1.0.tar.gz", probeArchive(t, "1.1.0")})
	g.reregister("grodt-app/plugin-probe")

	const message = "grodt-app/plugin-probe on GitHub is no longer the repository this plugin was installed from. " +
		"To go on, remove the plugin and install it again from a repository you trust."
	adam.WantInvalid(t, "POST", "/api/v1/plugin-installs/probe/releases", nil, "repo", message)
	adam.WantInvalid(t, "POST", "/api/v1/plugin-installs/probe/preview", api.PluginUpdateRequest{Tag: "v1.1.0"}, "tag", message)
	const summary = "Checked 1 plugins: 0 updates available."
	apitest.WaitIdle(t, adam, "plugin-updates")
	apitest.WaitForRun(t, adam, "plugin-updates", apitest.RunNow(t, adam, "plugin-updates", http.StatusCreated).ID, "succeeded",
		func(r api.JobRun) bool { return r.State == "succeeded" && apitest.Text(r.Summary) == summary })
	source := pluginStatus(t, adam, "probe").Source
	if apitest.Text(source.CheckError) != "Couldn't check for updates: "+message || source.LatestTag != nil {
		t.Errorf("probe's source after the daily check = %+v, want the refusal and no newer release", source)
	}
}

func TestAnUpdateThatAsksForMoreWaits(t *testing.T) {
	t.Parallel()
	setEnv(t, "PLUGINS_DIR", "")
	setEnv(t, "PLUGIN_CACHE_DIR", backupFolder(t))
	apitest.WithTestJobs(t, envSetter(t))
	g := fakeGitHub(t)
	g.release("grodt-app/plugin-probe", "v1.0.0", false, asset{"probe-v1.0.0.tar.gz", probeArchive(t, "1.0.0")})
	_, adam := start(t)
	installFromGitHub(t, adam, g, "grodt-app/plugin-probe", "v1.0.0")
	waitForPlugin(t, adam, "probe", 10*time.Second, func(p api.Plugin) bool { return p.Status == "disabled" })
	enable(t, adam, "probe")

	g.release("grodt-app/plugin-probe", "v1.1.0", false, asset{"probe-v1.1.0.tar.gz",
		probeArchiveEdited(t, "probe", "1.1.0", func(m map[string]any) {
			m["settings"] = map[string]any{"extra": map[string]any{"label": "Extra"}}
		})})
	p := apitest.Must[api.PluginPreview](adam, "POST", "/api/v1/plugin-installs/probe/preview", api.PluginUpdateRequest{Tag: "v1.1.0"}, http.StatusOK)
	if p.Added == nil || !slices.Equal(p.Added.Settings, []string{"extra"}) {
		t.Errorf("the preview of probe v1.1.0 asks for %+v, want the setting extra", p.Added)
	}
	adam.Want("POST", "/api/v1/plugin-installs/probe/update", api.PluginUpdateInstallRequest{Tag: "v1.1.0",
		SHA256: p.SHA256}, http.StatusOK)

	item := waitForPlugin(t, adam, "probe", 5*time.Second, func(p api.Plugin) bool {
		return p.Status == "unconfirmed"
	})
	if item.Added == nil || !slices.Equal(item.Added.Settings, []string{"extra"}) {
		t.Errorf("the updated probe asks for %+v, want the setting extra", item.Added)
	}
}

// TestABrokenInstallStillUpdates is the way out of a broken install: an update needs only the install's row, never the
// installed copy, which may be for an older plugin API or missing from the cache.
func TestABrokenInstallStillUpdates(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name    string
		breakIt func(t *testing.T, folder string)
	}{
		{"its manifest is for an older plugin API", func(t *testing.T, folder string) {
			editManifest(t, folder, func(m map[string]any) { m["apiVersion"] = 1 })
		}},
		{"it is not in the cache", func(t *testing.T, folder string) {
			if err := os.RemoveAll(folder); err != nil {
				t.Fatal(err)
			}
		}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			cache := backupFolder(t)
			setEnv(t, "PLUGINS_DIR", "")
			setEnv(t, "PLUGIN_CACHE_DIR", cache)
			apitest.WithTestJobs(t, envSetter(t))
			g := fakeGitHub(t)
			g.release("grodt-app/plugin-probe", "v1.0.0", false, asset{"probe-v1.0.0.tar.gz", probeArchive(t, "1.0.0")})
			_, adam := start(t)
			installFromGitHub(t, adam, g, "grodt-app/plugin-probe", "v1.0.0")
			waitForPlugin(t, adam, "probe", 10*time.Second, func(p api.Plugin) bool { return p.Status == "disabled" })
			// The release's file changes, so that the sync cannot put the installed copy back.
			g.replace("grodt-app/plugin-probe", "v1.0.0", "probe-v1.0.0.tar.gz", probeArchive(t, "1.0.0-changed"))
			// Against the image, the cache's files are its user's: open them to this run's user first.
			if err := cacheWritable(cache); err != nil {
				t.Fatal(err)
			}
			c.breakIt(t, filepath.Join(cache, "probe"))

			g.release("grodt-app/plugin-probe", "v1.1.0", false, asset{"probe-v1.1.0.tar.gz", probeArchive(t, "1.1.0")})
			p := apitest.Must[api.PluginPreview](adam, "POST", "/api/v1/plugin-installs/probe/preview",
				api.PluginUpdateRequest{Tag: "v1.1.0"}, http.StatusOK)
			adam.Want("POST", "/api/v1/plugin-installs/probe/update", api.PluginUpdateInstallRequest{Tag: "v1.1.0",
				SHA256: p.SHA256}, http.StatusOK)
			waitForPlugin(t, adam, "probe", 10*time.Second, func(p api.Plugin) bool {
				return p.Status == "disabled" && apitest.Text(p.Version) == "1.1.0"
			})
		})
	}
}

func TestARefusedTokenShowsOnTheItem(t *testing.T) {
	t.Parallel()
	const good = "t0k-good-for-tests"
	setEnv(t, "PLUGINS_DIR", "")
	setEnv(t, "PLUGIN_CACHE_DIR", backupFolder(t))
	apitest.WithTestJobs(t, envSetter(t))
	g := fakeGitHub(t)
	g.release("grodt-app/plugin-probe", "v1.0.0", false, asset{"probe-v1.0.0.tar.gz", probeArchive(t, "1.0.0")})
	g.private("grodt-app/plugin-probe", good)
	_, adam := start(t)
	p := apitest.Must[api.PluginPreview](adam, "POST", "/api/v1/plugin-installs/preview",
		api.PluginPreviewRequest{Repo: "grodt-app/plugin-probe", Tag: "v1.0.0", Token: good}, http.StatusOK)
	adam.Want("POST", "/api/v1/plugin-installs", api.PluginInstallRequest{Repo: "grodt-app/plugin-probe", Tag: "v1.0.0",
		Token: good, SHA256: p.SHA256, Password: apitest.Password}, http.StatusCreated)

	adam.Want("PUT", "/api/v1/plugin-installs/probe/token", api.PluginTokenRequest{Token: "bad",
		Password: apitest.Password}, http.StatusNoContent)
	// A wrong password changes nothing.
	adam.WantInvalid(t, "PUT", "/api/v1/plugin-installs/probe/token",
		api.PluginTokenRequest{Token: "other", Password: "not-the-password"}, "password", "This is not your password.")

	const summary = "Checked 1 plugins: 0 updates available."
	apitest.WaitIdle(t, adam, "plugin-updates")
	apitest.WaitForRun(t, adam, "plugin-updates", apitest.RunNow(t, adam, "plugin-updates", http.StatusCreated).ID, "succeeded",
		func(r api.JobRun) bool { return r.State == "succeeded" && apitest.Text(r.Summary) == summary })
	source := pluginStatus(t, adam, "probe").Source
	if apitest.Text(source.CheckError) != "Couldn't check for updates: GitHub refused the token." || !source.TokenSet {
		t.Errorf("probe's source with a refused token = %+v, want the error and the token set", source)
	}

	// An empty token removes it.
	adam.Want("PUT", "/api/v1/plugin-installs/probe/token", api.PluginTokenRequest{Password: apitest.Password}, http.StatusNoContent)
	if source := pluginStatus(t, adam, "probe").Source; source.TokenSet {
		t.Errorf("probe's source after its token was removed = %+v, want no token", source)
	}
}
