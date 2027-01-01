-- What the daily check found for each plugin installed from a github.com release: the newest release newer
-- than the installed version that is not a prerelease, when the job last looked, and why it could not. Only
-- internal/server/installs.go's pluginUpdates writes these columns, and an update to the plugin clears them.
ALTER TABLE plugin_installs ADD COLUMN latest_tag TEXT;
ALTER TABLE plugin_installs ADD COLUMN latest_version TEXT;
ALTER TABLE plugin_installs ADD COLUMN checked_at TEXT;
ALTER TABLE plugin_installs ADD COLUMN check_error TEXT;
