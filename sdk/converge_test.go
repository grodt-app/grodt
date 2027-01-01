package sdk

import (
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/sdk/wire"
)

// The converge function's matching, diffing and batching, against a core faked by commit: pure logic with many cases.
// What the core does with the writes is proven by the acceptance tests (acceptance/converge_test.go).

const (
	account = "0190f2a4-0000-7000-8000-00000000000a"
	today   = "2026-11-22"
)

var updated = time.Date(2026, 11, 20, 8, 0, 0, 123456000, time.UTC)

func d(s string) *decimal.Decimal { return new(decimal.RequireFromString(s)) }

// coupon is an income of amount HUF into account's cash on date.
func coupon(date, amount string) NewTransaction {
	return NewTransaction{Type: "income", AccountID: account, Date: date,
		Amount: &Money{Amount: decimal.RequireFromString(amount), Currency: "HUF"}, Settlement: "cash"}
}

// posted is the row t as the core lists it, written under key as id.
func posted(id, key string, t NewTransaction) Transaction {
	p := Transaction{ID: id, Key: key, Type: t.Type, AccountID: t.AccountID, PortfolioID: t.PortfolioID, Date: t.Date,
		InstrumentID: t.InstrumentID, Quantity: t.Quantity, Price: t.Price, Fees: t.Fees, Settlement: t.Settlement,
		UpdatedAt: updated}
	if t.Amount != nil {
		p.Amount = *t.Amount
	}
	if p.Settlement == "" {
		p.Settlement = "cash"
	}
	return p
}

// written is a write as the fake core saw it: its operation and key, and the row's id for an update or a delete.
func written(op wire.BatchOperation) string {
	if op.Op == "createTransaction" {
		return "create " + op.Key
	}
	return strings.TrimSuffix(op.Op, "Transaction") + " " + op.ID + " " + op.Key
}

func TestPlanMatchesExpectedRowsToPostedOnesByKey(t *testing.T) {
	edited := posted("e", "coupon/e", coupon("2026-11-01", "100"))
	edited.UserModified = true
	dropped := posted("e2", "coupon/e2", coupon("2026-11-01", "100")) // edited, and no longer expected
	dropped.UserModified = true
	ours := []Transaction{
		posted("same", "coupon/same", coupon("2026-11-02", "100")),
		posted("raised", "coupon/raised", coupon("2026-11-03", "100")),
		posted("gone", "coupon/gone", coupon("2026-11-04", "100")),
		edited,
		dropped,
		posted("buy", "buy/1", NewTransaction{Type: "buy", AccountID: account, Date: "2026-11-01"}), // not under the prefix
		posted("later", "coupon/later", coupon("2026-11-05", "100")),
	}
	expected := []Expected{
		{"coupon/new", coupon("2026-11-06", "50")},
		{"coupon/same", coupon("2026-11-02", "100.00")},
		{"coupon/raised", coupon("2026-11-03", "101")},
		{"coupon/e", coupon("2026-11-01", "999")},
		{"coupon/later", coupon("2026-11-23", "100")},
		{"coupon/tomorrow", coupon("2026-11-23", "7")},
	}
	writes, out, err := plan("coupon/", today, expected, ours)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, w := range writes {
		got = append(got, written(w.op))
	}
	want := []string{
		"create coupon/new",
		"update raised converge/update/raised/2026-11-20T08:00:00.123456Z",
		"delete gone converge/delete/gone",
		"delete later converge/delete/later",
	}
	if !slices.Equal(got, want) {
		t.Errorf("the writes = %q, want %q", got, want)
	}
	if out.Edited != 2 || out.NotYet != 2 || out.Created+out.Updated+out.Deleted+len(out.Refused) != 0 {
		t.Errorf("the plan's counts = %+v, want 2 edited and 2 not yet", out)
	}
	if u := writes[1].op.Transaction; u == nil || !u.Amount.Amount.Equal(decimal.NewFromInt(101)) || writes[1].row != "coupon/raised" {
		t.Errorf("the update = %+v, want the expected row under its key", writes[1])
	}
}

