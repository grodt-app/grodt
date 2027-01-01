package plugins

import (
	"context"
	"fmt"
	"maps"
	"slices"
	"strings"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/plugins/q"
	"github.com/grodt-app/grodt/sdk"
)

// Plugin settings: a user sets a plugin's own settings once for the
// installation, and a user sets the ones its manifest declares perUser for themselves; a plugin reads them, and takes
// from the limits, with the SDK calls "setting" and "take". A secret's value is read only by the plugin: no response,
// plugin listing or log carries it, only whether it is set.

// maxSettingLength is the longest value a setting may have, in bytes.
const maxSettingLength = 4096

// IsSecret says whether the manifest setting s is a secret.
func IsSecret(s sdk.Setting) bool { return s.Secret != nil && *s.Secret }

// IsPerUser says whether the manifest setting s is one each user sets for themselves.
func IsPerUser(s sdk.Setting) bool { return s.PerUser != nil && *s.PerUser }

// secretFlag is 1 when the manifest setting s is a secret and 0 otherwise, for a column of 0 and 1.
func secretFlag(s sdk.Setting) int64 {
	if IsSecret(s) {
		return 1
	}
	return 0
}

// HasKey says whether m has key, a manifest's map of settings, providers or collections.
func HasKey[V any](m map[string]V, key string) bool {
	_, ok := m[key]
	return ok
}

// CheckSettings returns what is wrong with a user's update of the plugin's settings and provider limits, by request
// field, or an empty map when nothing is. The messages never repeat a value, which may be a secret.
func CheckSettings(m *sdk.Manifest, req api.PluginSettingsUpdate) map[string]string {
	fields := map[string]string{}
	for key, value := range req.Settings {
		switch {
		case !HasKey(m.Settings, key):
			fields["settings."+key] = "This plugin has no such setting."
		case IsPerUser(m.Settings[key]):
			fields["settings."+key] = "Each user sets this setting for themselves."
		case len(value) > maxSettingLength:
			fields["settings."+key] = fmt.Sprintf("Must be at most %d bytes.", maxSettingLength)
		case strings.ContainsRune(value, 0): // SQLite's text stops at it
			fields["settings."+key] = "Must not contain a NUL character."
		}
	}
	for name, l := range req.Limits {
		switch {
		case !HasKey(m.Providers, name):
			fields["limits."+name] = "This plugin has no such provider."
		case l == nil:
		case l.PerMinute != nil && *l.PerMinute < 1:
			fields["limits."+name+".perMinute"] = "Must be at least 1, or null for the plugin's own limit."
		case l.PerDay != nil && *l.PerDay < 1:
			fields["limits."+name+".perDay"] = "Must be at least 1, or null for the plugin's own limit."
		}
	}
	return fields
}

// CheckUserSettings returns what is wrong with a user's update of their own settings of the plugin, by request field,
// or an empty map when nothing is. The messages never repeat a value, which may be a secret.
func CheckUserSettings(m *sdk.Manifest, req api.PluginSettingsUpdate) map[string]string {
	fields := map[string]string{}
	if req.Limits != nil {
		fields["limits"] = "Limits are set for the whole installation."
	}
	for key, value := range req.Settings {
		switch {
		case !HasKey(m.Settings, key) || !IsPerUser(m.Settings[key]):
			fields["settings."+key] = "This plugin has no such setting."
		case len(value) > maxSettingLength:
			fields["settings."+key] = fmt.Sprintf("Must be at most %d bytes.", maxSettingLength)
		case strings.ContainsRune(value, 0): // SQLite's text stops at it
			fields["settings."+key] = "Must not contain a NUL character."
		}
	}
	return fields
}

