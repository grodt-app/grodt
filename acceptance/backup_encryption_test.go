package acceptance

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// Encrypted backups: a user generates the passphrase with their own password and
// confirms it with its id, and every backup is then sealed with age to it, named ….db.gz.age, and grodt restore asks
// for it. Without one only the local folder can take backups, unencrypted.

// generated matches a passphrase the server generated: 10 words of the BIP39 English list joined by hyphens.
var generated = regexp.MustCompile(`^[a-z]+(-[a-z]+){9}$`)

// wrongPassphrase is what grodt restore says for a wrong passphrase, or a file age cannot open.
const wrongPassphrase = "Wrong passphrase, or not a Grodt backup."

// generatePassphrase sends POST /backup/passphrase as c's user and returns its status, the passphrase it generated and
// its id, and its error, if any.
func generatePassphrase(t *testing.T, c *client, password string) (int, api.BackupPassphraseGenerated, api.ErrorDetail) {
	t.Helper()
	return apitest.Call[api.BackupPassphraseGenerated](c, "POST", "/api/v1/backup/passphrase", api.BackupPassphraseGenerate{Password: password})
}

// confirmPassphrase sends POST /backup/passphrase/confirm with id as c's user and returns its status, the screen it
// answers, and its error, if any.
func confirmPassphrase(t *testing.T, c *client, id uuid.UUID) (int, api.BackupPassphraseConfirmed, api.ErrorDetail) {
	t.Helper()
	return apitest.Call[api.BackupPassphraseConfirmed](c, "POST", "/api/v1/backup/passphrase/confirm",
		api.BackupPassphraseConfirm{ID: id.String()})
}

// wantWrongPassphrase runs grodt restore on the data folder dir with passphrase on standard input, and fails unless it
// says the passphrase is wrong and changes nothing.
func wantWrongPassphrase(t *testing.T, dir, passphrase string, args ...string) {
	t.Helper()
	before := digests(t, dir)
	out, errOut, err := restore(t, dir, passphrase+"\n", args...)
	if err == nil || !strings.Contains(errOut, wrongPassphrase) || !strings.Contains(errOut, "Nothing was changed.") {
		t.Errorf("grodt restore %v with a wrong passphrase = %v, printed %q and %q; want %q, nothing changed", args, err, out, errOut, wrongPassphrase)
	}
	if passphrase != "" && strings.Contains(out+errOut, passphrase) {
		t.Errorf("grodt restore printed the passphrase: %q %q", out, errOut)
	}
	if after := digests(t, dir); !reflect.DeepEqual(after, before) {
		t.Errorf("grodt restore with a wrong passphrase changed the database:\nbefore %v\nafter  %v", before, after)
	}
}

// With a passphrase the next backup ends in .age and starts with age's header; age itself opens it with the
// passphrase, and grodt restore restores it with the passphrase on standard input, the passphrase included, so that
// the restored server encrypts too. A wrong passphrase, or none, changes nothing. No answer and no log holds it.
func TestWithAPassphraseABackupIsSealedWithAgeAndRestoresWithIt(t *testing.T) {
	t.Parallel()
	folder := withBackupDir(t)
	srv, c := start(t)
	apitest.WaitIdle(t, c, "backup")

	passphrase := apitest.MustSetPassphrase(t, c)
	if s := apitest.BackupsScreen(t, c); s.Settings.Enabled != true || apitest.Local(t, s).State != "ready" {
		t.Errorf("after setting a passphrase the screen = %+v", s)
	}
	file := apitest.MustBackUpSealed(t, c, folder)
	if os.Getenv("GRODT_IMAGE") == "" { // against the image the file is the image's user's, which only it reads
		if version, migrations := openSealed(t, file, passphrase); version == "" || len(migrations) == 0 {
			t.Errorf("the sealed backup's backup_info = %q with migrations %v, want a version and its migrations", version, migrations)
		}
	}
	// Another passphrase, for the wrong ones: its backup seals with it from now on, and the file above keeps its own.
	other := apitest.MustSetPassphrase(t, c)
	apitest.WaitIdle(t, c, "backup")

	// Into a database with tables, with --replace: a wrong passphrase, and none, change nothing.
	srv.stop()
	wantWrongPassphrase(t, srv.DataDir, other, "--replace", "--yes", file)
	wantWrongPassphrase(t, srv.DataDir, "", "--replace", "--yes", file)

	empty := dbtest.New(t)
	out, errOut, err := restore(t, empty, passphrase+"\n", file)
	if err != nil || !strings.Contains(out, "Restored ") {
		t.Fatalf("grodt restore with the passphrase = %v\n%s%s", err, out, errOut)
	}
	if strings.Contains(out+errOut, passphrase) {
		t.Errorf("grodt restore printed the passphrase: %q %q", out, errOut)
	}
	again := startServer(t, empty)
	adam := newClientAs(t, again, "Adam", apitest.Password)
	if !apitest.BackupsScreen(t, adam).Settings.PassphraseSet {
		t.Errorf("the restored database has no passphrase, want the backup's")
	}
	for _, s := range []*server{srv, again} {
		if strings.Contains(s.output(), passphrase) {
			t.Errorf("the server logged the passphrase:\n%s", s.output())
		}
	}
}

