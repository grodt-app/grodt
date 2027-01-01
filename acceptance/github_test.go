package acceptance

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"io/fs"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
)

// The fake GitHub API the install tests ask instead of github.com (GRODT_TEST_GITHUB_URL): a repository's releases, each
// with asset files whose ids the fake gives, a repository that a token must read, and the plugin directory's tagged
// repositories with their manifests.
type gitHub struct {
	mu        sync.Mutex
	server    *httptest.Server
	releases  map[string][]*gitHubRelease // by owner/name, in the order added
	ids       map[string]int64            // by owner/name, the repository's GitHub number
	tokens    map[string]string           // by owner/name, the token it needs
	assets    map[int64][]byte            // by the id this fake gave the asset
	nextID    int64
	offline   bool              // set by down: every request answers 503
	download  map[string]int    // by "repo tag", how many times an asset of that release was downloaded
	tagged    map[string]bool   // by owner/name, the repositories the search lists
	manifests map[string]string // by owner/name, the repository's grodt-plugin.yaml
}

// gitHubRelease is one release of the fake: its tag, its name, its notes, whether it is a prerelease and its assets.
type gitHubRelease struct {
	tag        string
	name       string
	body       string
	prerelease bool
	assets     []gitHubAsset
}

// gitHubAsset is one file of a fake release, with the id the fake gave it.
type gitHubAsset struct {
	id   int64
	name string
	body []byte
}

// asset is a file a test adds to a fake release: its name and bytes.
type asset struct {
	name string
	body []byte
}

// fakeGitHub starts a fake GitHub API and points the servers the test starts at it, with GRODT_TEST_GITHUB_URL; it
// closes when the test ends.
func fakeGitHub(t *testing.T) *gitHub {
	t.Helper()
	g := &gitHub{releases: map[string][]*gitHubRelease{}, ids: map[string]int64{}, tokens: map[string]string{},
		assets: map[int64][]byte{}, download: map[string]int{}, tagged: map[string]bool{}, manifests: map[string]string{}}
	g.server = httptest.NewServer(http.HandlerFunc(g.serve))
	t.Cleanup(g.server.Close)
	setEnv(t, "GRODT_TEST_GITHUB_URL", g.server.URL)
	return g
}

// down makes the fake answer 503 to every request, as GitHub being down does.
func (g *gitHub) down() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.offline = true
}

// downloads returns how many times an asset of repo's release tag was downloaded.
func (g *gitHub) downloads(repo, tag string) int {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.download[repo+" "+tag]
}

// release adds a release to repo with tag, named by the tag, whose files are assets. The repository gets its number
// with its first release.
func (g *gitHub) release(repo, tag string, prerelease bool, files ...asset) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if _, ok := g.ids[repo]; !ok {
		g.nextID++
		g.ids[repo] = g.nextID
	}
	release := &gitHubRelease{tag: tag, name: tag, prerelease: prerelease}
	for _, file := range files {
		release.assets = append(release.assets, g.addAsset(file))
	}
	g.releases[repo] = append(g.releases[repo], release)
}

// list marks repo as tagged grodt-plugin, so that the search lists it, with manifest as its grodt-plugin.yaml when it
// is not empty.
func (g *gitHub) list(repo, manifest string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.tagged[repo] = true
	if manifest != "" {
		g.manifests[repo] = manifest
	}
}

// private makes repo answer 404 unless a request carries the token.
func (g *gitHub) private(repo, token string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.tokens[repo] = token
}

// reregister gives repo a new number, as when its name was freed and someone else registered it.
func (g *gitHub) reregister(repo string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.nextID++
	g.ids[repo] = g.nextID
}

// replace makes the asset name of repo's release tag serve body from now on.
func (g *gitHub) replace(repo, tag, name string, body []byte) {
	g.mu.Lock()
	defer g.mu.Unlock()
	for _, release := range g.releases[repo] {
		if release.tag != tag {
			continue
		}
		for i := range release.assets {
			if release.assets[i].name == name {
				release.assets[i].body = body
				g.assets[release.assets[i].id] = body
				return
			}
		}
		release.assets = append(release.assets, g.addAsset(asset{name: name, body: body}))
		return
	}
}

// addAsset copies file into the fake and returns it with a new id.
func (g *gitHub) addAsset(file asset) gitHubAsset {
	g.nextID++
	g.assets[g.nextID] = file.body
	return gitHubAsset{id: g.nextID, name: file.name, body: file.body}
}

// releaseJSON is GitHub's release, with the fields the core reads.
type releaseJSON struct {
	TagName     string      `json:"tag_name"`
	Name        string      `json:"name"`
	Body        string      `json:"body"`
	Draft       bool        `json:"draft"`
	Prerelease  bool        `json:"prerelease"`
	PublishedAt string      `json:"published_at"`
	Assets      []assetJSON `json:"assets"`
}

// assetJSON is GitHub's asset, with the fields the core reads.
type assetJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// repoJSON is GitHub's repository, with the fields the core reads.
type repoJSON struct {
	ID int64 `json:"id"`
}

// json returns the release as GitHub's answer holds it.
func (r *gitHubRelease) json() releaseJSON {
	assets := make([]assetJSON, len(r.assets))
	for i, a := range r.assets {
		assets[i] = assetJSON{ID: a.id, Name: a.name, Size: int64(len(a.body))}
	}
	return releaseJSON{TagName: r.tag, Name: r.name, Body: r.body, Prerelease: r.prerelease,
		PublishedAt: time.Now().UTC().Format(time.RFC3339), Assets: assets}
}

