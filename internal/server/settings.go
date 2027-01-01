package server

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"net/http"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/limits"
	"github.com/grodt-app/grodt/internal/plugins"
	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/wire"
)

// Plugin settings and provider limits: a user sets a plugin's own
// settings once for the installation, and a user sets the ones its manifest declares perUser for themselves; a plugin
// reads them, and takes from the limits, with the SDK calls "setting" and "take". A secret's value is read only by the
// plugin: no response, plugin listing or log carries it, only whether it is set.

// manifest returns the manifest of the valid plugin id in the newest scan of the plugin folder, or nil.
func (s *Server) manifest(id string) *sdk.Manifest {
	if f, ok := plugins.Lookup(*s.found.Load(), id); ok {
		return f.Manifest
	}
	return nil
}

// settingsPlugin returns the plugin of the request's path and its manifest. Its error is 404 for a plugin not in the
// plugin folder, 409 for one whose manifest is not valid.
func (s *Server) settingsPlugin(r *http.Request) (id string, m *sdk.Manifest, err error) {
	p, m, err := s.pluginItem(r, r.PathValue("id"))
	if err != nil {
		return "", nil, err
	}
	if m == nil {
		return "", nil, conflict("", "This plugin's manifest is not valid, so it has no settings.")
	}
	return p.ID, m, nil
}

// getPluginSettings answers a plugin's settings and provider limits.
func (s *Server) getPluginSettings(w http.ResponseWriter, r *http.Request) error {
	id, m, err := s.settingsPlugin(r)
	if err != nil {
		return err
	}
	out, err := plugins.InstallationSettings(r.Context(), s.db, id, m)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// putPluginSettings sets the settings and provider limits the body names, keeps the others, and
// answers as getPluginSettings. The plugin reads a new value at its next Get, without a restart. It refreshes the
// snapshot.
func (s *Server) putPluginSettings(w http.ResponseWriter, r *http.Request) error {
	var req api.PluginSettingsUpdate
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	id, m, err := s.settingsPlugin(r)
	if err != nil {
		return err
	}
	if fields := plugins.CheckSettings(m, req); len(fields) > 0 {
		return invalid(fields)
	}
	err = db.BeginFunc(r.Context(), s.db, func(tx *db.Tx) error {
		return plugins.SetSettings(r.Context(), tx, id, m, req)
	})
	if err != nil {
		return err
	}
	if err := s.plugins.Refresh(r.Context()); err != nil {
		return err
	}
	return s.getPluginSettings(w, r)
}

// userSettingsPlugin returns the plugin of the request's path and its manifest, for the routes of a user's own
// settings. Its error is 404 for a plugin not in the plugin folder or one that serves the whole installation, and 409
// for one whose manifest is not valid.
func (s *Server) userSettingsPlugin(r *http.Request) (id string, m *sdk.Manifest, err error) {
	p, m, err := s.pluginItem(r, r.PathValue("id"))
	if err != nil {
		return "", nil, err
	}
	if m == nil {
		return "", nil, conflict("", "This plugin's manifest is not valid, so it has no settings.")
	}
	if plugins.InstallationWide(m) {
		return "", nil, errNotFound
	}
	return p.ID, m, nil
}

// getPluginUserSettings answers the logged-in user with the settings the plugin's manifest declares perUser, theirs.
func (s *Server) getPluginUserSettings(w http.ResponseWriter, r *http.Request) error {
	id, m, err := s.userSettingsPlugin(r)
	if err != nil {
		return err
	}
	out, err := plugins.OwnSettings(r.Context(), s.db, id, currentUser(r).ID, m)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, out)
	return nil
}

