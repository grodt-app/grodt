package acceptance

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// The converge function: the SDK's Converge makes a plugin's own rows of an
// owner under a key prefix equal to the rows the plugin expects, by key. The probe's owner job coupons converges the
// rows its file job-coupons lists, under the prefix "coupon/", and finishes with the result's summary (see
// testdata/probe/converge.go).

// noChange is the summary of a run that writes nothing.
const noChange = "0 created, 0 updated, 0 deleted, 0 left as edited, 0 left as deleted, 0 refused, 0 not yet"

// convergeSetUp starts a server with the fast scheduler and the probe, with its owner job coupons, enabled for Adam,
// whose time zone is zone, with an account in HUF; it returns the probe's folder and Adam's today.
func convergeSetUp(t *testing.T, zone string) (*client, string, api.Account, string) {
	t.Helper()
	folder := probeWithJobs(t, map[string]any{"coupons": map[string]any{"scope": "owner"}})
	_, c := startWithProbe(t)
	today := apitest.SetTimeZone(t, c, zone)
	a := apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "Treasury"), "Bonds", "HUF")
	enable(t, c, "probe")
	return c, folder, a, today
}

// couponRow is an expected row under key: an income of amount HUF on date into a's cash.
func couponRow(key string, a api.Account, date, amount string) map[string]any {
	return map[string]any{"key": key, "transaction": map[string]any{"type": "income", "accountId": a.ID.String(),
		"date": date, "amount": map[string]any{"amount": amount, "currency": "HUF"}, "settlement": "cash"}}
}

// converge runs the probe's job coupons as c's user, converging the rows under "coupon/", and returns the run's summary,
// failing unless the run succeeded.
func converge(t *testing.T, c *client, folder string, rows ...map[string]any) string {
	t.Helper()
	b, err := json.Marshal(map[string]any{"prefix": "coupon/", "rows": append([]map[string]any{}, rows...)})
	if err != nil {
		t.Fatal(err)
	}
	scriptJob(t, folder, "coupons", "converge "+string(b))
	run := apitest.RunNow(t, c, "probe.coupons", http.StatusCreated)
	if run = apitest.WaitForRun(t, c, "probe.coupons", run.ID, "finished", apitest.Finished); run.State != "succeeded" {
		t.Fatalf("the converge run of %v = %+v (error %q), want succeeded", rows, run, apitest.Text(run.Error))
	}
	return apitest.Text(run.Summary)
}

// wantSummary fails unless the summary got is want.
func wantSummary(t *testing.T, got, want string) {
	t.Helper()
	apitest.Equal(t, "the run's summary", got, want)
}

// amounts are the probe's own rows as "key amount", newest first.
func amounts(t *testing.T, c *client) []string {
	t.Helper()
	var out []string
	for _, r := range ownRows(t, c, "probe", map[string]any{}) {
		out = append(out, r.Key+" "+r.Amount.Amount)
	}
	return out
}

func wantAmounts(t *testing.T, c *client, want ...string) {
	t.Helper()
	apitest.Equal(t, "the probe's rows", strings.Join(amounts(t, c), ", "), strings.Join(want, ", "))
}

