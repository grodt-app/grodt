package backup

import (
	"compress/gzip"
	"context"
	"database/sql"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/grodt-app/grodt/internal/db"
)

// ErrNotBackup is the answer for a file that is not a Grodt backup.
var ErrNotBackup = errors.New("not a Grodt backup")

// Options are a restore's choices.
type Options struct {
	// Replace replaces the database that dir holds; without it, a folder that holds one is refused.
	Replace bool
	// Confirm is called, with the path of the database file about to be replaced, before it is; an error stops the
	// restore, which then changes nothing. Nil goes on.
	Confirm func(path string) error
}

// Restore restores the backup read from r into the data folder dir, putting the file r holds (already unsealed) in
// place of dir's database file. It holds the folder's lock throughout, so that no server runs on the data meanwhile.
// It refuses, before writing anything, a folder a Grodt server is running on, a file that is not a Grodt backup, a
// backup made with migrations this Grodt does not have, and a folder that holds a database without Replace. It
// records whether the backup brought back no passphrase (`restored_unencrypted`), and drops a pending one.
func Restore(ctx context.Context, dir string, r io.Reader, opts Options) (Manifest, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return Manifest{}, err
	}
	release, err := db.LockDir(dir)
	if err != nil {
		if errors.Is(err, db.ErrLocked) {
			return Manifest{}, errors.New("a Grodt server is running on this data: stop the server first")
		}
		return Manifest{}, err
	}
	defer release()
	copyPath, err := tempPath(dir, ".grodt-restore-", ".db")
	if err != nil {
		return Manifest{}, err
	}
	done := false
	defer func() {
		if !done {
			os.Remove(copyPath)
		}
	}()
	if err := gunzip(copyPath, r); err != nil {
		return Manifest{}, err
	}
	m, err := checkCopy(ctx, copyPath)
	if err != nil {
		return Manifest{}, err
	}
	if err := m.restorable(db.Names()); err != nil {
		return m, err
	}
	if err := finishCopy(ctx, copyPath); err != nil {
		return Manifest{}, err
	}
	path := filepath.Join(dir, "grodt.db")
	if _, err := os.Stat(path); err == nil {
		if !opts.Replace {
			return Manifest{}, fmt.Errorf("%s holds a database: add --replace to replace it", path)
		}
		if opts.Confirm != nil {
			if err := opts.Confirm(path); err != nil {
				return Manifest{}, err
			}
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return Manifest{}, err
	}
	for _, name := range []string{path + "-wal", path + "-shm"} {
		if err := os.Remove(name); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return Manifest{}, err
		}
	}
	if err := os.Rename(copyPath, path); err != nil {
		return Manifest{}, err
	}
	done = true
	if err := syncDir(dir); err != nil {
		return Manifest{}, err
	}
	return m, nil
}

// writeError is an error writing the copy, as opposed to reading the gzip stream.
type writeError struct{ err error }

func (e writeError) Error() string { return e.err.Error() }
func (e writeError) Unwrap() error { return e.err }

// copyWriter tags the errors of writing the copy's file, so that gunzip tells them from the gzip stream's.
type copyWriter struct{ f *os.File }

func (w copyWriter) Write(p []byte) (int, error) {
	n, err := w.f.Write(p)
	if err != nil {
		return n, writeError{err}
	}
	return n, nil
}

// gunzip writes the gzip file read from r to path, created readable by this user only; an error reading the gzip
// stream is ErrNotBackup, while an error writing the file is returned as it is.
func gunzip(path string, r io.Reader) error {
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	gz, err := gzip.NewReader(r)
	if err != nil {
		f.Close()
		return ErrNotBackup
	}
	_, copyErr := io.Copy(copyWriter{f}, gz)
	closeErr := f.Close()
	if copyErr != nil {
		var we writeError
		if errors.As(copyErr, &we) {
			return we.err
		}
		return ErrNotBackup
	}
	if closeErr != nil {
		return closeErr
	}
	return gz.Close()
}

// checkCopy opens the copy and says it is a Grodt backup, reading its manifest; a file that is not one is ErrNotBackup.
func checkCopy(ctx context.Context, path string) (Manifest, error) {
	sqlDB, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(DELETE)&_pragma=foreign_keys(1)")
	if err != nil {
		return Manifest{}, ErrNotBackup
	}
	defer sqlDB.Close()
	var check string
	if err := sqlDB.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&check); err != nil || check != "ok" {
		return Manifest{}, ErrNotBackup
	}
	var applicationID int64
	if err := sqlDB.QueryRowContext(ctx, "PRAGMA application_id").Scan(&applicationID); err != nil || applicationID != db.ApplicationID {
		return Manifest{}, ErrNotBackup
	}
	var version, createdAt string
	if err := sqlDB.QueryRowContext(ctx, "SELECT version, created_at FROM backup_info").Scan(&version, &createdAt); err != nil {
		return Manifest{}, ErrNotBackup
	}
	m := Manifest{Version: version}
	if m.CreatedAt, err = time.Parse(db.TimeFormat, createdAt); err != nil {
		return Manifest{}, ErrNotBackup
	}
	rows, err := sqlDB.QueryContext(ctx, "SELECT name FROM schema_migrations ORDER BY name")
	if err != nil {
		return Manifest{}, ErrNotBackup
	}
	defer rows.Close()
	for rows.Next() {
		var name string
		if err := rows.Scan(&name); err != nil {
			return Manifest{}, ErrNotBackup
		}
		m.Migrations = append(m.Migrations, name)
	}
	if err := rows.Err(); err != nil {
		return Manifest{}, ErrNotBackup
	}
	return m, nil
}

// finishCopy drops backup_info, which is not part of a database, and records whether the backup brought back no
// passphrase, dropping a pending one.
func finishCopy(ctx context.Context, path string) error {
	sqlDB, err := sql.Open("sqlite", "file:"+path+"?_pragma=journal_mode(DELETE)&_pragma=foreign_keys(1)")
	if err != nil {
		return err
	}
	defer sqlDB.Close()
	tx, err := sqlDB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, "DROP TABLE backup_info"); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE backup_settings SET restored_unencrypted = (passphrase IS NULL),
		pending_passphrase = NULL, pending_id = NULL`); err != nil {
		return err
	}
	return tx.Commit()
}

// syncDir flushes the folder's entries to disk, so that the renamed database file holds.
func syncDir(dir string) error {
	f, err := os.Open(dir)
	if err != nil {
		return err
	}
	if err := f.Sync(); err != nil {
		f.Close()
		return err
	}
	return f.Close()
}

// restorable says why this Grodt, whose migrations are binary, cannot restore the backup, if it cannot.
func (m Manifest) restorable(binary []string) error {
	if len(m.Migrations) == 0 {
		return ErrNotBackup
	}
	if len(m.Migrations) > len(binary) || !slices.Equal(m.Migrations, binary[:len(m.Migrations)]) {
		return fmt.Errorf("the backup was made by a newer Grodt (%s), whose newest migration is %s, which this Grodt does not have: "+
			"restore it with that version or later", m.Version, m.Migrations[len(m.Migrations)-1])
	}
	return nil
}
