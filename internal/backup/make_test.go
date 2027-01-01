package backup_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"errors"
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/backup"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// makeBackup writes a backup of d to a buffer.
func makeBackup(t *testing.T, ctx context.Context, d *db.DB) []byte {
	t.Helper()
	var buf bytes.Buffer
	if _, _, err := backup.Make(ctx, d, "test", t.TempDir(), &buf, time.Now()); err != nil {
		t.Fatalf("Make: %v", err)
	}
	return buf.Bytes()
}

func TestABackupHoldsNoBytesOfItsTransientTables(t *testing.T) {
	ctx := context.Background()
	src := dbtest.Open(t)
	if _, err := src.Exec(ctx, "INSERT INTO users (id, username, password_hash) VALUES ($1, $2, $3)",
		"u1", "alice", "hash"); err != nil {
		t.Fatal(err)
	}
	hash := []byte("a session token hash that no backup may hold")
	if _, err := src.Exec(ctx, "INSERT INTO sessions (token_hash, user_id, last_used_at) VALUES ($1, $2, $3)",
		hash, "u1", time.Now()); err != nil {
		t.Fatal(err)
	}
	scratch := t.TempDir()
	var buf bytes.Buffer
	if _, _, err := backup.Make(ctx, src, "test", scratch, &buf, time.Now()); err != nil {
		t.Fatalf("Make: %v", err)
	}
	if entries, err := os.ReadDir(scratch); err != nil {
		t.Fatal(err)
	} else if len(entries) > 0 {
		t.Fatalf("Make left %s in its scratch folder", entries[0].Name())
	}
	gz, err := gzip.NewReader(bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatalf("the backup is not gzip: %v", err)
	}
	plain, err := io.ReadAll(gz)
	if err != nil {
		t.Fatalf("reading the backup: %v", err)
	}
	if bytes.Contains(plain, hash) {
		t.Fatal("the backup holds the bytes of a session's token hash")
	}
}

// A backup holds no pending passphrase: it is pending in the server until a user confirms it, and the copy a backup
// makes clears it, sealed or not.
func TestABackupHoldsNoPendingPassphrase(t *testing.T) {
	ctx := context.Background()
	src := dbtest.Open(t)
	if err := backup.SavePending(ctx, src, uuid.New(), "a pending passphrase no backup may hold"); err != nil {
		t.Fatalf("SavePending: %v", err)
	}

	gz, err := gzip.NewReader(bytes.NewReader(makeBackup(t, ctx, src)))
	if err != nil {
		t.Fatalf("the backup is not gzip: %v", err)
	}
	plain, err := io.ReadAll(gz)
	if err != nil {
		t.Fatalf("reading the backup: %v", err)
	}
	path := filepath.Join(t.TempDir(), "copy.db")
	if err := os.WriteFile(path, plain, 0o600); err != nil {
		t.Fatal(err)
	}
	sqlDB, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatalf("opening the copy: %v", err)
	}
	defer sqlDB.Close()
	var passphrase, id *string
	if err := sqlDB.QueryRowContext(ctx, "SELECT pending_passphrase, pending_id FROM backup_settings").
		Scan(&passphrase, &id); err != nil {
		t.Fatalf("reading the copy's backup settings: %v", err)
	}
	if passphrase != nil || id != nil {
		t.Errorf("the backup's pending passphrase = %v, its pending id = %v, want neither", passphrase, id)
	}
}

// A backup without a passphrase holds no location setting, secret or not: no location but the local folder can be on
// while there is none.
func TestAPlainBackupKeepsNoLocationSetting(t *testing.T) {
	ctx := context.Background()
	src := dbtest.Open(t)
	if err := backup.SaveLocation(ctx, src, backup.Location{ID: "vault.folder.1", Destination: "vault.folder",
		On: true, Keep: 3}); err != nil {
		t.Fatalf("SaveLocation: %v", err)
	}
	if err := backup.SaveLocationSetting(ctx, src, "vault.folder.1", "bucket", "probe", false); err != nil {
		t.Fatalf("saving a plain setting: %v", err)
	}
	if err := backup.SaveLocationSetting(ctx, src, "vault.folder.1", "secretKey", "hunter2", true); err != nil {
		t.Fatalf("saving a secret setting: %v", err)
	}

	gz, err := gzip.NewReader(bytes.NewReader(makeBackup(t, ctx, src)))
	if err != nil {
		t.Fatalf("the backup is not gzip: %v", err)
	}
	plain, err := io.ReadAll(gz)
	if err != nil {
		t.Fatalf("reading the backup: %v", err)
	}
	path := filepath.Join(t.TempDir(), "copy.db")
	if err := os.WriteFile(path, plain, 0o600); err != nil {
		t.Fatal(err)
	}
	sqlDB, err := sql.Open("sqlite", "file:"+path+"?_pragma=foreign_keys(1)")
	if err != nil {
		t.Fatalf("opening the copy: %v", err)
	}
	defer sqlDB.Close()
	rows, err := sqlDB.QueryContext(ctx, "SELECT key FROM backup_location_settings ORDER BY key")
	if err != nil {
		t.Fatalf("reading the copy's location settings: %v", err)
	}
	defer rows.Close()
	var keys []string
	for rows.Next() {
		var key string
		if err := rows.Scan(&key); err != nil {
			t.Fatalf("reading a location setting: %v", err)
		}
		keys = append(keys, key)
	}
	if err := rows.Err(); err != nil {
		t.Fatalf("reading the copy's location settings: %v", err)
	}
	if len(keys) != 0 {
		t.Errorf("the plain backup's location settings = %v, want none", keys)
	}
}

func TestARestoreMakesTheFolder(t *testing.T) {
	ctx := context.Background()
	src := dbtest.Open(t)
	dir := filepath.Join(t.TempDir(), "new")
	if _, err := backup.Restore(ctx, dir, bytes.NewReader(makeBackup(t, ctx, src)), backup.Options{}); err != nil {
		t.Fatalf("Restore into a folder that does not exist: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "grodt.db")); err != nil {
		t.Fatalf("the restore made no grodt.db: %v", err)
	}
}

func TestARestoreRemovesAStaleWALAndSHM(t *testing.T) {
	ctx := context.Background()
	src := dbtest.Open(t)
	good := makeBackup(t, ctx, src)

	dir := t.TempDir()
	for _, name := range []string{"grodt.db-wal", "grodt.db-shm"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("stale"), 0o600); err != nil {
			t.Fatal(err)
		}
	}

	if _, err := backup.Restore(ctx, dir, bytes.NewReader(good), backup.Options{}); err != nil {
		t.Fatalf("Restore: %v", err)
	}
	for _, name := range []string{"grodt.db-wal", "grodt.db-shm"} {
		if _, err := os.Stat(filepath.Join(dir, name)); !errors.Is(err, os.ErrNotExist) {
			t.Errorf("the restore left %s: %v", name, err)
		}
	}
}