// Changing the expected rows and running the job creates, updates and deletes exactly the difference, and the job's
// summary on the Data and jobs page says so; running it again changes nothing. The plugin's rows outside the prefix
// and the user's own rows stay as they are.
func TestConvergeWritesExactlyTheDifferenceAndNothingTheSecondTime(t *testing.T) {
	t.Parallel()
	c, folder, a, today := convergeSetUp(t, "Europe/Budapest")
	day := func(n int) string { return mustParse(t, today).AddDate(0, 0, -n).Format(time.DateOnly) }
	users := apitest.PostTransaction(t, c, apitest.DepositBody(a, day(10), "10000", "HUF"))
	mustCommit(t, c, "probe", false, createOp("buy/1", apitest.DepositBody(a, day(9), "500", "HUF")))

	wantSummary(t, converge(t, c, folder, couponRow("coupon/A", a, day(5), "1688"), couponRow("coupon/B", a, day(4), "1700"),
		couponRow("coupon/C", a, day(3), "500")), "3 created, 0 updated, 0 deleted, 0 left as edited, 0 left as deleted, 0 refused, 0 not yet")
	last := apitest.ListJobs(t, c)["probe.coupons"].Last
	if last == nil {
		t.Fatalf("the Data and jobs page shows no last run, want its counts")
	}
	apitest.Equal(t, "the Data and jobs page's last run summary", apitest.Text(last.Summary),
		"3 created, 0 updated, 0 deleted, 0 left as edited, 0 left as deleted, 0 refused, 0 not yet")
	wantAmounts(t, c, "coupon/C 500", "coupon/B 1700", "coupon/A 1688", "buy/1 500")
	first := ownRows(t, c, "probe", map[string]any{})

	wantSummary(t, converge(t, c, folder, couponRow("coupon/A", a, day(5), "1688.00"), couponRow("coupon/B", a, day(4), "1700"),
		couponRow("coupon/C", a, day(3), "500")), noChange)
	if again := ownRows(t, c, "probe", map[string]any{}); !sameRows(again, first) {
		t.Errorf("a second run changed the rows: %+v, were %+v", again, first)
	}

	// A raised, B the same, C no longer expected, D new.
	wantSummary(t, converge(t, c, folder, couponRow("coupon/A", a, day(5), "1690"), couponRow("coupon/B", a, day(4), "1700"),
		couponRow("coupon/D", a, day(2), "250")), "1 created, 1 updated, 1 deleted, 0 left as edited, 0 left as deleted, 0 refused, 0 not yet")
	wantAmounts(t, c, "coupon/D 250", "coupon/B 1700", "coupon/A 1690", "buy/1 500")
	after := map[string]ownRow{}
	for _, r := range ownRows(t, c, "probe", map[string]any{}) {
		after[r.Key] = r
	}
	for _, r := range first {
		switch r.Key {
		case "coupon/A":
			if after[r.Key].ID != r.ID || after[r.Key].UpdatedAt == r.UpdatedAt {
				t.Errorf("A is %+v after the run, want the same row updated", after[r.Key])
			}
		case "coupon/B", "buy/1":
			if !sameRow(after[r.Key], r) {
				t.Errorf("%s is %+v after the run, want it untouched: %+v", r.Key, after[r.Key], r)
			}
		}
	}
	rows := apitest.Transactions(t, c, "/api/v1/transactions")
	if len(rows) != 5 || rows[4].ID != users.ID || rows[4].Source != "user" || rows[4].Amount.Amount != "10000" {
		t.Errorf("the ledger holds %+v, want the user's deposit, the probe's buy/1 and three coupons", rows)
	}
	apitest.WantCash(t, c, "/api/v1/cash", a.ID.String()+" HUF 14140")

	wantSummary(t, converge(t, c, folder, couponRow("coupon/A", a, day(5), "1690"), couponRow("coupon/B", a, day(4), "1700"),
		couponRow("coupon/D", a, day(2), "250")), noChange)
}

// sameRows says whether a and b are the same rows, as they were.
func sameRows(a, b []ownRow) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if !sameRow(a[i], b[i]) {
			return false
		}
	}
	return true
}

// sameRow says whether a and b are the same row, unchanged since.
func sameRow(a, b ownRow) bool {
	return a.ID == b.ID && a.Key == b.Key && a.UpdatedAt == b.UpdatedAt && a.Amount == b.Amount && a.Date == b.Date &&
		a.UserModified == b.UserModified
}

