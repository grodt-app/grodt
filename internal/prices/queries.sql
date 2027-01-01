-- The fixed statements of internal/prices: make sqlc writes the package q from them and the migrations.

-- name: ProviderOrder :many
SELECT provider_id, position FROM market_data_provider_order;

-- name: DeleteProviderOrder :exec
DELETE FROM market_data_provider_order;

-- name: Quotes :many
SELECT date, price, provider_id, fetched_at FROM quotes
WHERE instrument_id = sqlc.arg(instrument_id) AND (CAST(sqlc.arg(from_date) AS TEXT) = '' OR date >= CAST(sqlc.arg(from_date) AS TEXT))
	AND (CAST(sqlc.arg(to_date) AS TEXT) = '' OR date <= CAST(sqlc.arg(to_date) AS TEXT))
ORDER BY date;

-- name: InstrumentFreshness :many
SELECT i.id, CAST(coalesce((SELECT max(date) FROM quotes q WHERE q.instrument_id = i.id), '') AS TEXT) AS latest, coalesce(p.needs_symbol, 0)
FROM instruments i LEFT JOIN instrument_prices p ON p.instrument_id = i.id
WHERE EXISTS (SELECT 1 FROM transactions t WHERE t.instrument_id = i.id AND t.owner_id = sqlc.arg(owner))
	OR EXISTS (SELECT 1 FROM instrument_additions a WHERE a.instrument_id = i.id AND a.owner_id = sqlc.arg(owner));

-- name: IsEquity :one
SELECT EXISTS (SELECT 1 FROM instruments WHERE id = sqlc.arg(id) AND kind = 'equity');

-- name: CheckInstrument :exec
UPDATE instrument_prices SET checked_at = NULL WHERE instrument_id = sqlc.arg(instrument_id);

-- name: ProviderCodes :many
SELECT provider_id, code FROM provider_codes WHERE instrument_id = sqlc.arg(instrument_id);

-- name: CheckEquity :exec
UPDATE instrument_prices SET checked_at = sqlc.arg(checked_at) WHERE instrument_id = sqlc.arg(instrument_id);

-- name: FailEquity :exec
INSERT INTO instrument_prices (instrument_id, failed_at) VALUES (sqlc.arg(instrument_id), sqlc.arg(failed_at))
ON CONFLICT (instrument_id) DO UPDATE SET failed_at = EXCLUDED.failed_at;

-- name: NeedSymbol :exec
INSERT INTO instrument_prices (instrument_id, needs_symbol, checked_at) VALUES (sqlc.arg(instrument_id), true, sqlc.arg(checked_at))
ON CONFLICT (instrument_id) DO UPDATE SET needs_symbol = true, checked_at = excluded.checked_at, failed_at = NULL;

-- name: UpsertQuote :execrows
INSERT INTO quotes (instrument_id, date, price, provider_id, fetched_at)
VALUES (sqlc.arg(instrument_id), sqlc.arg(date), sqlc.arg(price), sqlc.arg(provider_id), sqlc.arg(fetched_at))
ON CONFLICT (instrument_id, date) DO UPDATE SET price = excluded.price, provider_id = excluded.provider_id,
	fetched_at = excluded.fetched_at
WHERE quotes.price <> excluded.price OR quotes.provider_id <> excluded.provider_id;

-- name: DeleteQuotes :execrows
DELETE FROM quotes WHERE instrument_id = sqlc.arg(instrument_id);

-- name: StoreQuotes :exec
INSERT INTO instrument_prices (instrument_id, rev, checked_at, as_traded)
VALUES (sqlc.arg(instrument_id), sqlc.arg(rev), sqlc.arg(checked_at), sqlc.arg(as_traded))
ON CONFLICT (instrument_id) DO UPDATE SET rev = instrument_prices.rev + EXCLUDED.rev, needs_symbol = false,
	checked_at = excluded.checked_at, failed_at = NULL,
	as_traded = max(instrument_prices.as_traded, excluded.as_traded);

-- name: DeleteCode :exec
DELETE FROM provider_codes WHERE instrument_id = sqlc.arg(instrument_id) AND provider_id = sqlc.arg(provider_id);

-- name: SetCode :exec
INSERT INTO provider_codes (instrument_id, provider_id, code) VALUES (sqlc.arg(instrument_id), sqlc.arg(provider_id), sqlc.arg(code))
ON CONFLICT (instrument_id, provider_id) DO UPDATE SET code = EXCLUDED.code;

-- name: NextEquity :one
SELECT i.id, i.symbol, i.exchange, i.currency, i.name, q.date,
	CAST(coalesce(q.fetched_at < date(q.date, '+1 day') || 'T00:00:00.000000Z', false) AS INTEGER) AS open,
	CAST(coalesce(p.failed_at >= sqlc.arg(created), false) AS INTEGER) AS failed,
	CAST(coalesce(p.as_traded, 0) AS INTEGER) AS as_traded,
	CAST(coalesce((SELECT min(qt.date) FROM quotes qt WHERE qt.instrument_id = i.id), '') AS TEXT) AS oldest
FROM instruments i LEFT JOIN instrument_prices p ON p.instrument_id = i.id
	LEFT JOIN quotes q ON q.instrument_id = i.id AND q.date = (SELECT max(date) FROM quotes WHERE instrument_id = i.id)
WHERE i.kind = 'equity'
	AND (EXISTS (SELECT 1 FROM transactions t WHERE t.instrument_id = i.id)
		OR EXISTS (SELECT 1 FROM instrument_additions a WHERE a.instrument_id = i.id))
	AND (p.checked_at IS NULL OR CAST(sqlc.arg(new_only) AS BOOLEAN) = false AND p.checked_at < sqlc.arg(created))
ORDER BY p.failed_at NULLS FIRST, p.checked_at NULLS FIRST, i.id LIMIT 1;

-- name: EquitySummary :one
SELECT count(*) AS n, count(CASE WHEN p.needs_symbol THEN 1 END) AS needs_symbol,
	count(CASE WHEN p.failed_at >= sqlc.arg(created) THEN 1 END) AS failed,
	count(CASE WHEN p.needs_symbol OR p.failed_at >= sqlc.arg(created) THEN 1 END) AS unfetched,
	CAST(coalesce((SELECT max(q.date) FROM quotes q), '') AS TEXT) AS latest
FROM instruments i LEFT JOIN instrument_prices p ON p.instrument_id = i.id
WHERE i.kind = 'equity'
	AND (EXISTS (SELECT 1 FROM transactions t WHERE t.instrument_id = i.id)
		OR EXISTS (SELECT 1 FROM instrument_additions a WHERE a.instrument_id = i.id));

