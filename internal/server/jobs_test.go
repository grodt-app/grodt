package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/jobs"
)

// newJobsServer returns a server whose scheduler has a system and an owner job on the seeded database, so that its job
// handlers can be called without HTTP.
func newJobsServer(t *testing.T) *Server {
	t.Helper()
	d := dbtest.Seed(t)
	done := func(context.Context, jobs.Call) (jobs.Result, error) { return jobs.Done("done"), nil }
	s := &Server{db: d, jobs: jobs.New(d, uuid.NewV7(), []jobs.Job{
		{ID: "system", Key: "system", Scope: jobs.System, Run: done},
		{ID: "mine", Key: "mine", Scope: jobs.Owner, Run: done},
	})}
	if err := s.jobs.Declare(context.Background()); err != nil {
		t.Fatalf("declaring the jobs: %v", err)
	}
	return s
}

// jobRequest is a request of the handler for the job id as u, with an empty body.
func jobRequest(id string, u user) (*httptest.ResponseRecorder, *http.Request) {
	r := httptest.NewRequest(http.MethodPost, "/api/v1/jobs/"+id+"/run", nil)
	r.SetPathValue("id", id)
	r = r.WithContext(context.WithValue(r.Context(), userKey{}, u))
	return httptest.NewRecorder(), r
}

// TestPostJobRunAnswersCreatedThenOK says that running a system job as a user answers 201 with a new run, then 200
// with that run while it is active, and that a user's own owner job answers 201.
func TestPostJobRunAnswersCreatedThenOK(t *testing.T) {
	t.Parallel()
	s := newJobsServer(t)
	adam := user{ID: dbtest.Adam}
	w, r := jobRequest("system", adam)
	if err := s.postJobRun(w, r); err != nil {
		t.Fatalf("the first run now: %v", err)
	}
	if w.Code != http.StatusCreated {
		t.Fatalf("the first run now answered %d, want 201", w.Code)
	}
	var first api.JobRun
	if err := json.Unmarshal(w.Body.Bytes(), &first); err != nil {
		t.Fatal(err)
	}
	w, r = jobRequest("system", adam)
	if err := s.postJobRun(w, r); err != nil {
		t.Fatalf("the second run now: %v", err)
	}
	if w.Code != http.StatusOK {
		t.Fatalf("the second run now answered %d, want 200", w.Code)
	}
	var again api.JobRun
	if err := json.Unmarshal(w.Body.Bytes(), &again); err != nil {
		t.Fatal(err)
	}
	if again.ID != first.ID {
		t.Errorf("the second run now answered the run %s, want the active one, %s", again.ID, first.ID)
	}

	w, r = jobRequest("mine", user{ID: dbtest.Eve})
	if err := s.postJobRun(w, r); err != nil {
		t.Fatalf("a user's own owner job: %v", err)
	}
	if w.Code != http.StatusCreated {
		t.Errorf("a user's own owner job answered %d, want 201", w.Code)
	}
}

// TestJobHandlersAreNotFoundForNoSuchJob says that a user running or listing the runs of a job that does not exist
// gets not_found and no body.
func TestJobHandlersAreNotFoundForNoSuchJob(t *testing.T) {
	t.Parallel()
	s := newJobsServer(t)
	eve := user{ID: dbtest.Eve}
	for _, id := range []string{"no-such-job"} {
		for name, call := range map[string]handlerFunc{
			"run":  s.postJobRun,
			"runs": s.getJobRuns,
		} {
			w, r := jobRequest(id, eve)
			err := call(w, r)
			var e *apiError
			if !errors.As(err, &e) || e.status != http.StatusNotFound || e.detail.Code != "not_found" {
				t.Errorf("%s of %s = %v, want not_found", name, id, err)
			}
			if w.Body.Len() != 0 {
				t.Errorf("%s of %s wrote %q, want nothing", name, id, w.Body.String())
			}
		}
	}
}
