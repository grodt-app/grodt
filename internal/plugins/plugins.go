// Package plugins finds the plugins in the plugin folder and the plugin cache and reads their manifests. No plugin
// code runs here.
package plugins

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/manifest"
)

// Found is a plugin folder: its name and either its manifest or what is wrong with it; Hash, the hex SHA-256 of the
// files in its bin folder; and Revision, the hex SHA-256 of its manifest and Hash, which changes with either, so that
// a confirmation can name the folder it was shown. Dir is the absolute path of the plugin's own folder,
// <root>/<id>, and Source the root it was found in, "folder" or "cache", or "both" when it is in both.
type Found struct {
	Folder   string
	Dir      string
	Source   string
	Manifest *sdk.Manifest
	Err      error
	Hash     string
	Revision string
	stamp    string // see look
}

// Scanner reads the plugin folder again on each Scan. A folder that is new or changed is read only once
// its manifest and binaries are the same in two scans in a row, so that one still being copied is not; until then
// Scan returns it as it was, or leaves it out when it is new. The first Scan takes every folder as it is. A folder
// that is gone, or has lost its manifest, is left out at once.
type Scanner struct {
	dir     string
	source  string
	version string            // the core's version, which a plugin's MinGrodtVersion must not be above
	last    map[string]string // each folder's stamp in the scan before
	taken   map[string]Found  // what the scan before returned, by folder; nil before the first
}

// NewScanner returns a scanner of the plugins in dir, whose Found's Source is source and whose core version is
// version.
func NewScanner(dir, source, version string) *Scanner {
	if dir != "" {
		if abs, err := filepath.Abs(dir); err == nil {
			dir = abs
		}
	}
	return &Scanner{dir: dir, source: source, version: version}
}

// Scan reads the plugin folder, one folder per plugin: a missing dir has no plugins, dot folders, files and folders
// without a manifest are left out, and the plugins are in the order of their folders' names, under the rule of Scanner.
func (s *Scanner) Scan() ([]Found, error) {
	entries, err := os.ReadDir(s.dir)
	if errors.Is(err, fs.ErrNotExist) {
		entries = nil
	} else if err != nil {
		return nil, err
	}
	first := s.taken == nil
	last, taken := s.last, map[string]Found{}
	s.last = map[string]string{}
	var found []Found
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), ".") {
			continue
		}
		folder := filepath.Join(s.dir, e.Name())
		if info, err := os.Stat(folder); err != nil || !info.IsDir() { // follows a symlink
			continue
		}
		stamp, b, err := look(folder)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		s.last[e.Name()] = stamp
		f, ok := s.taken[e.Name()]
		if first || stamp == last[e.Name()] && (!ok || f.stamp != stamp) {
			f, ok = Found{Folder: e.Name(), Dir: folder, Source: s.source, Hash: hashBinaries(folder), stamp: stamp}, true
			f.Revision = revision(b, f.Hash)
			if err != nil {
				f.Err = fmt.Errorf("the manifest cannot be read: %w", err)
			} else if f.Manifest, f.Err = manifest.Read(e.Name(), b); f.Err == nil {
				f.Err = MinVersionError(f.Manifest, s.version)
			}
		}
		if ok {
			taken[e.Name()] = f
			found = append(found, f)
		}
	}
	s.taken = taken
	return found, nil
}

// look reads the manifest of the plugin folder folder, grodt-plugin.yaml or manifest.json, and stamps the folder: its
// manifest, and the name, size, modification time and mode of each file in its bin folder. Two stamps differ when either
// changed.
func look(folder string) (stamp string, b []byte, err error) {
	path, err := manifest.Find(folder)
	if err == nil {
		b, err = os.ReadFile(path)
	}
	var stampBuilder strings.Builder
	fmt.Fprintf(&stampBuilder, "%q %v\n", b, err)
	bins, _ := os.ReadDir(filepath.Join(folder, "bin"))
	for _, bin := range bins {
		if info, err := bin.Info(); err == nil && info.Mode().IsRegular() {
			fmt.Fprintf(&stampBuilder, "%s %d %d %o\n", bin.Name(), info.Size(), info.ModTime().UnixNano(), info.Mode().Perm())
		}
	}
	return stampBuilder.String(), b, err
}

