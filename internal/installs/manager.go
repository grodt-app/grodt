package installs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/installs/q"
	"github.com/grodt-app/grodt/internal/jobs"
	"github.com/grodt-app/grodt/internal/plugins"
	"github.com/grodt-app/grodt/sdk/manifest"
)

// Times is how often a Manager brings its plugin cache in step with plugin_installs, how long after a failed download
// it tries again, and how long it leaves a folder it unpacked alone for the scanner to list it.
type Times struct {
	Sync   time.Duration // between two rounds of the install loop
	Retry  time.Duration // after a failed download, before it tries again
	Settle time.Duration // after unpacking a folder, before the scanner may list it
}

// DefaultTimes is what a Manager whose Config names none uses, and the production values.
var DefaultTimes = Times{Sync: 5 * time.Second, Retry: 5 * time.Minute, Settle: 30 * time.Second}

// errInstallChanged is the failure of a release whose file is not the one the row recorded: it is never unpacked
// again until the row changes.
var errInstallChanged = errors.New("the release's file changed since it was installed")

// errFileChanged is the failure of an install or an update whose archive is not the one the preview showed: the
// request's SHA-256 is stale, and the user must look at the release again.
var errFileChanged = &Error{Message: "The release's file changed since the preview: look at it again.", Field: "sha256",
	Conflict: true}

// Config is what NewManager needs: the rows of plugin_installs, the client that reads GitHub, the plugin cache, this
// Grodt's version and platform, the loop's times and clock, and the server's newest scan and snapshot refresh.
type Config struct {
	DB       *db.DB
	Client   *Client
	CacheDir string
	Version  string
	Platform string
	Times    Times
	Now      func() time.Time // the clock the manager reads; nil means time.Now
	// Found returns the newest scan of the plugin folder and the plugin cache.
	Found func() []plugins.Found
	// Changed refreshes what the server's readers use, after a write of the Manager's. Its error is the write's: the
	// row is written, but the readers keep what they had.
	Changed func() error
}

// Manager is the only writer of plugin_installs and of the plugin cache: the loop that keeps the cache in
// step with the rows, and the install, update and removal of a plugin from a GitHub release. Its methods take the
// server's request types; the password and the id typed to confirm they hold are the server's, which it checks
// before it calls.
type Manager struct {
	db             *db.DB
	client         *Client
	cacheDir       string
	version        string
	platform       string
	times          Times
	now            func() time.Time
	found          func() []plugins.Found
	changed        func() error
	installing     sync.Mutex // guards the cache's unpacking, which Install, Update, Remove and the sync all do
	installsMu     sync.Mutex // guards failures and unpacked, which the sync writes
	failures       map[string]Failure
	unpacked       map[string]time.Time
	directoryMu    sync.Mutex // guards the plugin directory's cache
	directory      []api.PluginListing
	directoryUntil time.Time
}

// Failure is why this server could not fill the cache with an installed plugin, and when it tries again: a zero RetryAt
// means never, until the row changes.
type Failure struct {
	Message   string
	UpdatedAt time.Time
	RetryAt   time.Time
}

// installRow is one row of plugin_installs as the Manager works with it: what to run and where it came from, the token
// that reads a private repository, and what the daily check found. It is the generated row, so that reading it is a
// conversion, and it never leaves the package.
type installRow q.InstallRowsRow

// Row is one row of plugin_installs as the server's plugin list reads it: what to run and where it came from, and
// what the daily check found. TokenSet says whether the install holds a token; the token itself never leaves the
// Manager.
type Row struct {
	PluginID      string
	Repo          string
	Tag           string
	Version       string
	TokenSet      bool
	LatestTag     *string
	LatestVersion *string
	CheckError    *string
}

// NewManager returns the Manager of c, whose zero Times are DefaultTimes.
func NewManager(c Config) *Manager {
	times := c.Times
	if times == (Times{}) {
		times = DefaultTimes
	}
	now := c.Now
	if now == nil {
		now = time.Now
	}
	return &Manager{db: c.DB, client: c.Client, cacheDir: c.CacheDir, version: c.Version, platform: c.Platform,
		times: times, now: now, found: c.Found, changed: c.Changed,
		failures: map[string]Failure{}, unpacked: map[string]time.Time{}}
}

