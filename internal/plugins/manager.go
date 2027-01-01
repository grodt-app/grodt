package plugins

import (
	"context"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
)

// Install is what the plugin list needs of a row of plugin_installs: the plugin id, the version the row recorded, and
// where the plugin came from.
type Install struct {
	ID      string
	Version string
	Source  api.PluginSource
}

// Config is what NewManager needs: the database, the host, the plugin folder's scanner when there is a folder, the
// plugin cache's, the newest scan, and the dependencies of the packages above this one as functions.
type Config struct {
	DB     *db.DB
	Host   *Host
	Folder *Scanner // the plugin folder's, nil when there is no folder
	Cache  *Scanner // the plugin cache's
	// Found holds the newest scan of both roots, merged: this package stores it, and the server reads it.
	Found *atomic.Pointer[[]Found]
	// Revisions returns the revision each install's row recorded, by plugin id.
	Revisions func(ctx context.Context) (map[string]string, error)
	// Installs returns every install as the plugin list reads it, by plugin id.
	Installs func(ctx context.Context) ([]Install, error)
	// Failure is why the sync could not fill an install's folder in the cache, and whether it recorded one.
	Failure func(id string) (string, bool)
	// Marker is the file an install's folder in the cache holds, which says the sync put it there.
	Marker string
	// Users returns the ids of every user.
	Users func(ctx context.Context) ([]uuid.UUID, error)
	// SyncJobs records the jobs of the plugins that run in the scheduler, before their processes start.
	SyncJobs func(ctx context.Context, run []Found) error
	// ClaimKinds gives each instrument kind the enabled plugins declare to the first of them.
	ClaimKinds func(ctx context.Context, enabled []Found) error
}

// Manager owns what the server does with plugins beyond HTTP: the scans of the plugin folder and the plugin cache, the
// newest scan and the snapshot readers use, the plugin processes in step with what is enabled, a plugin's owners, and
// the secret flags of its settings.
type Manager struct {
	db         *db.DB
	host       *Host
	folder     *Scanner // nil when there is no plugin folder
	cache      *Scanner
	found      *atomic.Pointer[[]Found]
	revisions  func(ctx context.Context) (map[string]string, error)
	installs   func(ctx context.Context) ([]Install, error)
	failure    func(id string) (string, bool)
	marker     string
	users      func(ctx context.Context) ([]uuid.UUID, error)
	syncJobs   func(ctx context.Context, run []Found) error
	claimKinds func(ctx context.Context, enabled []Found) error
	snap       atomic.Pointer[Snapshot] // the snapshot readers use, rebuilt after each scan and each write
	syncing    sync.Mutex               // see sync
	flagged    map[string]string        // by plugin, the manifest revision its settings' secret flags were last set at
}

// NewManager returns the Manager of c, with an empty snapshot, which readers never see as nil.
func NewManager(c Config) *Manager {
	found := c.Found
	if found == nil {
		found = &atomic.Pointer[[]Found]{}
	}
	m := &Manager{db: c.DB, host: c.Host, folder: c.Folder, cache: c.Cache, found: found,
		revisions: c.Revisions, installs: c.Installs, failure: c.Failure, marker: c.Marker, users: c.Users,
		syncJobs: c.SyncJobs, claimKinds: c.ClaimKinds, flagged: map[string]string{}}
	m.snap.Store(&Snapshot{})
	return m
}