// The passphrase is generated, 10 words, and pending until a user confirms it with its id, with their own password.
// An unconfirmed passphrase seals nothing; confirming the newest seals the next backups and starts
// one; a newer one replaces it, and an older backup keeps the passphrase it was made with. The typed passphrase's route
// is gone.
func TestThePassphraseIsGeneratedAndConfirmedWithTheUsersPassword(t *testing.T) {
	t.Parallel()
	folder := withBackupDir(t)
	srv, c := start(t)
	apitest.WaitIdle(t, c, "backup")

	// A wrong password is refused on its field.
	status, _, e := generatePassphrase(t, c, "not-the-password")
	if status != http.StatusUnprocessableEntity || e.Fields["password"] != "This is not your password." {
		t.Errorf("POST /api/v1/backup/passphrase with a wrong password = %d %+v, want 422 on password", status, e)
	}

	// Generated, a passphrase is pending: its answer holds it, the screen does not, and backups stay unencrypted.
	a := apitest.Must[api.BackupPassphraseGenerated](c, "POST", "/api/v1/backup/passphrase",
		api.BackupPassphraseGenerate{Password: apitest.Password}, http.StatusOK)
	if !generated.MatchString(a.Passphrase) {
		t.Errorf("the generated passphrase %q does not match %v", a.Passphrase, generated)
	}
	if d := time.Since(a.GeneratedAt); d < -time.Minute || d > time.Minute {
		t.Errorf("the passphrase says it was generated at %v, want within a minute of now", a.GeneratedAt)
	}
	if apitest.BackupsScreen(t, c).Settings.PassphraseSet {
		t.Errorf("a pending passphrase is set already")
	}
	plain := mustBackUp(t, c, folder)
	if !apitest.BackupName.MatchString(filepath.Base(plain)) {
		t.Errorf("with a pending passphrase the backup is %s, want it not encrypted", filepath.Base(plain))
	}

	// A newer generate replaces the pending one: its id is refused.
	_, b, _ := generatePassphrase(t, c, apitest.Password)
	status, _, e = confirmPassphrase(t, c, a.ID)
	if status != http.StatusUnprocessableEntity || e.Fields["id"] != "This passphrase was replaced: generate a new one." {
		t.Errorf("confirming the replaced passphrase = %d %+v, want 422 on id", status, e)
	}
	if apitest.BackupsScreen(t, c).Settings.PassphraseSet {
		t.Errorf("after confirming a replaced passphrase one is set")
	}

	// Confirmed, it seals the backups that follow, starting one.
	confirmed := apitest.Must[api.BackupPassphraseConfirmed](c, "POST", "/api/v1/backup/passphrase/confirm",
		api.BackupPassphraseConfirm{ID: b.ID.String()}, http.StatusOK)
	if !confirmed.Screen.Settings.PassphraseSet || confirmed.Screen.Settings.RestoredUnencrypted {
		t.Fatalf("POST /api/v1/backup/passphrase/confirm = %+v, want 200 with a passphrase set", confirmed)
	}
	apitest.WaitIdle(t, c, "backup")
	first := apitest.MustBackUpSealed(t, c, folder)
	if os.Getenv("GRODT_IMAGE") == "" {
		openSealed(t, first, b.Passphrase)
	}

	// Regenerated and confirmed, the next backups take the new one; the older file still needs its own.
	// The backup this confirm starts must not land in first's second: its name would be first's name, so it would
	// replace that file and the checks below would open a file sealed with the new passphrase.
	apitest.NextSecond()
	_, other, _ := generatePassphrase(t, c, apitest.Password)
	again := apitest.Must[api.BackupPassphraseConfirmed](c, "POST", "/api/v1/backup/passphrase/confirm",
		api.BackupPassphraseConfirm{ID: other.ID.String()}, http.StatusOK)
	if !again.Screen.Settings.PassphraseSet {
		t.Fatalf("confirming the regenerated passphrase = %+v, want 200 with a passphrase set", again)
	}
	apitest.WaitIdle(t, c, "backup")
	second := apitest.MustBackUpSealed(t, c, folder)
	if os.Getenv("GRODT_IMAGE") == "" {
		openSealed(t, second, other.Passphrase)
	}
	wantWrongPassphrase(t, dbtest.New(t), other.Passphrase, first)
	if out, errOut, err := restore(t, dbtest.New(t), b.Passphrase+"\n", first); err != nil || !strings.Contains(out, "Restored ") {
		t.Errorf("grodt restore %s with its passphrase = %v\n%s%s", filepath.Base(first), err, out, errOut)
	}

	// The typed passphrase's route is gone: the router answers with its catch-all's 404 for /api, as it does for any
	// other path whose method no route takes.
	status = c.Do("PUT", "/api/v1/backup/passphrase", api.BackupPassphraseGenerate{Password: apitest.Password}, nil)
	if same := c.Do("PUT", "/api/v1/backup/run", nil, nil); status != http.StatusNotFound || same != status {
		t.Errorf("PUT /api/v1/backup/passphrase = %d (%d for another removed method), want 404 from the /api catch-all", status, same)
	}
	for _, s := range []string{apitest.Password, a.Passphrase, b.Passphrase, other.Passphrase} {
		if strings.Contains(srv.output(), s) {
			t.Errorf("the server logged a password or passphrase:\n%s", srv.output())
		}
	}
}

