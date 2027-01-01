-- Drops transactions.note: notes are removed, and stored ones deleted (decided by the owner, 2026-12-19).
ALTER TABLE transactions DROP COLUMN note;
