-- GitHub's number of the repository each plugin was installed from. Null until Grodt has read it for an
-- install made before this column. An update is refused when the repository's name leads to another number.
ALTER TABLE plugin_installs ADD COLUMN repo_id INTEGER;
