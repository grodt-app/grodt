// Package backup is the core's own backup of its database, and its restore: a backup is a gzip-compressed
// copy of the SQLite database file, taken with VACUUM INTO, and sealed with age when a passphrase is set. It also holds
// the backup job and the local folder, the built-in destination.
package backup

import (
	"compress/gzip"
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/grodt-app/grodt/internal/db"
)

// Transient are the tables of transient state, which no backup holds. A migration that adds a table of
// transient state adds it here in the same change; every other table is in every backup.
var Transient = []string{"sessions", "limit_counters", "setup_code", "job_runs"}

// Manifest is what a backup records of itself: the version of the Grodt that made it, when, and the migrations it
// holds, in the order they were applied.
type Manifest struct {
	Version    string    // of the Grodt that made it
	CreatedAt  time.Time // in UTC
	Migrations []string  // the names of the migrations applied, in order
}

// FileName is the name of a backup made at t: grodt-backup-<UTC time as YYYYMMDDTHHMMSSZ>.db.gz.
func FileName(t time.Time) string {
	return "grodt-backup-" + t.UTC().Format("20060102T150405Z") + ".db.gz"
}

// FileNameBefore is the name of a backup made at t before migrating to version: FileName with -before-<version> before
// .db.gz, e.g. grodt-backup-20261127T210000Z-before-v0.3.0.db.gz.
func FileNameBefore(t time.Time, version string) string {
	return strings.TrimSuffix(FileName(t), ".db.gz") + "-before-" + version + ".db.gz"
}

// namePattern is the name of a Grodt backup, manual or automatic, encrypted or not, and of one taken before migrating,
// whose version follows -before-.
var namePattern = regexp.MustCompile(`^grodt-backup-\d{8}T\d{6}Z(-before-[0-9A-Za-z._+-]+|-manual)?\.db\.gz(\.age)?$`)

// FileNameManual is the name of a manual backup made at t: FileName with -manual before .db.gz, e.g.
// grodt-backup-20261202T093000Z-manual.db.gz.
func FileNameManual(t time.Time) string {
	return strings.TrimSuffix(FileName(t), ".db.gz") + "-manual.db.gz"
}

// IsName says whether name is that of a Grodt backup, encrypted or not: the only names a destination's listing is
// read for, and the only ones pruning deletes.
func IsName(name string) bool { return namePattern.MatchString(name) }

// Kind is the kind a backup's name says (glossary: Automatic backup, Manual backup): "manual" for a manual one,
// "automatic" for any other Grodt backup, and "" for a name that is not a Grodt backup's.
func Kind(name string) string {
	if !IsName(name) {
		return ""
	}
	base := strings.TrimSuffix(strings.TrimSuffix(name, SealedSuffix), ".db.gz")
	if strings.HasSuffix(base, "-manual") {
		return "manual"
	}
	return "automatic"
}

// NameVersion is the version a backup's name says it was made before, from -before-<version>, and nil for a name that
// does not have one: "v0.3.0" for grodt-backup-20261127T210000Z-before-v0.3.0.db.gz.
func NameVersion(name string) *string {
	if !IsName(name) {
		return nil
	}
	base := strings.TrimSuffix(strings.TrimSuffix(name, SealedSuffix), ".db.gz")
	_, version, ok := strings.Cut(base, "-before-")
	if !ok || version == "" {
		return nil
	}
	return &version
}

// tempPath returns a new path in dir, named prefix, 16 random hex digits and suffix: a name that IsName does not match.
func tempPath(dir, prefix, suffix string) (string, error) {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	return filepath.Join(dir, prefix+hex.EncodeToString(b[:])+suffix), nil
}

// Make writes a backup of the database d to w, taken as a copy of the database file made with VACUUM INTO in scratch,
// and returns its manifest, and whether it is sealed: when the backup settings hold a passphrase, the backup is sealed
// with age to it, so that no backup holding a passphrase is ever written in the clear. version is this Grodt's. The
// copy is removed before Make returns, so that a backup writes no file of its own: its memory is that of one write,
// whatever the database's size. The copy is made without holding the writer. now is the backup's time, which its name
// is made from too.
func Make(ctx context.Context, d *db.DB, version, scratch string, w io.Writer, now time.Time) (m Manifest, sealed bool, err error) {
	copyPath, err := tempPath(scratch, ".grodt-backup-", ".db")
	if err != nil {
		return Manifest{}, false, err
	}
	defer os.Remove(copyPath)
	defer os.Remove(copyPath + "-journal")
	if err := d.CopyTo(ctx, copyPath); err != nil {
		return Manifest{}, false, err
	}
	m = Manifest{Version: version, CreatedAt: now.UTC().Truncate(time.Second)}
	passphrase, err := prepareCopy(ctx, copyPath, &m)
	if err != nil {
		return Manifest{}, false, err
	}
	var out io.Writer = w
	var sw io.WriteCloser
	if passphrase != "" {
		if sw, err = seal(w, passphrase); err != nil {
			return Manifest{}, false, err
		}
		out = sw
	}
	f, err := os.Open(copyPath)
	if err != nil {
		return Manifest{}, false, err
	}
	defer f.Close()
	gz := gzip.NewWriter(out)
	_, err = io.Copy(gz, f)
	if cerr := gz.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return Manifest{}, false, err
	}
	if sw != nil {
		return m, true, sw.Close()
	}
	return m, false, nil
}

