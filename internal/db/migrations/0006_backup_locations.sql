-- Backup locations: a place of a backup destination, `local` or `<plugin>.<destination>`;
-- existing destinations become one location each, with the same id; NULL name means the destination's own name.
CREATE TABLE backup_locations (
    id TEXT PRIMARY KEY,
    destination TEXT NOT NULL,
    name TEXT CHECK (name IS NULL OR name <> ''),
    enabled INTEGER NOT NULL CHECK (enabled IN (0, 1)),
    keep INTEGER NOT NULL CHECK (keep BETWEEN 1 AND 365)
) STRICT;
INSERT INTO backup_locations (id, destination, name, enabled, keep)
SELECT id, id, NULL, enabled, keep FROM backup_destinations;
DROP TABLE backup_destinations;

-- A backup location's settings, by key: a secret value is write-only in the API and left out of a backup without a
-- passphrase, and a value is never stored empty, so a key without a row is unset. They go with their location.
CREATE TABLE backup_location_settings (
    location_id TEXT NOT NULL REFERENCES backup_locations ON DELETE CASCADE,
    key TEXT NOT NULL,
    value TEXT NOT NULL CHECK (value <> ''),
    secret INTEGER NOT NULL DEFAULT 0 CHECK (secret IN (0, 1)),
    PRIMARY KEY (location_id, key)
) STRICT;
