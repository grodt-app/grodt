package installs

import (
	"context"
	"encoding/json"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/grodt-app/grodt/internal/api"
)

// manifestListing is the part of a plugin's manifest the plugin directory reads. Unknown keys are ignored.
type manifestListing struct {
	ID                  string                     `json:"id"`
	Name                string                     `json:"name"`
	Description         string                     `json:"description"`
	MarketDataProviders map[string]json.RawMessage `json:"marketDataProviders"`
	BackupDestinations  map[string]json.RawMessage `json:"backupDestinations"`
	InstrumentKinds     map[string]json.RawMessage `json:"instrumentKinds"`
	AccountPanel        *string                    `json:"accountPanel"`
}

// listing returns the directory's listing of r given its manifest, which may be nil or invalid: then the repository's
// own name and description stand in, the id is empty and the group is other.
func listing(r FoundRepo, manifest []byte) api.PluginListing {
	var m manifestListing
	if len(manifest) > 0 {
		_ = json.Unmarshal(manifest, &m)
	}
	out := api.PluginListing{Repo: r.FullName, ID: m.ID, Name: m.Name, Description: m.Description}
	if out.Name == "" {
		out.Name = r.Name
	}
	if out.Description == "" {
		out.Description = r.Description
	}
	switch {
	case len(m.MarketDataProviders) > 0:
		out.Group = "prices"
	case len(m.BackupDestinations) > 0:
		out.Group = "backups"
	case len(m.InstrumentKinds) > 0 || m.AccountPanel != nil:
		out.Group = "accounts"
	default:
		out.Group = "other"
	}
	return out
}

// groupRank is the order the directory lists groups in.
var groupRank = map[string]int{"prices": 0, "backups": 1, "accounts": 2, "other": 3}

// Directory returns the plugins Grodt finds on GitHub, in public repositories tagged grodt-plugin, sorted by group
// and then by name. It caches them for an hour, by the manager's clock. A failed search returns the cached listings if
// any, however old, and never caches the failure.
func (m *Manager) Directory(ctx context.Context) ([]api.PluginListing, error) {
	m.directoryMu.Lock()
	defer m.directoryMu.Unlock()
	if !m.directoryAt.IsZero() && m.now().Sub(m.directoryAt) < time.Hour {
		return m.directory, nil
	}
	found, err := m.client.SearchPlugins(ctx)
	if err != nil {
		if !m.directoryAt.IsZero() {
			return m.directory, nil
		}
		return nil, err
	}
	var repos []FoundRepo
	for _, r := range found {
		if !r.Archived {
			repos = append(repos, r)
		}
	}
	listings := make([]api.PluginListing, len(repos))
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for i, r := range repos {
		wg.Add(1)
		go func(i int, r FoundRepo) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			owner, name, err := ParseRepo(r.FullName)
			var manifest []byte
			if err == nil {
				if b, err := m.client.Manifest(ctx, owner, name); err == nil {
					manifest = b
				}
			}
			listings[i] = listing(r, manifest)
		}(i, r)
	}
	wg.Wait()
	sort.SliceStable(listings, func(i, j int) bool {
		a, b := listings[i], listings[j]
		if groupRank[a.Group] != groupRank[b.Group] {
			return groupRank[a.Group] < groupRank[b.Group]
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	m.directory = listings
	m.directoryAt = m.now()
	return listings, nil
}