// No destination but the local folder can be turned on while no passphrase is set: a backup holds password hashes and
// plugins' secrets, and leaves this server. The local folder takes backups unencrypted without one. The probe's
// destination (vault.folder) is such a destination.
func TestADestinationOffThisServerNeedsAPassphraseFirst(t *testing.T) {
	t.Parallel()
	folder := withBackupDir(t)
	_, elsewhere := withVault(t)
	_, c := start(t)
	apitest.WaitIdle(t, c, "backup")
	enableVault(t, c, elsewhere)

	settings := func(on bool) api.BackupSettingsUpdate { return apitest.VaultOn(on, 7) }
	if d := apitest.Location(t, apitest.BackupsScreen(t, c), apitest.VaultID); d.Name != "Probe folder" || d.On || d.State != "ready" {
		t.Errorf("the probe's destination = %+v, want it ready and off", d)
	}
	if res := apitest.Must[api.BackupTest](c, "POST", "/api/v1/backup/locations/"+apitest.VaultID+"/test", nil, http.StatusOK); !res.OK {
		t.Errorf("Test on the probe's destination, off and without a passphrase = %+v (%q), want OK: its file holds no data", res, apitest.Text(res.Message))
	}

	status, _, e := apitest.Call[api.BackupSettings](c, "PUT", "/api/v1/backup/settings", settings(true))
	if status != http.StatusUnprocessableEntity ||
		e.Fields["locations.vault.folder.on"] !=
			"Set a passphrase first: a backup holds password hashes and plugins' secrets, and leaves this server." {
		t.Errorf("turning the probe's destination on without a passphrase = %d %+v, want 422 on locations.vault.folder.on", status, e)
	}
	if apitest.Location(t, apitest.BackupsScreen(t, c), apitest.VaultID).On {
		t.Errorf("after the refusal the probe's destination is on")
	}
	plain := mustBackUp(t, c, folder)
	if names := apitest.NamesIn(t, elsewhere, regexp.MustCompile(`.`)); len(names) != 0 {
		t.Errorf("the probe's destination, off, holds %v", names)
	}
	if os.Getenv("GRODT_IMAGE") == "" {
		if b, err := os.ReadFile(plain); err != nil || !bytes.HasPrefix(b, []byte{0x1f, 0x8b}) {
			t.Errorf("the local folder's backup without a passphrase starts with %x (%v), want gzip's header", b[:min(len(b), 2)], err)
		}
	}

	apitest.MustSetPassphrase(t, c)
	if d := apitest.Location(t, apitest.SaveBackupSettings(t, c, settings(true)), apitest.VaultID); !d.On {
		t.Errorf("with a passphrase the probe's destination = %+v, want it on", d)
	}
	file := filepath.Base(apitest.MustBackUpSealed(t, c, folder))
	apitest.Equal(t, "the probe's destination holds", apitest.NamesIn(t, elsewhere, apitest.SealedName), []string{file})
	if got := apitest.NamesIn(t, elsewhere, apitest.BackupName); len(got) != 0 {
		t.Errorf("the probe's destination holds backups not encrypted: %v", got)
	}
}
