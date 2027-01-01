package acceptance

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// previewOf asks for the preview of req as c's user and returns its status and answer.
func previewOf(t *testing.T, c *client, req api.PluginPreviewRequest) (int, api.PluginPreview) {
	t.Helper()
	var p api.PluginPreview
	return c.Do("POST", "/api/v1/plugin-installs/preview", req, &p), p
}

// installOf installs the previewed release as c's user and returns its status and answer.
func installOf(t *testing.T, c *client, req api.PluginInstallRequest) (int, api.PluginInstall) {
	t.Helper()
	var installed api.PluginInstall
	return c.Do("POST", "/api/v1/plugin-installs", req, &installed), installed
}

// wantNothingInstalled fails the test when the scanner lists the plugin id within 3 s, or when the cache holds its
// folder: an install that unpacked but left no row must not pass for one that unpacked nothing.
func wantNothingInstalled(t *testing.T, c *client, cache, id string) {
	t.Helper()
	apitest.Never(t, 3*time.Second, "a refused install listed by GET /plugins", func() bool {
		for _, p := range listPlugins(t, c) {
			if p.ID == id {
				return true
			}
		}
		return false
	})
	if _, err := os.Stat(filepath.Join(cache, id)); !os.IsNotExist(err) {
		t.Fatalf("the plugin cache holds %s, though the install was refused: %v", id, err)
	}
}

func TestAUserInstallsAPluginFromGitHub(t *testing.T) {
	t.Parallel()
	setEnv(t, "PLUGINS_DIR", "")
	cache := backupFolder(t)
	setEnv(t, "PLUGIN_CACHE_DIR", cache)
	g := fakeGitHub(t)
	g.release("grodt-app/plugin-probe", "v1.1.0-rc.1", true, asset{"probe-v1.1.0-rc.1.tar.gz", probeArchive(t, "1.1.0-rc.1")})
	g.release("grodt-app/plugin-probe", "v1.0.0", false, asset{"probe-v1.0.0.tar.gz", probeArchive(t, "1.0.0")})
	_, adam := start(t)

	releases := apitest.Must[api.PluginReleases](adam, "POST", "/api/v1/plugin-installs/releases",
		api.PluginRepoRequest{Repo: "grodt-app/plugin-probe"}, http.StatusOK)
	if releases.Repo != "grodt-app/plugin-probe" || len(releases.Releases) != 2 {
		t.Fatalf("releases = %+v, want the two releases of grodt-app/plugin-probe", releases)
	}
	if r := releases.Releases[0]; r.Tag != "v1.1.0-rc.1" || r.Version != "1.1.0-rc.1" || !r.Prerelease {
		t.Errorf("the newer release = %+v, want the v1.1.0-rc.1 prerelease first", r)
	}
	if r := releases.Releases[1]; r.Tag != "v1.0.0" || r.Version != "1.0.0" || r.Prerelease {
		t.Errorf("the older release = %+v, want v1.0.0", r)
	}

	p := apitest.Must[api.PluginPreview](adam, "POST", "/api/v1/plugin-installs/preview",
		api.PluginPreviewRequest{Repo: "grodt-app/plugin-probe", Tag: "v1.0.0"}, http.StatusOK)
	if p.ID != "probe" || p.Version != "1.0.0" || p.Name != "Probe" || !regexp.MustCompile(`^[0-9a-f]{64}$`).MatchString(p.SHA256) {
		t.Errorf("preview = %+v, want the probe plugin at 1.0.0 with a SHA-256", p)
	}

	// A wrong password downloads nothing and installs nothing.
	adam.WantInvalid(t, "POST", "/api/v1/plugin-installs", api.PluginInstallRequest{Repo: "grodt-app/plugin-probe", Tag: "v1.0.0",
		SHA256: p.SHA256, Password: "not-the-password"}, "password", "This is not your password.")
	wantNothingInstalled(t, adam, cache, "probe")

	installed := apitest.Must[api.PluginInstall](adam, "POST", "/api/v1/plugin-installs", api.PluginInstallRequest{
		Repo: "grodt-app/plugin-probe", Tag: "v1.0.0", SHA256: p.SHA256, Password: apitest.Password}, http.StatusCreated)
	apitest.Equal(t, "the install", installed, api.PluginInstall{ID: "probe", Repo: "grodt-app/plugin-probe", Tag: "v1.0.0", Version: "1.0.0"})

	item := waitForPlugin(t, adam, "probe", 10*time.Second, func(p api.Plugin) bool { return p.Status == "disabled" })
	if item.Source.Kind != "github" || item.Source.Repo == nil || *item.Source.Repo != "grodt-app/plugin-probe" ||
		item.Source.Tag == nil || *item.Source.Tag != "v1.0.0" {
		t.Errorf("probe's source = %+v, want github, grodt-app/plugin-probe, v1.0.0", item.Source)
	}
	if p := enable(t, adam, "probe"); p.Status != "running" {
		t.Fatalf("enabling the installed probe = %+v, want running", p)
	}
	callWhoami(t, adam, "probe", nil)
}

