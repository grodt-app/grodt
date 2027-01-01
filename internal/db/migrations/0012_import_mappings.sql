-- A user's saved CSV import mapping for one account: the columns, type values, instrument ids and date
-- order of its last import, as JSON. Only internal/imports writes it. Deleting the account deletes its mapping.
CREATE TABLE import_mappings (
    account_id TEXT PRIMARY KEY REFERENCES accounts(id) ON DELETE CASCADE,
    mapping TEXT NOT NULL CHECK (json_valid(mapping)),
    created_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z'),
    updated_at TEXT NOT NULL DEFAULT (strftime('%Y-%m-%dT%H:%M:%f', 'now') || '000Z')
) STRICT;