// CacheDir returns the plugin cache's folder.
func (m *Manager) CacheDir() string { return m.cacheDir }

// Run keeps this server's plugin cache in step with plugin_installs, once every Times' sync until ctx ends:
// it fills a plugin that is missing or damaged, removes one no longer installed, and remembers why it could not get one,
// for the Plugins page and /health.
func (m *Manager) Run(ctx context.Context) {
	for {
		if err := m.sync(ctx); err != nil && ctx.Err() == nil {
			slog.Warn("the plugin cache cannot be brought in step with the installs", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(m.times.Sync):
		}
	}
}

// sync is one round of Run: every install's folder in the cache is as the row says, and every folder the sync put there
// whose plugin is no longer installed is gone. It reads the rows and downloads without the install lock, and fills a
// plugin one at a time under it, since an install unpacks into the same cache.
func (m *Manager) sync(ctx context.Context) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	all, err := m.rows(ctx)
	if err != nil {
		return err
	}
	scanned := map[string]plugins.Found{}
	for _, f := range m.found() {
		scanned[f.Folder] = f
	}
	installed := map[string]bool{}
	now := m.now()
	for _, in := range all {
		installed[in.PluginID] = true
		f, found := scanned[in.PluginID]
		// A plugin the scan lists in both roots is installed twice and runs neither: there is nothing to fill.
		if found && (f.Source == "both" || f.Source == "cache" && f.Revision == in.Revision) {
			m.forgetFailure(in.PluginID)
			continue
		}
		failure, failed := m.Failure(in.PluginID)
		// A failure waits for its row to change, or for its retry time; an unpack waits for the scanner to list it.
		if skipRound(failure, failed, in.UpdatedAt.Time, m.unpackedHere(in.PluginID), now, m.times.Settle) {
			continue
		}
		if err := m.fillInstall(ctx, in); err != nil {
			m.recordInstallFailure(in, err)
			continue
		}
		m.forgetFailure(in.PluginID)
	}
	m.forgetGoneInstalls(installed)
	return m.removeUninstalled(installed)
}

// rows returns every row of plugin_installs, by plugin id, with its token.
func (m *Manager) rows(ctx context.Context) ([]installRow, error) {
	rows, err := q.New().InstallRows(ctx, m.db)
	if err != nil {
		return nil, err
	}
	all := make([]installRow, len(rows))
	for i, row := range rows {
		all[i] = installRow(row)
	}
	return all, nil
}

// Rows returns every install as the server's plugin list reads it, by plugin id.
func (m *Manager) Rows(ctx context.Context) ([]Row, error) {
	all, err := m.rows(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Row, len(all))
	for i, in := range all {
		out[i] = Row{PluginID: in.PluginID, Repo: in.Repo, Tag: in.Tag, Version: in.Version, TokenSet: in.Token != "",
			LatestTag: in.LatestTag, LatestVersion: in.LatestVersion, CheckError: in.CheckError}
	}
	return out, nil
}

// Revisions returns the revision each install's row recorded, by plugin id, which says which copy in the cache is the
// installed one.
func (m *Manager) Revisions(ctx context.Context) (map[string]string, error) {
	all, err := m.rows(ctx)
	if err != nil {
		return nil, err
	}
	revisions := make(map[string]string, len(all))
	for _, in := range all {
		revisions[in.PluginID] = in.Revision
	}
	return revisions, nil
}

// Sources returns the github.com release each installed plugin id came from, by id, and what the daily check found for
// it.
func (m *Manager) Sources(ctx context.Context) (map[string]api.PluginSource, error) {
	all, err := m.Rows(ctx)
	if err != nil {
		return nil, err
	}
	sources := map[string]api.PluginSource{}
	for _, in := range all {
		from, at := in.Repo, in.Tag
		sources[in.PluginID] = api.PluginSource{Kind: "github", Repo: &from, Tag: &at, LatestTag: in.LatestTag,
			LatestVersion: in.LatestVersion, CheckError: in.CheckError, TokenSet: in.TokenSet}
	}
	return sources, nil
}

