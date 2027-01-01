package acceptance

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// Backup destinations as plugins: the probe, installed as the plugin vault
// (testdata/vault), declares the backup destination folder, "Probe folder", which stores in the folder its setting
// backupDir names; a file destination-folder in its plugin folder switches its steps to fail (testdata/probe).

// withVault installs the probe as the plugin vault in a new plugin folder, for the servers the test starts, and makes
// the folder its destination stores in, writable by everyone, which the image mounts (PROBE_BACKUP_DIR). It returns
// the plugin's folder and that folder.
func withVault(t *testing.T) (plugin, stored string) {
	t.Helper()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	stored = backupFolder(t)
	setEnv(t, "PROBE_BACKUP_DIR", stored)
	return installProbe(t, dir, "vault"), stored
}

// enableVault enables vault as c's user, and sets the folder its destination stores in.
func enableVault(t *testing.T, c *client, stored string) {
	t.Helper()
	enable(t, c, "vault")
	c.Want("PUT", "/api/v1/plugins/vault/settings",
		api.PluginSettingsUpdate{Settings: map[string]string{"backupDir": stored}}, http.StatusOK)
}

// switchVault makes the steps of the probe's destination that line names fail, such as "put get", or "corrupt";
// "" switches every step back.
func switchVault(t *testing.T, plugin, line string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(plugin, "destination-folder"), []byte(line), 0o644); err != nil {
		t.Fatal(err)
	}
}

// vaultSetUp starts a server with vault installed and the local folder of its own, sets it up with Adam, the first user,
// enables vault with its folder, waits for the start's backup and sets the passphrase. It returns the client, the
// local folder, vault's plugin folder and the folder its destination stores in.
func vaultSetUp(t *testing.T) (c *client, local, plugin, stored string) {
	t.Helper()
	local = withBackupDir(t)
	plugin, stored = withVault(t)
	srv := startServer(t, dbtest.New(t))
	c = apitest.NewClient(t, srv.URL)
	setUp(t, srv, c)
	apitest.WaitIdle(t, c, "backup")
	enableVault(t, c, stored)
	apitest.MustSetPassphrase(t, c)
	return c, local, plugin, stored
}

// A plugin that declares a backup destination serves the installation: a user enables it for everyone.
// Until its required setting is set its destination needs setup; then it is ready, off and keeping 7.
// An update that adds a destination waits until a user confirms it, and then both are listed.
func TestABackupDestinationMakesAnInstallationPluginAndAnUpdateAddingOneAsksAgain(t *testing.T) {
	t.Parallel()
	plugin, stored := withVault(t)
	_, adam := start(t)

	p := pluginStatus(t, adam, "vault")
	if !p.Installation || p.Asks == nil || !reflect.DeepEqual(p.Asks.BackupDestinations, []string{"folder"}) {
		t.Fatalf("vault = %+v (asks %+v), want an installation plugin that asks for the backup destination folder", p, p.Asks)
	}
	if slices.ContainsFunc(apitest.BackupsScreen(t, adam).Locations, func(d api.BackupLocation) bool { return d.ID == apitest.VaultID }) {
		t.Errorf("the Backups screen lists the destination of a plugin nobody enabled")
	}
	if p := enable(t, adam, "vault"); p.Status != "needs_setup" {
		t.Fatalf("enabling vault, whose folder is not set, answered %+v, want needs_setup", p)
	}
	d := apitest.Location(t, apitest.BackupsScreen(t, adam), apitest.VaultID)
	if d.Name != "Probe folder" || d.PluginID == nil || *d.PluginID != "vault" || d.State != "needs_setup" || d.StateReason == nil || d.On || d.Keep != 7 {
		t.Errorf("before its folder is set the destination = %+v (reason %q), want Probe folder of vault, needs_setup, off, keeping 7", d, apitest.Text(d.StateReason))
	}
	adam.Want("PUT", "/api/v1/plugins/vault/settings",
		api.PluginSettingsUpdate{Settings: map[string]string{"backupDir": stored}}, http.StatusOK)
	if d := apitest.Location(t, apitest.BackupsScreen(t, adam), apitest.VaultID); d.State != "ready" || d.StateReason != nil || d.FilesError != nil {
		t.Errorf("with its folder set the destination = %+v (files error %q), want ready", d, apitest.Text(d.FilesError))
	}

	editManifest(t, plugin, func(m map[string]any) {
		m["version"] = "1.1.0"
		m["backupDestinations"].(map[string]any)["copy"] = map[string]any{"name": "Probe copy"}
	})
	p = waitForPlugin(t, adam, "vault", 5*time.Second, func(p api.Plugin) bool { return p.Status == "unconfirmed" })
	if p.Added == nil || !reflect.DeepEqual(p.Added.BackupDestinations, []string{"copy"}) {
		t.Errorf("the update asks for %+v, want the backup destination copy", p.Added)
	}
	for _, d := range apitest.BackupsScreen(t, adam).Locations {
		if d.PluginID != nil {
			t.Errorf("before the update is confirmed the Backups screen lists %s", d.ID)
		}
	}
	if p := enable(t, adam, "vault"); p.Status != "running" {
		t.Fatalf("confirming vault's update answered %+v, want running", p)
	}
	var ids []string
	for _, d := range apitest.BackupsScreen(t, adam).Locations {
		ids = append(ids, d.ID+" "+d.Name+" "+d.State)
	}
	apitest.Equal(t, "after the update the Backups screen lists", ids,
		[]string{"local Local folder ready", "vault.copy Probe copy ready", "vault.folder Probe folder ready"})
}

