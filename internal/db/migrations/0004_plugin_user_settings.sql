-- A manifest setting marked perUser, set by each user for themselves: the plugin reads the calling user's value, and a
-- user's rows go with the user. secret marks a value that a backup without a passphrase does not hold; value is never
-- stored empty, so a key without a row is unset. Rows stay when the plugin's folder is gone, as its enabling does.
CREATE TABLE plugin_user_settings (
    plugin_id TEXT NOT NULL,
    owner_id TEXT NOT NULL REFERENCES users ON DELETE CASCADE,
    key TEXT NOT NULL,
    value TEXT NOT NULL CHECK (value <> ''),
    secret INTEGER NOT NULL DEFAULT 0 CHECK (secret IN (0, 1)),
    PRIMARY KEY (plugin_id, owner_id, key)
) STRICT;

-- Whether an installation-wide setting's value is a secret, so that a backup without a passphrase leaves it out.
ALTER TABLE plugin_settings ADD COLUMN secret INTEGER NOT NULL DEFAULT 0 CHECK (secret IN (0, 1));