// hashBinaries returns the hex SHA-256 of the names, read and execute modes and contents of the files in folder's bin
// folder, all platforms' binaries, so that instances on different platforms that run the same release agree, and so
// that a binary made runnable (chmod 755) is a new revision, which is tried again. Write modes, which differ with the
// umask an archive was unpacked under, are left out.
func hashBinaries(folder string) string {
	h := sha256.New()
	bins, _ := os.ReadDir(filepath.Join(folder, "bin"))
	for _, bin := range bins {
		if !bin.Type().IsRegular() {
			continue
		}
		info, err := bin.Info()
		if err != nil {
			continue
		}
		fmt.Fprintf(h, "%s\x00%o\x00", bin.Name(), info.Mode().Perm()&0o555)
		if f, err := os.Open(filepath.Join(folder, "bin", bin.Name())); err == nil {
			io.Copy(h, f)
			f.Close()
		}
	}
	return hex.EncodeToString(h.Sum(nil))
}

// revision is what Scan puts in a Found's Revision: the hex SHA-256 of the folder's manifest, a zero and the hash of
// its binaries.
func revision(manifest []byte, hash string) string {
	return fmt.Sprintf("%x", sha256.Sum256(append(append(manifest, 0), hash...)))
}

// FolderRevision returns the revision a Scan of dir's parent would give the plugin folder dir: the hex SHA-256 of its
// manifest, a zero and the hash of its binaries, as Found.Revision holds.
func FolderRevision(dir string) (string, error) {
	path, err := manifest.Find(dir)
	if err != nil {
		return "", err
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return revision(b, hashBinaries(dir)), nil
}

// Merge returns the scans of the plugin folder and the plugin cache as one list, in the order of the plugins' folders.
// A plugin found in both is one Found, with Source "both", the folder's Dir and no manifest, so that it is listed as
// invalid and runs neither.
func Merge(folders, cache []Found) []Found {
	merged := make([]Found, 0, len(folders)+len(cache))
	at := map[string]int{}
	for _, f := range folders {
		at[f.Folder] = len(merged)
		merged = append(merged, f)
	}
	for _, f := range cache {
		if i, ok := at[f.Folder]; ok {
			merged[i].Source, merged[i].Manifest = "both", nil
			//lint:ignore ST1005 the user reads this as an instruction
			merged[i].Err = errors.New("Installed twice: remove one.")
			continue
		}
		at[f.Folder] = len(merged)
		merged = append(merged, f)
	}
	slices.SortFunc(merged, func(a, b Found) int { return strings.Compare(a.Folder, b.Folder) })
	return merged
}

// Asks returns what the manifest m asks for, which enabling a plugin confirms: the names of its jobs,
// providers, settings, market-data providers, storage collections, instrument kinds and backup destinations, and
// whether it asks for the server's own network.
func Asks(m *sdk.Manifest) api.PluginAsks {
	return api.PluginAsks{Jobs: keys(m.Jobs), Providers: keys(m.Providers), Settings: keys(m.Settings),
		MarketDataProviders: keys(m.MarketDataProviders), Collections: keys(m.Collections),
		InstrumentKinds: keys(m.InstrumentKinds), BackupDestinations: keys(m.BackupDestinations),
		PrivateNetwork: m.PrivateNetwork != nil && *m.PrivateNetwork}
}

// Added returns what asks asks for that confirmed did not, or nil when nothing: a plugin whose manifest asks for
// more than its enabling confirmed does not run until it is confirmed again.
func Added(asks, confirmed api.PluginAsks) *api.PluginAsks {
	minus := func(a, b []string) []string {
		out := []string{}
		for _, k := range a {
			if !slices.Contains(b, k) {
				out = append(out, k)
			}
		}
		return out
	}
	added := api.PluginAsks{Jobs: minus(asks.Jobs, confirmed.Jobs), Providers: minus(asks.Providers, confirmed.Providers),
		Settings:            minus(asks.Settings, confirmed.Settings),
		MarketDataProviders: minus(asks.MarketDataProviders, confirmed.MarketDataProviders),
		Collections:         minus(asks.Collections, confirmed.Collections),
		InstrumentKinds:     minus(asks.InstrumentKinds, confirmed.InstrumentKinds),
		BackupDestinations:  minus(asks.BackupDestinations, confirmed.BackupDestinations),
		PrivateNetwork:      asks.PrivateNetwork && !confirmed.PrivateNetwork}
	if !added.PrivateNetwork && len(added.Jobs)+len(added.Providers)+len(added.Settings)+
		len(added.MarketDataProviders)+len(added.Collections)+len(added.InstrumentKinds)+
		len(added.BackupDestinations) == 0 {
		return nil
	}
	return &added
}

// keys returns the keys of m in order, and an empty list, not nil, for none.
func keys[V any](m map[string]V) []string { return append([]string{}, slices.Sorted(maps.Keys(m))...) }