// row returns the row of plugin_installs of the plugin id, and false when there is none.
func (m *Manager) row(ctx context.Context, id string) (installRow, bool, error) {
	all, err := m.rows(ctx)
	if err != nil {
		return installRow{}, false, err
	}
	for _, in := range all {
		if in.PluginID == id {
			return in, true, nil
		}
	}
	return installRow{}, false, nil
}

// fillInstall downloads the release the row names into a file in the plugin cache without the install lock, and, when
// its SHA-256 is the row's, takes the lock, reads the row again and, unless it changed or went, unpacks the file into
// the plugin cache and marks the folder as the sync's. It remembers when it unpacked it; errInstallChanged says the
// file is not the recorded one, and nothing is unpacked then.
func (m *Manager) fillInstall(ctx context.Context, in installRow) error {
	file, _, sum, err := Fetch(ctx, m.client, in.Repo, in.Tag, in.Token, m.cacheDir)
	if err != nil {
		return err
	}
	defer os.Remove(file)
	if sum != in.ArchiveSha256 {
		return errInstallChanged
	}
	// One at a time with an install, which unpacks into the same cache. Another writer may have changed or removed
	// the row while the file came down: then a later round does what the row says now.
	m.installing.Lock()
	defer m.installing.Unlock()
	current, ok, err := m.row(ctx, in.PluginID)
	if err != nil {
		return err
	}
	if !ok || !current.UpdatedAt.Time.Equal(in.UpdatedAt.Time) {
		return nil
	}
	if _, _, err := Place(file, m.cacheDir, m.platform, m.version); err != nil {
		return err
	}
	m.installsMu.Lock()
	m.unpacked[in.PluginID] = m.now()
	m.installsMu.Unlock()
	return nil
}

// recordInstallFailure remembers why the install could not be filled: the row's file is never asked for again, and
// every other failure is retried after Times.Retry.
func (m *Manager) recordInstallFailure(in installRow, err error) {
	failure := Failure{UpdatedAt: in.UpdatedAt.Time}
	if errors.Is(err, errInstallChanged) {
		failure.Message = "The release's file changed since it was installed: update or remove the plugin."
	} else {
		message := "it could not be unpacked."
		var e *Error
		if errors.As(err, &e) {
			message = e.Message
			if e.Err != nil {
				slog.Warn("a plugin's release could not be read", "plugin", in.PluginID, "err", e.Err)
			}
		} else {
			slog.Warn("a plugin could not be unpacked", "plugin", in.PluginID, "err", err)
		}
		failure.Message = "Not available on this server: " + message
		failure.RetryAt = m.now().Add(m.times.Retry)
	}
	m.installsMu.Lock()
	m.failures[in.PluginID] = failure
	m.installsMu.Unlock()
}

// Failure returns the failure recorded for the plugin id, if the sync recorded one: what the Plugins page and /health
// read.
func (m *Manager) Failure(id string) (Failure, bool) {
	m.installsMu.Lock()
	defer m.installsMu.Unlock()
	failure, ok := m.failures[id]
	return failure, ok
}

// forgetFailure clears the failure recorded for the plugin id.
func (m *Manager) forgetFailure(id string) {
	m.installsMu.Lock()
	defer m.installsMu.Unlock()
	delete(m.failures, id)
}

// unpackedHere returns when this server unpacked the plugin id's folder, or the zero time if it did not.
func (m *Manager) unpackedHere(id string) time.Time {
	m.installsMu.Lock()
	defer m.installsMu.Unlock()
	return m.unpacked[id]
}

// forgetGoneInstalls forgets the failures and unpackings of plugins whose install row is gone.
func (m *Manager) forgetGoneInstalls(installed map[string]bool) {
	m.installsMu.Lock()
	defer m.installsMu.Unlock()
	for id := range m.failures {
		if !installed[id] {
			delete(m.failures, id)
		}
	}
	for id := range m.unpacked {
		if !installed[id] {
			delete(m.unpacked, id)
		}
	}
}

// removeUninstalled sweeps the plugin cache with Sweep, holding the install lock, so that it removes no folder that an
// install is unpacking.
func (m *Manager) removeUninstalled(installed map[string]bool) error {
	m.installing.Lock()
	defer m.installing.Unlock()
	return Sweep(m.cacheDir, installed, m.now())
}

