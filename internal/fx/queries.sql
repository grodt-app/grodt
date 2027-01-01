-- The fixed statements of internal/fx: make sqlc writes the package q from them and the migrations.

-- name: LoadRates :many
SELECT currency, date, rate FROM fx_rates
WHERE currency IN (sqlc.slice(currencies))
ORDER BY currency, date;

-- name: LatestDate :one
SELECT CAST(coalesce(max(date), '') AS TEXT) AS latest FROM fx_rates;

-- name: LatestDateOf :one
SELECT CAST(coalesce(max(date), '') AS TEXT) AS latest FROM fx_rates WHERE currency IN (sqlc.slice(currencies));

-- name: UsedCurrencies :many
SELECT c FROM (SELECT currency AS c FROM accounts UNION SELECT currency FROM instruments
	UNION SELECT currency FROM portfolios UNION SELECT home_currency FROM users WHERE home_currency IS NOT NULL
	UNION SELECT currency FROM transactions) in_use
WHERE c <> 'EUR'
ORDER BY c;

-- name: EarliestTransactionDate :one
SELECT CAST(coalesce(min(date), '') AS TEXT) AS earliest FROM transactions;

-- name: FetchedCurrencies :many
SELECT currency, fetched_from, fetched_to FROM fx_currencies
WHERE currency IN (sqlc.slice(currencies));

-- name: UpsertRate :execrows
INSERT INTO fx_rates (currency, date, rate) VALUES (sqlc.arg(currency), sqlc.arg(date), sqlc.arg(rate))
ON CONFLICT (currency, date) DO UPDATE SET rate = excluded.rate WHERE fx_rates.rate <> excluded.rate;

-- name: UpsertFetchedDays :exec
INSERT INTO fx_currencies (currency, rev, fetched_from, fetched_to) VALUES (sqlc.arg(currency), sqlc.arg(rev), sqlc.arg(fetched_from), sqlc.arg(fetched_to))
ON CONFLICT (currency) DO UPDATE SET rev = fx_currencies.rev + EXCLUDED.rev,
	fetched_from = min(fx_currencies.fetched_from, EXCLUDED.fetched_from),
	fetched_to = max(fx_currencies.fetched_to, EXCLUDED.fetched_to);
