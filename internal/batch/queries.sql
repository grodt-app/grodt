-- The fixed statements of internal/batch: make sqlc writes the package q from them and the migrations.

-- name: TouchBatchOperation :one
UPDATE plugin_batch_operations SET used_at = sqlc.arg(used_at)
WHERE plugin_id = sqlc.arg(plugin_id)
	AND (owner_id = sqlc.arg(owner_id) OR (owner_id IS NULL AND sqlc.arg(owner_id) IS NULL))
	AND key = sqlc.arg(key)
RETURNING digest;

-- name: InsertBatchOperation :exec
INSERT INTO plugin_batch_operations (plugin_id, owner_id, key, digest) VALUES (sqlc.arg(plugin_id), sqlc.arg(owner_id), sqlc.arg(key), sqlc.arg(digest));

-- name: PruneBatchOperations :execrows
DELETE FROM plugin_batch_operations WHERE rowid IN (
	SELECT plugin_batch_operations.rowid FROM plugin_batch_operations
	WHERE plugin_batch_operations.used_at < sqlc.arg(used_at) LIMIT sqlc.arg(limit));

-- name: DeleteBatchOperationsOfPlugin :execrows
DELETE FROM plugin_batch_operations WHERE plugin_id = sqlc.arg(plugin_id);
