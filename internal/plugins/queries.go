package plugins

import (
	"context"
	"encoding/json"
	"slices"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/plugins/q"
)

// The statements of the four plugin tables: each is one query of queries.sql, with plain values or this
// package's types, so that the package q stays internal to this package, and these tables stay this package's to write.

// Enablements returns the rows of plugin_enablements: the plugin, its owner, nil when it is enabled for the whole
// installation, and what its manifest asked for when it was enabled.
func Enablements(ctx context.Context, d db.Querier) ([]Enablement, error) {
	rows, err := q.New().Enablements(ctx, d)
	if err != nil {
		return nil, err
	}
	all := make([]Enablement, 0, len(rows))
	for _, row := range rows {
		e := Enablement{Plugin: row.PluginID, Owner: row.OwnerID}
		// The confirmed row comes as JSON text: the generated code reads no JSON itself.
		if err := json.Unmarshal([]byte(row.Confirmed), &e.Confirmed); err != nil {
			return nil, err
		}
		all = append(all, e)
	}
	return all, nil
}

// SettingKeys returns the keys of plugin_settings that have a value (values are not read), by plugin id.
func SettingKeys(ctx context.Context, d db.Querier) (map[string][]string, error) {
	rows, err := q.New().SettingKeys(ctx, d)
	if err != nil {
		return nil, err
	}
	set := map[string][]string{}
	for _, row := range rows {
		set[row.PluginID] = append(set[row.PluginID], row.Key)
	}
	return set, nil
}

// Enable enables the plugin for owner, or for the whole installation when owner is nil, and records asks, its
// manifest's asks, as what that enabling confirmed: enabling again confirms what the manifest asks for now.
func Enable(ctx context.Context, d db.Querier, pluginID string, owner *uuid.UUID, asks api.PluginAsks) error {
	confirmed, err := json.Marshal(asks)
	if err != nil {
		return err
	}
	return q.New().Enable(ctx, d, q.EnableParams{PluginID: pluginID, OwnerID: owner, Confirmed: string(confirmed)})
}

// DeleteEnablements deletes the enablings of the plugin id, of every owner and of the installation. An install calls it
// so that the plugin starts disabled.
func DeleteEnablements(ctx context.Context, d db.Querier, pluginID string) error {
	_, err := q.New().DeletePluginEnablements(ctx, d, pluginID)
	return err
}

// Disable disables the plugin for owner, or for the whole installation when owner is nil.
func Disable(ctx context.Context, d db.Querier, pluginID string, owner *uuid.UUID) error {
	return q.New().Disable(ctx, d, q.DisableParams{PluginID: pluginID, OwnerID: owner})
}

// Settings returns the settings of the plugin id, by key.
func Settings(ctx context.Context, d db.Querier, pluginID string) (map[string]string, error) {
	rows, err := q.New().Settings(ctx, d, pluginID)
	if err != nil {
		return nil, err
	}
	values := make(map[string]string, len(rows))
	for _, row := range rows {
		values[row.Key] = row.Value
	}
	return values, nil
}

// Setting returns the value of the plugin id's setting key, db.ErrNoRows when it is unset.
func Setting(ctx context.Context, d db.Querier, pluginID, key string) (string, error) {
	return q.New().Setting(ctx, d, q.SettingParams{PluginID: pluginID, Key: key})
}

// SetSetting writes the setting key of the plugin id to value, a secret when secret is 1, or deletes it when value is
// empty, which is never stored: a key without a row is unset.
func SetSetting(ctx context.Context, d db.Querier, pluginID, key, value string, secret int64) error {
	if value == "" {
		return q.New().DeleteSetting(ctx, d, q.DeleteSettingParams{PluginID: pluginID, Key: key})
	}
	return q.New().SetSetting(ctx, d, q.SetSettingParams{PluginID: pluginID, Key: key, Value: value, Secret: secret})
}

// UserSettings returns the settings the plugin id declares per user, of owner, by key.
func UserSettings(ctx context.Context, d db.Querier, pluginID string, owner uuid.UUID) (map[string]string, error) {
	rows, err := q.New().UserSettings(ctx, d, q.UserSettingsParams{PluginID: pluginID, OwnerID: owner})
	if err != nil {
		return nil, err
	}
	values := make(map[string]string, len(rows))
	for _, row := range rows {
		values[row.Key] = row.Value
	}
	return values, nil
}