func TestPlanUpdatesOnlyWhatAnUpdateWouldChange(t *testing.T) {
	instrument := "0190f2a4-0000-7000-8000-0000000000bb"
	buy := NewTransaction{Type: "buy", AccountID: account, Date: "2026-11-02", InstrumentID: instrument,
		Quantity: d("10"), Price: d("99.5"), Settlement: "cash"}
	base := posted("p", "k/1", buy)
	base.Amount = Money{Amount: decimal.RequireFromString("995"), Currency: "HUF"} // computed by the core
	for _, c := range []struct {
		name   string
		change func(t *NewTransaction)
		update bool
	}{
		{"nothing", func(*NewTransaction) {}, false},
		{"ids in capitals", func(t *NewTransaction) {
			t.AccountID, t.InstrumentID = strings.ToUpper(t.AccountID), strings.ToUpper(t.InstrumentID)
		}, false},
		{"the same decimals written otherwise", func(t *NewTransaction) { t.Quantity, t.Price = d("10.000"), d("99.50") }, false},
		{"no amount, which the core computes", func(t *NewTransaction) { t.Amount = nil }, false},
		{"no settlement, which the core keeps", func(t *NewTransaction) { t.Settlement = "" }, false},
		//lint:ignore SA1019 the case must be shown to ignore a note a plugin still sends
		{"a note, which Grodt no longer keeps", func(t *NewTransaction) { t.Note = " Bought " }, false},
		{"the type", func(t *NewTransaction) { t.Type = "sell" }, true},
		{"the date", func(t *NewTransaction) { t.Date = "2026-11-03" }, true},
		{"the account", func(t *NewTransaction) { t.AccountID = "0190f2a4-0000-7000-8000-00000000000c" }, true},
		{"the portfolio", func(t *NewTransaction) { t.PortfolioID = "0190f2a4-0000-7000-8000-00000000000d" }, true},
		{"the instrument", func(t *NewTransaction) { t.InstrumentID = "" }, true},
		{"the quantity", func(t *NewTransaction) { t.Quantity = d("11") }, true},
		{"the price", func(t *NewTransaction) { t.Price = nil }, true},
		{"the fees", func(t *NewTransaction) { t.Fees = d("1") }, true},
		{"the amount", func(t *NewTransaction) { t.Amount = &Money{Amount: decimal.RequireFromString("996"), Currency: "HUF"} }, true},
		{"the amount's currency", func(t *NewTransaction) { t.Amount = &Money{Amount: decimal.RequireFromString("995"), Currency: "EUR"} }, true},
		{"the settlement", func(t *NewTransaction) { t.Settlement = "external" }, true},
	} {
		t.Run(c.name, func(t *testing.T) {
			e := buy
			c.change(&e)
			writes, _, err := plan("k/", today, []Expected{{"k/1", e}}, []Transaction{base})
			if err != nil {
				t.Fatal(err)
			}
			if got := len(writes) == 1 && writes[0].op.Op == "updateTransaction"; got != c.update || len(writes) > 1 {
				t.Errorf("the writes = %+v, want an update: %v", writes, c.update)
			}
		})
	}
}

func TestPlanRefusesWhatWouldWriteOutsideItsRows(t *testing.T) {
	for _, c := range []struct {
		name, prefix string
		expected     []Expected
		want         string
	}{
		{"no prefix", "", []Expected{{"a", coupon(today, "1")}}, "a prefix"},
		{"a key outside the prefix", "coupon/", []Expected{{"buy/1", coupon(today, "1")}}, `"buy/1" does not start with`},
		{"a key twice", "coupon/", []Expected{{"coupon/1", coupon(today, "1")}, {"coupon/1", coupon(today, "2")}}, `"coupon/1" twice`},
	} {
		t.Run(c.name, func(t *testing.T) {
			if _, _, err := plan(c.prefix, today, c.expected, nil); err == nil || !strings.Contains(err.Error(), c.want) {
				t.Errorf("the plan's error = %v, want one saying %s", err, c.want)
			}
		})
	}
}

// fakeCore commits batches as the core does, all or nothing: refuse says what refuses an operation, given the keys
// of the operations committed so far, "" for none. A create under a key of deleted, a row the owner deleted, writes
// nothing and is answered DeletedByOwner. It records each batch's keys.
type fakeCore struct {
	refuse    func(op wire.BatchOperation, committed map[string]bool) (code string)
	committed map[string]bool
	deleted   map[string]bool
	batches   [][]string
}

