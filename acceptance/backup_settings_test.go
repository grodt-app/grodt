package acceptance

import (
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// The backup settings and the Backups screen: a user sets when the backup job runs, and how many
// backups each destination keeps, and sees each destination's state, its newest files and the latest runs.

// Saved weekly on a weekday at a time in a time zone, the schedule is the backup job's, which GET /jobs shows with its
// next slot, and which a restart keeps. Off, the job has no schedule and no next run, and Run now still backs up.
func TestTheBackupSettingsScheduleTheBackupJob(t *testing.T) {
	t.Parallel()
	folder := withBackupDir(t)
	srv, c := start(t)
	apitest.WaitIdle(t, c, "backup")

	s := apitest.SaveBackupSettings(t, c, api.BackupSettingsUpdate{Enabled: true, Frequency: "weekly", Weekday: new(3), Time: "02:15",
		TimeZone: "Europe/Budapest"})
	want := api.BackupSettings{Enabled: true, Frequency: "weekly", Weekday: new(3), Time: "02:15", TimeZone: "Europe/Budapest"}
	if s.Settings.Enabled != want.Enabled || s.Settings.Frequency != want.Frequency || s.Settings.Weekday == nil ||
		*s.Settings.Weekday != 3 || s.Settings.Time != want.Time || s.Settings.TimeZone != want.TimeZone {
		t.Errorf("the saved settings = %+v, want %+v", s.Settings, want)
	}
	if !strings.HasPrefix(s.Schedule, "Every Wednesday at 02:15, Europe/Budapest. Next backup ") {
		t.Errorf("the schedule = %q, want every Wednesday at 02:15 with the next backup", s.Schedule)
	}
	checkWeekly := func(j api.Job) {
		t.Helper()
		if apitest.Text(j.Schedule) != "15 2 * * 3" || j.TimeZone != "Europe/Budapest" || j.NextRunAt == nil {
			t.Fatalf("the backup job = %+v, want weekly on Wednesday at 02:15 in Europe/Budapest, with its next run", j)
		}
		budapest, _ := time.LoadLocation("Europe/Budapest")
		next := j.NextRunAt.In(budapest)
		if next.Weekday() != time.Wednesday || next.Hour() != 2 || next.Minute() != 15 || !next.After(time.Now()) ||
			next.After(time.Now().AddDate(0, 0, 7)) {
			t.Errorf("the backup job's next run = %v, want the next Wednesday at 02:15 in Budapest", next)
		}
	}
	checkWeekly(apitest.ListJobs(t, c)["backup"])

	// Every start declares the core's jobs again, but leaves the schedule the settings set.
	srv.stop()
	srv = startServer(t, srv.DataDir)
	c = newClientAs(t, srv, "Adam", apitest.Password)
	checkWeekly(apitest.ListJobs(t, c)["backup"])

	s = apitest.SaveBackupSettings(t, c, api.BackupSettingsUpdate{Enabled: false, Frequency: "daily", Time: "03:30", TimeZone: "UTC"})
	if s.Settings.Enabled || s.Schedule != "Off: backups run only when started with Run now." {
		t.Errorf("off, the settings = %+v and the schedule %q, want off", s.Settings, s.Schedule)
	}
	if j := apitest.ListJobs(t, c)["backup"]; j.Schedule != nil || j.NextRunAt != nil {
		t.Errorf("off, the backup job = %+v, want no schedule and no next run", j)
	}
	mustBackUp(t, c, folder)
}

// The screen says a local folder that is missing or not writable before any run fails, and so does its Test, at the
// step put; a run into the missing folder fails every call, and /health counts it until one succeeds; a writable one is
// ready, its Test passes and leaves nothing behind, and a backup shows in the runs and the files.
func TestTheBackupsScreenShowsTheFoldersStateTestAndRuns(t *testing.T) {
	t.Parallel()
	folder := filepath.Join(backupFolder(t), "backups")
	setEnv(t, "BACKUP_DIR", folder)
	_, c := start(t)

	if l := apitest.Local(t, apitest.BackupsScreen(t, c)); l.State != "not_writable" || l.FilesError == nil {
		t.Errorf("a missing folder = %+v, want not writable, with why its files are not listed", l)
	}
	if res := apitest.Must[api.BackupTest](c, "POST", "/api/v1/backup/locations/local/test", nil, http.StatusOK); res.OK || apitest.Text(res.Step) != "put" || !strings.Contains(apitest.Text(res.Message), "does not exist") {
		t.Errorf("Test of a missing folder = %+v (%s: %s), want it failed at put, saying why", res, apitest.Text(res.Step), apitest.Text(res.Message))
	}
	failBackup(t, c, "not stored in Local folder: the folder "+folder+" does not exist")
	if n := apitest.FailedJobs(t, c); n != 1 {
		t.Errorf("/health counts %d failed jobs, want the backup", n)
	}
	if err := os.Mkdir(folder, 0o555); err != nil {
		t.Fatal(err)
	}
	if err := os.Chmod(folder, 0o555); err != nil {
		t.Fatal(err)
	}
	if l := apitest.Local(t, apitest.BackupsScreen(t, c)); l.State != "not_writable" {
		t.Errorf("a read-only folder = %+v, want not writable", l)
	}
	if res := apitest.Must[api.BackupTest](c, "POST", "/api/v1/backup/locations/local/test", nil, http.StatusOK); res.OK || apitest.Text(res.Step) != "put" || !strings.Contains(apitest.Text(res.Message), "is not writable: permission denied") {
		t.Errorf("Test of a read-only folder = %+v (%s: %s), want it failed at put, saying why", res, apitest.Text(res.Step), apitest.Text(res.Message))
	}
	c.WantError(t, "POST", "/api/v1/backup/locations/nowhere/test", nil, http.StatusNotFound, "not_found", "")

	if err := os.Chmod(folder, 0o777); err != nil {
		t.Fatal(err)
	}
	if res := apitest.Must[api.BackupTest](c, "POST", "/api/v1/backup/locations/local/test", nil, http.StatusOK); !res.OK || res.Step != nil {
		t.Errorf("Test of a writable folder = %+v (%s: %s), want ok", res, apitest.Text(res.Step), apitest.Text(res.Message))
	}
	if entries, _ := os.ReadDir(folder); len(entries) != 0 {
		t.Errorf("after a Test the folder holds %v, want nothing", entries)
	}
	// The fresh install's first backup failed while the folder was missing, and waits for its retry: Run now calls it now.
	file := filepath.Base(mustBackUp(t, c, folder))
	if n := apitest.FailedJobs(t, c); n != 0 {
		t.Errorf("/health counts %d failed jobs once a backup succeeded, want none", n)
	}
	s := apitest.BackupsScreen(t, c)
	l := apitest.Local(t, s)
	if l.State != "ready" || l.FilesError != nil {
		t.Errorf("after a backup the local folder = %+v, want ready, its files listed", l)
	}
	if s.Last == nil || s.Last.Time == "" || s.Last.Stored != 1 || len(s.Last.Failed) != 0 {
		t.Errorf("after a backup the last backup = %+v, want it stored in the local folder", s.Last)
	}
	if len(s.Backups) == 0 || s.Backups[0].Name != file || s.Backups[0].Size == "" || s.Backups[0].Time == "" ||
		!slices.Contains(s.Backups[0].Locations, "local") {
		t.Errorf("after a backup the backups = %+v, want %s first, held by the local folder", s.Backups, file)
	}
	if s.Busy {
		t.Errorf("with no run due the screen is busy")
	}
}
