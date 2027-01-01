package acceptance

import (
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// The atomic batch and a plugin's own ledger rows: a plugin hands the core one batch of ledger
// writes and storage writes, which the core runs in one database transaction, all or nothing; and it lists, updates
// and deletes only the transactions it wrote. The probe's route batch builds a batch with the SDK from its body and
// commits it, and its route transactions lists its own rows (see testdata/probe/ledger.go).

// coupons is the owner collection the batch tests declare.
var coupons = map[string]any{"indexed": map[string]any{"series": "string"}}

// ownRow is a transaction as the SDK gives it to the plugin that wrote it: with its key and whether the owner edited it.
type ownRow struct {
	ID           string        `json:"id"`
	Key          string        `json:"key"`
	UserModified bool          `json:"userModified"`
	Type         string        `json:"type"`
	AccountID    string        `json:"accountId"`
	PortfolioID  string        `json:"portfolioId"`
	Date         string        `json:"date"`
	InstrumentID string        `json:"instrumentId"`
	Quantity     *string       `json:"quantity"`
	Price        *string       `json:"price"`
	Amount       apitest.Money `json:"amount"`
	Settlement   string        `json:"settlement"`
	UpdatedAt    string        `json:"updatedAt"`
}

// refusal is why the core refused a batch: the operation that failed, by its index and key, a code and a reason.
type refusal struct {
	Operation int               `json:"operation"`
	Key       string            `json:"key"`
	Code      string            `json:"code"`
	Reason    string            `json:"reason"`
	Fields    map[string]string `json:"fields"`
}

// batchAnswer is what the probe's route batch answers: a result per operation, or the refusal. A create under the key
// of a row the owner deleted is deletedByOwner.
type batchAnswer struct {
	Results []struct {
		Duplicate      bool    `json:"duplicate"`
		DeletedByOwner bool    `json:"deletedByOwner"`
		Transaction    *ownRow `json:"transaction"`
	} `json:"results"`
	Refused *refusal `json:"refused"`
}

// createOp is the batch operation that creates transaction t (a body as POST /transactions takes) under key.
func createOp(key string, t map[string]any) map[string]any {
	return map[string]any{"op": "createTransaction", "key": key, "transaction": t}
}

// updateOp is the batch operation that makes the plugin's transaction id t, under key.
func updateOp(key, id string, t map[string]any) map[string]any {
	return map[string]any{"op": "updateTransaction", "key": key, "id": id, "transaction": t}
}

// deleteOp is the batch operation that deletes the plugin's transaction id, under key.
func deleteOp(key, id string) map[string]any {
	return map[string]any{"op": "deleteTransaction", "key": key, "id": id}
}

// putOp is the batch operation that puts doc, JSON text, under docKey in collection; a document write has no key.
func putOp(collection, docKey, doc string) map[string]any {
	return map[string]any{"op": "putDocument", "collection": collection, "documentKey": docKey,
		"document": json.RawMessage(doc)}
}

// commit sends ops as one batch through the probe's route batch of the plugin id, as c's user.
func commit(t *testing.T, c *client, id string, ops ...map[string]any) batchAnswer {
	t.Helper()
	return route[batchAnswer](t, c, id, "batch", map[string]any{"operations": ops})
}

// mustCommit is commit, failing the test unless every operation is new (dup false) or every one a duplicate (dup).
func mustCommit(t *testing.T, c *client, id string, dup bool, ops ...map[string]any) batchAnswer {
	t.Helper()
	a := commit(t, c, id, ops...)
	if a.Refused != nil || len(a.Results) != len(ops) {
		t.Fatalf("the batch %v of %s = %+v, want a result per operation", ops, id, a)
	}
	for i, r := range a.Results {
		if r.Duplicate != dup {
			t.Errorf("operation %d (%v) duplicate = %v, want %v", i, ops[i]["key"], r.Duplicate, dup)
		}
	}
	return a
}

// refused is commit, failing the test unless the operation at index is refused with code, and nothing else.
func refused(t *testing.T, c *client, id string, index int, code string, ops ...map[string]any) refusal {
	t.Helper()
	a := commit(t, c, id, ops...)
	key, _ := ops[index]["key"].(string) // "" for a document write, which has no key
	if a.Refused == nil || a.Results != nil || a.Refused.Operation != index || a.Refused.Code != code ||
		a.Refused.Key != key || a.Refused.Reason == "" {
		t.Fatalf("the batch %v of %s = %+v (refused %+v), want operation %d refused with %s", ops, id, a, a.Refused, index, code)
	}
	return *a.Refused
}

// batchSetUp starts a server with the probe enabled for Adam, with the collection coupons and the kind probe-bond, and
// an account of Adam's in HUF; it returns Adam's today in Budapest.
func batchSetUp(t *testing.T) (*server, *client, api.Account, string) {
	t.Helper()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	folder := probeWithCollections(t, dir, "probe", map[string]any{"coupons": coupons})
	editManifest(t, folder, func(m map[string]any) { m["instrumentKinds"] = probeBond })
	srv, c := start(t)
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	a := apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "Treasury"), "Bonds", "HUF")
	enable(t, c, "probe")
	return srv, c, a, today
}

