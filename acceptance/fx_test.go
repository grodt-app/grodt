package acceptance

import (
	"net/http"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// A past range with no rate, such as Saturday to Monday on a Monday morning, Frankfurter answers 200 with the last
// rate before it; the run succeeds.
func TestFXPastRangeWithNoRate(t *testing.T) {
	t.Parallel()
	f, _ := apitest.WithFakeRates(t, "2026-11-20T17:00:00+01:00", "2026-11-20", envSetter(t)) // a Friday, after the ECB published
	srv, c := start(t)
	apitest.WaitIdle(t, c, "fx")
	c.Want("PATCH", "/api/v1/me", api.MeUpdate{HomeCurrency: new("USD")}, http.StatusOK)
	apitest.WaitIdle(t, c, "fx")
	srv.stop()
	f.SetNow(t, "2026-11-23T08:00:00+01:00") // the Monday after
	srv = startServer(t, srv.DataDir)
	c = newClientAs(t, srv, "Adam", apitest.Password)
	apitest.WaitIdle(t, c, "fx")
	for i := range 2 {
		run := apitest.WaitForRun(t, c, "fx", apitest.RunNow(t, c, "fx", http.StatusCreated).ID, "finished", apitest.Finished)
		if run.State != "succeeded" || apitest.Text(run.Summary) != "Rates up to 2026-11-20." || run.Error != nil {
			t.Errorf("run %d on Monday morning = %+v (error %q), want succeeded with rates up to 2026-11-20", i+1, run, apitest.Text(run.Error))
		}
	}
	want := []string{"2026-11-10..2026-11-20 USD", "2026-11-21..2026-11-23 USD", "2026-11-23..2026-11-23 USD"}
	apitest.Equal(t, "the job's requests", f.Requests(), want)
	apitest.Equal(t, "failed jobs", apitest.FailedJobs(t, c), 0)
}
