-- The schema of a Grodt database, the state of the migrations 0001 to 0039 that came before.
--
-- Every table is STRICT. A numeric column is TEXT with the `decimal` collation, so a value is kept exactly as it was
-- written and compared by value, in an index too. A jsonb column is TEXT of JSON, which CHECK (json_valid(...)) keeps
-- valid. A unique key that must treat nulls as equal uses a generated <column>_key column, coalescing the null to ''.

PRAGMA application_id = 1196576580;

-- Records which migrations have run. The runner adds each file's name in the same transaction as the file.
CREATE TABLE schema_migrations (
    name TEXT PRIMARY KEY,
    applied_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z')
) STRICT;

-- A user is also the owner of their data: other tables' owner_id references users.id.
CREATE TABLE users (
    id TEXT PRIMARY KEY,
    -- As typed; unique without regard to capitals, which the server compares in lower case. Only ASCII letters,
    -- digits, dots, dashes and underscores, so lower() needs no collation.
    username TEXT NOT NULL,
    -- scrypt with its parameters, see internal/server/password.go.
    password_hash TEXT NOT NULL,
    home_currency TEXT,
    time_zone TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z'),
    -- Each user's "Number and date format": a tag of api.Locales. A user from before it, or one made by
    -- grodt create-user, has en-GB until they choose; the first user, made in onboarding, starts with the one their
    -- browser's Accept-Language asks for.
    locale TEXT NOT NULL DEFAULT 'en-GB'
) STRICT;
CREATE UNIQUE INDEX users_username_key ON users (lower(username));

-- A browser's logged-in state. Only a SHA-256 hash of the token in the cookie is stored.
CREATE TABLE sessions (
    token_hash BLOB PRIMARY KEY,
    user_id TEXT NOT NULL REFERENCES users ON DELETE CASCADE,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z'),
    last_used_at TEXT NOT NULL
) STRICT;

-- The newest setup code, while no user exists. One row at most; only a SHA-256 hash of the code is stored.
CREATE TABLE setup_code (
    only_row INT PRIMARY KEY DEFAULT 1 CHECK (only_row = 1),
    code_hash BLOB NOT NULL
) STRICT;

-- Counts of something per key in fixed one-minute windows, such as the login failures of one username. Shared by
-- every instance on the database. Rows of past windows are removed; see internal/server/limit.go.
CREATE TABLE limit_counters (
    key TEXT NOT NULL,
    window_start TEXT NOT NULL,
    count INTEGER NOT NULL,
    PRIMARY KEY (key, window_start)
) STRICT;

-- A company that holds accounts for its owner. The name is unique among the owner's brokerages without regard to
-- capitals; name_key is the name in lower case, which the index compares.
CREATE TABLE brokerages (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL REFERENCES users ON DELETE CASCADE,
    name TEXT NOT NULL,
    name_key TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z'),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z'),
    -- The target of accounts' foreign key, which so also proves that an account's brokerage has the same owner.
    UNIQUE (id, owner_id)
) STRICT;
CREATE UNIQUE INDEX brokerages_name_key ON brokerages (owner_id, name_key);

-- A brokerage account. The name is unique within its brokerage without regard to capitals. A brokerage that still
-- has accounts cannot be deleted: the foreign key has no ON DELETE action.
CREATE TABLE accounts (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL REFERENCES users ON DELETE CASCADE,
    brokerage_id TEXT NOT NULL,
    name TEXT NOT NULL,
    name_key TEXT NOT NULL,
    -- A code of the Go table api.Currencies.
    currency TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z'),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z'),
    -- The target of transactions' foreign key, which so also proves that a transaction's account has the same owner.
    UNIQUE (id, owner_id),
    CONSTRAINT accounts_brokerage_fkey FOREIGN KEY (brokerage_id, owner_id) REFERENCES brokerages (id, owner_id)
) STRICT;
CREATE UNIQUE INDEX accounts_name_key ON accounts (brokerage_id, name_key);

