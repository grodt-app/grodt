-- The fixed statements of internal/places: make sqlc writes the package q from them and the migrations.

-- name: Brokerages :many
SELECT brokerages.id, brokerages.name,
	(SELECT count(*) FROM accounts a WHERE a.brokerage_id = brokerages.id),
	brokerages.created_at, brokerages.updated_at
FROM brokerages WHERE brokerages.owner_id = sqlc.arg(owner_id) ORDER BY brokerages.name_key, brokerages.id;

-- name: LoadBrokerage :one
SELECT brokerages.id, brokerages.name,
	(SELECT count(*) FROM accounts a WHERE a.brokerage_id = brokerages.id),
	brokerages.created_at, brokerages.updated_at
FROM brokerages WHERE brokerages.id = sqlc.arg(id) AND brokerages.owner_id = sqlc.arg(owner_id);

-- name: CreateBrokerage :exec
INSERT INTO brokerages (id, owner_id, name, name_key)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(name), sqlc.arg(name_key));

-- name: UpdateBrokerage :execrows
UPDATE brokerages SET name = coalesce(sqlc.narg(name), name), name_key = coalesce(sqlc.narg(name_key), name_key),
	updated_at = sqlc.arg(updated_at)
WHERE brokerages.id = sqlc.arg(id) AND brokerages.owner_id = sqlc.arg(owner_id);

-- name: DeleteBrokerage :execrows
DELETE FROM brokerages WHERE brokerages.id = sqlc.arg(id) AND brokerages.owner_id = sqlc.arg(owner_id);

-- name: Accounts :many
SELECT accounts.id, accounts.name, accounts.brokerage_id, accounts.currency,
	(SELECT count(*) FROM transactions t WHERE t.account_id = accounts.id AND t.owner_id = accounts.owner_id),
	accounts.created_at, accounts.updated_at
FROM accounts
WHERE accounts.owner_id = sqlc.arg(owner_id)
	AND (sqlc.narg(brokerage_id) IS NULL OR accounts.brokerage_id = sqlc.narg(brokerage_id))
ORDER BY accounts.name_key, accounts.id;

-- name: LoadAccount :one
SELECT accounts.id, accounts.name, accounts.brokerage_id, accounts.currency,
	(SELECT count(*) FROM transactions t WHERE t.account_id = accounts.id AND t.owner_id = accounts.owner_id),
	accounts.created_at, accounts.updated_at
FROM accounts WHERE accounts.id = sqlc.arg(id) AND accounts.owner_id = sqlc.arg(owner_id);

-- name: CreateAccount :exec
INSERT INTO accounts (id, owner_id, brokerage_id, name, name_key, currency)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(brokerage_id), sqlc.arg(name), sqlc.arg(name_key), sqlc.arg(currency));

-- name: UpdateAccount :execrows
UPDATE accounts SET name = coalesce(sqlc.narg(name), name), name_key = coalesce(sqlc.narg(name_key), name_key),
	brokerage_id = CASE WHEN CAST(sqlc.arg(brokerage_set) AS BOOLEAN) THEN sqlc.narg(brokerage_id) ELSE brokerage_id END,
	currency = coalesce(sqlc.narg(currency), currency), updated_at = sqlc.arg(updated_at)
WHERE accounts.id = sqlc.arg(id) AND accounts.owner_id = sqlc.arg(owner_id);

-- name: DeleteAccount :execrows
DELETE FROM accounts WHERE accounts.id = sqlc.arg(id) AND accounts.owner_id = sqlc.arg(owner_id);

-- name: Portfolios :many
SELECT portfolios.id, portfolios.name, portfolios.icon, portfolios.currency, portfolios.long_term,
	(SELECT count(*) FROM transactions t WHERE t.portfolio_id = portfolios.id AND t.owner_id = portfolios.owner_id),
	portfolios.created_at, portfolios.updated_at
FROM portfolios WHERE portfolios.owner_id = sqlc.arg(owner_id) ORDER BY portfolios.position, portfolios.id;

-- name: LoadPortfolio :one
SELECT portfolios.id, portfolios.name, portfolios.icon, portfolios.currency, portfolios.long_term,
	(SELECT count(*) FROM transactions t WHERE t.portfolio_id = portfolios.id AND t.owner_id = portfolios.owner_id),
	portfolios.created_at, portfolios.updated_at
FROM portfolios WHERE portfolios.id = sqlc.arg(id) AND portfolios.owner_id = sqlc.arg(owner_id);

-- name: CreatePortfolio :exec
INSERT INTO portfolios (id, owner_id, name, name_key, icon, currency, long_term, position)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.arg(name), sqlc.arg(name_key), sqlc.narg(icon), sqlc.arg(currency),
	sqlc.arg(long_term),
	(SELECT coalesce(max(portfolios.position), 0) + 1 FROM portfolios WHERE portfolios.owner_id = sqlc.arg(owner_id)));

