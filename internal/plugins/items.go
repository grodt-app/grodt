package plugins

import (
	"slices"
	"strings"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
)

// HostState is what the host says of a plugin's process: the state it is in, why it failed, and the SDK version of its
// binary.
type HostState struct {
	Status     string
	Error      *string
	SDKVersion *string
}

// Items returns the plugins of the plugin folder as the user u sees them: the plugins of the newest scan, each with its
// state for u, and, as items of their own, the installs this server's cache does not hold, unavailable and with why. An
// install's copy in the cache takes the source of its install, which Items reads from installs. failing says why the
// sync could not fill an install's folder, and host is what the host says of each plugin's process. The items are in
// the order of their ids.
func Items(snap Snapshot, found []Found, u uuid.UUID, installs []Install, failing map[string]string,
	host map[string]HostState) []api.Plugin {
	items := []api.Plugin{}
	sources := make(map[string]api.PluginSource, len(installs))
	for _, in := range installs {
		sources[in.ID] = in.Source
	}
	listed := map[string]bool{}
	for _, f := range found {
		listed[f.Folder] = true
		source := api.PluginSource{Kind: f.Source}
		if f.Source == "cache" {
			if installed, ok := sources[f.Folder]; ok {
				source = installed
			}
		}
		p := api.Plugin{ID: f.Folder, Status: "disabled", Revision: f.Revision, Source: source}
		if f.Err != nil {
			p.Status, p.Error = "invalid", new(f.Err.Error())
		} else {
			p.Name, p.Version, p.Description = &f.Manifest.Name, &f.Manifest.Version, &f.Manifest.Description
			p.Installation, p.Asks = InstallationWide(f.Manifest), new(Asks(f.Manifest))
			for _, setting := range f.Manifest.Settings {
				if IsPerUser(setting) {
					p.PerUserSettings = true
					break
				}
			}
			state := host[f.Folder]
			switch enabled, added := snap.For(f, u); {
			case added != nil:
				p.Status, p.Added = "unconfirmed", added
			case enabled:
				if p.Status, p.Error = state.Status, state.Error; p.Status != "failed" && snap.NeedsSetup(f.Folder) {
					p.Status = "needs_setup" // and its process runs, or starts, as before
				}
			}
			p.SDKVersion = state.SDKVersion
			if failure, failed := failing[f.Folder]; failed && f.Source == "cache" {
				p.Status, p.Error = "unavailable", new(failure)
			}
		}
		items = append(items, p)
	}
	for _, in := range installs {
		if listed[in.ID] {
			continue
		}
		version := in.Version
		message := "Not on this server yet: it is being downloaded."
		if failure, failed := failing[in.ID]; failed {
			message = failure
		}
		items = append(items, api.Plugin{ID: in.ID, Version: &version, Status: "unavailable", Error: &message,
			Source: in.Source})
	}
	slices.SortFunc(items, func(a, b api.Plugin) int { return strings.Compare(a.ID, b.ID) })
	return items
}