-- A label for what the owner's money is for, independent of accounts. The name is unique among the owner's
-- portfolios without regard to capitals. position orders the owner's portfolios, ascending; gaps are allowed.
CREATE TABLE portfolios (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL REFERENCES users ON DELETE CASCADE,
    name TEXT NOT NULL,
    name_key TEXT NOT NULL,
    -- A name of the Go table api.PortfolioIconGroups, or null for none.
    icon TEXT,
    -- A code of the Go table api.Currencies.
    currency TEXT NOT NULL,
    excluded_from_net_worth INTEGER NOT NULL DEFAULT 0 CHECK (excluded_from_net_worth IN (0, 1)),
    position INTEGER NOT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z'),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z'),
    -- The target of transactions' foreign key, which so also proves that a transaction's portfolio has the same owner.
    UNIQUE (id, owner_id)
) STRICT;
CREATE UNIQUE INDEX portfolios_name_key ON portfolios (owner_id, name_key);

-- Instruments are shared: no owner. An owner sees only those their own ledger has used. The kind is a free
-- string given by whoever creates the instrument (a plugin, later); the core never names one.
CREATE TABLE instruments (
    id TEXT PRIMARY KEY,
    kind TEXT NOT NULL,
    symbol TEXT NOT NULL,
    name TEXT NOT NULL,
    -- A code of the Go table api.Currencies: the currency of its price, and of a buy's or sell's amount.
    currency TEXT NOT NULL,
    -- The MIC code of the exchange it is listed on: an equity has one, a plugin's kind may have none. An
    -- instrument is identified by its kind, symbol, exchange and currency.
    exchange TEXT CHECK (length(exchange) = 4 AND exchange NOT GLOB '*[^A-Z0-9]*'),
    exchange_key TEXT GENERATED ALWAYS AS (coalesce(exchange, '')) VIRTUAL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z'),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z'),
    CHECK (kind <> 'equity' OR exchange IS NOT NULL)
) STRICT;
CREATE UNIQUE INDEX instruments_identity ON instruments (kind, symbol, exchange_key, currency);

-- The ledger: one row is one fact. Only the Go package
-- internal/ledger writes to it. Amounts are never negative; the type carries the direction. Nothing stores a
-- balance: cash is a sum over these rows. An account or a portfolio that has transactions cannot be deleted: the
-- foreign keys have no ON DELETE action.
CREATE TABLE transactions (
    id TEXT PRIMARY KEY,
    owner_id TEXT NOT NULL REFERENCES users ON DELETE CASCADE,
    account_id TEXT NOT NULL,
    portfolio_id TEXT,
    type TEXT NOT NULL
        CHECK (type IN ('deposit', 'withdrawal', 'buy', 'sell', 'income', 'fee', 'transferIn', 'transferOut')),
    date TEXT NOT NULL,
    instrument_id TEXT REFERENCES instruments,
    quantity TEXT COLLATE decimal CHECK (quantity > '0'),
    price TEXT COLLATE decimal CHECK (price >= '0'),
    -- The cash amount of the row, in currency, a code of the Go table api.Currencies.
    amount TEXT COLLATE decimal NOT NULL CHECK (amount >= '0'),
    currency TEXT NOT NULL,
    -- Informational; already inside amount.
    fees TEXT COLLATE decimal CHECK (fees >= '0'),
    settlement TEXT NOT NULL CHECK (settlement IN ('cash', 'external')),
    -- Pairs the two rows of a transfer.
    transfer_id TEXT,
    -- 'user', or the id of the plugin that wrote the row.
    source TEXT NOT NULL,
    idempotency_key TEXT,
    user_modified INTEGER NOT NULL DEFAULT 0 CHECK (user_modified IN (0, 1)),
    -- Small JSON for the plugin that wrote the row.
    meta TEXT CHECK (json_valid(meta)),
    note TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z'),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z'),
    CONSTRAINT transactions_account_fkey FOREIGN KEY (account_id, owner_id) REFERENCES accounts (id, owner_id),
    CONSTRAINT transactions_portfolio_fkey FOREIGN KEY (portfolio_id, owner_id) REFERENCES portfolios (id, owner_id),
    CONSTRAINT transactions_instrument_fkey FOREIGN KEY (instrument_id) REFERENCES instruments,
    CONSTRAINT transactions_idempotency_key UNIQUE (owner_id, source, idempotency_key)
) STRICT;
CREATE INDEX transactions_owner_date ON transactions (owner_id, date, created_at);
CREATE INDEX transactions_account ON transactions (account_id, owner_id);
CREATE INDEX transactions_portfolio ON transactions (portfolio_id, owner_id);
CREATE INDEX transactions_instrument ON transactions (instrument_id, owner_id);
-- Finds the other row of a transfer, which every read of a transaction names (its counterpart).
CREATE INDEX transactions_transfer ON transactions (transfer_id) WHERE transfer_id IS NOT NULL;

