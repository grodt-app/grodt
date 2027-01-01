-- The fixed statements of internal/installs: make sqlc writes the package q from them and the migrations.

-- name: InstallRows :many
SELECT plugin_id, repo, tag, version, coalesce(token, '') AS token, archive_sha256, revision,
	latest_tag, latest_version, check_error, repo_id, updated_at FROM plugin_installs ORDER BY plugin_id;

-- name: RecordInstallRepoID :exec
UPDATE plugin_installs SET repo_id = sqlc.arg(repo_id) WHERE plugin_id = sqlc.arg(plugin_id) AND repo_id IS NULL;

-- name: RecordInstallCheckError :exec
UPDATE plugin_installs SET check_error = sqlc.arg(check_error), checked_at = sqlc.arg(checked_at)
WHERE plugin_id = sqlc.arg(plugin_id);

-- name: RecordInstallUpdate :exec
UPDATE plugin_installs SET latest_tag = sqlc.narg(latest_tag), latest_version = sqlc.narg(latest_version),
	check_error = NULL, checked_at = sqlc.arg(checked_at) WHERE plugin_id = sqlc.arg(plugin_id);

-- name: InsertInstall :exec
INSERT INTO plugin_installs
	(plugin_id, repo, tag, version, token, archive_sha256, revision, installed_by, repo_id)
	VALUES (sqlc.arg(plugin_id), sqlc.arg(repo), sqlc.arg(tag), sqlc.arg(version), sqlc.narg(token),
		sqlc.arg(archive_sha256), sqlc.arg(revision), sqlc.arg(installed_by), sqlc.narg(repo_id));

-- name: UpdateInstall :exec
UPDATE plugin_installs SET tag = sqlc.arg(tag), version = sqlc.arg(version), archive_sha256 = sqlc.arg(archive_sha256),
	revision = sqlc.arg(revision), latest_tag = sqlc.narg(latest_tag), latest_version = sqlc.narg(latest_version),
	check_error = NULL, updated_at = sqlc.arg(updated_at)
WHERE plugin_id = sqlc.arg(plugin_id);

-- name: SetInstallToken :exec
UPDATE plugin_installs SET token = sqlc.narg(token), updated_at = sqlc.arg(updated_at)
WHERE plugin_id = sqlc.arg(plugin_id);

-- name: InstallData :one
SELECT
	(SELECT count(*) FROM plugin_documents d JOIN plugin_collections c ON c.id = d.collection_id
		WHERE c.plugin_id = sqlc.arg(plugin_id) AND d.owner_id IS NOT NULL) AS documents,
	(SELECT count(DISTINCT d.owner_id) FROM plugin_documents d JOIN plugin_collections c ON c.id = d.collection_id
		WHERE c.plugin_id = sqlc.arg(plugin_id) AND d.owner_id IS NOT NULL) AS owners,
	(SELECT count(*) FROM plugin_documents d JOIN plugin_collections c ON c.id = d.collection_id
		WHERE c.plugin_id = sqlc.arg(plugin_id) AND d.owner_id IS NULL) AS shared_documents,
	(SELECT count(*) FROM plugin_settings WHERE plugin_id = sqlc.arg(plugin_id))
		+ (SELECT count(*) FROM plugin_user_settings WHERE plugin_id = sqlc.arg(plugin_id)) AS settings,
	(SELECT count(*) FROM plugin_enablements WHERE plugin_id = sqlc.arg(plugin_id)) AS enablings;

-- name: DeleteInstall :execrows
DELETE FROM plugin_installs WHERE plugin_id = sqlc.arg(plugin_id);