func (f *fakeCore) commit(b *Batch) ([]Result, error) {
	var keys []string
	for _, op := range b.ops {
		keys = append(keys, op.Key)
	}
	f.batches = append(f.batches, keys)
	if f.committed == nil {
		f.committed = map[string]bool{}
	}
	for i, op := range b.ops {
		if code := f.refuse(op, f.committed); code != "" {
			return nil, &Refusal{Operation: i, Key: op.Key, Code: code, Reason: "Refused: " + op.Key + "."}
		}
	}
	results := make([]Result, len(b.ops))
	for i, op := range b.ops {
		if op.Op == "createTransaction" && f.deleted[op.Key] {
			results[i].DeletedByOwner = true
			continue
		}
		results[i].Duplicate = f.committed[op.Key]
		f.committed[op.Key] = true
	}
	return results, nil
}

func creates(n int) []Expected {
	var rows []Expected
	for i := range n {
		rows = append(rows, Expected{fmt.Sprintf("c/%03d", i), coupon(today, "1")})
	}
	return rows
}

func TestConvergeSendsItsWritesInBatchesOfAHundred(t *testing.T) {
	core := &fakeCore{refuse: func(wire.BatchOperation, map[string]bool) string { return "" }}
	out, err := converge("c/", today, creates(250), nil, core.commit)
	if err != nil {
		t.Fatal(err)
	}
	var sizes []int
	for _, b := range core.batches {
		sizes = append(sizes, len(b))
	}
	if !slices.Equal(sizes, []int{100, 100, 50}) || out.Created != 250 {
		t.Errorf("batches of %v, %+v, want 100, 100 and 50, all created", sizes, out)
	}
}

func TestConvergeTakesARefusedWriteOutAndSendsTheRestAgain(t *testing.T) {
	core := &fakeCore{refuse: func(op wire.BatchOperation, _ map[string]bool) string {
		if op.Key == "c/001" || op.Key == "c/150" {
			return "insufficient_cash"
		}
		return ""
	}}
	out, err := converge("c/", today, creates(200), nil, core.commit)
	if err != nil {
		t.Fatal(err)
	}
	if out.Created != 198 || len(out.Refused) != 2 ||
		out.Refused[0] != (RefusedRow{Key: "c/001", Write: "create", Code: "insufficient_cash", Reason: "Refused: c/001."}) ||
		out.Refused[1].Key != "c/150" {
		t.Errorf("the result = %+v, want 198 created and both refusals", out)
	}
	if n := len(core.batches); n != 6 { // 100 refused, 99; 100 refused, 99; each refused one alone again
		t.Errorf("%d batches, want 6: %v", n, core.batches)
	}
	if got := core.batches[1]; len(got) != 99 || slices.Contains(got, "c/001") || got[0] != "c/000" {
		t.Errorf("the batch sent again = %v, want the first without c/001", got)
	}
	if !core.committed["c/000"] || core.committed["c/001"] || !core.committed["c/199"] {
		t.Errorf("committed %v, want all but the refused ones", core.committed)
	}
}

// A write refused only because of one after it in its batch goes through when tried again alone at the end, and a
// write refused as the owner edited the row since it was listed is left as edited.
func TestConvergeTriesEachRefusedWriteAgainOnceTheOthersAreWritten(t *testing.T) {
	ours := []Transaction{
		posted("a", "c/a", coupon("2026-11-01", "100")),
		posted("b", "c/b", coupon("2026-11-02", "100")),
		posted("e", "c/e", coupon("2026-11-03", "100")),
	}
	lowerA := "converge/update/a/2026-11-20T08:00:00.123456Z"
	raiseB := "converge/update/b/2026-11-20T08:00:00.123456Z"
	core := &fakeCore{refuse: func(op wire.BatchOperation, committed map[string]bool) string {
		switch {
		case op.Key == lowerA && !committed[raiseB]:
			return "insufficient_cash"
		case op.ID == "e":
			return "user_modified"
		}
		return ""
	}}
	out, err := converge("c/", today, []Expected{
		{"c/a", coupon("2026-11-01", "50")}, {"c/b", coupon("2026-11-02", "150")}, {"c/e", coupon("2026-11-03", "1")},
	}, ours, core.commit)
	if err != nil {
		t.Fatal(err)
	}
	if out.Updated != 2 || out.Edited != 1 || len(out.Refused) != 0 {
		t.Errorf("the result = %+v, want both updates and the edited one left", out)
	}
	want := [][]string{
		{lowerA, raiseB, "converge/update/e/2026-11-20T08:00:00.123456Z"},
		{raiseB, "converge/update/e/2026-11-20T08:00:00.123456Z"},
		{raiseB},
		{lowerA},
	}
	if fmt.Sprint(core.batches) != fmt.Sprint(want) {
		t.Errorf("the batches = %v, want %v", core.batches, want)
	}
}

