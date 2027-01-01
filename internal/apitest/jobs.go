package apitest

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
)

// WithTestJobs gives the servers the test starts the test jobs (GRODT_TEST_JOBS; see internal/server/jobs.go), whose
// files are in the folder it returns, and a scheduler that enqueues and polls every second. An in-process test applies
// the returned function to its server's Config; a test of a running binary passes setEnv, which gives it the folder,
// and applies nothing.
func WithTestJobs(t testing.TB, setEnv func(key, value string)) (string, func(*Config)) {
	t.Helper()
	dir := t.TempDir()
	if setEnv != nil {
		setEnv("GRODT_TEST_JOBS", dir)
	}
	return dir, func(c *Config) { c.TestJobs = dir }
}

// Script makes the next calls of the test job do what line says, such as "error provider down".
func Script(t testing.TB, dir, job, line string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, job), []byte(line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// ListJobs returns the jobs c sees, by id.
func ListJobs(t testing.TB, c *Client) map[string]api.Job {
	t.Helper()
	list := Must[api.List[api.Job]](c, "GET", "/api/v1/jobs", nil, http.StatusOK)
	all := map[string]api.Job{}
	for _, j := range list.Items {
		all[j.ID] = j
	}
	return all
}

// Runs returns c's runs of the job, newest first.
func Runs(t testing.TB, c *Client, job string) []api.JobRun {
	t.Helper()
	return Must[api.List[api.JobRun]](c, "GET", "/api/v1/jobs/"+job+"/runs", nil, http.StatusOK).Items
}

// RunNow presses "Run now" on the job and returns the run, failing unless the answer is want.
func RunNow(t testing.TB, c *Client, job string, want int) api.JobRun {
	t.Helper()
	return Must[api.JobRun](c, "POST", "/api/v1/jobs/"+job+"/run", nil, want)
}

// WaitForRun waits until c's run id of the job is as ok wants it, and returns it.
func WaitForRun(t testing.TB, c *Client, job string, id uuid.UUID, why string, ok func(api.JobRun) bool) api.JobRun {
	t.Helper()
	var last api.JobRun
	Eventually(t, 15*time.Second, fmt.Sprintf("the %s run %s to %s", job, id, why), func() (bool, string) {
		for _, r := range Runs(t, c, job) {
			if r.ID == id {
				if last = r; ok(r) {
					return true, ""
				}
			}
		}
		return false, fmt.Sprintf("%+v", last)
	})
	return last
}

// WaitIdle waits until c's job has run at least once and has no active run.
func WaitIdle(t testing.TB, c *Client, job string) {
	t.Helper()
	var j api.Job
	Eventually(t, 15*time.Second, "the "+job+" job to have run and have no active run", func() (bool, string) {
		j = ListJobs(t, c)[job]
		return j.Last != nil && j.Active == nil, fmt.Sprintf("%+v", j)
	})
}

// Finished says whether the run r is over: succeeded or failed.
func Finished(r api.JobRun) bool { return r.State == "succeeded" || r.State == "failed" }

// FailedJobs returns GET /health's count of failed jobs.
func FailedJobs(t testing.TB, c *Client) int {
	t.Helper()
	return Must[api.Health](c, "GET", "/api/v1/health", nil, http.StatusOK).FailedJobs
}
