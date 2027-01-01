-- Stock splits (decided by the owner, 2026-12-20): a share of one instrument's price and units changes by the ratio
-- new_units:old_units, each old_units become new_units at the start of date. The splits are shared, one set per
-- instrument. reported_new, reported_old and reported_date are what a provider reported, null for one a user added.
-- source is 'user' or the provider's id. status is 'applied'; 'asking', an unclear ratio nobody has answered yet; or
-- 'unchanged', a split that did not change the number of units, or a reported one a user removed, kept so that no
-- provider brings it back.
CREATE TABLE instrument_splits (
    id TEXT PRIMARY KEY,
    instrument_id TEXT NOT NULL REFERENCES instruments,
    date TEXT NOT NULL,
    new_units INTEGER NOT NULL CHECK (new_units > 0),
    old_units INTEGER NOT NULL CHECK (old_units > 0),
    reported_new INTEGER,
    reported_old INTEGER,
    reported_date TEXT,
    source TEXT NOT NULL,
    status TEXT NOT NULL CHECK (status IN ('applied', 'asking', 'unchanged')),
    created_at TEXT NOT NULL,
    updated_at TEXT NOT NULL,
    UNIQUE (instrument_id, date)
) STRICT;

-- The splits each owner said their transactions are right as entered for, so the split counts for them although they
-- look already adjusted. They go with their owner and their split.
CREATE TABLE kept_splits (
    owner_id TEXT NOT NULL REFERENCES users ON DELETE CASCADE,
    split_id TEXT NOT NULL REFERENCES instrument_splits ON DELETE CASCADE,
    PRIMARY KEY (owner_id, split_id)
) STRICT;

-- as_traded is 1 when the stored quotes came from a provider that reports splits, so they are the closes as traded; 0
-- when that is not known.
ALTER TABLE instrument_prices ADD COLUMN as_traded INTEGER NOT NULL DEFAULT 0 CHECK (as_traded IN (0, 1));