// With a passphrase and the probe's destination on, a run puts the same sealed file in the probe's folder and the
// local folder, and prunes each to its own keep count. Names that are not Grodt's backups, which its List answers too,
// are neither shown nor deleted, and the screen lists its newest backups.
func TestARunPutsTheSameSealedFileInEachDestinationAndPrunesEach(t *testing.T) {
	t.Parallel()
	c, local, _, stored := vaultSetUp(t)
	setup := apitest.NamesIn(t, local, apitest.SealedName) // the backup the passphrase confirm started
	others := []string{"notes.txt", "grodt-backup-old.db.gz", "grodt-backup-20260101T000000Z.db.gz.bak"}
	for _, name := range others {
		if err := os.WriteFile(filepath.Join(stored, name), []byte("not Grodt's"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if d := apitest.Location(t, apitest.SaveBackupSettings(t, c, apitest.VaultOn(true, 2)), apitest.VaultID); !d.On || d.Keep != 2 {
		t.Fatalf("turning the probe's destination on, keeping 2 = %+v", d)
	}

	var made []string
	for range 3 {
		apitest.NextSecond()
		run := apitest.RunBackup(t, c)
		if run.State != "succeeded" || !strings.HasPrefix(apitest.Text(run.Summary), "Stored in 2 of 2 destinations, ") {
			t.Fatalf("the backup run = %+v (summary %q, error %q), want stored in both", run, apitest.Text(run.Summary), apitest.Text(run.Error))
		}
		got := apitest.NamesIn(t, stored, apitest.SealedName)
		made = append(made, got[len(got)-1])
	}
	apitest.Equal(t, "the probe's folder, keeping 2, holds", apitest.NamesIn(t, stored, apitest.SealedName), made[1:])
	apitest.Equal(t, "the local folder, keeping 7, holds", apitest.NamesIn(t, local, apitest.SealedName), append(slices.Clone(setup), made...))
	if os.Getenv("GRODT_IMAGE") == "" { // against the image the files are the image's user's, which only it reads
		for _, name := range made[1:] {
			a, errA := os.ReadFile(filepath.Join(stored, name))
			b, errB := os.ReadFile(filepath.Join(local, name))
			if errA != nil || errB != nil || !bytes.Equal(a, b) || !bytes.HasPrefix(a, []byte("age-encryption.org/v1\n")) {
				t.Errorf("%s differs between the two folders, or is not sealed (%v, %v)", name, errA, errB)
			}
		}
	}
	for _, name := range others {
		if _, err := os.Stat(filepath.Join(stored, name)); err != nil {
			t.Errorf("%s, not a Grodt backup, is gone from the probe's folder: %v", name, err)
		}
	}

	s := apitest.BackupsScreen(t, c)
	d := apitest.Location(t, s, apitest.VaultID)
	var files []string
	for _, b := range s.Backups {
		if slices.Contains(b.Locations, apitest.VaultID) {
			files = append(files, b.Name)
		}
	}
	if want := []string{made[2], made[1]}; !slices.Equal(files, want) || d.FilesError != nil {
		t.Errorf("the screen shows the probe's destination as %+v with backups %v, want %v, newest first", d, files, want)
	}
	if s.Last == nil || s.Last.Stored != 2 || len(s.Last.Failed) != 0 {
		t.Errorf("the last backup = %+v, want it stored in both locations", s.Last)
	}
}

// A destination that fails Put fails the run, while the local folder still takes the file; the retry makes a new file
// and puts it only to the destination that has none, and succeeds once the probe takes it.
func TestADestinationThatFailsFailsTheRunAndTheRetryPutsOnlyThere(t *testing.T) {
	t.Parallel()
	c, local, plugin, stored := vaultSetUp(t)
	apitest.SaveBackupSettings(t, c, apitest.VaultOn(true, 7))
	switchVault(t, plugin, "put")

	apitest.NextSecond()
	before := apitest.NamesIn(t, local, apitest.SealedName)
	run := apitest.RunBackup(t, c)
	if run.State == "succeeded" || !strings.Contains(apitest.Text(run.Error), "not stored in Probe folder: the probe's put is switched to fail") {
		t.Fatalf("the backup run with a failing destination = %+v (error %q), want it failed for Probe folder", run, apitest.Text(run.Error))
	}
	took := apitest.NamesIn(t, local, apitest.SealedName)
	if len(took) != len(before)+1 {
		t.Fatalf("the local folder holds %v after the failed run, want one more than %v", took, before)
	}
	if got := apitest.NamesIn(t, stored, regexp.MustCompile(`.`)); len(got) != 0 {
		t.Errorf("the probe's folder holds %v, want nothing", got)
	}
	last := apitest.BackupsScreen(t, c).Last
	if last == nil || len(last.Failed) != 1 || last.Failed[0].Location != apitest.VaultID ||
		!strings.Contains(last.Failed[0].Text, "switched to fail") {
		t.Errorf("the last backup = %+v, want the probe's failure", last)
	}

	switchVault(t, plugin, "")
	apitest.NextSecond()
	retry := apitest.RunBackup(t, c)
	if retry.ID != run.ID || retry.State != "succeeded" || apitest.Text(retry.Summary) == "" ||
		!strings.HasPrefix(apitest.Text(retry.Summary), "Stored in 2 of 2 destinations, ") {
		t.Fatalf("the retry = %+v (summary %q, error %q), want the same run stored in both", retry, apitest.Text(retry.Summary), apitest.Text(retry.Error))
	}
	apitest.Equal(t, "after the retry the local folder holds", apitest.NamesIn(t, local, apitest.SealedName), took)
	if got := apitest.NamesIn(t, stored, apitest.SealedName); len(got) != 1 || slices.Contains(took, got[0]) {
		t.Errorf("after the retry the probe's folder holds %v, want the retry's own new file", got)
	}
}

// Test puts, lists, gets, compares and deletes a file, even on a destination that is off, and says which step failed,
// with the destination's message; it leaves no file behind when it passes.
func TestATestOfAPluginDestinationSaysWhichStepFailed(t *testing.T) {
	t.Parallel()
	c, _, plugin, stored := vaultSetUp(t)
	if apitest.Location(t, apitest.BackupsScreen(t, c), apitest.VaultID).On {
		t.Fatal("the probe's destination is on before anyone turned it on")
	}
	if res := apitest.Must[api.BackupTest](c, "POST", "/api/v1/backup/locations/"+apitest.VaultID+"/test", nil, http.StatusOK); !res.OK || res.Step != nil {
		t.Errorf("Test on the probe's destination, off = %+v (%q), want OK", res, apitest.Text(res.Message))
	}
	if got := apitest.NamesIn(t, stored, regexp.MustCompile(`.`)); len(got) != 0 {
		t.Errorf("after a passed Test the probe's folder holds %v, want nothing", got)
	}
	for _, c2 := range []struct{ line, step, message string }{
		{"put", "put", "the probe's put is switched to fail"},
		{"list", "list", "the probe's list is switched to fail"},
		{"get", "get", "the probe's get is switched to fail"},
		{"corrupt", "compare", "the file it gave back differs from the one it took"},
		{"delete", "delete", "the probe's delete is switched to fail"},
	} {
		switchVault(t, plugin, c2.line)
		res := apitest.Must[api.BackupTest](c, "POST", "/api/v1/backup/locations/"+apitest.VaultID+"/test", nil, http.StatusOK)
		if res.OK || apitest.Text(res.Step) != c2.step || !strings.Contains(apitest.Text(res.Message), c2.message) {
			t.Errorf("Test with %s switched = %+v (step %q, message %q), want step %s: %s", c2.line, res, apitest.Text(res.Step), apitest.Text(res.Message), c2.step, c2.message)
		}
	}
	c.Want("POST", "/api/v1/backup/locations/vault.nowhere/test", nil, http.StatusNotFound)
}

// A plugin whose manifest declares a destination it registers no handlers for fails at Serve, saying so; its
// destination is then not running, and its part of a run fails with that while the local folder takes the file.
func TestADestinationWhosePluginDoesNotRunIsNotRunningAndFailsItsPart(t *testing.T) {
	t.Parallel()
	local := withBackupDir(t)
	plugin, stored := withVault(t)
	if err := os.WriteFile(filepath.Join(plugin, "misbehave"), []byte("unregistered-destination"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, c := start(t)
	apitest.WaitIdle(t, c, "backup")
	apitest.MustSetPassphrase(t, c)
	enable(t, c, "vault")
	p := waitForPlugin(t, c, "vault", 5*time.Second, func(p api.Plugin) bool { return p.Status == "failed" })
	const said = "the manifest names backup-destinations/folder/delete, backup-destinations/folder/get, " +
		"backup-destinations/folder/list and backup-destinations/folder/put, which the plugin does not register"
	if p.Error == nil || !strings.Contains(*p.Error, said) {
		t.Errorf("vault, which registers no destination = %+v (error %q), want failed: %s", p, apitest.Text(p.Error), said)
	}
	c.Want("PUT", "/api/v1/plugins/vault/settings",
		api.PluginSettingsUpdate{Settings: map[string]string{"backupDir": stored}}, http.StatusOK)
	d := apitest.Location(t, apitest.SaveBackupSettings(t, c, apitest.VaultOn(true, 7)), apitest.VaultID)
	if d.State != "not_running" || d.StateReason == nil || !d.On {
		t.Errorf("the destination of a plugin that does not run = %+v (reason %q), want not_running and on", d, apitest.Text(d.StateReason))
	}

	apitest.NextSecond()
	before := apitest.NamesIn(t, local, apitest.SealedName)
	run := apitest.RunBackup(t, c)
	if run.State == "succeeded" || !strings.Contains(apitest.Text(run.Error), "not stored in Probe folder: ") ||
		!strings.Contains(apitest.Text(run.Error), "not running") {
		t.Errorf("the backup run = %+v (error %q), want it failed as Probe folder is not running", run, apitest.Text(run.Error))
	}
	if got := apitest.NamesIn(t, local, apitest.SealedName); len(got) != len(before)+1 {
		t.Errorf("the local folder holds %v, want one more than %v", got, before)
	}
}