-- The instruments each owner added from a search. An owner sees an instrument their ledger names or they added, so
-- that one added to be bought next can be bought; another owner learns nothing of it.
CREATE TABLE instrument_additions (
    owner_id TEXT NOT NULL REFERENCES users ON DELETE CASCADE,
    instrument_id TEXT NOT NULL REFERENCES instruments,
    PRIMARY KEY (owner_id, instrument_id)
) STRICT;

-- The order of the market-data providers, set for the installation. provider_id is
-- "<plugin id>.<provider id>". A provider without a row, such as one newly enabled, comes after those with one; a
-- new order replaces every row.
CREATE TABLE market_data_provider_order (
    provider_id TEXT PRIMARY KEY,
    position INTEGER NOT NULL
) STRICT;

-- ECB reference rates: how many units of currency, a code of the Go
-- table api.Currencies other than EUR, one euro was worth on date. Shared: no owner. Only the core's fx job writes
-- them (internal/fx).
CREATE TABLE fx_rates (
    currency TEXT NOT NULL,
    date TEXT NOT NULL,
    -- CHECK (scale(rate) <= 10) is checked in Go, where the rate is made.
    rate TEXT COLLATE decimal NOT NULL CHECK (rate > '0'),
    PRIMARY KEY (currency, date)
) STRICT;

-- Each currency the fx job has fetched. rev is its fxRev, raised by every write of its rates, which a server's memo of
-- the currency's series is keyed by. fetched_from to fetched_to are the days already asked for,
-- without a gap, so that a day the ECB published nothing for (a holiday, or before it published the currency) is not
-- asked again.
CREATE TABLE fx_currencies (
    currency TEXT PRIMARY KEY,
    rev INTEGER NOT NULL DEFAULT 0,
    fetched_from TEXT NOT NULL,
    fetched_to TEXT NOT NULL
) STRICT;

-- Quotes: the price of one unit of an instrument on one
-- day, in its currency and main unit, with the market-data provider that delivered it ("<plugin id>.<provider id>")
-- and when. Shared: no owner. Only the core's prices job writes them (internal/prices); a put replaces that day's price.
CREATE TABLE quotes (
    instrument_id TEXT NOT NULL REFERENCES instruments,
    date TEXT NOT NULL,
    -- CHECK (scale(price) <= 8) is checked in Go, where the price is made.
    price TEXT COLLATE decimal NOT NULL CHECK (price > '0'),
    provider_id TEXT NOT NULL,
    fetched_at TEXT NOT NULL,
    PRIMARY KEY (instrument_id, date)
) STRICT;

-- What the prices job knows of each instrument it has looked at. rev is the instrument's quotesRev, raised by every
-- write of its quotes, which a server's memo of its series is keyed by. checked_at is when the job
-- last asked for its prices, or found that no provider can map it (needs_symbol: it "needs a symbol"); null makes it
-- due in any run. failed_at is when every provider that maps it last failed, which puts it after the others.
CREATE TABLE instrument_prices (
    instrument_id TEXT PRIMARY KEY REFERENCES instruments,
    rev INTEGER NOT NULL DEFAULT 0,
    needs_symbol INTEGER NOT NULL DEFAULT 0 CHECK (needs_symbol IN (0, 1)),
    checked_at TEXT,
    failed_at TEXT
) STRICT;

-- Provider codes a user set: the code the provider provider_id ("<plugin id>.<provider id>") is asked for
-- the instrument's prices with, instead of the code the provider's own rules give.
CREATE TABLE provider_codes (
    instrument_id TEXT NOT NULL REFERENCES instruments,
    provider_id TEXT NOT NULL,
    code TEXT NOT NULL CHECK (code <> ''),
    PRIMARY KEY (instrument_id, provider_id)
) STRICT;

