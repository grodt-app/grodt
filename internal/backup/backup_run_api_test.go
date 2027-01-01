package backup_test

import (
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// Back up now refuses a location that is not on: only the ones that are on can be chosen.
func TestBackUpNowRefusesADestinationThatIsNotOn(t *testing.T) {
	t.Parallel()
	_, c, _ := start(t)
	c.WantInvalid(t, "POST", "/api/v1/backup/run", api.BackupRunStart{Locations: []string{"nope"}},
		"locations", "Choose locations that are on.")
}

// Back up now without a body starts a run of the backup job, as before.
func TestBackUpNowWithNoBodyStartsARun(t *testing.T) {
	t.Parallel()
	_, c, _ := start(t)
	status, run, e := apitest.Call[api.JobRun](c, "POST", "/api/v1/backup/run", nil)
	if status != http.StatusCreated {
		t.Fatalf("POST /api/v1/backup/run = %d %+v, want 201 with a new run", status, e)
	}
	if runs := apitest.Runs(t, c, "backup"); len(runs) == 0 || runs[0].ID != run.ID {
		t.Errorf("the backup job's runs = %+v, want the new run first", runs)
	}
}

// Back up now with the local folder named stores a manual backup there.
func TestBackUpNowStoresAManualBackupInTheChosenDestination(t *testing.T) {
	t.Parallel()
	_, c, dir := start(t)
	apitest.NextSecond() // the new backup gets a second of its own
	before := backupFiles(t, dir)
	status, run, e := apitest.Call[api.JobRun](c, "POST", "/api/v1/backup/run",
		api.BackupRunStart{Locations: []string{"local"}})
	if status != http.StatusCreated {
		t.Fatalf("POST /api/v1/backup/run = %d %+v, want 201 with a new run", status, e)
	}
	done := apitest.WaitForRun(t, c, "backup", run.ID, "finished or failed a call", func(r api.JobRun) bool {
		return apitest.Finished(r) || r.Attempt > run.Attempt
	})
	if done.State != "succeeded" {
		t.Fatalf("the backup run = %+v (error %q), want it stored", done, apitest.Text(done.Error))
	}
	for _, name := range backupFiles(t, dir) {
		if !slices.Contains(before, name) {
			if !strings.Contains(name, "-manual.db.gz") {
				t.Errorf("the run stored %s, want a manual backup", name)
			}
			return
		}
	}
	t.Fatalf("the run added no file to %s: %v", dir, backupFiles(t, dir))
}
