-- The fixed statements of internal/ledger: make sqlc writes the package q from them and the migrations.
-- The statements built from parts stay in Go: the columns of a transaction with its counterpart, selectInstruments with a
-- condition, the guards' read, the filtered page, Cash, Replayed and rememberDeleted.

-- name: DeletedRowExists :one
SELECT EXISTS (SELECT 1 FROM owner_deleted_rows
	WHERE owner_id = sqlc.arg(owner_id) AND plugin_id = sqlc.arg(plugin_id) AND key = sqlc.arg(key));

-- name: InstrumentExists :one
SELECT id FROM instruments WHERE id = sqlc.arg(id);

-- name: InsertTransferRow :execrows
INSERT INTO transactions (id, owner_id, account_id, portfolio_id, type, date, instrument_id, quantity, price,
	amount, currency, settlement, transfer_id, source, idempotency_key)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(account_id), sqlc.narg(portfolio_id), sqlc.arg(type),
	sqlc.arg(date), sqlc.narg(instrument_id), sqlc.narg(quantity), sqlc.narg(price), sqlc.arg(amount),
	sqlc.arg(currency), sqlc.arg(settlement), sqlc.narg(transfer_id), sqlc.arg(source), sqlc.narg(idempotency_key))
ON CONFLICT (owner_id, source, idempotency_key) DO NOTHING;

-- name: DeleteTransactionsOfAccount :exec
DELETE FROM transactions WHERE owner_id = sqlc.arg(owner_id) AND account_id = sqlc.arg(account_id);

-- name: DeleteAccount :execrows
DELETE FROM accounts WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: DeleteTransactionsOfPortfolio :exec
DELETE FROM transactions WHERE owner_id = sqlc.arg(owner_id) AND portfolio_id = sqlc.arg(portfolio_id);

-- name: DeletePortfolio :execrows
DELETE FROM portfolios WHERE owner_id = sqlc.arg(owner_id) AND id = sqlc.arg(id);

-- name: DeleteTransfersBetweenPortfolios :exec
DELETE FROM transactions WHERE id IN (
	SELECT t.id FROM transactions t JOIN transactions o
		ON t.owner_id = sqlc.arg(owner_id) AND o.owner_id = sqlc.arg(owner_id) AND o.transfer_id = t.transfer_id
			AND o.id <> t.id
			AND o.account_id = t.account_id
			AND (t.portfolio_id = sqlc.arg(portfolio_id)
					AND o.portfolio_id IS sqlc.narg(to)
				OR o.portfolio_id = sqlc.arg(portfolio_id)
					AND t.portfolio_id IS sqlc.narg(to)));

-- name: ShortfallPlace :one
SELECT a.name AS account, b.name AS brokerage, p.name AS portfolio
FROM accounts a JOIN brokerages b ON b.id = a.brokerage_id
LEFT JOIN portfolios p ON p.id = sqlc.narg(portfolio_id)
WHERE a.id = sqlc.arg(account_id);

-- name: InsertInstrument :exec
INSERT INTO instruments (id, kind, symbol, exchange, name, currency)
VALUES (sqlc.arg(id), sqlc.arg(kind), sqlc.arg(symbol), sqlc.narg(exchange), sqlc.arg(name), sqlc.arg(currency));

-- name: InsertInstrumentIfAbsent :exec
INSERT INTO instruments (id, kind, symbol, exchange, name, currency)
VALUES (sqlc.arg(id), sqlc.arg(kind), sqlc.arg(symbol), sqlc.narg(exchange), sqlc.arg(name), sqlc.arg(currency))
ON CONFLICT DO NOTHING;

-- name: AddInstrumentAddition :exec
INSERT INTO instrument_additions (owner_id, instrument_id) VALUES (sqlc.arg(owner_id), sqlc.arg(instrument_id))
ON CONFLICT DO NOTHING;

-- name: ClaimKind :exec
INSERT INTO instrument_kinds (kind, plugin_id) VALUES (sqlc.arg(kind), sqlc.arg(plugin_id))
ON CONFLICT (kind) DO NOTHING;

-- name: InstrumentKindOwners :many
SELECT kind, plugin_id FROM instrument_kinds;

-- name: KindOwner :one
SELECT plugin_id FROM instrument_kinds WHERE kind = sqlc.arg(kind);

-- name: InstrumentUsed :one
SELECT EXISTS (SELECT 1 FROM transactions
	WHERE owner_id = sqlc.arg(owner_id) AND instrument_id = sqlc.arg(instrument_id));

-- name: DeleteInstrumentHidden :exec
DELETE FROM instrument_hidden WHERE owner_id = sqlc.arg(owner_id) AND instrument_id = sqlc.arg(instrument_id);

-- name: AddInstrumentHidden :exec
INSERT INTO instrument_hidden (owner_id, instrument_id) VALUES (sqlc.arg(owner_id), sqlc.arg(instrument_id))
ON CONFLICT DO NOTHING;

-- name: DeleteInstrumentAddition :execrows
DELETE FROM instrument_additions WHERE owner_id = sqlc.arg(owner_id) AND instrument_id = sqlc.arg(instrument_id);

-- name: CreationKeys :many
SELECT id, idempotency_key FROM transactions
WHERE owner_id = sqlc.arg(owner_id) AND source = sqlc.arg(source) AND id IN (sqlc.slice(ids))
	AND idempotency_key IS NOT NULL;
