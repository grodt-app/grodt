-- When the passphrase in use was confirmed, shown with it again; NULL for one confirmed before this column.
ALTER TABLE backup_settings ADD COLUMN passphrase_confirmed_at TEXT;