// putPluginUserSettings sets, for the logged-in user, the per-user settings the body names, keeps the others, and
// answers as getPluginUserSettings. The plugin reads a new value at its next Get, without a restart.
func (s *Server) putPluginUserSettings(w http.ResponseWriter, r *http.Request) error {
	var req api.PluginSettingsUpdate
	if err := decodeBody(w, r, &req); err != nil {
		return err
	}
	id, m, err := s.userSettingsPlugin(r)
	if err != nil {
		return err
	}
	owner := currentUser(r).ID
	if fields := plugins.CheckUserSettings(m, req); len(fields) > 0 {
		return invalid(fields)
	}
	err = db.BeginFunc(r.Context(), s.db, func(tx *db.Tx) error {
		return plugins.SetOwnSettings(r.Context(), tx, id, owner, m, req)
	})
	if err != nil {
		return err
	}
	return s.getPluginUserSettings(w, r)
}

// settingMethod answers the SDK call "setting" of the plugin c.Plugin: the value of one of its settings, "" when unset.
// A per-user setting answers the calling user's value, and "" in a call that has no owner.
func (s *Server) settingMethod(ctx context.Context, c plugins.Caller, req wire.SettingRequest) (any, error) {
	m := s.manifest(c.Plugin)
	if m == nil || !plugins.HasKey(m.Settings, req.Key) {
		return nil, fmt.Errorf("the manifest declares no setting %q", req.Key)
	}
	if plugins.IsPerUser(m.Settings[req.Key]) {
		if c.Owner == nil {
			return wire.Setting{}, nil
		}
		value, err := plugins.UserSetting(ctx, s.db, c.Plugin, *c.Owner, req.Key)
		if errors.Is(err, db.ErrNoRows) {
			err = nil
		}
		return wire.Setting{Value: value}, err
	}
	value, err := plugins.Setting(ctx, s.db, c.Plugin, req.Key)
	if errors.Is(err, db.ErrNoRows) {
		err = nil
	}
	return wire.Setting{Value: value}, err
}

// takeMethod answers the SDK call "take" of the plugin c.Plugin: it counts one request to one of its providers in each of
// the provider's limits, for each window the user's number when set and otherwise the manifest's, in limit_counters, so that every call of
// the plugin takes from the same counts. When a limit is reached, nothing is counted and the answer
// is when it allows one again.
func (s *Server) takeMethod(ctx context.Context, c plugins.Caller, req wire.TakeRequest) (any, error) {
	m := s.manifest(c.Plugin)
	if m == nil || !plugins.HasKey(m.Providers, req.Provider) {
		return nil, fmt.Errorf("the manifest declares no provider %q", req.Provider)
	}
	caps := api.ProviderLimits{PerMinute: m.Providers[req.Provider].PerMinute, PerDay: m.Providers[req.Provider].PerDay}
	o, err := plugins.ProviderLimit(ctx, s.db, c.Plugin, req.Provider)
	if err != nil && !errors.Is(err, db.ErrNoRows) {
		return nil, err
	}
	caps.PerMinute, caps.PerDay = cmp.Or(o.PerMinute, caps.PerMinute), cmp.Or(o.PerDay, caps.PerDay)
	now, key := s.now(), "provider:"+c.Plugin+"/"+req.Provider
	type window struct {
		key   string
		size  time.Duration
		limit *int
	}
	var taken []window
	// The minute first: a token taken and given back meanwhile then holds a concurrent request up for a minute, not a day.
	for _, w := range []window{{key + ":minute", time.Minute, caps.PerMinute}, {key + ":day", 24 * time.Hour, caps.PerDay}} {
		if w.limit == nil {
			continue
		}
		retryAt, err := limits.Take(ctx, s.db, w.key, *w.limit, w.size, now)
		if err == nil && retryAt.IsZero() {
			taken = append(taken, w)
			continue
		}
		for _, t := range taken { // no request is made, so none counts
			if err := limits.GiveBackLimit(ctx, s.db, t.key, t.size, now); err != nil {
				return nil, err
			}
		}
		if err != nil {
			return nil, err
		}
		return wire.Take{RetryAt: &retryAt}, nil
	}
	return wire.Take{OK: true}, nil
}
