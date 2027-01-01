package acceptance

import (
	"net/http"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// grodt restore of an encrypted backup is opened first with the passphrase stored in the database it restores
// into, when there is one (only with --replace); only otherwise, or when that one does not open it, with the passphrase
// on standard input. A backup brings back its own passphrase or none, and restore says so; with none, it records that, so
// that the Backups screen and GET /me show a notice until a passphrase is confirmed. A plain backup over a database that
// has a passphrase is refused unless --unencrypted says where it came from.

// openedWithStoredPassphrase is what grodt restore says when the database's stored passphrase opened the backup.
const openedWithStoredPassphrase = "Opened with the passphrase stored in this database."

// bringsItsOwnPassphrase is what grodt restore says when the backup brought back a passphrase the database did not have.
const bringsItsOwnPassphrase = "This backup brings back its own passphrase: new backups are sealed with the one that " +
	"opened it, not with the one this database had."

// restoredWithoutPassphrase is what grodt restore says when the backup brought back no passphrase.
const restoredWithoutPassphrase = "This backup has no passphrase: new backups are not encrypted until you generate " +
	"one on Settings → Backups."

// plainOverPassphrase is what grodt restore says when a plain backup would replace a database that has a passphrase.
const plainOverPassphrase = "This backup is not encrypted, but the database it replaces has a passphrase. " +
	"Someone who can write to where backups are kept could have made it. " +
	"Restore it only if you know where it came from, with --unencrypted. Nothing was changed."

// A restore of an encrypted backup into the database it came from needs no passphrase on standard input: the passphrase
// stored in that database opens it, restore says so, and neither output holds it. A backup made with an older passphrase
// brings it back: restore says so, and the next backup is sealed with the older one, which opens it, not with the one
// the database had, which does not.
func TestRestoreOpensWithTheDatabasesPassphraseFirstAndAnOlderBackupBringsItsOwn(t *testing.T) {
	t.Parallel()
	folder := withBackupDir(t)
	srv, c := start(t)
	apitest.WaitIdle(t, c, "backup")

	older := apitest.MustSetPassphrase(t, c)
	file := apitest.MustBackUpSealed(t, c, folder)
	srv.stop()

	// The database it came from has the passphrase that sealed it: no input.
	out, errOut, err := restore(t, srv.DataDir, "", "--replace", "--yes", file)
	if err != nil || !strings.Contains(errOut, openedWithStoredPassphrase) {
		t.Fatalf("grodt restore with the database's passphrase = %v, printed %q and %q; want %q",
			err, out, errOut, openedWithStoredPassphrase)
	}
	if strings.Contains(out+errOut, older) {
		t.Errorf("grodt restore printed the passphrase: %q %q", out, errOut)
	}
	again := startServer(t, srv.DataDir)
	adam := newClientAs(t, again, "Adam", apitest.Password)
	apitest.WaitIdle(t, adam, "backup")
	if screen := apitest.BackupsScreen(t, adam); !screen.Settings.PassphraseSet {
		t.Errorf("the restored database has no passphrase, want the backup's")
	}

	// A newer passphrase, then the older backup with its own on standard input: it brings that one back.
	newer := apitest.MustSetPassphrase(t, adam)
	again.stop()

	out, errOut, err = restore(t, again.DataDir, older+"\n", "--replace", "--yes", file)
	if err != nil {
		t.Fatalf("grodt restore of an older backup = %v\n%s%s", err, out, errOut)
	}
	if strings.Contains(errOut, openedWithStoredPassphrase) {
		t.Errorf("grodt restore opened the older backup with the database's passphrase, printed %q", errOut)
	}
	if !strings.Contains(out, bringsItsOwnPassphrase) {
		t.Errorf("grodt restore of an older backup printed %q, want %q", out, bringsItsOwnPassphrase)
	}
	if strings.Contains(out+errOut, older) || strings.Contains(out+errOut, newer) {
		t.Errorf("grodt restore printed a passphrase: %q %q", out, errOut)
	}

	third := startServer(t, again.DataDir)
	adam = newClientAs(t, third, "Adam", apitest.Password)
	apitest.WaitIdle(t, adam, "backup")
	sealed := apitest.MustBackUpSealed(t, adam, folder)
	if out, errOut, err := restore(t, dbtest.New(t), older+"\n", sealed); err != nil || !strings.Contains(out, "Restored ") {
		t.Errorf("grodt restore of the next backup with the older passphrase = %v\n%s%s", err, out, errOut)
	}
	wantWrongPassphrase(t, dbtest.New(t), newer, sealed)
}

// A restore of a backup with no passphrase records that: the Backups screen and GET /me show a notice until a passphrase
// is generated and confirmed. A restore of a sealed backup leaves no notice.
func TestABackupRestoredWithoutAPassphraseShowsANoticeUntilOneIsConfirmed(t *testing.T) {
	t.Parallel()
	folder := withBackupDir(t)
	srv, c := start(t)
	apitest.WaitIdle(t, c, "backup")

	plain := mustBackUp(t, c, folder)
	passphrase := apitest.MustSetPassphrase(t, c)
	srv.stop()

	out, errOut, err := restore(t, srv.DataDir, "", "--replace", "--yes", "--unencrypted", plain)
	if err != nil || !strings.Contains(out, restoredWithoutPassphrase) {
		t.Fatalf("grodt restore of a backup with no passphrase = %v, printed %q and %q; want %q",
			err, out, errOut, restoredWithoutPassphrase)
	}
	if strings.Contains(out+errOut, passphrase) {
		t.Errorf("grodt restore printed the passphrase: %q %q", out, errOut)
	}

	again := startServer(t, srv.DataDir)
	adam := newClientAs(t, again, "Adam", apitest.Password)
	apitest.WaitIdle(t, adam, "backup")
	if s := apitest.BackupsScreen(t, adam).Settings; s.PassphraseSet || !s.RestoredUnencrypted {
		t.Errorf("after restoring a backup with no passphrase the settings = %+v, want no passphrase and the notice", s)
	}
	if me := apitest.Must[api.Me](adam, "GET", "/api/v1/me", nil, http.StatusOK); !me.BackupNotice {
		t.Errorf("GET /api/v1/me after restoring a backup with no passphrase = %+v, want backupNotice", me)
	}

	// A generated but unconfirmed passphrase leaves the notice; confirming it clears it.
	g := apitest.Must[api.BackupPassphraseGenerated](adam, "POST", "/api/v1/backup/passphrase",
		api.BackupPassphraseGenerate{Password: apitest.Password}, http.StatusOK)
	if !apitest.BackupsScreen(t, adam).Settings.RestoredUnencrypted {
		t.Errorf("a generated passphrase cleared the notice, want it until one is confirmed")
	}
	confirmed := apitest.Must[api.BackupPassphraseConfirmed](adam, "POST", "/api/v1/backup/passphrase/confirm",
		api.BackupPassphraseConfirm{ID: g.ID.String()}, http.StatusOK)
	if !confirmed.Screen.Settings.PassphraseSet || confirmed.Screen.Settings.RestoredUnencrypted {
		t.Fatalf("confirming the passphrase = %+v, want 200 with it set and the notice gone", confirmed)
	}
	if me := apitest.Must[api.Me](adam, "GET", "/api/v1/me", nil, http.StatusOK); me.BackupNotice {
		t.Errorf("GET /api/v1/me after confirming the passphrase = %+v, want no backupNotice", me)
	}

	// A sealed backup restored into an empty database leaves no notice.
	apitest.WaitIdle(t, adam, "backup")
	sealed := apitest.MustBackUpSealed(t, adam, folder)
	empty := dbtest.New(t)
	if out, errOut, err := restore(t, empty, g.Passphrase+"\n", sealed); err != nil || !strings.Contains(out, "Restored ") {
		t.Errorf("grodt restore of a sealed backup into an empty database = %v\n%s%s", err, out, errOut)
	}
	onEmpty := startServer(t, empty)
	if apitest.BackupsScreen(t, newClientAs(t, onEmpty, "Adam", apitest.Password)).Settings.RestoredUnencrypted {
		t.Errorf("a restore of a sealed backup left the notice on")
	}
}

// A plain backup is refused over a database that has a passphrase, changing nothing, unless --unencrypted says where it
// came from: someone who can write to where backups are kept could have put it there, made by them. With the
// flag it restores, as any backup over --replace.
func TestRestoreRefusesAPlainBackupOverADatabaseWithAPassphrase(t *testing.T) {
	t.Parallel()
	folder := withBackupDir(t)
	srv, c := start(t)
	apitest.WaitIdle(t, c, "backup")

	apitest.AddBrokerage(t, c, "Earlier")
	plain := mustBackUp(t, c, folder)
	apitest.MustSetPassphrase(t, c)
	apitest.AddBrokerage(t, c, "Later")
	srv.stop()

	before := digests(t, srv.DataDir)
	out, errOut, err := restore(t, srv.DataDir, "", "--replace", "--yes", plain)
	if err == nil || !strings.Contains(errOut, plainOverPassphrase) {
		t.Fatalf("grodt restore of a plain backup over a database with a passphrase = %v, printed %q and %q; want %q",
			err, out, errOut, plainOverPassphrase)
	}
	if after := digests(t, srv.DataDir); !reflect.DeepEqual(after, before) {
		t.Errorf("grodt restore refused a plain backup, but changed the database:\nbefore %v\nafter  %v", before, after)
	}

	// The database it refused to replace is as it was: the brokerage made after the backup is still there.
	again := startServer(t, srv.DataDir)
	adam := newClientAs(t, again, "Adam", apitest.Password)
	if got := names(t, adam, "/api/v1/brokerages"); !slices.Contains(got, "Earlier") || !slices.Contains(got, "Later") {
		t.Errorf("the brokerages after grodt restore refused a plain backup = %v, want Earlier and Later", got)
	}
	again.stop()

	// With --unencrypted it restores the plain backup.
	if out, errOut, err := restore(t, srv.DataDir, "", "--replace", "--yes", "--unencrypted", plain); err != nil ||
		!strings.Contains(out, "Restored ") {
		t.Fatalf("grodt restore --unencrypted of a plain backup = %v\n%s%s", err, out, errOut)
	}
	third := startServer(t, srv.DataDir)
	if got := names(t, newClientAs(t, third, "Adam", apitest.Password), "/api/v1/brokerages"); !slices.Contains(got, "Earlier") ||
		slices.Contains(got, "Later") {
		t.Errorf("the brokerages after grodt restore --unencrypted = %v, want Earlier and not Later", got)
	}
}
