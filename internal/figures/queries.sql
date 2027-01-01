-- The fixed statements of internal/figures: make sqlc writes the package q from them and the migrations.

-- name: Quotes :many
SELECT instrument_id, date, price FROM quotes WHERE instrument_id IN (sqlc.slice(ids)) ORDER BY instrument_id, date;

-- name: QuoteRevisions :many
SELECT currency AS "key", rev FROM fx_currencies WHERE currency IN (sqlc.slice(currencies))
UNION ALL SELECT instrument_id, rev FROM instrument_prices WHERE instrument_id IN (sqlc.slice(ids));
