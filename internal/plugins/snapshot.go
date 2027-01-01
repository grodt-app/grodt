package plugins

import (
	"slices"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/manifest"
)

// InstallationWide says whether a plugin serves the whole installation, so that a user enables it once for
// everyone: one that declares market-data providers or backup destinations. A plugin whose
// manifest cannot be read has neither, and is not installation-wide.
func InstallationWide(m *sdk.Manifest) bool {
	return m != nil && manifest.InstallationWide(m)
}

// CallOwner is the owner an SDK call of the plugin whose manifest is m takes from the user u: u, or nil when the
// plugin serves the whole installation.
func CallOwner(m *sdk.Manifest, u uuid.UUID) *uuid.UUID {
	if InstallationWide(m) {
		return nil
	}
	return &u
}

// Lookup returns the found plugin whose folder is id, and whether there is one.
func Lookup(found []Found, id string) (Found, bool) {
	i := slices.IndexFunc(found, func(f Found) bool { return f.Folder == id })
	if i < 0 {
		return Found{}, false
	}
	return found[i], true
}

// Enablement is a row of plugin_enablements: the plugin, its owner, nil when it is enabled for the whole
// installation, and what its manifest asked for when it was enabled.
type Enablement struct {
	Plugin    string
	Owner     *uuid.UUID
	Confirmed api.PluginAsks
}

// Snapshot says which plugins are enabled, as their manifests are now and confirmed, for whom, and which
// need setup, from one scan of the plugin folder, the rows of plugin_enablements, by plugin id the keys of its settings
// that have a value and the revision each install's row recorded. It reads nothing itself.
type Snapshot struct {
	found    []Found
	all      []Enablement
	set      map[string][]string
	installs map[string]string // by plugin id, the revision its install row recorded
}

// NewSnapshot returns the snapshot of found, all, set and the revision each install's row recorded, by plugin id.
func NewSnapshot(found []Found, all []Enablement, set map[string][]string, installs map[string]string) Snapshot {
	return Snapshot{found, all, set, installs}
}

// Found returns the scan of the plugin folder the snapshot was taken from.
func (s Snapshot) Found() []Found { return s.found }

// Lookup returns the found plugin of the snapshot whose folder is id, and whether there is one.
func (s Snapshot) Lookup(id string) (Found, bool) { return Lookup(s.found, id) }

// InstallRevision returns the revision the install row of the plugin id recorded, and whether there is such a row.
func (s Snapshot) InstallRevision(id string) (string, bool) {
	revision, ok := s.installs[id]
	return revision, ok
}

// enables says whether e enables the valid plugin f as its manifest is now: e is of f's kind, and confirmed all it
// asks for.
func enables(e Enablement, f Found) bool {
	return e.Plugin == f.Folder && (e.Owner == nil) == InstallationWide(f.Manifest) &&
		Added(Asks(f.Manifest), e.Confirmed) == nil
}

// Enabled returns the valid plugins that anyone has enabled, in the order of their folders: those the host runs.
// Only these serve market-data providers and backup destinations, since only an installation plugin declares any.
func (s Snapshot) Enabled() []Found {
	var out []Found
	for _, f := range s.found {
		if f.Err == nil && slices.ContainsFunc(s.all, func(e Enablement) bool { return enables(e, f) }) {
			out = append(out, f)
		}
	}
	return out
}

// Owners says whether anyone has the plugin id enabled, and for whom: everyone when it is an installation plugin,
// and otherwise owners.
func (s Snapshot) Owners(id string) (enabled, everyone bool, owners []uuid.UUID) {
	for _, f := range s.Enabled() {
		if f.Folder != id {
			continue
		}
		if InstallationWide(f.Manifest) {
			return true, true, nil
		}
		for _, e := range s.all {
			if enables(e, f) {
				owners = append(owners, *e.Owner)
			}
		}
		return true, false, owners
	}
	return false, false, nil
}

// NeedsSetup says whether a setting that the valid plugin id's manifest requires has no value. A per-user setting is
// each user's own, so it is never the plugin's setup.
func (s Snapshot) NeedsSetup(id string) bool {
	for _, f := range s.found {
		if f.Folder == id && f.Err == nil {
			for key, setting := range f.Manifest.Settings {
				required := setting.Required != nil && *setting.Required
				perUser := setting.PerUser != nil && *setting.PerUser
				if required && !perUser && !slices.Contains(s.set[id], key) {
					return true
				}
			}
		}
	}
	return false
}

// For says whether the plugin f is enabled for the user u, or for everyone when it is an installation plugin, and
// what its manifest asks for beyond what that enabling confirmed: while added is not nil, it is not enabled for u.
func (s Snapshot) For(f Found, u uuid.UUID) (enabled bool, added *api.PluginAsks) {
	if f.Err != nil {
		return false, nil
	}
	for _, e := range s.all {
		mine := e.Owner == nil || *e.Owner == u
		if e.Plugin == f.Folder && mine && (e.Owner == nil) == InstallationWide(f.Manifest) {
			added = Added(Asks(f.Manifest), e.Confirmed)
			return added == nil, added
		}
	}
	return false, nil
}