// A batch of ledger and storage writes is written whole: the rows carry the plugin as their source in the list and on
// the Transaction screen, and the document is there. Sending the ledger writes again reports them as duplicates, with
// the rows the first one wrote; a document write has no key, so it is written again, the last one winning.
func TestABatchWritesTransactionsAndDocumentsTogetherAndARepeatIsADuplicate(t *testing.T) {
	t.Parallel()
	_, c, a, today := batchSetUp(t)
	ops := []map[string]any{
		createOp("deposit-1", apitest.DepositBody(a, today, "100000", "HUF")),
		createOp("coupon-2030/I-2026-11-20", map[string]any{"type": "income", "accountId": a.ID.String(), "date": today,
			"amount": map[string]any{"amount": "1688.00", "currency": "HUF"}, "settlement": "cash", "note": "Coupon"}),
		putOp("coupons", "coupon-2030/I-2026-11-20", `{"series": "2030/I", "accrued": "0.1000000000000000000001"}`),
	}
	first := mustCommit(t, c, "probe", false, ops...)
	deposit, coupon := first.Results[0].Transaction, first.Results[1].Transaction
	if deposit == nil || coupon == nil || deposit.Key != "deposit-1" || coupon.Key != "coupon-2030/I-2026-11-20" ||
		coupon.Amount.Amount != "1688" || coupon.UserModified || first.Results[2].Transaction != nil {
		t.Fatalf("the batch's results = %+v, want both rows with their keys", first.Results)
	}

	rows := apitest.Transactions(t, c, "/api/v1/transactions")
	apitest.Equal(t, "the ledger's rows", len(rows), 2)
	for _, r := range rows {
		apitest.Equal(t, "the source of the "+r.Type+" row", r.Source, "probe")
	}
	screen := apitest.Must[api.TransactionScreen](c, "GET", "/api/v1/screens/transaction/"+coupon.ID, nil, http.StatusOK)
	apitest.Equal(t, "the coupon's source", screen.Form.Transaction.Source, "probe")
	cashLines := apitest.Cash(t, c, "/api/v1/cash")
	apitest.Equal(t, "the cash", cashLines, []string{a.ID.String() + " HUF 101688"})
	if g := getDocument(t, c, "probe", "coupons", "coupon-2030/I-2026-11-20"); !g.Found ||
		!sameJSON(t, g.Document, []byte(`{"series": "2030/I", "accrued": "0.1000000000000000000001"}`)) {
		t.Errorf("the batch's document = %+v, want it as put", g)
	}

	again := mustCommit(t, c, "probe", true, ops[:2]...)
	if r := again.Results[1].Transaction; r == nil || r.ID != coupon.ID || r.Amount.Amount != "1688" {
		t.Errorf("the repeated create answered %+v, want the coupon the first batch wrote", r)
	}
	apitest.Equal(t, "the ledger's rows after the repeat", len(apitest.Transactions(t, c, "/api/v1/transactions")), 2)

	// A document write has no key: it writes again, the last one winning.
	replaced := `{"series": "2030/I", "accrued": "0.2"}`
	again = mustCommit(t, c, "probe", false, putOp("coupons", "coupon-2030/I-2026-11-20", replaced))
	apitest.Equal(t, "the repeated document write's transaction", again.Results[0].Transaction, nil)
	if g := getDocument(t, c, "probe", "coupons", "coupon-2030/I-2026-11-20"); !g.Found || !sameJSON(t, g.Document, []byte(replaced)) {
		t.Errorf("the document after its second put = %+v, want the last one", g)
	}
}

