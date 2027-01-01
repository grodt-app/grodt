package acceptance

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// namedItems is a list route's items as names reads them.
type namedItems struct {
	Items []struct {
		Name string `json:"name"`
	} `json:"items"`
	NextCursor *string `json:"nextCursor"`
}

// names lists the names of path's items, in order, and checks that the list is whole: nextCursor is null.
func names(t *testing.T, c *client, path string) []string {
	t.Helper()
	list := apitest.Must[namedItems](c, "GET", path, nil, http.StatusOK)
	if list.Items == nil || list.NextCursor != nil {
		t.Fatalf("GET %s = %+v, want items and no cursor", path, list)
	}
	var got []string
	for _, item := range list.Items {
		got = append(got, item.Name)
	}
	return got
}

// waitForPlugin waits up to within until c's user sees the plugin id as ok says, and returns it. A plugin not listed is
// the zero api.Plugin.
func waitForPlugin(t *testing.T, c *client, id string, within time.Duration, ok func(api.Plugin) bool) api.Plugin {
	t.Helper()
	var p api.Plugin
	apitest.Eventually(t, within, "the plugin "+id+" to be as the test expects", func() (bool, string) {
		p = api.Plugin{}
		for _, item := range listPlugins(t, c) {
			if item.ID == id {
				p = item
			}
		}
		return ok(p), fmt.Sprintf("%+v (error %v)", p, p.Error)
	})
	return p
}

// route posts body to a route of the plugin id as c's user, and reads its answer as T: it fails the test unless the
// route answers 200.
func route[T any](t testing.TB, c *client, plugin, name string, body any) T {
	t.Helper()
	status, out, e := apitest.Call[T](c, "POST", "/api/v1/plugins/"+plugin+"/routes/"+name, body)
	if status != http.StatusOK {
		t.Fatalf("POST /plugins/%s/routes/%s %v = %d %+v, want 200", plugin, name, body, status, e)
	}
	return out
}

// wantPluginError checks that method path with body answers status with code naming pluginID, and, when one is given,
// the exact message.
func wantPluginError(t *testing.T, c *client, method, path string, body any, status int, code, pluginID string, message ...string) {
	t.Helper()
	var e apitest.ErrorBody
	got := c.Do(method, path, body, &e)
	ok := got == status && e.Error.Code == code && e.Error.PluginID != nil && *e.Error.PluginID == pluginID
	if len(message) > 0 && e.Error.Message != message[0] {
		ok = false
	}
	if !ok {
		want := fmt.Sprintf("%d %s naming %s", status, code, pluginID)
		if len(message) > 0 {
			want += " with message " + strconv.Quote(message[0])
		}
		t.Errorf("%s %s %v = %d %+v, want %s", method, path, body, got, e, want)
	}
}

// probeJob runs the probe's job (such as "probe.refresh", of the plugin in folder) as c's user, whose next call does
// verb with body, and reads the run's summary as T, failing unless the run succeeded. A body that is a string is the
// verb's own text, such as a date; any other body is sent as JSON.
func probeJob[T any](t *testing.T, c *client, folder, job, verb string, body any) T {
	t.Helper()
	arg := ""
	if text, ok := body.(string); ok {
		arg = text
	} else {
		b, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		arg = string(b)
	}
	_, key, _ := strings.Cut(job, ".")
	scriptJob(t, folder, key, strings.TrimSpace(verb+" "+arg))
	run := startRun(t, c, job)
	if run = apitest.WaitForRun(t, c, job, run.ID, "finished", apitest.Finished); run.State != "succeeded" {
		t.Fatalf("the %s run doing %s = %+v (error %q), want succeeded", job, arg, run, apitest.Text(run.Error))
	}
	var out T
	if err := json.Unmarshal([]byte(apitest.Text(run.Summary)), &out); err != nil {
		t.Fatalf("the %s run's summary %q: %v", job, apitest.Text(run.Summary), err)
	}
	return out
}

// startRun presses "Run now" on the job and returns its run: a new one, or the one already active, which it makes due
// at once.
func startRun(t *testing.T, c *client, job string) api.JobRun {
	t.Helper()
	var run api.JobRun
	if status := c.Do("POST", "/api/v1/jobs/"+job+"/run", nil, &run); status != http.StatusCreated && status != http.StatusOK {
		t.Fatalf("POST /api/v1/jobs/%s/run = %d, want 200 or 201", job, status)
	}
	return run
}

// refusedCall makes the next call of the probe's job do verb, such as "call held", and fails the test unless that run
// fails with an error that holds want. It starts from a job with no active run and finishes the run afterwards (a
// refused call leaves it queued for a retry a minute or more ahead), so calls in a row on one job don't wait out a
// backoff.
func refusedCall(t *testing.T, c *client, folder, job, verb, want string) {
	t.Helper()
	apitest.Eventually(t, 15*time.Second, "the "+job+" job to have no active run", func() (bool, string) {
		active := apitest.ListJobs(t, c)[job].Active
		return active == nil, fmt.Sprintf("%+v", active)
	})
	_, key, _ := strings.Cut(job, ".")
	scriptJob(t, folder, key, verb)
	run := startRun(t, c, job)
	if run.Attempt != 0 {
		t.Fatalf("the %s run doing %s began at attempt %d, want a new run", job, verb, run.Attempt)
	}
	run = apitest.WaitForRun(t, c, job, run.ID, "its first call to fail", func(r api.JobRun) bool {
		return r.Attempt >= 1 && r.State != "running"
	})
	if !strings.Contains(apitest.Text(run.Error), want) {
		t.Errorf("the %s run doing %s = %+v (error %s), want an error with %q", job, verb, run, apitest.Text(run.Error), want)
	}
	scriptJob(t, folder, key, "done")
	if again := startRun(t, c, job); again.ID != run.ID {
		t.Fatalf("the %s job's run after doing %s = %s, want the queued run %s", job, verb, again.ID, run.ID)
	}
	apitest.WaitForRun(t, c, job, run.ID, "to finish", func(r api.JobRun) bool {
		return r.State == "succeeded"
	})
}
