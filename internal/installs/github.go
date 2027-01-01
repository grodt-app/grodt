package installs

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"sort"
	"strings"
	"time"
)

// GitHubAPI is GitHub's REST API.
const GitHubAPI = "https://api.github.com"

// MaxArchive is the largest archive we download: 256 MiB.
const MaxArchive = 256 << 20

// unreadableMessage is the failure of an answer from GitHub that is not JSON or lacks what it must hold.
const unreadableMessage = "GitHub's answer could not be read."

// Client reads a repository's releases from GitHub and downloads their assets. BaseURL may name another server, as
// the tests' does; HTTP may be replaced, for one that follows no redirects, for example.
type Client struct {
	BaseURL   string
	HTTP      *http.Client
	UserAgent string
}

// NewClient returns a Client of GitHub's REST API at baseURL (its trailing / trimmed, if it has one), saying version
// as Grodt's version.
func NewClient(baseURL, version string) *Client {
	return &Client{
		BaseURL:   strings.TrimSuffix(baseURL, "/"),
		HTTP:      &http.Client{Timeout: 5 * time.Minute},
		UserAgent: "grodt/" + version,
	}
}

// Asset is one file of a release, as GitHub lists it.
type Asset struct {
	ID   int64
	Name string
	Size int64
}

// FoundRepo is one repository GitHub's plugin search answers: its owner/name and the fields the directory reads.
type FoundRepo struct {
	FullName    string `json:"full_name"`
	Name        string `json:"name"`
	Description string `json:"description"`
	Archived    bool   `json:"archived"`
}

// Release is one release of a repository, with its tag read as a version. Notes is the release's text; Prerelease is
// GitHub's flag or a prerelease version, whichever says so.
type Release struct {
	Tag         string
	Version     string
	Name        string
	Notes       string
	Prerelease  bool
	PublishedAt time.Time
	Assets      []Asset
}

// The failures of a request, with the message the server shows the user.
var (
	errNotFound     = &Error{Message: "Not found, or the token cannot read it."}
	errRefused      = &Error{Message: "GitHub refused the token."}
	errRateLimit    = &Error{Message: "GitHub's rate limit is reached: try again later, or add a token."}
	errUnreachable  = &Error{Message: "GitHub could not be reached."}
	errNoArchive    = &Error{Message: "No archive in this release."}
	errManyArchives = &Error{Message: "More than one archive in this release."}
	errLargeArchive = &Error{Message: "The archive is larger than 256 MB."}
)

// repoJSON is GitHub's repository, with the fields we read. Unknown fields are ignored: this is not our API.
type repoJSON struct {
	ID int64 `json:"id"`
}

// releaseJSON is GitHub's release, with the fields we read. Unknown fields are ignored: this is not our API.
type releaseJSON struct {
	TagName     string      `json:"tag_name"`
	Name        string      `json:"name"`
	Body        string      `json:"body"`
	Draft       bool        `json:"draft"`
	Prerelease  bool        `json:"prerelease"`
	PublishedAt time.Time   `json:"published_at"`
	Assets      []assetJSON `json:"assets"`
}

// assetJSON is GitHub's asset, with the fields we read.
type assetJSON struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
	Size int64  `json:"size"`
}

// release returns r as a Release of version.
func (r releaseJSON) release(version string) Release {
	assets := make([]Asset, len(r.Assets))
	for i, a := range r.Assets {
		assets[i] = Asset(a)
	}
	return Release{
		Tag:         r.TagName,
		Version:     version,
		Name:        r.Name,
		Notes:       r.Body,
		Prerelease:  r.Prerelease || Prerelease(version),
		PublishedAt: r.PublishedAt,
		Assets:      assets,
	}
}

// RepoID returns GitHub's number of owner/name, the number that stays with a repository when it is renamed or moved,
// with the token when it is not empty. An answer without a number above 0 is a failure.
func (c *Client) RepoID(ctx context.Context, owner, name, token string) (int64, error) {
	var r repoJSON
	if err := c.get(ctx, fmt.Sprintf("%s/repos/%s/%s", c.BaseURL, owner, name), token, &r); err != nil {
		return 0, err
	}
	if r.ID <= 0 {
		return 0, &Error{Message: unreadableMessage}
	}
	return r.ID, nil
}