func TestAPreviewSaysWhatIsWrong(t *testing.T) {
	t.Parallel()
	setEnv(t, "PLUGINS_DIR", "")
	g := fakeGitHub(t)
	g.release("grodt-app/plugin-probe", "v1.0.0", false, asset{"probe-v1.0.0.tar.gz", probeArchive(t, "1.0.0")})
	g.release("grodt-app/plugin-probe", "v1.0.1", false)
	g.release("grodt-app/plugin-probe", "v1.0.2", false, asset{"a.tar.gz", probeArchive(t, "1.0.0")},
		asset{"b.tar.gz", probeArchive(t, "1.0.0")})
	g.release("grodt-app/plugin-probe", "v1.0.3", false, asset{"plain.tar.gz", []byte("not a gzip-compressed tar")})
	g.release("grodt-app/plugin-probe", "v2.0.0", false, asset{"probe-v2.0.0.tar.gz", probeArchive(t, "1.0.0")})
	g.release("grodt-app/plugin-probe", "v1.0.4", false, asset{"evil.tar.gz", tarGzWithEntry(t, "../evil")})
	g.release("grodt-app/other", "v1.0.0", false, asset{"probe-v1.0.0.tar.gz", probeArchive(t, "1.0.0")})
	_, adam := start(t)

	for _, tc := range []struct{ name, repo, tag, field, message string }{
		{"a release with no asset", "grodt-app/plugin-probe", "v1.0.1", "tag", "No archive in this release."},
		{"a release with two archives", "grodt-app/plugin-probe", "v1.0.2", "tag", "More than one archive in this release."},
		{"a file that is no archive", "grodt-app/plugin-probe", "v1.0.3", "tag", "Not a plugin archive: it is not a gzip-compressed tar."},
		{"a manifest whose version is not the tag's", "grodt-app/plugin-probe", "v2.0.0", "tag", "This release is v2.0.0, but its manifest says 1.0.0."},
		{"an entry outside the plugin's folder", "grodt-app/plugin-probe", "v1.0.4", "tag", "Not a plugin archive: ../evil is outside the plugin's folder."},
		{"a repository that is not found", "nobody/nothing", "v1.0.0", "repo", "Not found, or the token cannot read it."},
		{"a repository that is not named as one", "not a repo", "v1.0.0", "repo", "Write it as owner/repo, or the repository's github.com address."},
		{"a tag that is no release", "grodt-app/plugin-probe", "latest", "tag", "Choose one of the repository's releases."},
	} {
		t.Run(tc.name, func(t *testing.T) {
			adam.WantInvalid(t, "POST", "/api/v1/plugin-installs/preview", api.PluginPreviewRequest{Repo: tc.repo, Tag: tc.tag}, tc.field, tc.message)
		})
	}

	// Installed already, another repository's probe is refused.
	p := apitest.Must[api.PluginPreview](adam, "POST", "/api/v1/plugin-installs/preview",
		api.PluginPreviewRequest{Repo: "grodt-app/plugin-probe", Tag: "v1.0.0"}, http.StatusOK)
	adam.Want("POST", "/api/v1/plugin-installs", api.PluginInstallRequest{Repo: "grodt-app/plugin-probe", Tag: "v1.0.0",
		SHA256: p.SHA256, Password: apitest.Password}, http.StatusCreated)
	adam.WantInvalid(t, "POST", "/api/v1/plugin-installs/preview", api.PluginPreviewRequest{Repo: "grodt-app/other", Tag: "v1.0.0"},
		"tag", "A plugin with the id probe is already installed from grodt-app/plugin-probe.")
}

func TestAPreviewRefusesAnIDInThePluginFolder(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	installProbe(t, dir, "probe")
	g := fakeGitHub(t)
	g.release("grodt-app/plugin-probe", "v1.0.0", false, asset{"probe-v1.0.0.tar.gz", probeArchive(t, "1.0.0")})
	_, adam := start(t)
	waitForPlugin(t, adam, "probe", 5*time.Second, func(p api.Plugin) bool { return p.ID != "" })

	adam.WantInvalid(t, "POST", "/api/v1/plugin-installs/preview", api.PluginPreviewRequest{Repo: "grodt-app/plugin-probe", Tag: "v1.0.0"},
		"tag", "A plugin with the id probe is in the plugin folder: remove it there first.")
}

