-- Drops two columns nothing reads or writes: transactions.meta and instruments.updated_at.
-- Adds an index for the prices job's lookup of who added an instrument, and one for a user's sessions.
ALTER TABLE transactions DROP COLUMN meta;
ALTER TABLE instruments DROP COLUMN updated_at;
CREATE INDEX instrument_additions_instrument ON instrument_additions (instrument_id);
CREATE INDEX sessions_user ON sessions (user_id);
