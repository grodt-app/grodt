package acceptance

import (
	"fmt"
	"net/http"
	"reflect"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// How long a batch's keys are kept:
// the key of each update and delete a batch wrote answers as a duplicate until it has not been sent for 90 days; the
// core's job batch-keys then removes it. A create's key is its transaction's, and a row the owner deleted is the
// ledger's record (owner_deleted_rows), so neither is touched. A document write has no key, so it writes again.

// startRunDone waits until the run of batch-keys that a fresh install starts with has finished, so that it is not the
// run that prunes what a test makes old.
func startRunDone(t *testing.T, c *client) {
	t.Helper()
	apitest.Eventually(t, 15*time.Second, "batch-keys to finish the run it starts with", func() (bool, string) {
		j := apitest.ListJobs(t, c)["batch-keys"]
		return j.Last != nil && j.Active == nil, fmt.Sprintf("%+v", j)
	})
}

// pruneKeys runs the job batch-keys as c's user, and returns its run once it succeeded.
func pruneKeys(t *testing.T, c *client) api.JobRun {
	t.Helper()
	run := apitest.RunNow(t, c, "batch-keys", http.StatusCreated)
	return apitest.WaitForRun(t, c, "batch-keys", run.ID, "succeeded", func(r api.JobRun) bool { return r.State == "succeeded" })
}

// A key not sent for 90 days is removed; one sent within them, or sent again since, stays, so a batch retried within
// the window is still a duplicate. The prune leaves the ledger, the documents and a row the owner deleted as they were;
// a document write has no key, so it writes again, the last one winning.
func TestBatchKeysUnusedFor90DaysArePrunedAndTheLedgerAndDocumentsStay(t *testing.T) {
	t.Parallel()
	apitest.WithTestJobs(t, envSetter(t))
	srv, c, a, today := batchSetUp(t)
	written := mustCommit(t, c, "probe", false,
		createOp("deposit-1", apitest.DepositBody(a, today, "1000", "HUF")),
		createOp("deposit-2", apitest.DepositBody(a, today, "2000", "HUF")),
		createOp("deposit-3", apitest.DepositBody(a, today, "3000", "HUF")),
		putOp("coupons", "c-1", `{"series": "2030/I"}`))
	id := func(i int) string { return written.Results[i].Transaction.ID }
	c.Want("DELETE", "/api/v1/transactions/"+id(2), nil, http.StatusNoContent)
	changes := []map[string]any{
		updateOp("update-1", id(0), apitest.DepositBody(a, today, "1500", "HUF")),
		deleteOp("delete-2", id(1)),
		putOp("coupons", "c-1", `{"series": "2030/II"}`),
	}
	mustCommit(t, c, "probe", false, changes...)

	// update-1 was last sent 91 days ago, delete-2 89 days ago; the document write has no key to age.
	ageKeys(t, srv, c, 91, "update-1")
	ageKeys(t, srv, c, 89, "delete-2")
	ledger, docs := apitest.Transactions(t, c, "/api/v1/transactions"), getDocument(t, c, "probe", "coupons", "c-1")

	apitest.Equal(t, "the prune's summary", apitest.Text(pruneKeys(t, c).Summary), "Old batch keys removed: 1.")
	apitest.Equal(t, "the ledger after the prune", apitest.Transactions(t, c, "/api/v1/transactions"), ledger)
	if got := getDocument(t, c, "probe", "coupons", "c-1"); !reflect.DeepEqual(got, docs) ||
		!sameJSON(t, got.Document, []byte(`{"series": "2030/II"}`)) {
		t.Errorf("after the prune the document is %+v, want %+v", got, docs)
	}
	apitest.WantCash(t, c, "/api/v1/cash", a.ID.String()+" HUF 1500")

	// Within the window the retried delete is a duplicate; the document write has no key, so it writes again.
	apitest.Equal(t, "the retried delete and put", outcomes(t, commit(t, c, "probe", changes[1:]...)), "dup new")
	// Past it, the key is free: the same update is written again, to the same amount.
	apitest.Equal(t, "the update under its pruned key", outcomes(t, commit(t, c, "probe", changes[0])), "new")
	apitest.WantCash(t, c, "/api/v1/cash", a.ID.String()+" HUF 1500")
	// The row Adam deleted stays deleted, however old.
	apitest.Equal(t, "the create under the key of the row Adam deleted", outcomes(t, commit(t, c, "probe", createOp("deposit-3", apitest.DepositBody(a, today, "3000", "HUF")))), "deleted")
}

// Converge needs no old key: after a prune that removes every key of its updates and deletes, it writes nothing the
// second time, a row the owner deleted stays deleted, and a later change is written once.
func TestConvergeStillConvergesAfterThePrune(t *testing.T) {
	t.Parallel()
	folder := probeWithJobs(t, map[string]any{"coupons": map[string]any{"scope": "owner"}})
	srv, c := startWithProbe(t)
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	a := apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "Treasury"), "Bonds", "HUF")
	enable(t, c, "probe")
	day := func(n int) string { return mustParse(t, today).AddDate(0, 0, -n).Format(time.DateOnly) }

	converge(t, c, folder, couponRow("coupon/A", a, day(5), "1688"), couponRow("coupon/B", a, day(4), "1700"),
		couponRow("coupon/C", a, day(3), "500"))
	wantSummary(t, converge(t, c, folder, couponRow("coupon/A", a, day(5), "1690"), couponRow("coupon/B", a, day(4), "1700")),
		"0 created, 1 updated, 1 deleted, 0 left as edited, 0 left as deleted, 0 refused, 0 not yet")
	for _, r := range ownRows(t, c, "probe", map[string]any{}) {
		if r.Key == "coupon/B" {
			c.Want("DELETE", "/api/v1/transactions/"+r.ID, nil, http.StatusNoContent)
		}
	}
	rows := ownRows(t, c, "probe", map[string]any{})

	ageKeys(t, srv, c, 91)
	apitest.Equal(t, "the prune's summary", apitest.Text(pruneKeys(t, c).Summary), "Old batch keys removed: 2.")
	wantSummary(t, converge(t, c, folder, couponRow("coupon/A", a, day(5), "1690"), couponRow("coupon/B", a, day(4), "1700")),
		"0 created, 0 updated, 0 deleted, 0 left as edited, 1 left as deleted, 0 refused, 0 not yet")
	if again := ownRows(t, c, "probe", map[string]any{}); !sameRows(again, rows) {
		t.Errorf("the run after the prune changed the rows: %+v, were %+v", again, rows)
	}
	wantSummary(t, converge(t, c, folder, couponRow("coupon/A", a, day(5), "1695"), couponRow("coupon/C", a, day(3), "500")),
		"1 created, 1 updated, 0 deleted, 0 left as edited, 0 left as deleted, 0 refused, 0 not yet")
	wantAmounts(t, c, "coupon/C 500", "coupon/A 1695")
	apitest.WantCash(t, c, "/api/v1/cash", a.ID.String()+" HUF 2195")
}