// makeFile writes a backup of d to a new temporary file, and returns its path, its manifest and whether it is sealed.
// The copy Make takes is made in the data folder, which is always writable, under a hidden name, and removed before
// Make returns. The caller owns path and removes it. now is the clock the backup's time comes from; nil means
// time.Now.
func makeFile(ctx context.Context, d *db.DB, version string, now func() time.Time) (path string, m Manifest, sealed bool, err error) {
	if now == nil {
		now = time.Now
	}
	f, err := os.CreateTemp("", "grodt-backup-*.db.gz")
	if err != nil {
		return "", Manifest{}, false, err
	}
	m, sealed, err = Make(ctx, d, version, d.Dir(), f, now())
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		os.Remove(f.Name())
		return "", Manifest{}, false, err
	}
	return f.Name(), m, sealed, nil
}

// prepareCopy makes the copy a backup: it empties the transient tables, leaves out the secret settings of a backup
// without a passphrase, writes backup_info, and returns the passphrase the backup settings hold, reading it from the
// copy.
func prepareCopy(ctx context.Context, path string, m *Manifest) (string, error) {
	sqlDB, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(DELETE)&_pragma=foreign_keys(1)&_pragma=secure_delete(1)")
	if err != nil {
		return "", err
	}
	defer sqlDB.Close()
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return "", err
	}
	defer tx.Rollback()
	for _, name := range Transient {
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+name); err != nil {
			return "", err
		}
	}
	// A pending passphrase belongs to the server that generated it, not to the database: no backup holds one, sealed
	// or not (a sealed one has no use for it either).
	if _, err := tx.ExecContext(ctx, "UPDATE backup_settings SET pending_passphrase = NULL, pending_id = NULL"); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, "CREATE TABLE backup_info (version TEXT NOT NULL, created_at TEXT NOT NULL) STRICT"); err != nil {
		return "", err
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO backup_info (version, created_at) VALUES (?1, ?2)",
		m.Version, m.CreatedAt.Format(db.TimeFormat)); err != nil {
		return "", err
	}
	rows, err := tx.QueryContext(ctx, "SELECT name FROM schema_migrations ORDER BY name")
	if err != nil {
		return "", err
	}
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			rows.Close()
			return "", err
		}
		m.Migrations = append(m.Migrations, name)
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return "", err
	}
	rows.Close()
	var passphrase *string
	if err := tx.QueryRowContext(ctx, "SELECT passphrase FROM backup_settings").Scan(&passphrase); err != nil {
		return "", err
	}
	if passphrase == nil {
		// A backup without a passphrase holds no secret setting of any user.
		if err := deleteSecrets(ctx, tx); err != nil {
			return "", err
		}
	}
	if err := tx.Commit(); err != nil {
		return "", err
	}
	if passphrase == nil {
		return "", nil
	}
	return *passphrase, nil
}

// deleteSecrets deletes the secret settings and tokens from the copy of a backup without a passphrase, and every
// location setting: a plain backup exists only while no passphrase is set, when no location but the local folder can be
// on, so its location settings serve nothing, and a setting a later manifest marks secret could otherwise leak. A
// database migrated only up to an older migration has neither the secret column nor the table of a user's settings:
// each is deleted only where it is, and backup_location_settings only where it exists.
func deleteSecrets(ctx context.Context, tx *sql.Tx) error {
	for _, table := range []string{"plugin_settings", "plugin_user_settings"} {
		var columns int
		query := fmt.Sprintf("SELECT count(*) FROM pragma_table_info('%s') WHERE name = 'secret'", table)
		if err := tx.QueryRowContext(ctx, query).Scan(&columns); err != nil {
			return err
		}
		if columns == 0 {
			continue
		}
		if _, err := tx.ExecContext(ctx, "DELETE FROM "+table+" WHERE secret = 1"); err != nil {
			return err
		}
	}
	var locationSettings int
	if err := tx.QueryRowContext(ctx,
		"SELECT count(*) FROM sqlite_schema WHERE type = 'table' AND name = 'backup_location_settings'").Scan(&locationSettings); err != nil {
		return err
	}
	if locationSettings > 0 {
		if _, err := tx.ExecContext(ctx, "DELETE FROM backup_location_settings"); err != nil {
			return err
		}
	}
	// The GitHub token of a private plugin repository is a secret as a plugin's secret setting is (docs/running.md).
	var tokens int
	if err := tx.QueryRowContext(ctx,
		"SELECT count(*) FROM pragma_table_info('plugin_installs') WHERE name = 'token'").Scan(&tokens); err != nil {
		return err
	}
	if tokens > 0 {
		if _, err := tx.ExecContext(ctx, "UPDATE plugin_installs SET token = NULL"); err != nil {
			return err
		}
	}
	return nil
}