-- Each owner's own name and stock share for an instrument; null keeps the instrument's own. The instrument
-- row has no stock share: without an override it is 1 for an equity (all stocks) and 0 for any other kind, until a
-- plugin that creates its kind can give its own. A row with both null is the same as none.
CREATE TABLE instrument_overrides (
    owner_id TEXT NOT NULL REFERENCES users ON DELETE CASCADE,
    instrument_id TEXT NOT NULL REFERENCES instruments,
    name TEXT,
    stock_share TEXT COLLATE decimal CHECK (stock_share BETWEEN '0' AND '1'),
    PRIMARY KEY (owner_id, instrument_id)
) STRICT;

-- The instruments each owner hid from their own lists (the picker of a buy). Their ledger rows and figures are
-- untouched; only the owner's list reads it.
CREATE TABLE instrument_hidden (
    owner_id TEXT NOT NULL REFERENCES users ON DELETE CASCADE,
    instrument_id TEXT NOT NULL REFERENCES instruments,
    PRIMARY KEY (owner_id, instrument_id)
) STRICT;

-- The instrument kinds plugins declare: each belongs to the first plugin enabled for it, which alone
-- creates its instruments and values them by a call to it. The row stays when that plugin is disabled or removed, so
-- that no other plugin takes the kind over. equity is the core's own kind and has no row.
CREATE TABLE instrument_kinds (
    kind TEXT PRIMARY KEY CHECK (kind <> 'equity'),
    plugin_id TEXT NOT NULL,
    claimed_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z')
) STRICT;