// Releases returns the newest release of owner/name first, from GitHub's newest 100: drafts and tags that are not
// versions are left out.
func (c *Client) Releases(ctx context.Context, owner, name, token string) ([]Release, error) {
	var list []releaseJSON
	if err := c.get(ctx, fmt.Sprintf("%s/repos/%s/%s/releases?per_page=100", c.BaseURL, owner, name), token, &list); err != nil {
		return nil, err
	}
	out := make([]Release, 0, len(list))
	for _, r := range list {
		if r.Draft {
			continue
		}
		version, ok := ParseTag(r.TagName)
		if !ok {
			continue
		}
		out = append(out, r.release(version))
	}
	sort.SliceStable(out, func(i, j int) bool { return Newer(out[i].Version, out[j].Version) })
	return out, nil
}

// Release returns the release of owner/name whose tag is tag, or the not-found error when it is a draft or tag is not
// a version.
func (c *Client) Release(ctx context.Context, owner, name, tag, token string) (Release, error) {
	version, ok := ParseTag(tag)
	if !ok {
		return Release{}, &Error{Message: errNotFound.Message}
	}
	var r releaseJSON
	if err := c.get(ctx, fmt.Sprintf("%s/repos/%s/%s/releases/tags/%s", c.BaseURL, owner, name, url.PathEscape(tag)), token, &r); err != nil {
		return Release{}, err
	}
	if r.Draft {
		return Release{}, &Error{Message: errNotFound.Message}
	}
	return r.release(version), nil
}

// SearchPlugins returns the public repositories GitHub finds tagged grodt-plugin, most stars first, without a token.
func (c *Client) SearchPlugins(ctx context.Context) ([]FoundRepo, error) {
	var answer struct {
		Items []FoundRepo `json:"items"`
	}
	u := c.BaseURL + "/search/repositories?q=topic:grodt-plugin&sort=stars&order=desc&per_page=100"
	if err := c.get(ctx, u, "", &answer); err != nil {
		return nil, err
	}
	return answer.Items, nil
}

// Manifest returns the bytes of owner/name's grodt-plugin.yaml from GitHub, or its manifest.json when that has none,
// without a token. More than 1 MiB is an error.
func (c *Client) Manifest(ctx context.Context, owner, name string) ([]byte, error) {
	base := c.BaseURL + "/repos/" + owner + "/" + name + "/contents/"
	files := []string{"grodt-plugin.yaml", "manifest.json"}
	for i, file := range files {
		req, err := c.request(ctx, base+file, "", "application/vnd.github.raw+json")
		if err != nil {
			return nil, err
		}
		resp, err := c.HTTP.Do(req)
		if err != nil {
			return nil, &Error{Message: errUnreachable.Message, Err: err}
		}
		if resp.StatusCode == http.StatusNotFound && i == 0 {
			resp.Body.Close()
			continue
		}
		if resp.StatusCode != http.StatusOK {
			err := statusError(resp)
			resp.Body.Close()
			return nil, err
		}
		const maxManifest = 1 << 20
		b, err := io.ReadAll(io.LimitReader(resp.Body, maxManifest+1))
		resp.Body.Close()
		if err != nil {
			return nil, &Error{Message: errUnreachable.Message, Err: err}
		}
		if len(b) > maxManifest {
			return nil, &Error{Message: "The plugin's manifest is too large."}
		}
		return b, nil
	}
	return nil, &Error{Message: errNotFound.Message}
}

// Archive returns the release's only asset whose name ends in .tar.gz.
func Archive(r Release) (Asset, error) {
	var found []Asset
	for _, a := range r.Assets {
		if strings.HasSuffix(a.Name, ".tar.gz") {
			found = append(found, a)
		}
	}
	switch len(found) {
	case 0:
		return Asset{}, &Error{Message: errNoArchive.Message}
	case 1:
		return found[0], nil
	default:
		return Asset{}, &Error{Message: errManyArchives.Message}
	}
}

