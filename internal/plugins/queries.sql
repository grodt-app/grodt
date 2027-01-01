-- The fixed statements of internal/plugins' four tables: make sqlc writes the package q from them and the
-- migrations.

-- name: Enablements :many
SELECT plugin_id, owner_id, confirmed FROM plugin_enablements;

-- name: SettingKeys :many
SELECT plugin_id, key FROM plugin_settings;

-- name: Enable :exec
INSERT INTO plugin_enablements (plugin_id, owner_id, confirmed) VALUES (sqlc.arg(plugin_id), sqlc.arg(owner_id), sqlc.arg(confirmed))
ON CONFLICT (plugin_id, owner_id_key) DO UPDATE SET confirmed = EXCLUDED.confirmed;

-- name: Disable :exec
DELETE FROM plugin_enablements WHERE plugin_id = sqlc.arg(plugin_id)
	AND owner_id IS sqlc.narg(owner_id);

-- name: Settings :many
SELECT key, value FROM plugin_settings WHERE plugin_id = sqlc.arg(plugin_id);

-- name: Setting :one
SELECT value FROM plugin_settings WHERE plugin_id = sqlc.arg(plugin_id) AND key = sqlc.arg(key);

-- name: SetSetting :exec
INSERT INTO plugin_settings (plugin_id, key, value, secret)
VALUES (sqlc.arg(plugin_id), sqlc.arg(key), sqlc.arg(value), sqlc.arg(secret))
ON CONFLICT (plugin_id, key) DO UPDATE SET value = EXCLUDED.value, secret = EXCLUDED.secret;

-- name: DeleteSetting :exec
DELETE FROM plugin_settings WHERE plugin_id = sqlc.arg(plugin_id) AND key = sqlc.arg(key);

-- name: UserSettings :many
SELECT key, value FROM plugin_user_settings WHERE plugin_id = sqlc.arg(plugin_id) AND owner_id = sqlc.arg(owner_id);

-- name: UserSetting :one
SELECT value FROM plugin_user_settings
WHERE plugin_id = sqlc.arg(plugin_id) AND owner_id = sqlc.arg(owner_id) AND key = sqlc.arg(key);

-- name: SetUserSetting :exec
INSERT INTO plugin_user_settings (plugin_id, owner_id, key, value, secret)
VALUES (sqlc.arg(plugin_id), sqlc.arg(owner_id), sqlc.arg(key), sqlc.arg(value), sqlc.arg(secret))
ON CONFLICT (plugin_id, owner_id, key) DO UPDATE SET value = EXCLUDED.value, secret = EXCLUDED.secret;

-- name: DeleteUserSetting :exec
DELETE FROM plugin_user_settings WHERE plugin_id = sqlc.arg(plugin_id) AND owner_id = sqlc.arg(owner_id) AND key = sqlc.arg(key);

-- name: FlagSettingsSecrets :exec
UPDATE plugin_settings SET secret = 1
WHERE plugin_id = sqlc.arg(plugin_id) AND key IN (sqlc.slice(keys)) AND secret = 0;

-- name: FlagUserSettingsSecrets :exec
UPDATE plugin_user_settings SET secret = 1
WHERE plugin_id = sqlc.arg(plugin_id) AND key IN (sqlc.slice(keys)) AND secret = 0;

-- name: ProviderLimits :many
SELECT provider, per_minute, per_day FROM plugin_provider_limits WHERE plugin_id = sqlc.arg(plugin_id);

-- name: ProviderLimit :one
SELECT per_minute, per_day FROM plugin_provider_limits
WHERE plugin_id = sqlc.arg(plugin_id) AND provider = sqlc.arg(provider);

-- name: SetProviderLimit :exec
INSERT INTO plugin_provider_limits (plugin_id, provider, per_minute, per_day)
VALUES (sqlc.arg(plugin_id), sqlc.arg(provider), sqlc.narg(per_minute), sqlc.narg(per_day))
ON CONFLICT (plugin_id, provider) DO UPDATE SET per_minute = EXCLUDED.per_minute, per_day = EXCLUDED.per_day;

-- name: DeleteProviderLimit :exec
DELETE FROM plugin_provider_limits WHERE plugin_id = sqlc.arg(plugin_id) AND provider = sqlc.arg(provider);

-- name: DeletePluginSettings :execrows
DELETE FROM plugin_settings WHERE plugin_id = sqlc.arg(plugin_id);

-- name: DeletePluginUserSettings :execrows
DELETE FROM plugin_user_settings WHERE plugin_id = sqlc.arg(plugin_id);

-- name: DeletePluginProviderLimits :execrows
DELETE FROM plugin_provider_limits WHERE plugin_id = sqlc.arg(plugin_id);

-- name: DeletePluginEnablements :execrows
DELETE FROM plugin_enablements WHERE plugin_id = sqlc.arg(plugin_id);
