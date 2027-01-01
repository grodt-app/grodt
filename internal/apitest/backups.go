package apitest

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
)

// BackupName is the name of a backup the job makes, automatic or manual, that is not encrypted.
var BackupName = regexp.MustCompile(`^grodt-backup-\d{8}T\d{6}Z(-manual)?\.db\.gz$`)

// SealedName is the name of a backup the job makes, automatic or manual, sealed with age.
var SealedName = regexp.MustCompile(`^grodt-backup-\d{8}T\d{6}Z(-manual)?\.db\.gz\.age$`)

// VaultID is the probe's backup destination's id on the API: <plugin>.<destination>.
const VaultID = "vault.folder"

// BackupsScreen answers GET /screens/backups as c's user.
func BackupsScreen(t testing.TB, c *Client) api.BackupsScreen {
	t.Helper()
	return Must[api.BackupsScreen](c, "GET", "/api/v1/screens/backups", nil, http.StatusOK)
}

// SaveBackupSettings saves the backup settings as c's user, and returns the screen it answers.
func SaveBackupSettings(t testing.TB, c *Client, s api.BackupSettingsUpdate) api.BackupsScreen {
	t.Helper()
	return Must[api.BackupsScreen](c, "PUT", "/api/v1/backup/settings", s, http.StatusOK)
}

// Local is the local folder's row of the screen s.
func Local(t testing.TB, s api.BackupsScreen) api.BackupLocation {
	t.Helper()
	if len(s.Locations) == 0 || s.Locations[0].ID != "local" {
		t.Fatalf("the screen's locations = %+v, want the local folder first", s.Locations)
	}
	return s.Locations[0]
}

// RunBackup presses "Run now" on the Backups screen as c's user, and returns the run once it finished.
func RunBackup(t testing.TB, c *Client) api.JobRun {
	t.Helper()
	status, run, e := Call[api.JobRun](c, "POST", "/api/v1/backup/run", nil)
	if status != http.StatusCreated && status != http.StatusOK {
		t.Fatalf("POST /api/v1/backup/run = %d %+v, want 201 or 200", status, e)
	}
	return WaitForRun(t, c, "backup", run.ID, "finished or failed a call", func(r api.JobRun) bool {
		return Finished(r) || r.Attempt > run.Attempt
	})
}

// NextSecond waits until the next second starts: a backup's name says the second it was made in, so a backup made in
// the same second as another replaces it.
func NextSecond() { time.Sleep(time.Until(time.Now().Truncate(time.Second).Add(time.Second))) }

// NamesIn lists the files in dir whose names match pattern, oldest first.
func NamesIn(t testing.TB, dir string, pattern *regexp.Regexp) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if pattern.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	return names
}

// MustBackUpSealed runs a backup that must succeed into the local folder dir, sealed with age, in a second of its own,
// and returns the path of the file it added.
func MustBackUpSealed(t testing.TB, c *Client, dir string) string {
	t.Helper()
	NextSecond()
	before := NamesIn(t, dir, SealedName)
	if run := RunBackup(t, c); run.State != "succeeded" || !strings.HasPrefix(Text(run.Summary), "Stored in ") {
		t.Fatalf("the backup run = %+v (summary %q, error %q), want it stored", run, Text(run.Summary), Text(run.Error))
	}
	for _, name := range NamesIn(t, dir, SealedName) {
		if !slices.Contains(before, name) {
			return filepath.Join(dir, name)
		}
	}
	t.Fatalf("the backup run added no sealed file to %s: plain %v, sealed %v", dir, NamesIn(t, dir, BackupName), NamesIn(t, dir, SealedName))
	return ""
}

// MustSetPassphrase generates and confirms a passphrase as c's user, with Password, waits for the backup the
// confirm starts, fails unless the screen says backups are sealed, and returns the passphrase.
func MustSetPassphrase(t testing.TB, c *Client) string {
	t.Helper()
	NextSecond() // the backup the confirm starts gets a second of its own
	g := Must[api.BackupPassphraseGenerated](c, "POST", "/api/v1/backup/passphrase",
		api.BackupPassphraseGenerate{Password: Password}, http.StatusOK)
	confirmed := Must[api.BackupPassphraseConfirmed](c, "POST", "/api/v1/backup/passphrase/confirm",
		api.BackupPassphraseConfirm{ID: g.ID.String()}, http.StatusOK)
	raw, _ := json.Marshal(confirmed)
	WaitIdle(t, c, "backup")
	if !confirmed.Screen.Settings.PassphraseSet {
		t.Errorf("after confirming the passphrase passphraseSet = false, want true")
	}
	if strings.Contains(string(raw), g.Passphrase) {
		t.Errorf("POST /api/v1/backup/passphrase/confirm answered the passphrase: %s", raw)
	}
	return g.Passphrase
}

// Location returns the location with that id on the Backups screen s, and fails the test when it is not there.
func Location(t testing.TB, s api.BackupsScreen, id string) api.BackupLocation {
	t.Helper()
	i := slices.IndexFunc(s.Locations, func(d api.BackupLocation) bool { return d.ID == id })
	if i < 0 {
		t.Fatalf("the Backups screen's locations = %+v, want %s", s.Locations, id)
	}
	return s.Locations[i]
}

// VaultOn turns the probe's location on, or off, keeping keep, with the schedule as a fresh install has it.
func VaultOn(on bool, keep int) api.BackupSettingsUpdate {
	return api.BackupSettingsUpdate{Enabled: true, Frequency: "daily", Time: "03:30", TimeZone: "UTC",
		Locations: map[string]api.BackupDestinationUpdate{VaultID: {On: on, Keep: keep}}}
}

// Text is the string s holds, or "<nil>".
func Text(s *string) string {
	if s == nil {
		return "<nil>"
	}
	return *s
}