// release is a release whose archive was downloaded and checked: where it came from, the archive's file and SHA-256,
// and what the archive holds.
type release struct {
	repo, tag, version string
	sha256             string
	file               string
	contents           Contents
	release            Release
}

// on returns err as a failure the API shows on the request field field: an *Error with that field, or, for a failure
// that is not one (a database's, say), err as it is, which the server maps as its own.
func on(field string, err error) error {
	var e *Error
	if !errors.As(err, &e) {
		return err
	}
	failure := *e
	failure.Field = field
	return &failure
}

// fieldOfRelease is the request field a failure of reading a release belongs on: the repository's for a failure of it,
// and the release's for the rest.
func fieldOfRelease(err error) string {
	var repoErr *RepoError
	if errors.As(err, &repoErr) {
		return "repo"
	}
	return "tag"
}

// sameRepo checks that the repository the install's name leads to on GitHub is the one it was installed from, by
// reading the repository's number with RepoID. A row from before the number was stored learns it here, once. When
// the number differs, sameRepo returns an *Error that refuses the update.
func (m *Manager) sameRepo(ctx context.Context, in installRow) error {
	owner, name, err := ParseRepo(in.Repo)
	if err != nil {
		return err
	}
	id, err := m.client.RepoID(ctx, owner, name, in.Token)
	if err != nil {
		return err
	}
	if in.RepoID == nil {
		return q.New().RecordInstallRepoID(ctx, m.db, q.RecordInstallRepoIDParams{RepoID: &id, PluginID: in.PluginID})
	}
	if *in.RepoID != id {
		return &Error{Message: fmt.Sprintf("%s on GitHub is no longer the repository this plugin was installed from. "+
			"To go on, remove the plugin and install it again from a repository you trust.", in.Repo)}
	}
	return nil
}

// install returns the row of plugin_installs of the plugin id, or db.ErrNoRows when it is no install.
func (m *Manager) install(ctx context.Context, id string) (installRow, error) {
	in, ok, err := m.row(ctx, id)
	if err != nil {
		return installRow{}, err
	} else if !ok {
		return installRow{}, db.ErrNoRows
	}
	return in, nil
}

// readRelease reads the release tag of repo from GitHub, downloads its archive into a file in the plugin cache and
// checks that the archive is one plugin's and that its manifest's version is the tag's. The caller removes p.file.
func (m *Manager) readRelease(ctx context.Context, repo, tag, token string) (release, error) {
	owner, name, err := ParseRepo(repo)
	if err != nil {
		return release{}, on("repo", err)
	}
	if _, isVersion := ParseTag(tag); !isVersion {
		return release{}, &Error{Message: "Choose one of the repository's releases.", Field: "tag"}
	}
	p := release{repo: owner + "/" + name, tag: tag}
	p.file, p.release, p.sha256, err = Fetch(ctx, m.client, repo, tag, token, m.cacheDir)
	if err != nil {
		return release{}, on(fieldOfRelease(err), err)
	}
	contents, err := Check(p.file, m.platform, m.version)
	if err != nil {
		os.Remove(p.file)
		return release{}, on("tag", err)
	}
	if contents.Manifest.Version != p.release.Version {
		os.Remove(p.file)
		return release{}, &Error{Message: fmt.Sprintf("This release is v%s, but its manifest says %s.",
			p.release.Version, contents.Manifest.Version), Field: "tag"}
	}
	p.version, p.contents = p.release.Version, contents
	return p, nil
}

