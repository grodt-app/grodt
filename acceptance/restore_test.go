package acceptance

import (
	"bytes"
	"compress/gzip"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// grodt restore: what it refuses, all or nothing with --replace, and an older backup. The backups are made
// with makeBackup, the core's own code, into files the tests may read and change.

// gzipFile writes a gzip of the file at src to dst, readable by everyone.
func gzipFile(t *testing.T, src, dst string) {
	t.Helper()
	b, err := os.ReadFile(src)
	if err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	if _, err := zw.Write(b); err != nil {
		t.Fatal(err)
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(dst, buf.Bytes(), 0o644); err != nil {
		t.Fatal(err)
	}
}

// wantRefused runs grodt restore with args on the data folder dir, with input on its standard input, and fails unless
// it fails saying want and that nothing was changed, and the database is as it was.
func wantRefused(t *testing.T, dir, input, want string, args ...string) {
	t.Helper()
	before := digests(t, dir)
	out, errOut, err := restore(t, dir, input, args...)
	if err == nil || !strings.Contains(errOut, want) || !strings.Contains(errOut, "nothing was changed") {
		t.Errorf("grodt restore %v = %v, printed %q and %q; want it refused with %q, nothing changed", args, err, out, errOut, want)
	}
	if after := digests(t, dir); !reflect.DeepEqual(after, before) {
		t.Errorf("grodt restore %v was refused, but changed the database:\nbefore %v\nafter  %v", args, before, after)
	}
}

// A restore refuses, saying why and changing nothing: a file that is not a backup, a gzip of another SQLite database, a
// backup made with a migration this Grodt does not have, the folder of a server a Grodt runs on, and one that holds a
// database, without --replace.
func TestARestoreRefusesWhatItCannotRestoreAndChangesNothing(t *testing.T) {
	t.Parallel()
	srv, c := start(t)
	apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "Broker"), "Main", "EUR")
	folder := backupFolder(t)
	file := filepath.Join(folder, "grodt-backup-20261124T101500Z.db.gz")
	makeBackup(t, srv.DataDir, file)
	empty := dbtest.New(t)

	// Not a backup: a text file, and a gzip of a SQLite database that is not Grodt's.
	notes := filepath.Join(folder, "notes.txt")
	if err := os.WriteFile(notes, []byte("not a backup\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	wantRefused(t, empty, "", notes+" is not a Grodt backup", notes)
	plain := dbtest.New(t)
	databaseWithTable(t, plain)
	other := filepath.Join(folder, "other.db.gz")
	gzipFile(t, filepath.Join(plain, "grodt.db"), other)
	wantRefused(t, empty, "", other+" is not a Grodt backup", other)

	// A backup of a newer Grodt, which has a migration this one has not.
	source := dbtest.Open(t).Dir()
	addFutureMigration(t, source, "9999_from_the_future.sql")
	newer := filepath.Join(folder, "newer.db.gz")
	makeBackup(t, source, newer)
	wantRefused(t, empty, "", "made by a newer Grodt (test), whose newest migration is 9999_from_the_future.sql, "+
		"which this Grodt does not have", newer)

	// The folder of a server that runs, even with --replace.
	wantRefused(t, srv.DataDir, "", "a Grodt server is running on this data: stop the server first", file)
	wantRefused(t, srv.DataDir, "", "stop the server first", "--replace", "--yes", file)

	// A folder that holds a database, without --replace.
	srv.kill()
	wantRefused(t, srv.DataDir, "", filepath.Join(srv.DataDir, "grodt.db")+" holds a database: add --replace to replace it", file)

	// Its usage, without a file or with a flag it does not know.
	if _, errOut, err := restore(t, empty, ""); err == nil || !strings.Contains(errOut, "usage: grodt restore [--replace] [--yes] [--unencrypted] <file>") {
		t.Errorf("grodt restore without a file = %v %q, want its usage", err, errOut)
	}
	if _, errOut, err := restore(t, empty, "", "--force", file); err == nil || !strings.Contains(errOut, "usage: grodt restore") {
		t.Errorf("grodt restore --force = %v %q, want its usage", err, errOut)
	}

	// After all of them, the backup restores into an empty folder.
	if out, errOut, err := restore(t, empty, "", file); err != nil {
		t.Fatalf("grodt restore after the refusals = %v\n%s%s", err, out, errOut)
	}
}

// --replace replaces the database once the user typed the word replace, and puts the backup in its place. A backup cut
// in half is refused as not a Grodt backup, changing nothing.
func TestAReplaceIsAllOrNothing(t *testing.T) {
	t.Parallel()
	srv, c := start(t, zone("Europe/Budapest"))
	broker := apitest.AddBrokerage(t, c, "Broker")
	main := apitest.AddAccount(t, c, broker, "Main", "EUR")
	apitest.PostTransaction(t, c, apitest.DepositBody(main, "2026-11-02", "100", "EUR"))
	apitest.PostTransaction(t, c, apitest.DepositBody(main, "2026-11-03", "200", "EUR"))
	waitForStartBackup(t, c, "Europe/Budapest")
	folder := backupFolder(t)
	file := filepath.Join(folder, "grodt-backup-20261124T101500Z.db.gz")
	makeBackup(t, srv.DataDir, file)
	backedUp := digests(t, srv.DataDir)
	apitest.AddAccount(t, c, broker, "Later", "EUR")
	apitest.PostTransaction(t, c, apitest.DepositBody(main, "2026-11-04", "300", "EUR"))
	srv.kill()

	// A backup cut in half is not a Grodt backup.
	b, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	cut := filepath.Join(folder, "cut.db.gz")
	if err := os.WriteFile(cut, b[:len(b)/2], 0o644); err != nil {
		t.Fatal(err)
	}
	wantRefused(t, srv.DataDir, "", cut+" is not a Grodt backup", "--replace", "--yes", cut)

	// Without --yes the user types the word replace; another word, or nothing, changes nothing.
	wantRefused(t, srv.DataDir, "grodt\n", "the word typed is not replace", "--replace", file)
	wantRefused(t, srv.DataDir, "", "nothing was typed; type replace, or give --yes", "--replace", file)
	out, errOut, err := restore(t, srv.DataDir, "replace\n", "--replace", file)
	if err != nil {
		t.Fatalf("grodt restore --replace with replace typed = %v\n%s%s", err, out, errOut)
	}
	if want := filepath.Join(srv.DataDir, "grodt.db") + " holds a database, which --replace replaces."; !strings.Contains(errOut, want) ||
		!strings.Contains(errOut, "Type replace to replace it and restore the backup: ") {
		t.Errorf("grodt restore --replace printed %q, want it to say %q and ask for the word", errOut, want)
	}
	// The restore records that the backup brought back no passphrase (this one is unsealed); digests leaves that
	// derived column out, so the content compares as it was.
	if got := digests(t, srv.DataDir); !reflect.DeepEqual(got, backedUp) {
		t.Errorf("after the replace the database is\n%v\nwant the backup's\n%v", got, backedUp)
	}
}

// A backup made at an older migration restores and is migrated on: the server applies the migrations it lacks, so that
// the user logs in, and a backup was taken before migrating.
func TestAnOlderBackupIsMigratedOn(t *testing.T) {
	t.Parallel()
	const older = "0001_schema.sql"
	old := anOlderDatabaseWithAdam(t, older)
	file := filepath.Join(backupFolder(t), "grodt-backup-20251124T101500Z.db.gz")
	if m := makeBackup(t, old, file); m.Migrations[len(m.Migrations)-1] != older {
		t.Fatalf("the older backup's migrations are %v, want them up to %s", m.Migrations, older)
	}

	folder := withBackupDir(t)
	restored := dbtest.New(t)
	if out, errOut, err := restore(t, restored, "", file); err != nil {
		t.Fatalf("grodt restore of an older backup = %v\n%s%s", err, out, errOut)
	}
	srv := startServer(t, restored)
	apitest.Equal(t, "the migrations applied to the restored older backup", appliedMigrations(t, restored), allMigrations(t))
	if got := apitest.NamesIn(t, folder, beforeName); len(got) != 1 {
		t.Errorf("the backup folder holds %v, want one backup taken before migrating", got)
	}
	c := newClientAs(t, srv, "Adam", apitest.Password)
	me := apitest.Must[api.Me](c, "GET", "/api/v1/me", nil, http.StatusOK)
	if me.Username != "Adam" || me.Locale != "en-GB" {
		t.Errorf("GET /me after restoring an older backup = %+v, want Adam with the default en-GB", me)
	}
	apitest.Equal(t, "the brokerages after the restore", names(t, c, "/api/v1/brokerages"), []string{"Old broker"})
}