// A batch with one operation the core refuses writes nothing, neither the transactions nor the documents before it,
// and its answer names that operation, by index and key, with why: a guard (the cash guard, as for the user's own
// write), a missing instrument, a date after the owner's today, a plugin-valued buy without its amount, a document
// that plugin storage refuses, or a key used twice.
func TestABatchWithAFailingOperationWritesNothingAndNamesIt(t *testing.T) {
	t.Parallel()
	_, c, a, today := batchSetUp(t)
	tomorrow := mustParse(t, today).AddDate(0, 0, 1).Format(time.DateOnly)
	record := putOp("coupons", "c1", `{"series": "2030/I"}`)
	bond := kindInstrument(t, c, "probe", "probe-bond", "2030/I", "HUF", "Bond 2030/I")

	r := refused(t, c, "probe", 2, "insufficient_cash", record, createOp("deposit", apitest.DepositBody(a, today, "100", "HUF")),
		createOp("withdrawal", apitest.Entry("withdrawal", a, nil, today, "150", "HUF", "")))
	if !strings.Contains(r.Reason, "Not enough cash") || !strings.Contains(r.Reason, "50 short") {
		t.Errorf("the cash guard's reason = %q, want the user's sentence", r.Reason)
	}
	missing := apitest.Trade("buy", a, nil, today, "0190f2a4-0000-7000-8000-000000000000", "1", "10", "cash")
	if r := refused(t, c, "probe", 1, "not_found", record, createOp("buy", missing)); r.Fields["instrumentId"] == "" {
		t.Errorf("a missing instrument's refusal = %+v, want it on instrumentId", r)
	}
	if r := refused(t, c, "probe", 0, "invalid", createOp("later", apitest.DepositBody(a, tomorrow, "100", "HUF")), record); r.Fields["date"] != "Use today or an earlier date." {
		t.Errorf("a date after today's refusal = %+v, want it on date", r)
	}
	bondBuy := apitest.Trade("buy", a, nil, today, bond, "10000", "99.5", "external")
	if r := refused(t, c, "probe", 0, "invalid", createOp("bond", bondBuy)); r.Fields["amount"] == "" {
		t.Errorf("a plugin-valued buy without its amount's refusal = %+v, want it on amount", r)
	}
	if r := refused(t, c, "probe", 1, "storage", createOp("deposit", apitest.DepositBody(a, today, "100", "HUF")),
		putOp("coupons", "c2", `{"rate": "1"}`)); !strings.Contains(r.Reason, "document.series: is required") {
		t.Errorf("a refused document's reason = %q, want storage's", r.Reason)
	}
	refused(t, c, "probe", 1, "key_reused", createOp("deposit", apitest.DepositBody(a, today, "100", "HUF")),
		createOp("deposit", apitest.DepositBody(a, today, "100", "HUF")))

	apitest.Equal(t, "the ledger's rows after the refused batches", len(apitest.Transactions(t, c, "/api/v1/transactions")), 0)
	if g := getDocument(t, c, "probe", "coupons", "c1"); g.Found {
		t.Errorf("a refused batch's document is there: %s", g.Document)
	}
	// The same operations without the failing one go through.
	mustCommit(t, c, "probe", false, record, createOp("deposit", apitest.DepositBody(a, today, "100", "HUF")))
}

// ownRows lists the own transactions of the plugin id as c's user, through the probe's route transactions, with the
// filter f, as sdk.TransactionFilter.
func ownRows(t *testing.T, c *client, id string, f map[string]any) []ownRow {
	t.Helper()
	return route[[]ownRow](t, c, id, "transactions", f)
}

// keys are the keys of rows, in order.
func keys(rows []ownRow) []string {
	out := []string{}
	for _, r := range rows {
		out = append(out, r.Key)
	}
	return out
}

