package acceptance

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// Backups: the core's backup job writes a gzipped copy of its database, without the tables of transient
// state, into the local folder (BACKUP_DIR), and `grodt restore` puts a backup file back into a data folder, all or
// nothing.

// restoredMessage is what grodt restore prints on success: the Grodt that made the backup, and when.
var restoredMessage = regexp.MustCompile(`Restored a backup made by Grodt \S+ on \d{4}-\d{2}-\d{2} \d{2}:\d{2}:\d{2} UTC\.\nEvery user logs in again\.`)

// backupFolder makes a new folder for backups, writable by everyone, so that the image's user writes it too.
func backupFolder(t testing.TB) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.Chmod(dir, 0o777); err != nil {
		t.Fatal(err)
	}
	return dir
}

// withBackupDir makes the servers the test starts, and the commands it runs, use a new backup folder, and returns it.
// Without it each server gets a folder of its own (startServer).
func withBackupDir(t *testing.T) string {
	dir := backupFolder(t)
	setEnv(t, "BACKUP_DIR", dir)
	return dir
}

// backupFiles lists the Grodt backups in dir, oldest first.
func backupFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if apitest.BackupName.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	return names
}

// failBackup presses "Run now" until the backup run has failed its fifth call, each failing with want, and the run
// with it, as the scheduler's retries would after about an hour and a half.
func failBackup(t *testing.T, c *client, want string) {
	t.Helper()
	for {
		run := apitest.RunBackup(t, c)
		if !strings.Contains(apitest.Text(run.Error), want) {
			t.Fatalf("the backup run = %+v, error %q; want it to fail with %q", run, apitest.Text(run.Error), want)
		}
		if run.State == "failed" {
			return
		}
	}
}

// mustBackUp runs a backup that must succeed into dir, in a second of its own, and returns the path of the file it
// added.
func mustBackUp(t *testing.T, c *client, dir string) string {
	t.Helper()
	apitest.NextSecond()
	before := backupFiles(t, dir)
	if run := apitest.RunBackup(t, c); run.State != "succeeded" || !strings.HasPrefix(apitest.Text(run.Summary), "Stored in 1 of 1 destinations, ") {
		t.Fatalf("the backup run = %+v (summary %q, error %q), want stored in the local folder", run, apitest.Text(run.Summary), apitest.Text(run.Error))
	}
	for _, name := range backupFiles(t, dir) {
		if !slices.Contains(before, name) {
			return filepath.Join(dir, name)
		}
	}
	t.Fatalf("the backup run added no file to %s: %v", dir, backupFiles(t, dir))
	return ""
}

// restore runs `grodt restore args...` on the data folder dir, with input on its standard input.
func restore(t *testing.T, dir, input string, args ...string) (stdout, stderr string, err error) {
	t.Helper()
	return runGrodtWithInput(t, dir, input, append([]string{"restore"}, args...)...)
}

// A backup holds every table but the transient ones. Restored into an empty database, every table has the same rows,
// exact decimals, awkward text and times included, but for a secret setting, which a backup without a passphrase does
// not hold: the plugin needs setup again. There are no sessions, so a user logs in again.
func TestABackupRestoredIntoAnEmptyDatabaseHoldsEveryTableAsItWas(t *testing.T) {
	t.Parallel()
	folder := withBackupDir(t)
	srv, adam, _ := fillEveryKind(t)
	token := apitest.SessionToken(t, adam)

	before := digestsOf(t, srv.DataDir, true)
	file := mustBackUp(t, adam, folder)
	after := digestsOf(t, srv.DataDir, true)
	for table, d := range before {
		if table != "backup_results" && after[table] != d {
			t.Fatalf("%s changed while the backup ran (%s, then %s): the comparison would not hold", table, d, after[table])
		}
	}
	for table, d := range before {
		if rowCount(d) == 0 {
			t.Errorf("the source database has no rows in %s: fill it too, so that the round trip covers it", table)
		}
	}
	if os.Getenv("GRODT_IMAGE") != "" { // made by the image's user, as the compose file runs it
		info, err := os.Stat(file)
		if err != nil {
			t.Fatal(err)
		}
		if st := info.Sys().(*syscall.Stat_t); st.Uid != 65532 || info.Mode().Perm() != 0o600 {
			t.Errorf("the backup file belongs to %d with mode %v, want 65532 and 0600", st.Uid, info.Mode().Perm())
		}
	}

	empty := dbtest.New(t)
	out, errOut, err := restore(t, empty, "", file)
	if err != nil {
		t.Fatalf("grodt restore = %v\n%s%s", err, out, errOut)
	}
	if !restoredMessage.MatchString(out) {
		t.Errorf("grodt restore printed %q, want %v", out, restoredMessage)
	}
	// The restore records that the backup brought back no passphrase (this one is unsealed); digests leaves that
	// derived column out, so the content compares as it was.
	restored := digestsOf(t, empty, true)
	for table, d := range before {
		if restored[table] != d {
			t.Errorf("restored %s = %s, want %s", table, restored[table], d)
		}
	}
	for table := range restored {
		if _, ok := before[table]; !ok {
			t.Errorf("the restored database has a table %s that the source has not", table)
		}
	}

	again := startServer(t, empty)
	if strings.Contains(again.output(), "Setup code") {
		t.Errorf("the restored database asks for setup:\n%s", again.output())
	}
	withSession(t, again, token).Want("GET", "/api/v1/me", nil, http.StatusUnauthorized)
	adamAgain := newClientAs(t, again, "Adam", apitest.Password)
	// Its secret is gone with the unsealed backup, so the plugin needs setup again and reads no API key.
	waitForPlugin(t, adamAgain, "probe", 5*time.Second, func(p api.Plugin) bool { return p.Status == "needs_setup" })
	if v, _ := readSetting(t, adamAgain, "apiKey"); v != "" {
		t.Errorf("after the restore the plugin read its secret as %q, want \"\": the backup had no passphrase", v)
	}
	if v, _ := readSetting(t, adamAgain, "region"); v != "eu" {
		t.Errorf("after the restore the plugin read the region as %q, want the one set", v)
	}
	l := apitest.Must[api.List[json.RawMessage]](adamAgain, "GET", "/api/v1/transactions", nil, http.StatusOK)
	apitest.Equal(t, "Adam's transactions after the restore", len(l.Items), 10)
}
