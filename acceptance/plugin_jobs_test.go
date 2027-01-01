package acceptance

import (
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// Plugin jobs: jobs the probe's manifest declares, whose calls the files
// job-<key> in its folder script (see testdata/probe/main.go).

// probeWithJobs installs the probe in a new plugin folder, for the servers the test starts, with the jobs as its
// manifest declares them, and returns its folder.
func probeWithJobs(t *testing.T, jobs map[string]any) string {
	t.Helper()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	folder := installProbe(t, dir, "probe")
	editManifest(t, folder, func(m map[string]any) { m["jobs"] = jobs })
	return folder
}

// scriptJob makes the next calls of the probe's job key do what line says, such as "continue 3", by a rename, so a
// call never reads it half written.
func scriptJob(t *testing.T, folder, key, line string) {
	t.Helper()
	name := filepath.Join(folder, "job-"+key)
	if err := os.WriteFile(name+".tmp", []byte(line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Rename(name+".tmp", name); err != nil {
		t.Fatal(err)
	}
}

// startWithProbe starts a server with the test scheduler and sets it up, with Adam as the first user.
func startWithProbe(t *testing.T) (*server, *client) {
	t.Helper()
	apitest.WithTestJobs(t, envSetter(t))
	srv, c := start(t)
	return srv, c
}

// A plugin job is called in pieces with its cursor, waits when not ready (at least 10 s, even for a time already past)
// and is called again by itself, and fails a call that outlasts the timeout its manifest sets.
func TestAPluginJobContinuesWaitsAndTimesOut(t *testing.T) {
	t.Parallel()
	folder := probeWithJobs(t, map[string]any{"work": map[string]any{"scope": "system", "timeout": "2s"}})
	_, c := startWithProbe(t)
	if _, ok := apitest.ListJobs(t, c)["probe.work"]; ok {
		t.Error("the job of a plugin nobody enabled is listed")
	}
	enable(t, c, "probe")
	j := apitest.ListJobs(t, c)["probe.work"]
	if apitest.Text(j.PluginID) != "probe" || j.Scope != "system" || j.Schedule != nil || j.TimeZone != "UTC" {
		t.Fatalf("the plugin's job = %+v", j)
	}

	scriptJob(t, folder, "work", "continue 3")
	run := apitest.WaitForRun(t, c, "probe.work", apitest.RunNow(t, c, "probe.work", http.StatusCreated).ID, "finished", apitest.Finished)
	if run.State != "succeeded" || apitest.Text(run.Summary) != "3 pieces" || run.Calls != 3 || run.Attempt != 0 {
		t.Errorf("a run that continued twice = %+v, want 3 calls with the cursor kept between them", run)
	}

	scriptJob(t, folder, "work", "notready -60 nothing published yet")
	started := time.Now()
	run = apitest.RunNow(t, c, "probe.work", http.StatusCreated)
	run = apitest.WaitForRun(t, c, "probe.work", run.ID, "waited", func(r api.JobRun) bool { return r.State == "waiting" })
	if apitest.Text(run.Reason) != "nothing published yet" || run.Error != nil || run.RunAt.Before(started.Add(9*time.Second)) ||
		run.RunAt.After(time.Now().Add(11*time.Second)) {
		t.Errorf("a waiting run = %+v, want the reason and a 10 s wait for a time a minute ago", run)
	}
	scriptJob(t, folder, "work", "done published")
	run = apitest.WaitForRun(t, c, "probe.work", run.ID, "was called again once ready", apitest.Finished)
	if run.State != "succeeded" || apitest.Text(run.Summary) != "published" || run.Calls != 2 || run.Attempt != 0 {
		t.Errorf("the waiting run, called again by itself = %+v", run)
	}

	scriptJob(t, folder, "work", "hang")
	run = apitest.WaitForRun(t, c, "probe.work", apitest.RunNow(t, c, "probe.work", http.StatusCreated).ID, "timed out", func(r api.JobRun) bool { return r.Attempt == 1 })
	if run.State != "queued" || apitest.Text(run.Error) != "it did not answer within 2s" {
		t.Errorf("a call that outlasted its 2 s = %+v", run)
	}
}

// A crash in the middle of a run is one failed call, however often the run is due while the plugin restarts; the
// retry goes on from the cursor the run had.
func TestAPluginJobThatCrashesMidRunGoesOnFromItsCursor(t *testing.T) {
	t.Parallel()
	folder := probeWithJobs(t, map[string]any{"work": map[string]any{"scope": "system"}})
	_, c := startWithProbe(t)
	enable(t, c, "probe")
	scriptJob(t, folder, "work", "crash 2") // two pieces, then the process ends
	run := apitest.RunNow(t, c, "probe.work", http.StatusCreated)
	run = apitest.WaitForRun(t, c, "probe.work", run.ID, "failed once", func(r api.JobRun) bool { return r.Attempt == 1 })
	if run.State != "queued" || run.Calls != 3 || run.Error == nil || run.RunAt.Before(time.Now().Add(50*time.Second)) {
		t.Errorf("after the crash: %+v, want queued for its retry in a minute, with the error", run)
	}
	scriptJob(t, folder, "work", "continue 4")
	if again := apitest.RunNow(t, c, "probe.work", http.StatusOK); again.ID != run.ID {
		t.Fatalf("Run now after the crash = %+v, want the run retried", again)
	}
	// Run now again and again while the plugin restarts: a claim or call that finds it gone is not a failed attempt.
	apitest.Eventually(t, 2*time.Second, "the retried run to finish so that Run now starts a new one", func() (bool, string) {
		status := c.Do("POST", "/api/v1/jobs/probe.work/run", nil, nil)
		return status != http.StatusOK, fmt.Sprintf("Run now answered %d", status)
	})
	run = apitest.WaitForRun(t, c, "probe.work", run.ID, "finished", apitest.Finished)
	if run.State != "succeeded" || apitest.Text(run.Summary) != "4 pieces" || run.Calls != 5 || run.Attempt != 1 || run.Error != nil {
		t.Errorf("the retried run = %+v, want it done after pieces 3 and 4, from the cursor kept", run)
	}
}

// A call queues a run of another of its plugin's jobs with arguments, or gets the active one; a job it does not have
// fails the call.
func TestAPluginJobEnqueuesItsOwnJobWithArguments(t *testing.T) {
	t.Parallel()
	folder := probeWithJobs(t, map[string]any{"first": map[string]any{"scope": "system"}, "second": map[string]any{"scope": "system"}})
	_, c := startWithProbe(t)
	enable(t, c, "probe")
	scriptJob(t, folder, "first", `enqueue second {"instrument":"x"}`)
	scriptJob(t, folder, "second", "args")
	first := apitest.WaitForRun(t, c, "probe.first", apitest.RunNow(t, c, "probe.first", http.StatusCreated).ID, "finished", apitest.Finished)
	id, created, _ := strings.Cut(apitest.Text(first.Summary), " ")
	if first.State != "succeeded" || created != "true" {
		t.Fatalf("the enqueueing run = %+v, want a new run", first)
	}
	var second api.JobRun
	for _, r := range apitest.Runs(t, c, "probe.second") {
		if r.ID.String() == id {
			second = apitest.WaitForRun(t, c, "probe.second", r.ID, "finished", apitest.Finished)
		}
	}
	if second.State != "succeeded" || apitest.Text(second.Summary) != `args {"instrument":"x"}` || second.Slot != nil {
		t.Errorf("the enqueued run %s = %+v, want it called with the arguments", id, second)
	}

	// While the job has an active run, enqueue answers it.
	scriptJob(t, folder, "second", "notready 60 later")
	first = apitest.WaitForRun(t, c, "probe.first", apitest.RunNow(t, c, "probe.first", http.StatusCreated).ID, "finished", apitest.Finished)
	id, _, _ = strings.Cut(apitest.Text(first.Summary), " ")
	waiting := apitest.Runs(t, c, "probe.second")[0]
	apitest.WaitForRun(t, c, "probe.second", waiting.ID, "waited", func(r api.JobRun) bool { return r.State == "waiting" })
	first = apitest.WaitForRun(t, c, "probe.first", apitest.RunNow(t, c, "probe.first", http.StatusCreated).ID, "finished", apitest.Finished)
	if apitest.Text(first.Summary) != id+" false" || waiting.ID.String() != id {
		t.Errorf("enqueueing while %s waits answered %q", id, apitest.Text(first.Summary))
	}

	scriptJob(t, folder, "first", "enqueue nope {}")
	first = apitest.WaitForRun(t, c, "probe.first", apitest.RunNow(t, c, "probe.first", http.StatusCreated).ID, "failed", func(r api.JobRun) bool { return r.Attempt == 1 })
	if !strings.Contains(apitest.Text(first.Error), `the manifest declares no job "nope"`) {
		t.Errorf("enqueueing a job the plugin does not have = %+v", first)
	}
}

// A scheduled system job of a plugin runs once, and a scheduled owner job once for each owner who enabled the plugin,
// who alone sees it; disabling the plugin drops the owner's runs not being called.
func TestScheduledPluginJobsRunOnceAndOncePerOwnerWhoEnabledThePlugin(t *testing.T) {
	t.Parallel()
	yearly := "0 0 1 1 *" // its latest slot is past, so each runs once at start
	folder := probeWithJobs(t, map[string]any{
		"nightly": map[string]any{"scope": "system", "schedule": yearly},
		"owned":   map[string]any{"scope": "owner", "schedule": yearly, "timeZone": "Europe/Budapest"},
	})
	scriptJob(t, folder, "nightly", "done nightly")
	scriptJob(t, folder, "owned", "owner")
	srv, adam := startWithProbe(t)
	eve, carol := user(t, srv, "Eve"), user(t, srv, "Carol")
	enable(t, adam, "probe")
	enable(t, eve, "probe")

	lastOf := func(c *client, job string) api.JobRun {
		t.Helper()
		var last *api.JobRun
		apitest.Eventually(t, 15*time.Second, "the "+job+" job to have run", func() (bool, string) {
			j := apitest.ListJobs(t, c)[job]
			if j.Last != nil {
				last = j.Last
			}
			return last != nil, fmt.Sprintf("%+v", j)
		})
		return *last
	}
	if r := lastOf(adam, "probe.nightly"); r.State != "succeeded" || apitest.Text(r.Summary) != "nightly" || r.Slot == nil {
		t.Errorf("the system job's run = %+v", r)
	}
	for name, c := range map[string]*client{"Adam": adam, "Eve": eve} {
		if r := lastOf(c, "probe.owned"); r.State != "succeeded" || apitest.Text(r.Summary) != "owner "+userID(t, srv, name) || r.Slot == nil {
			t.Errorf("%s's run of the owner job = %+v", name, r)
		}
	}
	if j := apitest.ListJobs(t, adam)["probe.owned"]; j.TimeZone != "Europe/Budapest" || apitest.Text(j.Schedule) != yearly {
		t.Errorf("the owner job = %+v", j)
	}
	if _, ok := apitest.ListJobs(t, carol)["probe.owned"]; ok {
		t.Errorf("a user who did not enable the plugin sees its owner job")
	}
	if _, ok := apitest.ListJobs(t, carol)["probe.nightly"]; !ok {
		t.Errorf("a user who did not enable the plugin does not see its system job")
	}
	carol.WantError(t, "POST", "/api/v1/jobs/probe.owned/run", nil, http.StatusNotFound, "not_found", "")
	time.Sleep(2 * time.Second) // more ticks enqueue nothing more
	if r := apitest.Runs(t, adam, "probe.nightly"); len(r) != 1 {
		t.Errorf("the system job has %d runs, want 1", len(r))
	}
	for name, c := range map[string]*client{"Adam": adam, "Eve": eve} {
		if r := apitest.Runs(t, c, "probe.owned"); len(r) != 1 {
			t.Errorf("the owner job has %d runs for %s, want one for each of the 2 owners who enabled the plugin", len(r), name)
		}
	}

	scriptJob(t, folder, "owned", "notready 60 later")
	run := apitest.RunNow(t, eve, "probe.owned", http.StatusCreated)
	apitest.WaitForRun(t, eve, "probe.owned", run.ID, "waited", func(r api.JobRun) bool { return r.State == "waiting" })
	eve.Want("POST", "/api/v1/plugins/probe/disable", nil, http.StatusOK)
	eveID := userID(t, srv, "Eve")
	if n := dbtest.JobRunCount(t, openData(t, srv.DataDir), "probe.owned", eveID); n != 1 {
		t.Errorf("Eve has %d runs left, want her finished one kept and not the waiting one", n)
	}
	if _, ok := apitest.ListJobs(t, eve)["probe.owned"]; ok {
		t.Error("the owner job is listed for a user who disabled its plugin")
	}
}

// A plugin that needs setup gets its jobs waiting with that reason, and they run once it is set up.
func TestAPluginJobWaitsWhileThePluginNeedsSetup(t *testing.T) {
	t.Parallel()
	folder := probeWithJobs(t, map[string]any{"work": map[string]any{"scope": "system"}})
	editManifest(t, folder, func(m map[string]any) {
		m["settings"] = map[string]any{"apiKey": map[string]any{"label": "API key", "secret": true, "required": true}}
	})
	_, c := startWithProbe(t)
	if p := enable(t, c, "probe"); p.Status != "needs_setup" {
		t.Fatalf("the probe without its key = %+v", p)
	}
	run := apitest.RunNow(t, c, "probe.work", http.StatusCreated)
	run = apitest.WaitForRun(t, c, "probe.work", run.ID, "waited", func(r api.JobRun) bool { return r.State == "waiting" })
	if !strings.Contains(apitest.Text(run.Reason), "needs setup") || run.Error != nil {
		t.Errorf("the job of a plugin that needs setup = %+v", run)
	}
	putSettings(t, c, map[string]any{"settings": map[string]string{"apiKey": fakeKey}})
	apitest.RunNow(t, c, "probe.work", http.StatusOK)
	if run = apitest.WaitForRun(t, c, "probe.work", run.ID, "finished", apitest.Finished); run.State != "succeeded" {
		t.Errorf("the job once the plugin is set up = %+v", run)
	}
}

// A plugin job's run is claimed only where the plugin runs, and an instance calls one run of a plugin at a time.
func TestAPluginJobRunsOnlyWhereThePluginRunsAndOneAtATime(t *testing.T) {
	t.Parallel()
	folder := probeWithJobs(t, map[string]any{"a": map[string]any{"scope": "system", "timeout": "2s"},
		"b": map[string]any{"scope": "system"}})
	if err := os.WriteFile(filepath.Join(folder, "misbehave"), []byte("garbage"), 0o644); err != nil {
		t.Fatal(err)
	}
	_, c := startWithProbe(t)
	enable(t, c, "probe")
	waitForPlugin(t, c, "probe", 5*time.Second, func(p api.Plugin) bool { return p.Status == "failed" })
	run := apitest.RunNow(t, c, "probe.b", http.StatusCreated)
	time.Sleep(3 * time.Second)
	if got := apitest.Runs(t, c, "probe.b")[0]; got.State != "queued" || got.Calls != 0 {
		t.Fatalf("the run of a plugin that does not run = %+v, want it left queued", got)
	}
	os.Remove(filepath.Join(folder, "misbehave"))
	editManifest(t, folder, func(m map[string]any) { m["version"] = "1.0.1" }) // a new version is started again
	if run = apitest.WaitForRun(t, c, "probe.b", run.ID, "finished", apitest.Finished); run.State != "succeeded" {
		t.Errorf("the queued run once the plugin runs = %+v", run)
	}

	// a hangs until its 2 s timeout; b waits for it though a worker is free.
	scriptJob(t, folder, "a", "hang")
	a := apitest.RunNow(t, c, "probe.a", http.StatusCreated)
	apitest.WaitForRun(t, c, "probe.a", a.ID, "ran", func(r api.JobRun) bool { return r.State == "running" })
	b := apitest.RunNow(t, c, "probe.b", http.StatusCreated)
	time.Sleep(time.Second)
	if got := apitest.WaitForRun(t, c, "probe.b", b.ID, "listed", func(api.JobRun) bool { return true }); got.State != "queued" || got.Calls != 0 {
		t.Errorf("a second run of the plugin while one is called = %+v, want it queued", got)
	}
	b = apitest.WaitForRun(t, c, "probe.b", b.ID, "finished", apitest.Finished)
	a = apitest.WaitForRun(t, c, "probe.a", a.ID, "timed out", func(r api.JobRun) bool { return r.Attempt == 1 })
	if b.State != "succeeded" || b.StartedAt == nil || b.StartedAt.Before(a.StartedAt.Add(2*time.Second)) {
		t.Errorf("b = %+v, want it called after a's call timed out (a: %+v)", b, a)
	}
}

// /health counts a plugin job's failed run only while the plugin is enabled.
func TestAFailedRunOfADisabledPluginIsNotCountedAsFailed(t *testing.T) {
	t.Parallel()
	folder := probeWithJobs(t, map[string]any{"work": map[string]any{"scope": "system"}})
	_, c := startWithProbe(t)
	enable(t, c, "probe")
	scriptJob(t, folder, "work", "error the source is gone")
	run := apitest.RunNow(t, c, "probe.work", http.StatusCreated)
	for i := range 4 {
		apitest.WaitForRun(t, c, "probe.work", run.ID, fmt.Sprint("failed ", i+1, " times"), func(r api.JobRun) bool { return r.Attempt == i+1 })
		apitest.RunNow(t, c, "probe.work", http.StatusOK)
	}
	if run = apitest.WaitForRun(t, c, "probe.work", run.ID, "failed", apitest.Finished); run.State != "failed" {
		t.Fatalf("the run = %+v, want failed", run)
	}
	apitest.Equal(t, "/health's failed jobs", apitest.FailedJobs(t, c), 1)
	c.Want("POST", "/api/v1/plugins/probe/disable", nil, http.StatusOK)
	apitest.Equal(t, "/health's failed jobs after the plugin was disabled", apitest.FailedJobs(t, c), 0)
}
