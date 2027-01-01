package db

import (
	"context"
	"io/fs"
	"time"
)

// MigrateFS runs the runner over the files of fsys, for its tests.
func MigrateFS(ctx context.Context, d *DB, fsys fs.FS, upTo string) error {
	return migrateFS(ctx, d, fsys, upTo)
}

// MissingFS is Missing over the files of fsys rather than the binary's, for its tests.
func MissingFS(ctx context.Context, d *DB, fsys fs.FS) (applied bool, missing []string, err error) {
	return missingFrom(ctx, d, fsys)
}

// NewerFS is Newer over the files of fsys rather than the binary's, for its tests.
func NewerFS(ctx context.Context, d *DB, fsys fs.FS) ([]string, error) {
	return newerFrom(ctx, d, fsys)
}

// SetWriteWait sets how long a write waits for the write connection, and returns a func putting the old value back.
func SetWriteWait(d time.Duration) (restore func()) {
	old := writeWait
	writeWait = d
	return func() { writeWait = old }
}

// IsCheckViolation reports whether err is SQLite's CHECK violation.
func IsCheckViolation(err error) bool {
	return hasSQLiteCode(err, 275)
}
