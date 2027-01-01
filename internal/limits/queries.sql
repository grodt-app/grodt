-- The fixed statements of internal/limits: make sqlc writes the package q from them and the migrations.

-- name: GiveBackLimit :exec
UPDATE limit_counters SET count = count - 1
WHERE key = sqlc.arg(key) AND window_start = sqlc.arg(window_start);

-- name: DeleteOldLimitCounters :exec
DELETE FROM limit_counters WHERE window_start < sqlc.arg(before);