// A plugin lists only the transactions it wrote, newest first, by account, instrument and dates, those the owner
// edited marked so. It updates and deletes its own, and a repeat of either is a duplicate; it cannot change the
// user's, another plugin's, another owner's, or one the owner edited, and a create under the key of one the owner
// edited is a duplicate, so it never doubles it. Its own rows pass the guards as the user's do.
func TestAPluginListsAndChangesOnlyItsOwnTransactions(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	probeWithCollections(t, dir, "probe", map[string]any{})
	probeWithCollections(t, dir, "other", map[string]any{})
	srv, c := start(t)
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	b := apitest.AddBrokerage(t, c, "Treasury")
	main, second := apitest.AddAccount(t, c, b, "Main", "EUR"), apitest.AddAccount(t, c, b, "Second", "EUR")
	enable(t, c, "probe")
	enable(t, c, "other")
	instrument := addInstrument(t, srv, "equity", "ABC", "XETR", "EUR", "ABC AG")
	day := func(n int) string { return mustParse(t, today).AddDate(0, 0, -n).Format(time.DateOnly) }
	income := func(a api.Account, date, amount string) map[string]any {
		return map[string]any{"type": "income", "accountId": a.ID.String(), "date": date, "instrumentId": instrument,
			"amount": map[string]any{"amount": amount, "currency": "EUR"}, "settlement": "cash"}
	}

	users := apitest.PostTransaction(t, c, apitest.DepositBody(main, day(10), "1000", "EUR"))
	written := mustCommit(t, c, "probe", false,
		createOp("main-deposit", apitest.DepositBody(main, day(9), "500", "EUR")),
		createOp("main-dividend", income(main, day(5), "12.34")),
		createOp("second-dividend", income(second, day(3), "7.5")),
		createOp("second-deposit", apitest.DepositBody(second, day(1), "200", "EUR")))
	mainDeposit, mainDividend := *written.Results[0].Transaction, *written.Results[1].Transaction
	others := mustCommit(t, c, "other", false, createOp("main-deposit", apitest.DepositBody(main, day(2), "50", "EUR")))
	othersRow := others.Results[0].Transaction.ID

	for _, f := range []struct {
		filter map[string]any
		want   string
	}{
		{map[string]any{}, "second-deposit second-dividend main-dividend main-deposit"},
		{map[string]any{"accountId": main.ID.String()}, "main-dividend main-deposit"},
		{map[string]any{"instrumentId": instrument}, "second-dividend main-dividend"},
		{map[string]any{"from": day(5), "to": day(3)}, "second-dividend main-dividend"},
		{map[string]any{"accountId": second.ID.String(), "instrumentId": instrument, "from": day(3)}, "second-dividend"},
	} {
		apitest.Equal(t, fmt.Sprint("the probe's transactions by ", f.filter), strings.Join(keys(ownRows(t, c, "probe", f.filter)), " "), f.want)
	}
	apitest.Equal(t, "the other plugin's transactions", strings.Join(keys(ownRows(t, c, "other", map[string]any{})), " "), "main-deposit")

	// Its own: an update, then the same again, a duplicate; the key again for another update is refused.
	raised := income(main, day(5), "12.35")
	update := updateOp("raise/"+mainDividend.ID+"/"+mainDividend.UpdatedAt, mainDividend.ID, raised)
	if got := mustCommit(t, c, "probe", false, update).Results[0].Transaction; got == nil || got.Amount.Amount != "12.35" ||
		got.UserModified || got.Key != "main-dividend" {
		t.Fatalf("the update answered %+v, want the dividend corrected, still its own", got)
	}
	mustCommit(t, c, "probe", true, update)
	raised["amount"] = map[string]any{"amount": "99", "currency": "EUR"}
	refused(t, c, "probe", 0, "key_reused", updateOp(update["key"].(string), mainDividend.ID, raised))

	// Not its own: the user's, another plugin's, and another owner's.
	refused(t, c, "probe", 0, "not_own", updateOp("u1", users.ID, apitest.DepositBody(main, day(10), "1", "EUR")))
	refused(t, c, "probe", 0, "not_own", deleteOp("d1", users.ID))
	refused(t, c, "probe", 0, "not_own", deleteOp("d2", othersRow))
	eve := user(t, srv, "Eve")
	apitest.SetTimeZone(t, eve, "Europe/Budapest")
	enable(t, eve, "probe")
	refused(t, eve, "probe", 0, "not_found", deleteOp("d3", mainDeposit.ID))
	apitest.Equal(t, "Eve's probe's rows", len(ownRows(t, eve, "probe", map[string]any{})), 0)

	// The owner edits the plugin's deposit: it is marked so, the plugin can neither update nor delete it, and a create
	// under its key is a duplicate that answers it as the owner left it.
	c.Want("PATCH", "/api/v1/transactions/"+mainDeposit.ID,
		map[string]any{"amount": map[string]any{"amount": "501", "currency": "EUR"}}, http.StatusOK)
	rows := ownRows(t, c, "probe", map[string]any{"accountId": main.ID.String(), "to": day(9)})
	if len(rows) != 1 || !rows[0].UserModified || rows[0].Amount.Amount != "501" {
		t.Fatalf("the edited deposit lists as %+v, want it user-modified", rows)
	}
	refused(t, c, "probe", 0, "user_modified", updateOp("u2", mainDeposit.ID, apitest.DepositBody(main, day(9), "600", "EUR")))
	refused(t, c, "probe", 0, "user_modified", deleteOp("d4", mainDeposit.ID))
	again := mustCommit(t, c, "probe", true, createOp("main-deposit", apitest.DepositBody(main, day(9), "600", "EUR")))
	if got := again.Results[0].Transaction; got == nil || got.ID != mainDeposit.ID || got.Amount.Amount != "501" || !got.UserModified {
		t.Errorf("a create under the edited row's key answered %+v, want that row as the owner left it", got)
	}

	// A delete that the cash guard refuses, as the user's would be: the user spent the plugin's deposit.
	apitest.PostTransaction(t, c, apitest.Entry("withdrawal", second, nil, day(0), "150", "EUR", ""))
	secondDeposit := written.Results[3].Transaction.ID
	if r := refused(t, c, "probe", 0, "insufficient_cash", deleteOp("delete/"+secondDeposit, secondDeposit)); !strings.Contains(r.Reason, "Not enough cash") {
		t.Errorf("the guard's reason = %q", r.Reason)
	}

	// Its own delete, then the same again, a duplicate.
	mustCommit(t, c, "probe", false, deleteOp("delete/"+mainDividend.ID, mainDividend.ID))
	mustCommit(t, c, "probe", true, deleteOp("delete/"+mainDividend.ID, mainDividend.ID))
	apitest.Equal(t, "the probe's rows in Main after the delete", strings.Join(keys(ownRows(t, c, "probe", map[string]any{"accountId": main.ID.String()})), " "), "main-deposit")
	apitest.Equal(t, "Main's rows", len(apitest.Transactions(t, c, "/api/v1/transactions?accountId="+main.ID.String())), 3)
}