// Download writes the asset a of owner/name into dst and returns the lowercase hex SHA-256 of what it wrote. GitHub
// answers with a redirect to the asset on another host, which the HTTP client follows without the token, as that
// host needs none.
func (c *Client) Download(ctx context.Context, owner, name string, a Asset, token string, dst io.Writer) (string, error) {
	u := fmt.Sprintf("%s/repos/%s/%s/releases/assets/%d", c.BaseURL, owner, name, a.ID)
	req, err := c.request(ctx, u, token, "application/octet-stream")
	if err != nil {
		return "", err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return "", &Error{Message: errUnreachable.Message, Err: err}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", statusError(resp)
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(dst, h), io.LimitReader(resp.Body, MaxArchive+1))
	if err != nil {
		return "", &Error{Message: errUnreachable.Message, Err: err}
	}
	if n > MaxArchive {
		return "", &Error{Message: errLargeArchive.Message}
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// get reads the JSON of GitHub's answer to url into out.
func (c *Client) get(ctx context.Context, u, token string, out any) error {
	req, err := c.request(ctx, u, token, "application/vnd.github+json")
	if err != nil {
		return err
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return &Error{Message: errUnreachable.Message, Err: err}
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return statusError(resp)
	}
	// GitHub's answers are small; 10 MiB keeps a broken or hostile one from filling memory.
	if err := json.NewDecoder(io.LimitReader(resp.Body, 10<<20)).Decode(out); err != nil {
		return &Error{Message: unreadableMessage, Err: err}
	}
	return nil
}

// request returns a GET request to u with GitHub's headers, and the token when it is not empty.
func (c *Client) request(ctx context.Context, u, token, accept string) (*http.Request, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u, nil)
	if err != nil {
		return nil, &Error{Message: errUnreachable.Message, Err: err}
	}
	req.Header.Set("Accept", accept)
	req.Header.Set("X-GitHub-Api-Version", "2022-11-28")
	req.Header.Set("User-Agent", c.UserAgent)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	return req, nil
}

// RepoError is Fetch's failure of the repository or of reading its release, rather than of the release's archive: the
// server shows it on the repository it was given.
type RepoError struct{ Err error }

func (e *RepoError) Error() string { return e.Err.Error() }

// Unwrap returns the failure RepoError wraps.
func (e *RepoError) Unwrap() error { return e.Err }

// Fetch reads the release tag of repo from GitHub, downloads the release's archive into a temporary file in cacheDir and
// returns the file's path, the release and the archive's SHA-256. The caller removes the file; Fetch removes it when the
// download fails. A failure of the repository or of reading its release is a *RepoError.
func Fetch(ctx context.Context, c *Client, repo, tag, token, cacheDir string) (file string, rel Release, sum string,
	err error) {
	owner, name, err := ParseRepo(repo)
	if err != nil {
		return "", Release{}, "", &RepoError{Err: err}
	}
	rel, err = c.Release(ctx, owner, name, tag, token)
	if err != nil {
		return "", Release{}, "", &RepoError{Err: err}
	}
	asset, err := Archive(rel)
	if err != nil {
		return "", Release{}, "", err
	}
	f, err := os.CreateTemp(cacheDir, downloadPrefix+"*.tar.gz")
	if err != nil {
		return "", Release{}, "", err
	}
	file = f.Name()
	sum, err = c.Download(ctx, owner, name, asset, token, f)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		os.Remove(file)
		return "", Release{}, "", err
	}
	return file, rel, sum, nil
}

// statusError returns the failure of a response GitHub gave that is not 200.
func statusError(resp *http.Response) error {
	switch resp.StatusCode {
	case http.StatusNotFound:
		return &Error{Message: errNotFound.Message}
	case http.StatusUnauthorized:
		return &Error{Message: errRefused.Message}
	case http.StatusForbidden:
		if resp.Header.Get("X-RateLimit-Remaining") == "0" {
			return &Error{Message: errRateLimit.Message}
		}
	case http.StatusTooManyRequests:
		return &Error{Message: errRateLimit.Message}
	}
	return &Error{Message: fmt.Sprintf("GitHub answered %d.", resp.StatusCode)}
}