-- name: UpdatePortfolio :execrows
UPDATE portfolios SET name = coalesce(sqlc.narg(name), name), name_key = coalesce(sqlc.narg(name_key), name_key),
	icon = CASE WHEN CAST(sqlc.arg(icon_set) AS BOOLEAN) THEN sqlc.narg(icon) ELSE icon END,
	currency = coalesce(sqlc.narg(currency), currency),
	long_term = CASE WHEN CAST(sqlc.arg(long_term_set) AS BOOLEAN)
		THEN CAST(sqlc.arg(long_term) AS BOOLEAN) ELSE long_term END,
	updated_at = sqlc.arg(updated_at)
WHERE portfolios.id = sqlc.arg(id) AND portfolios.owner_id = sqlc.arg(owner_id);

-- name: DeletePortfolio :execrows
DELETE FROM portfolios WHERE portfolios.id = sqlc.arg(id) AND portfolios.owner_id = sqlc.arg(owner_id);

-- name: PortfolioInnerTransfers :many
SELECT t.portfolio_id, o.portfolio_id, count(*) AS n
FROM transactions t
JOIN transactions o ON o.transfer_id = t.transfer_id AND o.id <> t.id AND o.account_id = t.account_id
WHERE t.owner_id = sqlc.arg(owner_id) AND t.portfolio_id IS NOT NULL
GROUP BY t.portfolio_id, o.portfolio_id
ORDER BY t.portfolio_id, o.portfolio_id NULLS FIRST;

-- name: PortfolioCount :one
SELECT count(*) FROM portfolios WHERE portfolios.owner_id = sqlc.arg(owner_id);

-- name: SetPortfolioPosition :execrows
UPDATE portfolios SET position = sqlc.arg(position)
WHERE portfolios.id = sqlc.arg(id) AND portfolios.owner_id = sqlc.arg(owner_id);

-- name: PlanLines :many
SELECT plan_lines.id, plan_lines.portfolio_id, plan_lines.amount, plan_lines.currency, plan_lines.period,
	plan_lines.created_at, plan_lines.updated_at
FROM plan_lines WHERE plan_lines.owner_id = sqlc.arg(owner_id)
ORDER BY plan_lines.position, plan_lines.created_at, plan_lines.id;

-- name: LoadPlanLine :one
SELECT plan_lines.id, plan_lines.portfolio_id, plan_lines.amount, plan_lines.currency, plan_lines.period,
	plan_lines.created_at, plan_lines.updated_at
FROM plan_lines WHERE plan_lines.id = sqlc.arg(id) AND plan_lines.owner_id = sqlc.arg(owner_id);

-- name: CreatePlanLine :exec
INSERT INTO plan_lines (id, owner_id, portfolio_id, amount, currency, period, position)
VALUES (sqlc.arg(id), sqlc.arg(owner_id), sqlc.narg(portfolio_id), sqlc.arg(amount), sqlc.arg(currency),
	sqlc.arg(period),
	(SELECT coalesce(max(plan_lines.position), 0) + 1 FROM plan_lines WHERE plan_lines.owner_id = sqlc.arg(owner_id)));

-- name: UpdatePlanLine :execrows
UPDATE plan_lines SET portfolio_id = sqlc.narg(portfolio_id), amount = sqlc.arg(amount), currency = sqlc.arg(currency),
	period = sqlc.arg(period), updated_at = sqlc.arg(updated_at)
WHERE plan_lines.id = sqlc.arg(id) AND plan_lines.owner_id = sqlc.arg(owner_id);

-- name: DeletePlanLine :execrows
DELETE FROM plan_lines WHERE plan_lines.id = sqlc.arg(id) AND plan_lines.owner_id = sqlc.arg(owner_id);

-- name: PlanLineCount :one
SELECT count(*) FROM plan_lines WHERE plan_lines.owner_id = sqlc.arg(owner_id);

-- name: SetPlanLinePosition :execrows
UPDATE plan_lines SET position = sqlc.arg(position)
WHERE plan_lines.id = sqlc.arg(id) AND plan_lines.owner_id = sqlc.arg(owner_id);

-- name: ScreenBrokerages :many
SELECT id, name FROM brokerages WHERE owner_id = sqlc.arg(owner_id) ORDER BY name_key, id;

-- name: ScreenPortfolios :many
SELECT id, name, icon, currency, long_term FROM portfolios
WHERE owner_id = sqlc.arg(owner_id) ORDER BY position, id;

-- name: ScreenAccounts :many
SELECT id, name, brokerage_id, currency FROM accounts WHERE owner_id = sqlc.arg(owner_id) ORDER BY name_key, id;

-- name: OwnAccount :one
SELECT EXISTS (SELECT 1 FROM accounts WHERE id = sqlc.arg(id) AND owner_id = sqlc.arg(owner_id));

-- name: OwnPortfolio :one
SELECT EXISTS (SELECT 1 FROM portfolios WHERE id = sqlc.arg(id) AND owner_id = sqlc.arg(owner_id));

-- name: OwnBrokerage :one
SELECT EXISTS (SELECT 1 FROM brokerages WHERE id = sqlc.arg(id) AND owner_id = sqlc.arg(owner_id));

-- name: AccountSummaries :many
SELECT a.id, a.name, a.currency, b.id, b.name
FROM accounts a JOIN brokerages b ON b.id = a.brokerage_id
WHERE a.owner_id = sqlc.arg(owner_id);