// serve answers GitHub's REST API: the plugin search, a repository's manifest, its releases, a release by its tag, and
// an asset's bytes.
func (g *gitHub) serve(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()
	if g.offline {
		http.Error(w, `{"message":"Service Unavailable"}`, http.StatusServiceUnavailable)
		return
	}
	if r.URL.Path == "/search/repositories" {
		repos := make([]string, 0, len(g.tagged))
		for repo := range g.tagged {
			repos = append(repos, repo)
		}
		sort.Slice(repos, func(i, j int) bool {
			_, a, _ := strings.Cut(repos[i], "/")
			_, b, _ := strings.Cut(repos[j], "/")
			return a < b
		})
		items := make([]map[string]any, len(repos))
		for i, repo := range repos {
			_, name, _ := strings.Cut(repo, "/")
			items[i] = map[string]any{"full_name": repo, "name": name, "description": "", "archived": false}
		}
		writeFakeJSON(w, map[string]any{"total_count": len(items), "items": items})
		return
	}
	parts := strings.Split(strings.TrimPrefix(r.URL.Path, "/"), "/")
	if len(parts) < 3 || parts[0] != "repos" {
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
		return
	}
	repo := parts[1] + "/" + parts[2]
	if token, ok := g.tokens[repo]; ok && r.Header.Get("Authorization") != "Bearer "+token {
		// A request with no token reads nothing, as GitHub hides a private repository; a wrong one is refused.
		if r.Header.Get("Authorization") != "" {
			http.Error(w, `{"message":"Bad credentials"}`, http.StatusUnauthorized)
		} else {
			http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
		}
		return
	}
	if len(parts) == 5 && parts[3] == "contents" && parts[4] == "grodt-plugin.yaml" {
		manifest, ok := g.manifests[repo]
		if !ok {
			http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
			return
		}
		io.WriteString(w, manifest)
		return
	}
	releases, ok := g.releases[repo]
	if !ok {
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
		return
	}
	switch {
	case len(parts) == 3:
		writeFakeJSON(w, repoJSON{ID: g.ids[repo]})
	case len(parts) == 4 && parts[3] == "releases":
		out := make([]releaseJSON, len(releases))
		for i, release := range releases {
			out[i] = release.json()
		}
		writeFakeJSON(w, out)
	case len(parts) == 6 && parts[3] == "releases" && parts[4] == "tags":
		for _, release := range releases {
			if release.tag == parts[5] {
				writeFakeJSON(w, release.json())
				return
			}
		}
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
	case len(parts) == 6 && parts[3] == "releases" && parts[4] == "assets":
		id, err := strconv.ParseInt(parts[5], 10, 64)
		body, ok := g.assets[id]
		if err != nil || !ok {
			http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
			return
		}
		for _, release := range releases {
			downloaded := false
			for _, a := range release.assets {
				if a.id == id {
					downloaded = true
					break
				}
			}
			if downloaded {
				g.download[repo+" "+release.tag]++
				break
			}
		}
		w.Header().Set("Content-Type", "application/octet-stream")
		w.Write(body)
	default:
		http.Error(w, `{"message":"Not Found"}`, http.StatusNotFound)
	}
}

// writeFakeJSON answers body as JSON.
func writeFakeJSON(w http.ResponseWriter, body any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(body)
}

// installFromGitHub previews the release tag of repo with the fake g and installs it as c's user, and fails the test
// unless Grodt answers 201.
func installFromGitHub(t *testing.T, c *client, g *gitHub, repo, tag string) {
	t.Helper()
	status, p := previewOf(t, c, api.PluginPreviewRequest{Repo: repo, Tag: tag})
	if status != http.StatusOK {
		t.Fatalf("previewing %s %s = %d, want 200", repo, tag, status)
	}
	if status, _ := installOf(t, c, api.PluginInstallRequest{Repo: repo, Tag: tag, SHA256: p.SHA256}); status != http.StatusCreated {
		t.Fatalf("installing %s %s = %d, want 201", repo, tag, status)
	}
}

// probeArchive returns a tar.gz of the probe plugin's folder, whose manifest's version is version.
func probeArchive(t *testing.T, version string) []byte {
	return probeArchiveAs(t, "probe", version)
}

// probeArchiveAs is probeArchive with the plugin's id, and the folder in the archive, named id.
func probeArchiveAs(t *testing.T, id, version string) []byte {
	return probeArchiveEdited(t, id, version, nil)
}

// probeArchiveEdited is probeArchiveAs whose manifest edit changes before the archive is made, as an update's does.
func probeArchiveEdited(t *testing.T, id, version string, edit func(m map[string]any)) []byte {
	t.Helper()
	dir := t.TempDir()
	folder := installProbe(t, dir, "probe")
	if id != "probe" {
		renamed := filepath.Join(dir, id)
		if err := os.Rename(folder, renamed); err != nil {
			t.Fatal(err)
		}
		folder = renamed
	}
	editManifest(t, folder, func(m map[string]any) {
		m["id"] = id
		m["version"] = version
		if edit != nil {
			edit(m)
		}
	})
	return tarFolder(t, dir, id)
}

// tarFolder returns dir/folder as a gzip-compressed tar whose entries are named folder/….
func tarFolder(t testing.TB, dir, folder string) []byte {
	t.Helper()
	var buf bytes.Buffer
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	err := filepath.WalkDir(filepath.Join(dir, folder), func(name string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(dir, name)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		hdr, err := tar.FileInfoHeader(info, "")
		if err != nil {
			return err
		}
		hdr.Name = filepath.ToSlash(rel)
		if d.IsDir() {
			hdr.Name += "/"
		}
		if err := tw.WriteHeader(hdr); err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		f, err := os.Open(name)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(tw, f)
		return err
	})
	if err != nil {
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