// checkRelease reads the release tag of repo from GitHub, downloads its archive into a temporary file and checks it,
// and refuses a plugin id that is already installed or in the plugin folder. The caller removes p.file.
func (m *Manager) checkRelease(ctx context.Context, repo, tag, token string) (release, error) {
	p, err := m.readRelease(ctx, repo, tag, token)
	if err != nil {
		return release{}, err
	}
	if installedFrom, _, ok, err := m.installedSource(ctx, p.contents.ID); err != nil {
		os.Remove(p.file)
		return release{}, err
	} else if ok {
		os.Remove(p.file)
		return release{}, &Error{Message: fmt.Sprintf("A plugin with the id %s is already installed from %s.",
			p.contents.ID, installedFrom), Field: "tag"}
	}
	if found, ok := plugins.Lookup(m.found(), p.contents.ID); ok && (found.Source == "folder" || found.Source == "both") {
		os.Remove(p.file)
		return release{}, &Error{Message: fmt.Sprintf("A plugin with the id %s is in the plugin folder: remove it there first.",
			p.contents.ID), Field: "tag"}
	}
	return p, nil
}

// installedSource returns the repository and the archive's SHA-256 the plugin id was installed from, and whether it was.
func (m *Manager) installedSource(ctx context.Context, id string) (repo, sha256 string, ok bool, err error) {
	in, ok, err := m.row(ctx, id)
	if err != nil || !ok {
		return "", "", false, err
	}
	return in.Repo, in.ArchiveSha256, true, nil
}

// releases returns the releases that keep accepts, newest first, as the server lists them.
func releases(all []Release, keep func(Release) bool, owner, name string) api.PluginReleases {
	out := []api.PluginRelease{}
	for _, release := range all {
		if !keep(release) {
			continue
		}
		releaseName := release.Name
		if releaseName == "" {
			releaseName = release.Tag
		}
		out = append(out, api.PluginRelease{Tag: release.Tag, Version: release.Version, Name: releaseName,
			Prerelease: release.Prerelease})
	}
	return api.PluginReleases{Repo: owner + "/" + name, Releases: out}
}

// optionalToken returns token as a row stores it: nil when it is empty, so that a public repository needs none.
func optionalToken(token string) *string {
	if token == "" {
		return nil
	}
	return &token
}

// checkUpdate refuses a release that is not newer than the installed version, or that holds another plugin, and says
// why.
func checkUpdate(p release, in installRow) error {
	if !Newer(p.version, in.Version) {
		return &Error{Message: fmt.Sprintf("Choose a version newer than the installed v%s.", in.Version), Field: "tag"}
	}
	if p.contents.ID != in.PluginID {
		return &Error{Message: fmt.Sprintf("This release holds the plugin %s, not %s.", p.contents.ID, in.PluginID),
			Field: "tag"}
	}
	return nil
}

// Releases returns a repository's releases from GitHub, newest first, prereleases included, as the server API lists
// them. The web app filters.
func (m *Manager) Releases(ctx context.Context, req api.PluginRepoRequest) (api.PluginReleases, error) {
	owner, name, err := ParseRepo(req.Repo)
	if err != nil {
		return api.PluginReleases{}, on("repo", err)
	}
	all, err := m.client.Releases(ctx, owner, name, req.Token)
	if err != nil {
		return api.PluginReleases{}, on("repo", err)
	}
	return releases(all, func(Release) bool { return true }, owner, name), nil
}

// Preview downloads a release's archive, checks it and runs nothing, and says what the plugin is and asks for.
func (m *Manager) Preview(ctx context.Context, req api.PluginPreviewRequest) (api.PluginPreview, error) {
	p, err := m.checkRelease(ctx, req.Repo, req.Tag, req.Token)
	if err != nil {
		return api.PluginPreview{}, err
	}
	defer os.Remove(p.file)
	mf := p.contents.Manifest
	return api.PluginPreview{Repo: p.repo, Tag: p.tag, Version: p.version, SHA256: p.sha256,
		ID: p.contents.ID, Name: mf.Name, Description: mf.Description, Installation: plugins.InstallationWide(mf),
		Asks: plugins.Asks(mf), Notes: p.release.Notes}, nil
}

// record writes the install row and deletes every enabling of its plugin id in the same transaction, so that the plugin
// starts disabled, also when an earlier plugin with this id was enabled.
func (m *Manager) record(ctx context.Context, in q.InsertInstallParams) error {
	return db.BeginFunc(ctx, m.db, func(tx *db.Tx) error {
		if err := plugins.DeleteEnablements(ctx, tx, in.PluginID); err != nil {
			return err
		}
		return q.New().InsertInstall(ctx, tx, in)
	})
}

