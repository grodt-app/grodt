-- The fixed statements of internal/splits: make sqlc writes the package q from them and the migrations.

-- name: SplitsOf :many
SELECT id, instrument_id, date, new_units, old_units, reported_new, reported_old, reported_date, source, status
FROM instrument_splits WHERE instrument_id IN (sqlc.slice(instruments)) ORDER BY instrument_id, date;

-- name: GetSplit :one
SELECT id, instrument_id, date, new_units, old_units, reported_new, reported_old, reported_date, source, status
FROM instrument_splits WHERE id = sqlc.arg(id);

-- name: KeptFor :many
SELECT owner_id, split_id FROM kept_splits WHERE owner_id = sqlc.arg(owner_id);

-- name: KeepSplit :exec
INSERT INTO kept_splits (owner_id, split_id)
VALUES (sqlc.arg(owner_id), sqlc.arg(split_id))
ON CONFLICT DO NOTHING;

-- name: UnkeepSplit :exec
DELETE FROM kept_splits WHERE split_id = sqlc.arg(split_id);

-- name: QuotesFor :many
SELECT qt.date, qt.price FROM quotes qt JOIN instrument_prices p ON p.instrument_id = qt.instrument_id
WHERE qt.instrument_id = sqlc.arg(instrument_id) AND p.as_traded = 1 ORDER BY qt.date;

-- name: InsertSplit :exec
INSERT INTO instrument_splits (id, instrument_id, date, new_units, old_units, reported_new, reported_old,
    reported_date, source, status, created_at, updated_at)
VALUES (sqlc.arg(id), sqlc.arg(instrument_id), sqlc.arg(date), sqlc.arg(new_units), sqlc.arg(old_units),
    sqlc.narg(reported_new), sqlc.narg(reported_old), sqlc.narg(reported_date), sqlc.arg(source),
    sqlc.arg(status), sqlc.arg(created_at), sqlc.arg(updated_at));

-- name: UpdateSplitApplied :exec
UPDATE instrument_splits SET new_units = sqlc.arg(new_units), old_units = sqlc.arg(old_units),
    status = 'applied', updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- name: ChangeSplit :exec
UPDATE instrument_splits SET date = sqlc.arg(date), new_units = sqlc.arg(new_units), old_units = sqlc.arg(old_units),
    status = 'applied', updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- name: SetSplitUnchanged :exec
UPDATE instrument_splits SET status = 'unchanged', updated_at = sqlc.arg(updated_at)
WHERE id = sqlc.arg(id);

-- name: DeleteUserSplit :execrows
DELETE FROM instrument_splits WHERE id = sqlc.arg(id) AND source = 'user';
