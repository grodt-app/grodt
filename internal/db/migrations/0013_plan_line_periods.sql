-- One line of a user's investment plan: a target amount to put into a portfolio (or into money without a portfolio,
-- portfolio_id nil) every period. A line is done for a period when the ledger has a buy in that portfolio dated
-- inside it.
CREATE TABLE plan_lines_new (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL REFERENCES users ON DELETE CASCADE,
    portfolio_id TEXT,
    amount TEXT COLLATE decimal NOT NULL CHECK (amount > '0'),
    currency TEXT NOT NULL,
    period TEXT NOT NULL DEFAULT 'monthly' CHECK (period IN ('weekly', 'everyTwoWeeks', 'twiceAMonth', 'monthly', 'every2Months', 'every3Months', 'every6Months', 'yearly')),
    position INTEGER NOT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z'),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z'),
    FOREIGN KEY (portfolio_id, owner_id) REFERENCES portfolios (id, owner_id) ON DELETE CASCADE
) STRICT;
INSERT INTO plan_lines_new (id, owner_id, portfolio_id, amount, currency, period, position, created_at, updated_at)
SELECT id, owner_id, portfolio_id, amount, currency, 'monthly', position, created_at, updated_at FROM plan_lines;
DROP TABLE plan_lines;
ALTER TABLE plan_lines_new RENAME TO plan_lines;
CREATE INDEX plan_lines_owner ON plan_lines (owner_id, position);