// Install downloads the previewed release again, checks that it is the previewed file, unpacks it into the plugin cache
// and records the install for the user installedBy, with GitHub's number of the repository it came from. The plugin
// starts disabled, also when an earlier plugin with this id was enabled. It refreshes the snapshot.
func (m *Manager) Install(ctx context.Context, req api.PluginInstallRequest, installedBy uuid.UUID) (api.PluginInstall, error) {
	p, err := m.checkRelease(ctx, req.Repo, req.Tag, req.Token)
	if err != nil {
		return api.PluginInstall{}, err
	}
	defer os.Remove(p.file)
	if p.sha256 != req.SHA256 {
		return api.PluginInstall{}, errFileChanged
	}
	owner, name, err := ParseRepo(p.repo)
	if err != nil {
		return api.PluginInstall{}, on("repo", err)
	}
	repoID, err := m.client.RepoID(ctx, owner, name, req.Token)
	if err != nil {
		return api.PluginInstall{}, on("repo", err)
	}
	// One install at a time; the sync of the cache with plugin_installs takes the same lock.
	m.installing.Lock()
	defer m.installing.Unlock()
	// Another install of the same id may have finished between the check and this lock. Refuse without unpacking, so
	// that a losing install can neither replace nor remove the winner's folder.
	if installedFrom, _, installed, err := m.installedSource(ctx, p.contents.ID); err != nil {
		return api.PluginInstall{}, err
	} else if installed {
		return api.PluginInstall{}, &Error{Message: fmt.Sprintf("A plugin with the id %s is already installed from %s.",
			p.contents.ID, installedFrom), Field: "tag"}
	}
	dir, revision, err := Place(p.file, m.cacheDir, m.platform, m.version)
	if err != nil {
		return api.PluginInstall{}, on("tag", err)
	}
	token := optionalToken(req.Token)
	if err := m.record(ctx, q.InsertInstallParams{
		PluginID: p.contents.ID, Repo: p.repo, Tag: p.tag, Version: p.version, Token: token,
		ArchiveSha256: p.sha256, Revision: revision, InstalledBy: &installedBy, RepoID: &repoID}); err != nil {
		os.RemoveAll(dir)
		return api.PluginInstall{}, err
	}
	if err := m.changed(); err != nil {
		return api.PluginInstall{}, err
	}
	return api.PluginInstall{ID: p.contents.ID, Repo: p.repo, Tag: p.tag, Version: p.version, TokenSet: token != nil}, nil
}

// UpdateReleases returns the releases of an install's repository that are newer than the installed version,
// prereleases included, as the server lists them. The web app filters. It refuses an install whose repository name
// now leads to another repository.
func (m *Manager) UpdateReleases(ctx context.Context, id string) (api.PluginReleases, error) {
	in, err := m.install(ctx, id)
	if err != nil {
		return api.PluginReleases{}, err
	}
	if err := m.sameRepo(ctx, in); err != nil {
		return api.PluginReleases{}, on("repo", err)
	}
	owner, name, err := ParseRepo(in.Repo)
	if err != nil {
		return api.PluginReleases{}, on("repo", err)
	}
	all, err := m.client.Releases(ctx, owner, name, in.Token)
	if err != nil {
		return api.PluginReleases{}, on("repo", err)
	}
	return releases(all, func(release Release) bool { return Newer(release.Version, in.Version) }, owner, name), nil
}

// UpdatePreview downloads a newer release of an installed plugin, checks it and runs nothing, and says what the plugin
// is and asks for beyond what the installed version asks. It refuses an install whose repository name now leads to
// another repository.
func (m *Manager) UpdatePreview(ctx context.Context, id string, req api.PluginUpdateRequest) (api.PluginPreview, error) {
	in, err := m.install(ctx, id)
	if err != nil {
		return api.PluginPreview{}, err
	}
	if err := m.sameRepo(ctx, in); err != nil {
		return api.PluginPreview{}, on("tag", err)
	}
	p, err := m.readRelease(ctx, in.Repo, req.Tag, in.Token)
	if err != nil {
		return api.PluginPreview{}, err
	}
	defer os.Remove(p.file)
	if err := checkUpdate(p, in); err != nil {
		return api.PluginPreview{}, err
	}
	mf := p.contents.Manifest
	return api.PluginPreview{Repo: p.repo, Tag: p.tag, Version: p.version, SHA256: p.sha256,
		ID: p.contents.ID, Name: mf.Name, Description: mf.Description, Installation: plugins.InstallationWide(mf),
		Asks: plugins.Asks(mf), Added: addedAsks(in.PluginID, m.installedManifest(in.PluginID), mf),
		Notes: p.release.Notes}, nil
}