// A row the owner edited survives every run, whether it is expected otherwise or no longer at all, and its key is
// never posted beside it.
func TestARowTheOwnerEditedSurvivesEveryRunAndIsNeverPostedTwice(t *testing.T) {
	t.Parallel()
	c, folder, a, today := convergeSetUp(t, "Europe/Budapest")
	day := func(n int) string { return mustParse(t, today).AddDate(0, 0, -n).Format(time.DateOnly) }
	converge(t, c, folder, couponRow("coupon/A", a, day(5), "1688"), couponRow("coupon/B", a, day(4), "1700"))
	var edited ownRow
	for _, r := range ownRows(t, c, "probe", map[string]any{}) {
		if r.Key == "coupon/A" {
			edited = r
		}
	}
	c.Want("PATCH", "/api/v1/transactions/"+edited.ID,
		map[string]any{"amount": map[string]any{"amount": "1600", "currency": "HUF"}}, http.StatusOK)
	wantSummary(t, converge(t, c, folder, couponRow("coupon/A", a, day(5), "1700"), couponRow("coupon/B", a, day(4), "1700")),
		"0 created, 0 updated, 0 deleted, 1 left as edited, 0 left as deleted, 0 refused, 0 not yet")
	wantAmounts(t, c, "coupon/B 1700", "coupon/A 1600")
	wantSummary(t, converge(t, c, folder, couponRow("coupon/B", a, day(4), "1700")),
		"0 created, 0 updated, 0 deleted, 1 left as edited, 0 left as deleted, 0 refused, 0 not yet")
	wantAmounts(t, c, "coupon/B 1700", "coupon/A 1600")
	rows := ownRows(t, c, "probe", map[string]any{})
	if a := rows[1]; a.ID != edited.ID || !a.UserModified {
		t.Errorf("the edited coupon is %+v, want it as Adam left it", a)
	}
	if n := len(apitest.Transactions(t, c, "/api/v1/transactions")); n != 2 {
		t.Errorf("the ledger holds %d rows, want the two coupons", n)
	}
}

// A row the owner deleted stays deleted (decided by the owner, 2026-11-22): no later run posts it again, whatever the
// plugin expects under its key, and each counts it as left as deleted; the figures leave it out. The plugin's other
// rows converge as before, and the owner brings the coupon back only by recording it themselves.
func TestARowTheOwnerDeletedStaysDeleted(t *testing.T) {
	t.Parallel()
	c, folder, a, today := convergeSetUp(t, "Europe/Budapest")
	day := func(n int) string { return mustParse(t, today).AddDate(0, 0, -n).Format(time.DateOnly) }
	converge(t, c, folder, couponRow("coupon/A", a, day(5), "1688"), couponRow("coupon/B", a, day(4), "1700"))
	for _, r := range ownRows(t, c, "probe", map[string]any{}) {
		if r.Key != "coupon/A" {
			continue
		}
		c.Want("DELETE", "/api/v1/transactions/"+r.ID, nil, http.StatusNoContent)
	}

	wantSummary(t, converge(t, c, folder, couponRow("coupon/A", a, day(5), "1688"), couponRow("coupon/B", a, day(4), "1700"),
		couponRow("coupon/C", a, day(3), "500")), "1 created, 0 updated, 0 deleted, 0 left as edited, 1 left as deleted, 0 refused, 0 not yet")
	wantAmounts(t, c, "coupon/C 500", "coupon/B 1700")
	apitest.WantCash(t, c, "/api/v1/cash", a.ID.String()+" HUF 2200")
	last := apitest.ListJobs(t, c)["probe.coupons"].Last
	if last == nil {
		t.Fatalf("the Data and jobs page shows no last run, want the deleted coupon counted")
	}
	apitest.Equal(t, "the Data and jobs page's last run summary", apitest.Text(last.Summary),
		"1 created, 0 updated, 0 deleted, 0 left as edited, 1 left as deleted, 0 refused, 0 not yet")

	// Its amount corrected, A is still not posted; Adam records it himself, and the plugin leaves his row alone.
	corrected := []map[string]any{couponRow("coupon/A", a, day(5), "1690"), couponRow("coupon/B", a, day(4), "1700"),
		couponRow("coupon/C", a, day(3), "500")}
	wantSummary(t, converge(t, c, folder, corrected...), "0 created, 0 updated, 0 deleted, 0 left as edited, 1 left as deleted, 0 refused, 0 not yet")
	own := apitest.PostTransaction(t, c, apitest.Entry("income", a, nil, day(5), "1690", "HUF", "cash"))
	wantSummary(t, converge(t, c, folder, corrected...), "0 created, 0 updated, 0 deleted, 0 left as edited, 1 left as deleted, 0 refused, 0 not yet")
	wantAmounts(t, c, "coupon/C 500", "coupon/B 1700")
	if rows := apitest.Transactions(t, c, "/api/v1/transactions"); len(rows) != 3 || rows[2].ID != own.ID || rows[2].Source != "user" {
		t.Errorf("the ledger holds %+v, want B and C and Adam's own coupon", rows)
	}
	apitest.WantCash(t, c, "/api/v1/cash", a.ID.String()+" HUF 3890")
}