// batchJob runs the probe's job (job, such as "probe.refresh", of the plugin in folder) as c's user, committing ops
// as one batch, and returns the batch's answer.
func batchJob(t *testing.T, c *client, folder, job string, ops ...map[string]any) batchAnswer {
	t.Helper()
	return probeJob[batchAnswer](t, c, folder, job, "call batch", map[string]any{"operations": ops})
}

// A batch is the owner's of the call that sends it. An owner job's batch writes that owner's ledger; a system job's
// call is for no owner, so it has no ledger, and its batch writes only the plugin's shared documents, which no other
// call's batch may write.
func TestABatchIsBoundToItsCallsOwnerAndSharedDocumentsComeOnlyFromSystemJobs(t *testing.T) {
	t.Parallel()
	folder := probeWithJobs(t, map[string]any{"refresh": map[string]any{"scope": "system"}, "mine": map[string]any{"scope": "owner"}})
	editManifest(t, folder, func(m map[string]any) {
		m["collections"] = map[string]any{"catalog": catalog, "coupons": coupons}
	})
	_, c := startWithProbe(t)
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	a := apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "Treasury"), "Bonds", "HUF")
	enable(t, c, "probe")
	series := putOp("catalog", "2030/I", `{"series": "2030/I", "rate": "6.75", "maturity": "2030-10-22"}`)

	if a := batchJob(t, c, folder, "probe.refresh", series); a.Refused != nil || len(a.Results) != 1 || a.Results[0].Duplicate {
		t.Fatalf("the system job's batch = %+v (refused %+v), want the shared document written", a, a.Refused)
	}
	if g := getDocument(t, c, "probe", "catalog", "2030/I"); !g.Found {
		t.Error("Adam does not read the shared document the system job's batch wrote")
	}
	// A document write has no key: the same write again puts the document again, the last one winning.
	raised := `{"series": "2030/I", "rate": "6.80", "maturity": "2030-10-22"}`
	if a := batchJob(t, c, folder, "probe.refresh", putOp("catalog", "2030/I", raised)); a.Refused != nil || len(a.Results) != 1 {
		t.Errorf("the system job's batch again = %+v, want the document written again", a)
	}
	if g := getDocument(t, c, "probe", "catalog", "2030/I"); !g.Found || !sameJSON(t, g.Document, []byte(raised)) {
		t.Errorf("the shared document after its second put = %+v, want the last one", g)
	}
	for _, op := range []map[string]any{createOp("deposit", apitest.DepositBody(a, today, "100", "HUF")), deleteOp("delete", "0190f2a4-0000-7000-8000-000000000000")} {
		if got := batchJob(t, c, folder, "probe.refresh", op); got.Refused == nil || got.Refused.Code != "no_owner" {
			t.Errorf("the system job's batch %v = %+v (refused %+v), want no_owner", op, got, got.Refused)
		}
	}
	if got := batchJob(t, c, folder, "probe.refresh", putOp("coupons", "c1", `{"series": "2030/I"}`)); got.Refused == nil ||
		got.Refused.Code != "storage" || !strings.Contains(got.Refused.Reason, "no owner's documents") {
		t.Errorf("the system job's batch putting an owner's document = %+v, want it refused", got.Refused)
	}

	if r := refused(t, c, "probe", 0, "storage", putOp("catalog", "2031/I",
		`{"series": "2031/I", "rate": "7", "maturity": "2031-10-22"}`)); !strings.Contains(r.Reason, systemJobsOnly) {
		t.Errorf("a route's batch putting a shared document = %+v, want %q", r, systemJobsOnly)
	}
	got := batchJob(t, c, folder, "probe.mine", createOp("deposit", apitest.DepositBody(a, today, "100", "HUF")),
		putOp("coupons", "c1", `{"series": "2030/I"}`))
	if got.Refused != nil || len(got.Results) != 2 || got.Results[0].Transaction == nil {
		t.Fatalf("the owner job's batch = %+v (refused %+v), want both written", got, got.Refused)
	}
	if rows := apitest.Transactions(t, c, "/api/v1/transactions"); len(rows) != 1 || rows[0].Source != "probe" || rows[0].ID != got.Results[0].Transaction.ID {
		t.Errorf("after the owner job's batch Adam's ledger holds %+v, want its deposit", rows)
	}
}