// InstallationSettings returns the settings and provider limits of the plugin id, whose manifest is m, as set for
// the installation: without the value of a secret, and without the settings each user sets for themselves.
func InstallationSettings(ctx context.Context, d db.Querier, pluginID string, m *sdk.Manifest) (api.PluginSettings, error) {
	out := api.PluginSettings{Settings: []api.PluginSetting{}, Providers: []api.PluginProvider{}}
	values, err := Settings(ctx, d, pluginID)
	if err != nil {
		return out, err
	}
	overrides, err := ProviderLimits(ctx, d, pluginID)
	if err != nil {
		return out, err
	}
	for _, key := range slices.Sorted(maps.Keys(m.Settings)) {
		setting := m.Settings[key]
		if IsPerUser(setting) {
			continue // each user has their own
		}
		v, set := values[key]
		item := api.PluginSetting{Key: key, Label: setting.Label, Secret: IsSecret(setting),
			Required: setting.Required != nil && *setting.Required, Set: set}
		if set && !item.Secret {
			item.Value = &v
		}
		out.Settings = append(out.Settings, item)
	}
	for _, name := range slices.Sorted(maps.Keys(m.Providers)) {
		p := api.PluginProvider{Name: name, Default: api.ProviderLimits{PerMinute: m.Providers[name].PerMinute, PerDay: m.Providers[name].PerDay}}
		if o, ok := overrides[name]; ok {
			p.Override = &o
		}
		out.Providers = append(out.Providers, p)
	}
	return out, nil
}

// OwnSettings returns the settings the plugin id's manifest m declares perUser, as the user owner sees them: without the
// value of a secret.
func OwnSettings(ctx context.Context, d db.Querier, pluginID string, owner uuid.UUID, m *sdk.Manifest) (api.PluginSettings, error) {
	out := api.PluginSettings{Settings: []api.PluginSetting{}, Providers: []api.PluginProvider{}}
	values, err := UserSettings(ctx, d, pluginID, owner)
	if err != nil {
		return out, err
	}
	for _, key := range slices.Sorted(maps.Keys(m.Settings)) {
		setting := m.Settings[key]
		if !IsPerUser(setting) {
			continue
		}
		v, set := values[key]
		item := api.PluginSetting{Key: key, Label: setting.Label, Secret: IsSecret(setting),
			Required: setting.Required != nil && *setting.Required, Set: set}
		if set && !item.Secret {
			item.Value = &v
		}
		out.Settings = append(out.Settings, item)
	}
	return out, nil
}

// SetSettings writes the settings and provider limits a user's request names, and keeps the others: the plugin reads
// a new value at its next Get, without a restart.
func SetSettings(ctx context.Context, d db.Querier, pluginID string, m *sdk.Manifest, req api.PluginSettingsUpdate) error {
	for key, value := range req.Settings {
		if err := SetSetting(ctx, d, pluginID, key, value, secretFlag(m.Settings[key])); err != nil {
			return err
		}
	}
	for name, limits := range req.Limits {
		if err := SetProviderLimit(ctx, d, pluginID, name, limits); err != nil {
			return err
		}
	}
	return nil
}

// SetOwnSettings writes the settings of the user owner that the request names, and keeps the others: the plugin reads
// a new value at its next Get, without a restart.
func SetOwnSettings(ctx context.Context, d db.Querier, pluginID string, owner uuid.UUID, m *sdk.Manifest, req api.PluginSettingsUpdate) error {
	for key, value := range req.Settings {
		if err := SetUserSetting(ctx, d, pluginID, owner, key, value, secretFlag(m.Settings[key])); err != nil {
			return err
		}
	}
	return nil
}

// DeletePlugin deletes the plugin's settings, its settings of each user, its provider limits and its enablements, of
// every owner and of the installation, in d, and says how many rows it deleted.
func DeletePlugin(ctx context.Context, d db.Querier, pluginID string) (int64, error) {
	n, err := q.New().DeletePluginSettings(ctx, d, pluginID)
	if err != nil {
		return n, err
	}
	ofUsers, err := q.New().DeletePluginUserSettings(ctx, d, pluginID)
	if err != nil {
		return n + ofUsers, err
	}
	limits, err := q.New().DeletePluginProviderLimits(ctx, d, pluginID)
	if err != nil {
		return n + ofUsers + limits, err
	}
	enabled, err := q.New().DeletePluginEnablements(ctx, d, pluginID)
	return n + ofUsers + limits + enabled, err
}
