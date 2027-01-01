-- A user's investment plan: lines each to buy an instrument with a market price every month in an account, optionally
-- in a portfolio, for an amount in any currency. A paused line is kept but not offered when the month is recorded.
-- Deleting an account or a portfolio deletes its lines.
CREATE TABLE plan_lines (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL REFERENCES users ON DELETE CASCADE,
    account_id TEXT NOT NULL,
    portfolio_id TEXT,
    instrument_id TEXT NOT NULL REFERENCES instruments,
    amount TEXT COLLATE decimal NOT NULL CHECK (amount > '0'),
    currency TEXT NOT NULL,
    paused INTEGER NOT NULL DEFAULT 0 CHECK (paused IN (0, 1)),
    position INTEGER NOT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z'),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z'),
    FOREIGN KEY (account_id, owner_id) REFERENCES accounts (id, owner_id) ON DELETE CASCADE,
    FOREIGN KEY (portfolio_id, owner_id) REFERENCES portfolios (id, owner_id) ON DELETE CASCADE
) STRICT;
CREATE INDEX plan_lines_owner ON plan_lines (owner_id, position);