// outcomes are the results of a, each "deleted" (deletedByOwner, with no transaction), "dup" or "new", space-separated;
// it fails the test when a was refused.
func outcomes(t *testing.T, a batchAnswer) string {
	t.Helper()
	if a.Refused != nil {
		t.Fatalf("the batch was refused: %+v", a.Refused)
	}
	var out []string
	for _, r := range a.Results {
		switch {
		case r.DeletedByOwner && !r.Duplicate && r.Transaction == nil:
			out = append(out, "deleted")
		case r.DeletedByOwner:
			out = append(out, fmt.Sprintf("deleted but %+v", r))
		case r.Duplicate:
			out = append(out, "dup")
		default:
			out = append(out, "new")
		}
	}
	return strings.Join(out, " ")
}

// A row a plugin wrote that the owner deletes stays deleted (decided by the owner, 2026-11-22): a create under its key
// by that plugin for that owner writes nothing and answers deletedByOwner, every time, while the batch's other
// operations are written. So does one the owner edited before deleting it, and one the owner deleted with its account
// or its portfolio. Only the owner's delete counts: the plugin's own delete of its row leaves the key free. Another
// plugin, or another owner, under the same key writes its row.
func TestACreateUnderTheKeyOfARowTheOwnerDeletedWritesNothing(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	probeWithCollections(t, dir, "probe", map[string]any{})
	probeWithCollections(t, dir, "other", map[string]any{})
	srv, c := start(t)
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	b := apitest.AddBrokerage(t, c, "Treasury")
	main, closing := apitest.AddAccount(t, c, b, "Main", "EUR"), apitest.AddAccount(t, c, b, "Closing", "EUR")
	p := apitest.AddPortfolio(t, c, "Bonds", "EUR")
	enable(t, c, "probe")
	enable(t, c, "other")
	day := func(n int) string { return mustParse(t, today).AddDate(0, 0, -n).Format(time.DateOnly) }
	dep := func(a api.Account, n int, amount string) map[string]any {
		return apitest.DepositBody(a, day(n), amount, "EUR")
	}
	labelled := dep(main, 6, "60")
	labelled["portfolioId"] = p.ID.String()
	creates := []map[string]any{createOp("dep/1", dep(main, 5, "100")), createOp("dep/2", dep(main, 4, "200")),
		createOp("dep/3", dep(main, 3, "300")), createOp("closing/1", dep(closing, 2, "50")), createOp("portfolio/1", labelled)}
	written := mustCommit(t, c, "probe", false, creates...)
	id := func(i int) string { return written.Results[i].Transaction.ID }

	// Adam deletes dep/1, edits dep/2 and then deletes it, and deletes Closing and the portfolio with their rows; the
	// plugin deletes dep/3 itself.
	c.Want("PATCH", "/api/v1/transactions/"+id(1),
		map[string]any{"amount": map[string]any{"amount": "201", "currency": "EUR"}}, http.StatusOK)
	for _, i := range []int{0, 1} {
		c.Want("DELETE", "/api/v1/transactions/"+id(i), nil, http.StatusNoContent)
	}
	c.Want("DELETE", "/api/v1/accounts/"+closing.ID.String(), api.AccountDelete{Password: new(apitest.Password)}, http.StatusNoContent)
	apitest.DeletePortfolio(t, c, p, map[string]any{"password": apitest.Password, "transactions": "delete"})
	mustCommit(t, c, "probe", false, deleteOp("delete/"+id(2), id(2)))

	again := append(slices.Clone(creates), createOp("dep/4", dep(main, 1, "400")))
	apitest.Equal(t, "the creates again", outcomes(t, commit(t, c, "probe", again...)), "deleted deleted new deleted deleted new")
	apitest.Equal(t, "the probe's rows", strings.Join(keys(ownRows(t, c, "probe", map[string]any{})), " "), "dep/4 dep/3")
	apitest.Equal(t, "the same batch once more", outcomes(t, commit(t, c, "probe", again...)), "deleted deleted dup deleted deleted dup")
	apitest.WantCash(t, c, "/api/v1/cash", main.ID.String()+" EUR 700.00")

	// Another plugin, and another owner, under the same key.
	apitest.Equal(t, "the other plugin's create under dep/1", outcomes(t, commit(t, c, "other", createOp("dep/1", dep(main, 5, "100")))), "new")
	eve := user(t, srv, "Eve")
	apitest.SetTimeZone(t, eve, "Europe/Budapest")
	evesAccount := apitest.AddAccount(t, eve, apitest.AddBrokerage(t, eve, "Bank"), "Everyday", "EUR")
	enable(t, eve, "probe")
	apitest.Equal(t, "the probe's create under dep/1 for Eve", outcomes(t, commit(t, eve, "probe", createOp("dep/1", apitest.DepositBody(evesAccount, day(5), "100", "EUR")))), "new")
	apitest.WantCash(t, c, "/api/v1/cash", main.ID.String()+" EUR 800.00")
}

// mustParse is the date day, YYYY-MM-DD.
func mustParse(t *testing.T, day string) time.Time {
	t.Helper()
	d, err := time.Parse(time.DateOnly, day)
	if err != nil {
		t.Fatal(err)
	}
	return d
}
