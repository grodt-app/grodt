// Package db opens Grodt's database and brings its schema up to date.
package db

import (
	"context"
	"database/sql"
	"embed"
	"fmt"
	"io/fs"
	"log/slog"
	"slices"
	"strings"
)

// ApplicationID is what a Grodt database writes in its header, so that a file that is not one is told apart.
const ApplicationID = 1196576580

// Migrations are applied in file-name order and only go forward. A file, once released, never changes or gets renamed.
//
//go:embed migrations/*.sql
var migrations embed.FS

func migrationFS() fs.FS {
	sub, err := fs.Sub(migrations, "migrations")
	if err != nil {
		panic(err) // embedded: it cannot fail
	}
	return sub
}

// Migrate applies every migration that has not run yet.
func Migrate(ctx context.Context, d *DB) error {
	return MigrateUpTo(ctx, d, "")
}

// MigrateUpTo is Migrate, up to and including the migration upTo, or every one when upTo is "".
func MigrateUpTo(ctx context.Context, d *DB, upTo string) error {
	return migrateFS(ctx, d, migrationFS(), upTo)
}

// migrateFS applies the missing files in fsys, in name order, up to and including upTo, or all of them when upTo is "".
// Every missing file is applied in one transaction, except a file that rebuilds a table, which needs its own.
func migrateFS(ctx context.Context, d *DB, fsys fs.FS, upTo string) error {
	conn, err := d.conn(ctx)
	if err != nil {
		return err
	}
	defer conn.Close()
	return migrate(ctx, conn, fsys, upTo)
}

func migrate(ctx context.Context, conn *sql.Conn, fsys fs.FS, upTo string) error {
	names, err := migrationNames(fsys)
	if err != nil {
		return err
	}
	if upTo != "" && !slices.Contains(names, upTo) {
		return fmt.Errorf("this Grodt has no migration %s", upTo)
	}

	// The write connection is held for the whole run, so an instance starting meanwhile waits for it.
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	for _, name := range names {
		body, err := fs.ReadFile(fsys, name)
		if err != nil {
			_ = tx.Rollback()
			return err
		}
		done, err := Applied(ctx, tx)
		if err != nil {
			_ = tx.Rollback()
			return err
		}
		if slices.Contains(done, name) {
			if name == upTo {
				break
			}
			continue
		}
		if isForeignKeyOff(body) {
			// A table rebuild needs foreign keys off outside its transaction, so it cannot share this one.
			if err := tx.Commit(); err != nil {
				return err
			}
			if err := applyForeignKeysOff(ctx, conn, name, body); err != nil {
				return err
			}
			if tx, err = conn.BeginTx(ctx, nil); err != nil {
				return err
			}
		} else {
			if err := applyFile(ctx, tx, name, body); err != nil {
				_ = tx.Rollback()
				return err
			}
			slog.Info("applied migration", "name", name)
		}
		if name == upTo {
			break
		}
	}
	return tx.Commit()
}

// Names returns the names of the binary's migrations, in the order they are applied.
func Names() []string {
	names, err := migrationNames(migrationFS())
	if err != nil {
		panic(err) // embedded: it cannot fail
	}
	return names
}

// Applied returns the names of the migrations applied to the database of e, in order; none on an empty database.
func Applied(ctx context.Context, e execer) ([]string, error) {
	// The first migration creates schema_migrations, so on an empty database there is nothing to read yet.
	var exists bool
	if err := queryRowOn(ctx, e, "SELECT EXISTS (SELECT 1 FROM sqlite_schema WHERE type = 'table' AND name = 'schema_migrations')").Scan(&exists); err != nil {
		return nil, err
	}
	if !exists {
		return []string{}, nil
	}
	rows, _ := queryOn(ctx, e, "SELECT name FROM schema_migrations ORDER BY name")
	return CollectRows(rows, RowTo[string])
}

// Missing returns whether any migration has been applied to the database, and which of this binary's have not, in the
// order they are applied.
func Missing(ctx context.Context, d *DB) (applied bool, missing []string, err error) {
	return missingFrom(ctx, d, migrationFS())
}

func missingFrom(ctx context.Context, q Querier, fsys fs.FS) (applied bool, missing []string, err error) {
	done, err := Applied(ctx, q)
	if err != nil {
		return false, nil, err
	}
	names, err := migrationNames(fsys)
	if err != nil {
		return false, nil, err
	}
	applied = len(done) > 0
	for _, name := range names {
		if !slices.Contains(done, name) {
			missing = append(missing, name)
		}
	}
	return applied, missing, nil
}

// Newer returns the migrations applied to the database that this binary does not have, in order: a newer Grodt
// migrated it.
func Newer(ctx context.Context, d *DB) ([]string, error) {
	return newerFrom(ctx, d, migrationFS())
}

func newerFrom(ctx context.Context, q Querier, fsys fs.FS) ([]string, error) {
	done, err := Applied(ctx, q)
	if err != nil {
		return nil, err
	}
	names, err := migrationNames(fsys)
	if err != nil {
		return nil, err
	}
	var newer []string
	for _, name := range done {
		if !slices.Contains(names, name) {
			newer = append(newer, name)
		}
	}
	return newer, nil
}

// migrationNames returns the .sql files of fsys, in the order they are applied.
func migrationNames(fsys fs.FS) ([]string, error) {
	entries, err := fs.ReadDir(fsys, ".")
	if err != nil {
		return nil, err
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() || !strings.HasSuffix(e.Name(), ".sql") {
			continue
		}
		names = append(names, e.Name())
	}
	slices.Sort(names)
	return names, nil
}

// isForeignKeyOff reports whether the file's first line asks for foreign keys to be off while it runs.
func isForeignKeyOff(body []byte) bool {
	line, _, _ := strings.Cut(string(body), "\n")
	return strings.TrimRight(line, "\r") == "-- grodt: foreign keys off"
}

// applyFile runs one migration in tx and records it.
func applyFile(ctx context.Context, tx *sql.Tx, name string, body []byte) error {
	if _, err := tx.ExecContext(ctx, string(body)); err != nil {
		return fmt.Errorf("migration %s: %w", name, err)
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO schema_migrations (name) VALUES (?1)", name); err != nil {
		return err
	}
	return nil
}

// applyForeignKeysOff runs a table rebuild on its own, with foreign keys off and checked afterwards.
func applyForeignKeysOff(ctx context.Context, conn *sql.Conn, name string, body []byte) (err error) {
	if _, err := conn.ExecContext(ctx, "PRAGMA foreign_keys = OFF"); err != nil {
		return err
	}
	defer func() {
		if _, e := conn.ExecContext(context.WithoutCancel(ctx), "PRAGMA foreign_keys = ON"); e != nil && err == nil {
			err = e
		}
	}()
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()

	if _, err := tx.ExecContext(ctx, string(body)); err != nil {
		return fmt.Errorf("migration %s: %w", name, err)
	}
	if _, err := tx.ExecContext(ctx, "INSERT INTO schema_migrations (name) VALUES (?1)", name); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, "PRAGMA foreign_key_check")
	if err != nil {
		return err
	}
	var broken int
	for rows.Next() {
		broken++
	}
	if err := rows.Err(); err != nil {
		rows.Close()
		return err
	}
	rows.Close()
	if broken > 0 {
		return fmt.Errorf("migration %s: foreign_key_check found %d rows", name, broken)
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	slog.Info("applied migration", "name", name)
	return nil
}
