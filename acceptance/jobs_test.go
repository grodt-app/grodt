package acceptance

import (
	"fmt"
	"net/http"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// A fresh install runs housekeeping once at start, for its latest daily slot, however many times a server starts on it.
func TestHousekeepingRunsOnceForItsLatestSlot(t *testing.T) {
	t.Parallel()
	first, c := start(t)

	j := apitest.ListJobs(t, c)["housekeeping"]
	apitest.Equal(t, "housekeeping scope", j.Scope, "system")
	apitest.Equal(t, "housekeeping schedule", apitest.Text(j.Schedule), "15 3 * * *")
	apitest.Equal(t, "housekeeping time zone", j.TimeZone, "UTC")
	apitest.Equal(t, "housekeeping plugin id", j.PluginID, (*string)(nil))
	now := time.Now().UTC()
	slot := time.Date(now.Year(), now.Month(), now.Day(), 3, 15, 0, 0, time.UTC)
	if slot.After(now) {
		slot = slot.AddDate(0, 0, -1)
	}
	var run api.JobRun
	apitest.Eventually(t, 15*time.Second, "housekeeping to run once at start", func() (bool, string) {
		all := apitest.Runs(t, c, "housekeeping")
		if len(all) == 1 && all[0].State == "succeeded" {
			run = all[0]
		}
		return len(all) == 1 && all[0].State == "succeeded", fmt.Sprintf("%+v", all)
	})
	if run.Slot == nil || !run.Slot.Equal(slot) || run.Attempt != 0 || run.Calls != 1 || run.FinishedAt == nil {
		t.Errorf("the run at start = %+v, want the slot %s, called once", run, slot)
	}
	if next := apitest.ListJobs(t, c)["housekeeping"].NextRunAt; next == nil || !next.Equal(slot.AddDate(0, 0, 1)) {
		t.Errorf("housekeeping's next run is %v, want %s", next, slot.AddDate(0, 0, 1))
	}

	// Restarted: still that one run, from the slot the first start caught up.
	first.stop()
	second := startServer(t, first.DataDir)
	time.Sleep(2 * time.Second)
	c = newClientAs(t, second, "Adam", apitest.Password)
	apitest.Equal(t, "the housekeeping runs after a restart", len(apitest.Runs(t, c, "housekeeping")), 1)
	if got := apitest.ListJobs(t, c)["housekeeping"]; got.Last == nil || got.Last.ID != run.ID {
		t.Errorf("housekeeping's last run = %+v, want %s", got.Last, run.ID)
	}
}

// When a server stops during a call, the next start counts the call as failed at once, and retries it.
func TestAPassedLeaseIsAFailedAttempt(t *testing.T) {
	t.Parallel()
	dir, _ := apitest.WithTestJobs(t, envSetter(t))
	first, c := start(t)
	apitest.Script(t, dir, "test", "hang")
	run := apitest.RunNow(t, c, "test", http.StatusCreated)
	apitest.WaitForRun(t, c, "test", run.ID, "ran", func(r api.JobRun) bool { return r.State == "running" })
	first.kill()
	second := startServer(t, first.DataDir)
	c = newClientAs(t, second, "Adam", apitest.Password)
	var last api.JobRun
	apitest.Eventually(t, 15*time.Second, "the run's call to be counted as failed", func() (bool, string) {
		last = apitest.Runs(t, c, "test")[0]
		return last.Attempt != 0, fmt.Sprintf("%+v", last)
	})
	if last.ID != run.ID || last.State != "queued" || last.Attempt != 1 || apitest.Text(last.Error) != "The server calling it stopped before it answered." {
		t.Errorf("after the server stopped: %+v", last)
	}
}