// installedManifest returns the bytes of the manifest of the plugin id in this server's cache, or nil when it has none:
// an update never needs the installed copy, which may be missing or broken.
func (m *Manager) installedManifest(id string) []byte {
	path, err := manifest.Find(filepath.Join(m.cacheDir, id))
	if err != nil {
		return nil
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	return b
}

// Update downloads a newer release of an installed plugin again, checks that it is the previewed file, unpacks it into
// the plugin cache and records the new version. The scan finds the new folder and restarts the plugin; one that asks
// for more waits for confirmation. It refreshes the snapshot. It refuses an install whose repository name
// now leads to another repository.
func (m *Manager) Update(ctx context.Context, id string, req api.PluginUpdateInstallRequest) (api.PluginInstall, error) {
	in, err := m.install(ctx, id)
	if err != nil {
		return api.PluginInstall{}, err
	}
	if err := m.sameRepo(ctx, in); err != nil {
		return api.PluginInstall{}, on("tag", err)
	}
	p, err := m.readRelease(ctx, in.Repo, req.Tag, in.Token)
	if err != nil {
		return api.PluginInstall{}, err
	}
	defer os.Remove(p.file)
	if err := checkUpdate(p, in); err != nil {
		return api.PluginInstall{}, err
	}
	if p.sha256 != req.SHA256 {
		return api.PluginInstall{}, errFileChanged
	}
	// One install at a time, as Install: the sync of the cache with plugin_installs takes the same lock.
	m.installing.Lock()
	defer m.installing.Unlock()
	// Another update may have finished between the check and this lock: the release must still be newer than the row.
	current, err := m.install(ctx, in.PluginID)
	if err != nil {
		return api.PluginInstall{}, err
	}
	if err := checkUpdate(p, current); err != nil {
		return api.PluginInstall{}, err
	}
	dir, revision, err := Place(p.file, m.cacheDir, m.platform, m.version)
	if err != nil {
		return api.PluginInstall{}, on("tag", err)
	}
	// What the daily check found stays only while it is newer than the version now installed.
	var latestTag, latestVersion *string
	if current.LatestVersion != nil && Newer(*current.LatestVersion, p.version) {
		latestTag, latestVersion = current.LatestTag, current.LatestVersion
	}
	if err := q.New().UpdateInstall(ctx, m.db, q.UpdateInstallParams{
		Tag: p.tag, Version: p.version, ArchiveSha256: p.sha256, Revision: revision, LatestTag: latestTag,
		LatestVersion: latestVersion, UpdatedAt: db.Time{Time: m.now()}, PluginID: in.PluginID}); err != nil {
		os.RemoveAll(dir)
		return api.PluginInstall{}, err
	}
	if err := m.changed(); err != nil {
		return api.PluginInstall{}, err
	}
	return api.PluginInstall{ID: in.PluginID, Repo: p.repo, Tag: p.tag, Version: p.version,
		TokenSet: current.Token != ""}, nil
}

// SetToken replaces or removes an install's token: an empty token removes it, so that a public repository needs none,
// and a changed one is tried again at once.
func (m *Manager) SetToken(ctx context.Context, id string, req api.PluginTokenRequest) error {
	in, err := m.install(ctx, id)
	if err != nil {
		return err
	}
	return q.New().SetInstallToken(ctx, m.db, q.SetInstallTokenParams{
		Token: optionalToken(req.Token), UpdatedAt: db.Time{Time: m.now()}, PluginID: in.PluginID})
}

// Data returns what removing the plugin id's install with "Also delete its data" would delete: its documents with an
// owner and how many owners have any, its shared documents, its settings and its enablements. A plugin that is no
// install is db.ErrNoRows.
func (m *Manager) Data(ctx context.Context, id string) (api.PluginData, error) {
	if _, err := m.install(ctx, id); err != nil {
		return api.PluginData{}, err
	}
	data, err := q.New().InstallData(ctx, m.db, id)
	if err != nil {
		return api.PluginData{}, err
	}
	return api.PluginData{Documents: int(data.Documents), Owners: int(data.Owners),
		SharedDocuments: int(data.SharedDocuments), Settings: int(data.Settings), Enablings: int(data.Enablings)}, nil
}

// Remove removes the plugin id's install, for a user: its row and, in one transaction with it, the plugin's own data
// when deleteData is not nil, which the core's packages delete. It then removes this server's cached copy, all but the
// install. The plugin stops, and its data, if kept, comes back with a new install, which starts disabled. The ledger is
// never touched. A plugin that is no install, or is only in the plugin folder, is db.ErrNoRows. It refreshes the
// snapshot.
func (m *Manager) Remove(ctx context.Context, id string, deleteData func(*db.Tx) error) error {
	// One at a time with an install and with the sync that unpacks into the same cache.
	m.installing.Lock()
	defer m.installing.Unlock()
	removed := false
	err := db.BeginFunc(ctx, m.db, func(tx *db.Tx) error {
		n, err := q.New().DeleteInstall(ctx, tx, id)
		if err != nil {
			return err
		}
		if n == 0 { // another user removed it meanwhile
			return nil
		}
		removed = true
		if deleteData == nil {
			return nil
		}
		return deleteData(tx)
	})
	if err != nil {
		return err
	}
	if !removed {
		return db.ErrNoRows
	}
	if err := m.changed(); err != nil {
		return err
	}
	// This server's copy goes now. A folder someone put there by hand has no marker, and stays.
	dir := filepath.Join(m.cacheDir, id)
	if _, err := os.Stat(filepath.Join(dir, Marker)); err == nil {
		if err := os.RemoveAll(dir); err != nil {
			slog.Warn("a removed plugin's folder cannot be removed from the plugin cache", "plugin", id, "err", err)
		}
	}
	return nil
}

// CheckUpdates is the plugin-updates job: it checks each install's repository is still the one it came from, asks
// GitHub for its releases, and records the newest one newer than the installed version that is not a prerelease, so
// that the Plugins page can offer it. An install whose repository it cannot read or that is refused records
// why and keeps what it found before; any other failure is the run's.
func (m *Manager) CheckUpdates(ctx context.Context, _ jobs.Call) (jobs.Result, error) {
	all, err := m.rows(ctx)
	if err != nil {
		return jobs.Result{}, err
	}
	updates := 0
	for _, in := range all {
		owner, name, err := ParseRepo(in.Repo)
		if err != nil { // the install checked it before writing the row
			return jobs.Result{}, err
		}
		var found []Release
		err = m.sameRepo(ctx, in)
		if err == nil {
			found, err = m.client.Releases(ctx, owner, name, in.Token)
		}
		var e *Error
		if errors.As(err, &e) {
			if err := q.New().RecordInstallCheckError(ctx, m.db, q.RecordInstallCheckErrorParams{
				CheckError: new("Couldn't check for updates: " + e.Message), CheckedAt: &db.Time{Time: m.now()},
				PluginID: in.PluginID}); err != nil {
				return jobs.Result{}, err
			}
			continue
		} else if err != nil {
			return jobs.Result{}, err
		}
		var tag, version *string
		for _, release := range found { // newest first
			if release.Prerelease || !Newer(release.Version, in.Version) {
				continue
			}
			at, v := release.Tag, release.Version
			tag, version = &at, &v
			break
		}
		if tag != nil {
			updates++
		}
		if err := q.New().RecordInstallUpdate(ctx, m.db, q.RecordInstallUpdateParams{
			LatestTag: tag, LatestVersion: version, CheckedAt: &db.Time{Time: m.now()},
			PluginID: in.PluginID}); err != nil {
			return jobs.Result{}, err
		}
	}
	return jobs.Done(fmt.Sprintf("Checked %d plugins: %d updates available.", len(all), updates)), nil
}