func TestConvergeCountsNoDuplicateAsWritten(t *testing.T) {
	core := &fakeCore{refuse: func(wire.BatchOperation, map[string]bool) string { return "" },
		committed: map[string]bool{"c/000": true}} // written by another run since this one listed its rows
	out, err := converge("c/", today, creates(2), nil, core.commit)
	if err != nil || out.Created != 1 {
		t.Errorf("the result = %+v, %v, want only the new one created", out, err)
	}
}

// A create the core answers as deleted by the owner wrote nothing: it counts as left as deleted, not as created, and is
// not sent again in the run, while the writes beside it count as they are.
func TestConvergeCountsACreateTheOwnerDeletedAsLeftDeleted(t *testing.T) {
	core := &fakeCore{refuse: func(wire.BatchOperation, map[string]bool) string { return "" },
		deleted: map[string]bool{"c/001": true, "c/003": true}}
	out, err := converge("c/", today, creates(4), nil, core.commit)
	if err != nil || out.Created != 2 || out.DeletedByOwner != 2 || len(out.Refused) != 0 {
		t.Errorf("the result = %+v, %v, want 2 created and 2 left as deleted", out, err)
	}
	if want := [][]string{{"c/000", "c/001", "c/002", "c/003"}}; fmt.Sprint(core.batches) != fmt.Sprint(want) {
		t.Errorf("the batches = %v, want one, %v", core.batches, want)
	}
}

func TestConvergedSummary(t *testing.T) {
	for _, c := range []struct {
		r    Converged
		want string
	}{
		{Converged{}, "0 created, 0 updated, 0 deleted, 0 left as edited, 0 left as deleted, 0 refused, 0 not yet"},
		{Converged{Created: 1, Updated: 2, Deleted: 3, Edited: 4, DeletedByOwner: 6, NotYet: 5, Refused: []RefusedRow{
			{Key: "c/a", Write: "update", Code: "insufficient_cash", Reason: "Not enough cash."},
			{Key: "c/b", Write: "delete", Code: "insufficient_cash", Reason: "Not enough cash either."},
		}}, "1 created, 2 updated, 3 deleted, 4 left as edited, 6 left as deleted, 2 refused, 5 not yet. " +
			"Refused: the update of c/a: Not enough cash. The deletion of c/b: Not enough cash either."},
	} {
		if got := c.r.Summary(); got != c.want {
			t.Errorf("Summary() = %q, want %q", got, c.want)
		}
	}
}

// The summary names at most five refused rows, then how many more.
func TestConvergedSummaryNamesAtMostFiveRefusedRows(t *testing.T) {
	var r Converged
	for i := range 7 {
		r.Refused = append(r.Refused, RefusedRow{Key: fmt.Sprintf("coupon/%d", i), Write: "update", Code: "insufficient_cash", Reason: "Not enough cash."})
	}
	s := r.Summary()
	if !strings.Contains(s, "coupon/4") || strings.Contains(s, "coupon/5") || !strings.HasSuffix(s, " (and 2 more)") {
		t.Errorf("summary of 7 refused rows = %q, want the first five named and \" (and 2 more)\" at the end", s)
	}
	r.Refused = r.Refused[:5]
	if s := r.Summary(); !strings.Contains(s, "coupon/4") || strings.Contains(s, "more") {
		t.Errorf("summary of 5 refused rows = %q, want all five named and nothing more", s)
	}
}