// Run rescans the plugin folder and the plugin cache, keeps the plugin processes in step with them and with
// what is enabled, once a second until ctx ends. sync reads the database and stores the snapshot it read, so nothing is
// read twice a second.
func (m *Manager) Run(ctx context.Context) {
	for {
		if found, err := m.Scan(); err != nil {
			slog.Warn("the plugins cannot be read", "folder", folderDir(m.folder), "cache", m.cache.dir, "err", err)
		} else {
			m.found.Store(&found)
		}
		if err := m.Sync(ctx); err != nil {
			slog.Warn("the plugins cannot be brought in step with what is enabled", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(time.Second):
		}
	}
}

// Close stops every plugin process, so that none is left running: the server's shutdown.
func (m *Manager) Close() { m.host.Stop() }

// folderDir returns the plugin folder's path, "" when there is no folder.
func folderDir(s *Scanner) string {
	if s == nil {
		return ""
	}
	return s.dir
}

// Scan scans the plugin folder, when there is one, and the plugin cache, and returns their merged list.
func (m *Manager) Scan() ([]Found, error) {
	cache, err := m.cache.Scan()
	if err != nil {
		return nil, err
	}
	if m.folder == nil {
		return cache, nil
	}
	folder, err := m.folder.Scan()
	if err != nil {
		return nil, err
	}
	return Merge(folder, cache), nil
}

// Plugins returns what the newest scan of the plugin folder and the plugin cache found.
func (m *Manager) Plugins() []Found { return *m.found.Load() }

// readSnapshot reads the snapshot of the newest scan of both roots, the revision each install's row recorded, the rows
// of plugin_enablements, by plugin id the keys of plugin_settings that have a value (values are not read), the three in
// turn. It reads the revisions before the enablings because an install deletes the enablings in the transaction that
// writes its row: a read that sees the install must read the enablings after it, and the other order could pair the new
// install with the old enablings and start the plugin.
func (m *Manager) readSnapshot(ctx context.Context) (Snapshot, error) {
	revisions, err := m.revisions(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	all, err := Enablements(ctx, m.db)
	if err != nil {
		return Snapshot{}, err
	}
	set, err := SettingKeys(ctx, m.db)
	if err != nil {
		return Snapshot{}, err
	}
	return NewSnapshot(*m.found.Load(), all, set, revisions), nil
}

// Refresh rebuilds the snapshot readers use from readSnapshot, one at a time with sync, so that a read that started
// before a write cannot be stored after the one that saw it.
func (m *Manager) Refresh(ctx context.Context) error {
	m.syncing.Lock()
	defer m.syncing.Unlock()
	snap, err := m.readSnapshot(ctx)
	if err != nil {
		return err
	}
	m.snap.Store(&snap)
	return nil
}

// Changed refreshes the snapshot readers use after the installs Manager writes an install, an update or a removal: the
// Manager's Config.Changed. Its error is the write's, which the handler answers as a 500, as it did before the Manager
// wrote the install itself.
func (m *Manager) Changed() error { return m.Refresh(context.Background()) }

// Snapshot returns the snapshot readers use: the newest scan and the newest write, as this server left them.
func (m *Manager) Snapshot() Snapshot { return *m.snap.Load() }

// Sync starts the process of every valid plugin that anyone has enabled, in the way its manifest asks for, and
// confirmed as its manifest is now, and stops every other: one round of Run.
func (m *Manager) Sync(ctx context.Context) error {
	// One at a time from reading to syncing, so that a sync that read before an enabling cannot undo it.
	m.syncing.Lock()
	defer m.syncing.Unlock()
	snap, err := m.readSnapshot(ctx)
	if err != nil {
		return err
	}
	// The snapshot this sync read is the one readers use: one read a second, and no older read can replace it.
	m.snap.Store(&snap)
	// A secret saved before the column that marks it has the flag 0: mark it, so that a backup without a passphrase
	// leaves it out.
	if err := m.flagSecretSettings(ctx, snap.Found()); err != nil {
		return err
	}
	want, run := map[string]Wanted{}, []Found{}
	for _, f := range snap.Enabled() {
		// A copy in the cache runs only when it is the installed one: the revision its row recorded, or, when no row
		// says it is installed, a folder someone put there by hand, which has no marker.
		if f.Source == "cache" {
			if revision, installed := snap.InstallRevision(f.Folder); installed {
				if revision != f.Revision {
					continue
				}
			} else if _, err := os.Stat(filepath.Join(f.Dir, m.marker)); err == nil {
				continue
			}
		}
		// A new version, binary or folder starts it again.
		want[f.Folder] = Wanted{Revision: f.Manifest.Version + " " + f.Hash, Dir: f.Dir,
			PrivateNetwork: f.Manifest.PrivateNetwork != nil && *f.Manifest.PrivateNetwork}
		run = append(run, f)
	}
	// Before the processes start, so that a plugin finds its jobs to enqueue and owns its kinds.
	if err := m.syncJobs(ctx, run); err != nil {
		return err
	}
	if err := m.claimKinds(ctx, snap.Enabled()); err != nil {
		return err
	}
	m.host.Sync(want)
	return nil
}

// PluginOwners says whether anyone has the plugin id enabled, as its manifest is now and confirmed, and for whom: its
// owner jobs run for those owners, and for every user when it serves the whole installation.
func (m *Manager) PluginOwners(ctx context.Context, id string) (enabled bool, owners []uuid.UUID, err error) {
	return m.Owners(ctx, m.Snapshot(), id)
}

// Owners is PluginOwners from snap.
func (m *Manager) Owners(ctx context.Context, snap Snapshot, id string) (enabled bool, owners []uuid.UUID, err error) {
	enabled, everyone, owners := snap.Owners(id)
	if everyone {
		ids, err := m.users(ctx)
		if err != nil {
			return false, nil, err
		}
		owners = make([]uuid.UUID, len(ids))
		copy(owners, ids)
	}
	return enabled, owners, err
}

// UnavailablePlugins counts the installs this server cannot run: its cache does not hold them, or it recorded a failure
// to fill it. It is what /health's unavailablePlugins counts.
func (m *Manager) UnavailablePlugins(ctx context.Context) (int, error) {
	all, err := m.installs(ctx)
	if err != nil {
		return 0, err
	}
	listed := map[string]bool{}
	for _, f := range m.Plugins() {
		listed[f.Folder] = true
	}
	n := 0
	for _, in := range all {
		if _, failed := m.failure(in.ID); failed || !listed[in.ID] {
			n++
		}
	}
	return n, nil
}

// flagSecretSettings marks every stored setting whose plugin's manifest declares it secret, so that a backup without a
// passphrase leaves out a secret saved before the column existed, or before its manifest marked it. It
// flags the secret keys in both tables, because a new version may change a setting's perUser and the old row stays in
// the other table. It runs only when a plugin's manifest revision differs from the one it last flagged, so that a
// sync that changes nothing runs no statement. sync calls it with syncing held.
func (m *Manager) flagSecretSettings(ctx context.Context, found []Found) error {
	for _, f := range found {
		if f.Err != nil || m.flagged[f.Folder] == f.Revision {
			continue
		}
		var keys []string
		for key, setting := range f.Manifest.Settings {
			if IsSecret(setting) {
				keys = append(keys, key)
			}
		}
		for _, perUser := range []bool{false, true} {
			if err := FlagSecrets(ctx, m.db, f.Folder, keys, perUser); err != nil {
				return err
			}
		}
		m.flagged[f.Folder] = f.Revision
	}
	return nil
}