func TestAPrivateRepositoryNeedsItsToken(t *testing.T) {
	t.Parallel()
	const token = "t0k-secret-for-tests"
	setEnv(t, "PLUGINS_DIR", "")
	g := fakeGitHub(t)
	g.release("grodt-app/plugin-probe", "v1.0.0", false, asset{"probe-v1.0.0.tar.gz", probeArchive(t, "1.0.0")})
	g.private("grodt-app/plugin-probe", token)
	_, adam := start(t)

	adam.WantInvalid(t, "POST", "/api/v1/plugin-installs/releases", api.PluginRepoRequest{Repo: "grodt-app/plugin-probe"},
		"repo", "Not found, or the token cannot read it.")
	adam.WantInvalid(t, "POST", "/api/v1/plugin-installs/preview", api.PluginPreviewRequest{Repo: "grodt-app/plugin-probe", Tag: "v1.0.0"},
		"repo", "Not found, or the token cannot read it.")
	releases := apitest.Must[api.PluginReleases](adam, "POST", "/api/v1/plugin-installs/releases",
		api.PluginRepoRequest{Repo: "grodt-app/plugin-probe", Token: token}, http.StatusOK)
	apitest.Equal(t, "the releases with the token", len(releases.Releases), 1)
	p := apitest.Must[api.PluginPreview](adam, "POST", "/api/v1/plugin-installs/preview",
		api.PluginPreviewRequest{Repo: "grodt-app/plugin-probe", Tag: "v1.0.0", Token: token}, http.StatusOK)

	status, raw, _, err := adam.Send("POST", "/api/v1/plugin-installs", api.PluginInstallRequest{Repo: "grodt-app/plugin-probe",
		Tag: "v1.0.0", Token: token, SHA256: p.SHA256, Password: apitest.Password})
	if err != nil {
		t.Fatal(err)
	}
	if status != http.StatusCreated {
		t.Fatalf("install with the token = %d, want 201: %s", status, raw)
	}
	var installed api.PluginInstall
	if err := json.Unmarshal(raw, &installed); err != nil {
		t.Fatal(err)
	}
	if !installed.TokenSet {
		t.Errorf("install with a token = %+v, want tokenSet true", installed)
	}
	if strings.Contains(string(raw), token) {
		t.Errorf("the install's answer holds the token: %s", raw)
	}
	status, raw, _, err = adam.Send("GET", "/api/v1/plugins", nil)
	if err != nil {
		t.Fatal(err)
	}
	if status != http.StatusOK {
		t.Fatalf("GET /api/v1/plugins = %d, want 200", status)
	}
	if strings.Contains(string(raw), token) {
		t.Errorf("GET /api/v1/plugins holds the token: %s", raw)
	}
}

func TestAnInstallRefusesAChangedFile(t *testing.T) {
	t.Parallel()
	setEnv(t, "PLUGINS_DIR", "")
	cache := backupFolder(t)
	setEnv(t, "PLUGIN_CACHE_DIR", cache)
	g := fakeGitHub(t)
	g.release("grodt-app/plugin-probe", "v1.0.0", false, asset{"probe-v1.0.0.tar.gz", probeArchive(t, "1.0.0")})
	_, adam := start(t)

	p := apitest.Must[api.PluginPreview](adam, "POST", "/api/v1/plugin-installs/preview",
		api.PluginPreviewRequest{Repo: "grodt-app/plugin-probe", Tag: "v1.0.0"}, http.StatusOK)
	changed := withExtraFile(t, probeArchive(t, "1.0.0"), "probe/extra.txt", []byte("other bytes"))
	g.replace("grodt-app/plugin-probe", "v1.0.0", "probe-v1.0.0.tar.gz", changed)
	status, _, e := apitest.Call[api.ErrorDetail](adam, "POST", "/api/v1/plugin-installs", api.PluginInstallRequest{Repo: "grodt-app/plugin-probe",
		Tag: "v1.0.0", SHA256: p.SHA256, Password: apitest.Password})
	if status != http.StatusConflict || e.Fields["sha256"] != "The release's file changed since the preview: look at it again." {
		t.Errorf("installing the changed file = %d %+v, want 409 on sha256", status, e)
	}
	wantNothingInstalled(t, adam, cache, "probe")
}

// tarGzWithEntry returns a gzip-compressed tar with one empty regular file named name.
func tarGzWithEntry(t *testing.T, name string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

// withExtraFile returns archive, a gzip-compressed tar, with one more regular file.
func withExtraFile(t *testing.T, archive []byte, name string, body []byte) []byte {
	t.Helper()
	gz, err := gzip.NewReader(bytes.NewReader(archive))
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	var buf bytes.Buffer
	out := gzip.NewWriter(&buf)
	tw := tar.NewWriter(out)
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		if err := tw.WriteHeader(hdr); err != nil {
			t.Fatal(err)
		}
		if _, err := io.Copy(tw, tr); err != nil {
			t.Fatal(err)
		}
	}
	if err := tw.WriteHeader(&tar.Header{Name: name, Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(body); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}