// A change that the cash guard refuses is left undone and reported, and does not keep the run's other writes from
// going through; it is tried again on every run, and goes through once cash allows.
func TestAChangeTheCashGuardRefusesIsReportedAndGoesThroughOnceCashAllows(t *testing.T) {
	t.Parallel()
	c, folder, a, today := convergeSetUp(t, "Europe/Budapest")
	day := func(n int) string { return mustParse(t, today).AddDate(0, 0, -n).Format(time.DateOnly) }
	converge(t, c, folder, couponRow("coupon/A", a, day(5), "1000"))
	apitest.PostTransaction(t, c, apitest.Entry("withdrawal", a, nil, today, "1000", "HUF", "")) // Adam spent the coupon

	// Lowering A by 400 with B's 300 come in would leave cash 100 short today.
	lowered := []map[string]any{couponRow("coupon/A", a, day(5), "600"), couponRow("coupon/B", a, day(1), "300")}
	summary := converge(t, c, folder, lowered...)
	if want := "1 created, 0 updated, 0 deleted, 0 left as edited, 0 left as deleted, 1 refused, 0 not yet. Refused: the update of coupon/A: Not enough cash: "; !strings.HasPrefix(summary, want) ||
		!strings.Contains(summary, "100 short") {
		t.Errorf("the run's summary = %q, want it to start %q and say how short", summary, want)
	}
	wantAmounts(t, c, "coupon/B 300", "coupon/A 1000")
	if again := converge(t, c, folder, lowered...); !strings.HasPrefix(again, "0 created, 0 updated, 0 deleted, 0 left as edited, 0 left as deleted, 1 refused, 0 not yet. Refused: the update of coupon/A") {
		t.Errorf("the next run's summary = %q, want the update tried and refused again", again)
	}

	apitest.PostTransaction(t, c, apitest.DepositBody(a, today, "100", "HUF"))
	wantSummary(t, converge(t, c, folder, lowered...), "0 created, 1 updated, 0 deleted, 0 left as edited, 0 left as deleted, 0 refused, 0 not yet")
	wantAmounts(t, c, "coupon/B 300", "coupon/A 600")
	apitest.WantCash(t, c, "/api/v1/cash", a.ID.String()+" HUF 0")
}

// A row dated after the owner's today in their time zone is not yet: not written, and not a failure. A row posted
// before whose date the plugin now expects after today is deleted, as no row may be dated after today.
func TestARowDatedAfterTheOwnersTodayIsNotYet(t *testing.T) {
	t.Parallel()
	c, folder, a, today := convergeSetUp(t, "Pacific/Kiritimati") // UTC+14: often a day ahead of the server
	tomorrow := mustParse(t, today).AddDate(0, 0, 1).Format(time.DateOnly)

	wantSummary(t, converge(t, c, folder, couponRow("coupon/A", a, today, "100"), couponRow("coupon/T", a, tomorrow, "50")),
		"1 created, 0 updated, 0 deleted, 0 left as edited, 0 left as deleted, 0 refused, 1 not yet")
	wantAmounts(t, c, "coupon/A 100")
	wantSummary(t, converge(t, c, folder, couponRow("coupon/A", a, tomorrow, "100"), couponRow("coupon/T", a, tomorrow, "50")),
		"0 created, 0 updated, 1 deleted, 0 left as edited, 0 left as deleted, 0 refused, 2 not yet")
	wantAmounts(t, c)
}