// UserSetting returns the value of the plugin id's setting key of owner, db.ErrNoRows when it is unset.
func UserSetting(ctx context.Context, d db.Querier, pluginID string, owner uuid.UUID, key string) (string, error) {
	return q.New().UserSetting(ctx, d, q.UserSettingParams{PluginID: pluginID, OwnerID: owner, Key: key})
}

// SetUserSetting writes the per-user setting key of the plugin id and owner to value, a secret when secret is 1, or
// deletes it when value is empty, which is never stored: a key without a row is unset.
func SetUserSetting(ctx context.Context, d db.Querier, pluginID string, owner uuid.UUID, key, value string, secret int64) error {
	if value == "" {
		return q.New().DeleteUserSetting(ctx, d, q.DeleteUserSettingParams{PluginID: pluginID, OwnerID: owner, Key: key})
	}
	return q.New().SetUserSetting(ctx, d, q.SetUserSettingParams{PluginID: pluginID, OwnerID: owner, Key: key,
		Value: value, Secret: secret})
}

// FlagSecrets marks the stored settings of the plugin id whose keys are keys as secret, in plugin_settings or, when
// perUser, in plugin_user_settings: only the rows not marked yet, so that a second call writes nothing. It sends at
// most 500 keys in one statement, because SQLite refuses a statement with more than 32,766 variables.
func FlagSecrets(ctx context.Context, d db.Querier, pluginID string, keys []string, perUser bool) error {
	for chunk := range slices.Chunk(keys, 500) {
		if perUser {
			if err := q.New().FlagUserSettingsSecrets(ctx, d, q.FlagUserSettingsSecretsParams{PluginID: pluginID, Keys: chunk}); err != nil {
				return err
			}
		} else {
			if err := q.New().FlagSettingsSecrets(ctx, d, q.FlagSettingsSecretsParams{PluginID: pluginID, Keys: chunk}); err != nil {
				return err
			}
		}
	}
	return nil
}

// ProviderLimits returns a user's request limits of the plugin id's providers, by provider; a provider without a row
// has the manifest's own.
func ProviderLimits(ctx context.Context, d db.Querier, pluginID string) (map[string]api.ProviderLimits, error) {
	rows, err := q.New().ProviderLimits(ctx, d, pluginID)
	if err != nil {
		return nil, err
	}
	limits := make(map[string]api.ProviderLimits, len(rows))
	for _, row := range rows {
		limits[row.Provider] = api.ProviderLimits{PerMinute: intOf(row.PerMinute), PerDay: intOf(row.PerDay)}
	}
	return limits, nil
}

// ProviderLimit returns a user's request limits of the plugin id's provider, db.ErrNoRows when it has none.
func ProviderLimit(ctx context.Context, d db.Querier, pluginID, provider string) (api.ProviderLimits, error) {
	row, err := q.New().ProviderLimit(ctx, d, q.ProviderLimitParams{PluginID: pluginID, Provider: provider})
	if err != nil {
		return api.ProviderLimits{}, err
	}
	return api.ProviderLimits{PerMinute: intOf(row.PerMinute), PerDay: intOf(row.PerDay)}, nil
}

// SetProviderLimit writes a user's request limits of the plugin id's provider, or deletes its row when limits is nil
// or has neither number, which is the manifest's own.
func SetProviderLimit(ctx context.Context, d db.Querier, pluginID, provider string, limits *api.ProviderLimits) error {
	if limits == nil || limits.PerMinute == nil && limits.PerDay == nil {
		return q.New().DeleteProviderLimit(ctx, d, q.DeleteProviderLimitParams{PluginID: pluginID, Provider: provider})
	}
	return q.New().SetProviderLimit(ctx, d, q.SetProviderLimitParams{PluginID: pluginID, Provider: provider,
		PerMinute: int64Of(limits.PerMinute), PerDay: int64Of(limits.PerDay)})
}

// intOf makes the API's nullable number of a nullable INTEGER column.
func intOf(v *int64) *int {
	if v == nil {
		return nil
	}
	n := int(*v)
	return &n
}

// int64Of makes a nullable INTEGER column's value of the API's nullable number.
func int64Of(v *int) *int64 {
	if v == nil {
		return nil
	}
	n := int64(*v)
	return &n
}
