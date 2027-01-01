-- The fixed statements of internal/backup: make sqlc writes the package q from them and the migrations.
-- The statements Make and Restore run on the copy through database/sql stay in Go, on their own handle.

-- name: LoadPassphrase :one
SELECT passphrase FROM backup_settings;

-- name: PassphraseSet :one
SELECT passphrase IS NOT NULL AS is_set FROM backup_settings;

-- name: SavePending :exec
UPDATE backup_settings SET pending_passphrase = sqlc.arg(pending_passphrase), pending_id = sqlc.arg(pending_id);

-- name: ConfirmPending :execrows
UPDATE backup_settings SET passphrase = pending_passphrase, pending_passphrase = NULL,
	pending_id = NULL, restored_unencrypted = false, passphrase_confirmed_at = sqlc.arg(confirmed_at)
	WHERE pending_id = sqlc.arg(pending_id);

-- name: LoadConfirmedPassphrase :one
SELECT passphrase, passphrase_confirmed_at FROM backup_settings;

-- name: RestoredUnencrypted :one
SELECT restored_unencrypted FROM backup_settings;

-- name: LoadSettings :one
SELECT enabled, frequency, weekday, hour, minute, time_zone FROM backup_settings;

-- name: SaveSettings :exec
UPDATE backup_settings SET enabled = sqlc.arg(enabled), frequency = sqlc.arg(frequency), weekday = sqlc.narg(weekday),
	hour = sqlc.arg(hour), minute = sqlc.arg(minute), time_zone = sqlc.arg(time_zone);

-- name: FirstUserTimeZone :one
SELECT time_zone FROM users ORDER BY created_at, id LIMIT 1;

-- name: LoadLocations :many
SELECT id, destination, name, enabled, keep FROM backup_locations;

-- name: SaveLocation :exec
INSERT INTO backup_locations (id, destination, name, enabled, keep)
VALUES (sqlc.arg(id), sqlc.arg(destination), sqlc.narg(name), sqlc.arg(enabled), sqlc.arg(keep))
ON CONFLICT (id) DO UPDATE SET destination = EXCLUDED.destination, name = EXCLUDED.name,
	enabled = EXCLUDED.enabled, keep = EXCLUDED.keep;

-- name: DeleteLocation :exec
DELETE FROM backup_locations WHERE id = sqlc.arg(id);

-- name: LoadLocationSettings :many
SELECT location_id, key, value, secret FROM backup_location_settings;

-- name: SaveLocationSetting :exec
INSERT INTO backup_location_settings (location_id, key, value, secret)
VALUES (sqlc.arg(location_id), sqlc.arg(key), sqlc.arg(value), sqlc.arg(secret))
ON CONFLICT (location_id, key) DO UPDATE SET value = EXCLUDED.value, secret = EXCLUDED.secret;

-- name: DeleteLocationSetting :exec
DELETE FROM backup_location_settings WHERE location_id = sqlc.arg(location_id) AND key = sqlc.arg(key);

-- name: TookDestinations :many
SELECT DISTINCT destination FROM backup_results WHERE run_id = sqlc.arg(run_id) AND error IS NULL;

-- name: RecordResult :exec
INSERT INTO backup_results (run_id, destination, file, size, error)
VALUES (sqlc.arg(run_id), sqlc.arg(destination), sqlc.arg(file), sqlc.arg(size), sqlc.narg(error));

-- name: PruneResults :exec
DELETE FROM backup_results WHERE run_id NOT IN (
	SELECT DISTINCT run_id FROM backup_results ORDER BY run_id DESC LIMIT sqlc.arg(keep));

-- name: DestinationResults :one
SELECT (SELECT max(backup_results.at) FROM backup_results
		WHERE backup_results.destination = sqlc.arg(dest) AND backup_results.error IS NULL) AS last_success,
	(SELECT backup_results.error FROM backup_results
		WHERE backup_results.destination = sqlc.arg(dest) ORDER BY backup_results.at DESC LIMIT 1) AS last_error;

-- name: LastResults :many
SELECT destination, error, created_at FROM (
	SELECT r.destination, r.error,
		coalesce(j.created_at, (SELECT max(r2.at) FROM backup_results r2 WHERE r2.run_id = r.run_id)) AS created_at,
		row_number() OVER (PARTITION BY r.destination ORDER BY r.at DESC) AS n
	FROM backup_results r
	LEFT JOIN job_runs j ON j.id = r.run_id
	WHERE r.run_id = (SELECT run_id FROM backup_results ORDER BY at DESC, run_id DESC LIMIT 1)
)
WHERE n = 1
ORDER BY destination;