-- The jobs every instance knows: each instance writes
-- the core's own at start, from code; a plugin's come from its manifest. id is the job's key for the core's, such as
-- housekeeping, and "<plugin>.<key>" for a plugin's. schedule is a five-field cron expression in time_zone, or null
-- for a job that runs only when started.
CREATE TABLE jobs (
    id TEXT PRIMARY KEY,
    plugin_id TEXT,
    key TEXT NOT NULL,
    scope TEXT NOT NULL CHECK (scope IN ('system', 'owner')),
    schedule TEXT,
    time_zone TEXT NOT NULL,
    timeout_seconds INTEGER NOT NULL,
    -- When the schedule of a job whose schedule is set at run time (the backup job's) was last set: none of its slots
    -- before then is run, so that saving a schedule does not start a run. Null for a job declared by code.
    schedule_since TEXT
) STRICT;

-- One run of a job, for an owner or, for a system job, for none. slot is the scheduled time it belongs to, null for
-- a run started by hand. run_at is when to call it next; lease_until and instance are set while an instance calls
-- it. attempt counts the failed calls, calls all of them.
CREATE TABLE job_runs (
    id TEXT PRIMARY KEY,
    job_id TEXT NOT NULL REFERENCES jobs ON DELETE CASCADE,
    owner_id TEXT REFERENCES users ON DELETE CASCADE,
    owner_id_key TEXT GENERATED ALWAYS AS (coalesce(owner_id, '')) VIRTUAL,
    slot TEXT,
    slot_key TEXT GENERATED ALWAYS AS (coalesce(slot, '')) VIRTUAL,
    state TEXT NOT NULL CHECK (state IN ('queued', 'running', 'waiting', 'succeeded', 'failed')),
    run_at TEXT NOT NULL,
    attempt INTEGER NOT NULL DEFAULT 0,
    calls INTEGER NOT NULL DEFAULT 0,
    cursor TEXT CHECK (json_valid(cursor)),
    args TEXT CHECK (json_valid(args)),
    -- A run asked for again while it was being called (jobs.Scheduler.EnqueueCore): its call may already have looked
    -- for work and missed what the request added, so when the run succeeds the scheduler queues a new run at once,
    -- with rerun as its arguments (JSON null for none). Cleared by any other answer, after which the next call sees
    -- the request's work anyway.
    rerun TEXT CHECK (json_valid(rerun)),
    lease_until TEXT,
    instance TEXT,
    summary TEXT,
    reason TEXT,
    error TEXT,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z'),
    started_at TEXT,
    finished_at TEXT
) STRICT;
-- One active run per job and owner, across instances and with runs started by hand.
CREATE UNIQUE INDEX job_runs_active_key ON job_runs (job_id, owner_id_key)
    WHERE state IN ('queued', 'running', 'waiting');
-- One run per slot: of two instances enqueueing the same slot, one inserts it.
CREATE UNIQUE INDEX job_runs_slot_key ON job_runs (job_id, owner_id_key, slot_key) WHERE slot IS NOT NULL;
CREATE INDEX job_runs_due ON job_runs (run_at) WHERE state IN ('queued', 'waiting');
CREATE INDEX job_runs_recent ON job_runs (job_id, owner_id, id DESC);

-- Who has enabled which plugin, after confirming the trust notice. An ordinary plugin is
-- enabled by each user for themselves: owner_id is that user. A plugin that serves the whole installation is enabled
-- once, for everyone: owner_id is null. plugin_id is the name of the plugin's folder, which may be gone; the
-- row then stays, and counts again when the folder comes back. A plugin's process runs while any row enables it.
CREATE TABLE plugin_enablements (
    plugin_id TEXT NOT NULL,
    owner_id TEXT REFERENCES users ON DELETE CASCADE,
    owner_id_key TEXT GENERATED ALWAYS AS (coalesce(owner_id, '')) VIRTUAL,
    enabled_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z'),
    -- What each enabling confirmed: the names of the jobs, providers, settings and market-data providers
    -- the plugin's manifest asked for then, as api.PluginAsks. A manifest that asks for more keeps the plugin from
    -- running for that enabling until it is enabled again.
    confirmed TEXT NOT NULL DEFAULT '{}' CHECK (json_valid(confirmed))
) STRICT;
CREATE UNIQUE INDEX plugin_enablements_key ON plugin_enablements (plugin_id, owner_id_key);

-- The settings of each plugin, set once for the whole installation, by the keys its
-- manifest declares. A key without a row is unset; so is the empty string, which is never stored. A secret is stored
-- like any other value: not encrypted at rest in v1 (design/scheduling-and-market-data.md); only the API keeps it
-- from being read back. Rows stay when the plugin's folder is gone, as its enabling does.
CREATE TABLE plugin_settings (
    plugin_id TEXT NOT NULL,
    key TEXT NOT NULL,
    value TEXT NOT NULL CHECK (value <> ''),
    PRIMARY KEY (plugin_id, key)
) STRICT;

-- The request limits a user set for a provider a plugin declares, each replacing the manifest's number for its window.
-- Null is the manifest's number; a row with both null is not kept. The counts are in limit_counters, which from now on
-- also counts in windows of a UTC day, under keys of their own (internal/server/limit.go).
CREATE TABLE plugin_provider_limits (
    plugin_id TEXT NOT NULL,
    provider TEXT NOT NULL,
    per_minute INTEGER CHECK (per_minute >= 1),
    per_day INTEGER CHECK (per_day >= 1),
    PRIMARY KEY (plugin_id, provider)
) STRICT;

-- Plugin storage: the documents a plugin keeps through the core, in the collections its
-- manifest declares. Only internal/storage writes these tables. Rows stay when the plugin's folder is gone, as its
-- enabling does.
--
-- A collection of a plugin, by its name in the manifest. layout names the indexed fields the slot columns of its
-- documents hold, as internal/storage computes it from the manifest: when the manifest declares other fields, the
-- slots of every document are filled again from its body, before the collection is used.
CREATE TABLE plugin_collections (
    id TEXT PRIMARY KEY,
    plugin_id TEXT NOT NULL,
    name TEXT NOT NULL,
    layout TEXT NOT NULL,
    UNIQUE (plugin_id, name)
) STRICT;

-- A document: a JSON object under its key, for one owner. The constraint does not tell nulls apart, so that the
-- shared scope (one per plugin, without an owner) can come by leaving owner_id null.
-- s1 to s4, n1 to n4 and d1 to d4 hold the values of its indexed fields, of type string, decimal and date, in the
-- slots the collection's layout names, and null in the others. Each slot has an index for equality, ranges and order,
-- with the key after it for paging. Strings and keys are compared byte by byte, SQLite's default order, whatever the
-- database's locale, so that their order is the same everywhere.
CREATE TABLE plugin_documents (
    collection_id TEXT NOT NULL REFERENCES plugin_collections ON DELETE CASCADE,
    owner_id TEXT REFERENCES users ON DELETE CASCADE,
    owner_id_key TEXT GENERATED ALWAYS AS (coalesce(owner_id, '')) VIRTUAL,
    key TEXT NOT NULL,
    body TEXT NOT NULL CHECK (json_valid(body)),
    s1 TEXT, s2 TEXT, s3 TEXT, s4 TEXT,
    n1 TEXT COLLATE decimal, n2 TEXT COLLATE decimal, n3 TEXT COLLATE decimal, n4 TEXT COLLATE decimal,
    d1 TEXT, d2 TEXT, d3 TEXT, d4 TEXT,
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z'),
    CHECK (json_type(body) = 'object')
) STRICT;
CREATE UNIQUE INDEX plugin_documents_key ON plugin_documents (collection_id, owner_id_key, key);
CREATE INDEX plugin_documents_collection_id_owner_id_s1_key_idx ON plugin_documents (collection_id, owner_id, s1, key) WHERE s1 IS NOT NULL;
CREATE INDEX plugin_documents_collection_id_owner_id_s2_key_idx ON plugin_documents (collection_id, owner_id, s2, key) WHERE s2 IS NOT NULL;
CREATE INDEX plugin_documents_collection_id_owner_id_s3_key_idx ON plugin_documents (collection_id, owner_id, s3, key) WHERE s3 IS NOT NULL;
CREATE INDEX plugin_documents_collection_id_owner_id_s4_key_idx ON plugin_documents (collection_id, owner_id, s4, key) WHERE s4 IS NOT NULL;
CREATE INDEX plugin_documents_collection_id_owner_id_n1_key_idx ON plugin_documents (collection_id, owner_id, n1, key) WHERE n1 IS NOT NULL;
CREATE INDEX plugin_documents_collection_id_owner_id_n2_key_idx ON plugin_documents (collection_id, owner_id, n2, key) WHERE n2 IS NOT NULL;
CREATE INDEX plugin_documents_collection_id_owner_id_n3_key_idx ON plugin_documents (collection_id, owner_id, n3, key) WHERE n3 IS NOT NULL;
CREATE INDEX plugin_documents_collection_id_owner_id_n4_key_idx ON plugin_documents (collection_id, owner_id, n4, key) WHERE n4 IS NOT NULL;
CREATE INDEX plugin_documents_collection_id_owner_id_d1_key_idx ON plugin_documents (collection_id, owner_id, d1, key) WHERE d1 IS NOT NULL;
CREATE INDEX plugin_documents_collection_id_owner_id_d2_key_idx ON plugin_documents (collection_id, owner_id, d2, key) WHERE d2 IS NOT NULL;
CREATE INDEX plugin_documents_collection_id_owner_id_d3_key_idx ON plugin_documents (collection_id, owner_id, d3, key) WHERE d3 IS NOT NULL;
CREATE INDEX plugin_documents_collection_id_owner_id_d4_key_idx ON plugin_documents (collection_id, owner_id, d4, key) WHERE d4 IS NOT NULL;
-- A user's documents are deleted with them, through owner_id.
CREATE INDEX plugin_documents_owner_id_idx ON plugin_documents (owner_id);
-- The indexes above lead with owner_id, which a query of shared documents filters with IS NULL; the planner takes no
-- order from that, and would sort every document found for each page. These partial indexes hold only the shared
-- documents, in the order of each slot and of the key, as the owner indexes do for an owner's.
CREATE INDEX plugin_documents_collection_id_key_idx ON plugin_documents (collection_id, key) WHERE owner_id IS NULL;
CREATE INDEX plugin_documents_collection_id_s1_key_idx ON plugin_documents (collection_id, s1, key) WHERE owner_id IS NULL AND s1 IS NOT NULL;
CREATE INDEX plugin_documents_collection_id_s2_key_idx ON plugin_documents (collection_id, s2, key) WHERE owner_id IS NULL AND s2 IS NOT NULL;
CREATE INDEX plugin_documents_collection_id_s3_key_idx ON plugin_documents (collection_id, s3, key) WHERE owner_id IS NULL AND s3 IS NOT NULL;
CREATE INDEX plugin_documents_collection_id_s4_key_idx ON plugin_documents (collection_id, s4, key) WHERE owner_id IS NULL AND s4 IS NOT NULL;
CREATE INDEX plugin_documents_collection_id_n1_key_idx ON plugin_documents (collection_id, n1, key) WHERE owner_id IS NULL AND n1 IS NOT NULL;
CREATE INDEX plugin_documents_collection_id_n2_key_idx ON plugin_documents (collection_id, n2, key) WHERE owner_id IS NULL AND n2 IS NOT NULL;
CREATE INDEX plugin_documents_collection_id_n3_key_idx ON plugin_documents (collection_id, n3, key) WHERE owner_id IS NULL AND n3 IS NOT NULL;
CREATE INDEX plugin_documents_collection_id_n4_key_idx ON plugin_documents (collection_id, n4, key) WHERE owner_id IS NULL AND n4 IS NOT NULL;
CREATE INDEX plugin_documents_collection_id_d1_key_idx ON plugin_documents (collection_id, d1, key) WHERE owner_id IS NULL AND d1 IS NOT NULL;
CREATE INDEX plugin_documents_collection_id_d2_key_idx ON plugin_documents (collection_id, d2, key) WHERE owner_id IS NULL AND d2 IS NOT NULL;
CREATE INDEX plugin_documents_collection_id_d3_key_idx ON plugin_documents (collection_id, d3, key) WHERE owner_id IS NULL AND d3 IS NOT NULL;
CREATE INDEX plugin_documents_collection_id_d4_key_idx ON plugin_documents (collection_id, d4, key) WHERE owner_id IS NULL AND d4 IS NOT NULL;

-- The atomic batch: the operations of plugins' batches that were written, but for creates, whose key
-- is their transaction's (transactions.idempotency_key). An operation sent again under its key is a duplicate when
-- its digest, a hash of the operation, is the same, and refused otherwise. owner_id is the owner of the call that sent
-- it, null for a call for no owner, such as a system job's writing shared documents; the constraint does not tell
-- nulls apart, so a key is unique among those too. Only internal/batch writes this table. A row stays as long as its
-- owner, or for good without one. used_at is when its operation was last sent: written, or answered as a duplicate;
-- the core's job batch-keys removes a key not sent for 90 days, a bounded number at a time, by its index.
CREATE TABLE plugin_batch_operations (
    plugin_id TEXT NOT NULL,
    owner_id TEXT REFERENCES users ON DELETE CASCADE,
    owner_id_key TEXT GENERATED ALWAYS AS (coalesce(owner_id, '')) VIRTUAL,
    key TEXT NOT NULL,
    digest TEXT NOT NULL,
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z'),
    used_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z')
) STRICT;
CREATE UNIQUE INDEX plugin_batch_operations_key ON plugin_batch_operations (plugin_id, owner_id_key, key);
CREATE INDEX plugin_batch_operations_used_at ON plugin_batch_operations (used_at);

-- A row the owner deleted stays deleted (decided by the owner, 2026-11-22): the key of each transaction a
-- plugin created (transactions.source and idempotency_key) that the owner then deleted, alone or with its account or
-- portfolio. While a key is here, the plugin's create under it for the owner writes nothing. Only internal/ledger writes
-- this table, in the database transaction of the delete. It is the ledger's record, not a batch's operation, so pruning
-- plugin_batch_operations leaves it; a row stays as long as its owner.
CREATE TABLE owner_deleted_rows (
    owner_id TEXT NOT NULL REFERENCES users ON DELETE CASCADE,
    plugin_id TEXT NOT NULL,
    key TEXT NOT NULL,
    deleted_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z'),
    PRIMARY KEY (owner_id, plugin_id, key)
) STRICT;

-- What each run of the core's backup job did at each backup destination: one row per attempt to store the
-- run's file, with its name and size, and the destination's error, null when it took the file. A retry of the run
-- stores a new file only where no row of the run without an error is. run_id is the run's id in job_runs, without a
-- foreign key: job_runs is transient and in no backup, while this table is. The job keeps the newest 50 runs' rows.
CREATE TABLE backup_results (
    run_id TEXT NOT NULL,
    destination TEXT NOT NULL,
    file TEXT NOT NULL,
    size INTEGER NOT NULL,
    error TEXT,
    at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z')
) STRICT;
CREATE INDEX backup_results_run ON backup_results (run_id, destination);

-- The installation's backup settings: one row, made here with the defaults. enabled says
-- whether the backup job runs on its schedule (Run now works either way): daily, or weekly on weekday (1 Monday to 7
-- Sunday), at hour:minute in time_zone, an IANA name; null means the first user's, else UTC, until the settings are
-- saved. Saving them writes the backup job's schedule and time zone into its row of jobs.
--
-- passphrase is the passphrase every backup is sealed with, with age to an scrypt recipient; null while backups are
-- not encrypted. It is kept as it was typed, as the backup job seals each scheduled
-- backup with it and no one is there to type it: the database protects it, as it protects plugins' secrets
-- (plugin_settings), and the API never answers it. Every encrypted backup holds it, sealed with itself.
--
-- pending_passphrase is the one the server generated and answered once, waiting for a user to confirm they saved it
-- with pending_id, which confirm names; and restored_unencrypted, true after `grodt restore` brought back a
-- backup with no passphrase, until a passphrase is confirmed. Only internal/backup writes them.
CREATE TABLE backup_settings (
    id INT PRIMARY KEY DEFAULT 1 CHECK (id = 1),
    enabled INTEGER NOT NULL DEFAULT 1 CHECK (enabled IN (0, 1)),
    frequency TEXT NOT NULL DEFAULT 'daily' CHECK (frequency IN ('daily', 'weekly')),
    weekday INTEGER CHECK (weekday BETWEEN 1 AND 7),
    hour INTEGER NOT NULL DEFAULT 3 CHECK (hour BETWEEN 0 AND 23),
    minute INTEGER NOT NULL DEFAULT 30 CHECK (minute BETWEEN 0 AND 59),
    time_zone TEXT,
    passphrase TEXT CHECK (passphrase <> ''),
    pending_passphrase TEXT CHECK (pending_passphrase <> ''),
    pending_id TEXT,
    restored_unencrypted INTEGER NOT NULL DEFAULT 0 CHECK (restored_unencrypted IN (0, 1)),
    CHECK ((frequency = 'weekly') = (weekday IS NOT NULL)),
    CHECK ((pending_passphrase IS NULL) = (pending_id IS NULL))
) STRICT;
INSERT INTO backup_settings DEFAULT VALUES;

-- Each backup destination's settings, by its id: "local" for the local folder, "<plugin>.<destination>" for a
-- plugin's. enabled says whether it takes backups, and keep how many Grodt backups it keeps. A destination without a
-- row is off, keeping 7; the local folder starts on.
CREATE TABLE backup_destinations (
    id TEXT PRIMARY KEY,
    enabled INTEGER NOT NULL CHECK (enabled IN (0, 1)),
    keep INTEGER NOT NULL CHECK (keep BETWEEN 1 AND 365)
) STRICT;
INSERT INTO backup_destinations (id, enabled, keep) VALUES ('local', 1, 7);

-- A portfolio's target allocation: the share of its value wanted in each asset class, each from 0 to 1 with
-- at most four decimals (which the server checks), together exactly 1. At most one per portfolio, gone with it; a
-- portfolio with none has no row.
CREATE TABLE portfolio_targets (
    portfolio_id TEXT PRIMARY KEY REFERENCES portfolios ON DELETE CASCADE,
    owner_id TEXT NOT NULL REFERENCES users ON DELETE CASCADE,
    stocks TEXT COLLATE decimal NOT NULL CHECK (stocks BETWEEN '0' AND '1'),
    bonds TEXT COLLATE decimal NOT NULL CHECK (bonds BETWEEN '0' AND '1'),
    cash TEXT COLLATE decimal NOT NULL CHECK (cash BETWEEN '0' AND '1'),
    other TEXT COLLATE decimal NOT NULL CHECK (other BETWEEN '0' AND '1'),
    -- CHECK (stocks + bonds + cash + other = 1) is checked in Go, where the shares are made.
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z')
) STRICT;

-- The plugins installed from a github.com release: where each came from, the release's file and the
-- revision of the folder it unpacked, and who installed it. Only internal/server/installs.go writes it. The token is
-- optional, for a private repository; it is write-only in the API and not encrypted at rest, as a plugin's secret
-- setting is.
CREATE TABLE plugin_installs (
    plugin_id TEXT PRIMARY KEY,
    repo TEXT NOT NULL,
    tag TEXT NOT NULL,
    version TEXT NOT NULL,
    token TEXT,
    archive_sha256 TEXT NOT NULL,
    revision TEXT NOT NULL,
    installed_by TEXT REFERENCES users ON DELETE SET NULL,
    installed_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z'),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z')
) STRICT;
