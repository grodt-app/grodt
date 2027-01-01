-- The fixed statements of internal/imports: make sqlc writes the package q from them and the migrations.

-- name: ImportMapping :one
SELECT mapping, created_at, updated_at FROM import_mappings WHERE account_id = sqlc.arg(account_id);

-- name: PutImportMapping :exec
INSERT INTO import_mappings (account_id, mapping, updated_at)
VALUES (sqlc.arg(account_id), sqlc.arg(mapping), sqlc.arg(updated_at))
ON CONFLICT (account_id) DO UPDATE SET mapping = excluded.mapping, updated_at = excluded.updated_at;
