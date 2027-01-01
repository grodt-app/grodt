package batch

import (
	"context"
	"fmt"
	"reflect"
	"testing"
	"time"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/wire"
)

// TestCheckOwnTransactions checks the rules of a plugin's page request of its own transactions, a function of values:
// its limit, from 1 to 1000, its ids and its dates, and the filter it picks.
func TestCheckOwnTransactions(t *testing.T) {
	t.Parallel()
	account := uuid.MustParse("019a0000-0000-7000-8000-000000000001")
	instrument := uuid.MustParse("019a0000-0000-7000-8000-000000000003")
	tests := []struct {
		name string
		req  wire.TransactionsRequest
		want ledger.Filter
		err  string
	}{
		{"a page with no filters", wire.TransactionsRequest{Limit: 500}, ledger.Filter{}, ""},
		{"a page of one row", wire.TransactionsRequest{Limit: 1}, ledger.Filter{}, ""},
		{"a page of a thousand rows", wire.TransactionsRequest{Limit: 1000}, ledger.Filter{}, ""},
		{"a limit below one", wire.TransactionsRequest{Limit: 0}, ledger.Filter{}, "ledger: the limit must be from 1 to 1000, not 0"},
		{"a negative limit", wire.TransactionsRequest{Limit: -1}, ledger.Filter{}, "ledger: the limit must be from 1 to 1000, not -1"},
		{"a limit above a thousand", wire.TransactionsRequest{Limit: 1001}, ledger.Filter{},
			"ledger: the limit must be from 1 to 1000, not 1001"},
		{
			name: "an account",
			req:  wire.TransactionsRequest{TransactionFilter: sdk.TransactionFilter{AccountID: account.String()}, Limit: 500},
			want: ledger.Filter{Scope: ledger.Scope{AccountID: &account}},
		},
		{
			name: "an instrument",
			req:  wire.TransactionsRequest{TransactionFilter: sdk.TransactionFilter{InstrumentID: instrument.String()}, Limit: 500},
			want: ledger.Filter{InstrumentID: &instrument},
		},
		{
			name: "a period from and to",
			req:  wire.TransactionsRequest{TransactionFilter: sdk.TransactionFilter{From: "2026-01-01", To: "2026-01-31"}, Limit: 500},
			want: ledger.Filter{From: "2026-01-01", To: "2026-01-31"},
		},
		{"an account that is not an id", wire.TransactionsRequest{TransactionFilter: sdk.TransactionFilter{AccountID: "not-an-id"}, Limit: 500},
			ledger.Filter{}, `ledger: accountId "not-an-id" is not an id`},
		{"an instrument that is not an id", wire.TransactionsRequest{TransactionFilter: sdk.TransactionFilter{InstrumentID: "not-an-id"}, Limit: 500},
			ledger.Filter{}, `ledger: instrumentId "not-an-id" is not an id`},
		{"a from that is not a date", wire.TransactionsRequest{TransactionFilter: sdk.TransactionFilter{From: "2026-02-30"}, Limit: 500},
			ledger.Filter{}, `ledger: from "2026-02-30" is not a date as YYYY-MM-DD`},
		{"a to that is not a date", wire.TransactionsRequest{TransactionFilter: sdk.TransactionFilter{To: "yesterday"}, Limit: 500},
			ledger.Filter{}, `ledger: to "yesterday" is not a date as YYYY-MM-DD`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got, err := CheckOwnTransactions(tt.req)
			if tt.err != "" {
				if err == nil || err.Error() != tt.err {
					t.Fatalf("CheckOwnTransactions = %v, want %q", err, tt.err)
				}
				return
			}
			if err != nil {
				t.Fatalf("CheckOwnTransactions = %v, want it taken", err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("filter %+v, want %+v", got, tt.want)
			}
		})
	}
}

// precheck holds the rules of a batch's operations that need no transaction: an unknown one, a document write with a
// key, and a transaction write whose key is not one or is used twice.
func TestPrecheck(t *testing.T) {
	ledger := wire.BatchOperation{Op: "updateTransaction", Key: "update/1"}
	cases := []struct {
		name string
		ops  []wire.BatchOperation
		code string
		at   int
	}{
		{"a transaction write with its key", []wire.BatchOperation{ledger}, "", 0},
		{"a document write with no key", []wire.BatchOperation{{Op: "putDocument", Collection: "c", DocumentKey: "k"}}, "", 0},
		{"a document write with a key", []wire.BatchOperation{{Op: "putDocument", Key: "k", Collection: "c"}}, "invalid", 0},
		{"a document delete with a key", []wire.BatchOperation{{Op: "deleteDocument", Key: "k", Collection: "c"}}, "invalid", 0},
		{"no operation", []wire.BatchOperation{{Op: "move"}}, "invalid", 0},
		{"no key", []wire.BatchOperation{{Op: "updateTransaction"}}, "invalid", 0},
		{"two transaction writes under one key", []wire.BatchOperation{ledger, ledger}, "key_reused", 1},
		{"a key used again after document writes", []wire.BatchOperation{{Op: "putDocument", Collection: "c"}, ledger, ledger}, "key_reused", 2},
	}
	for _, c := range cases {
		got := precheck(c.ops)
		switch {
		case c.code == "" && got != nil:
			t.Errorf("%s: refused at %d with %q, want it taken", c.name, got.Operation, got.Code)
		case c.code != "" && (got == nil || got.Code != c.code || got.Operation != c.at):
			t.Errorf("%s: refused %+v, want %q at %d", c.name, got, c.code, c.at)
		}
	}
}

// Prune removes the keys of the batch operations not sent for KeepDays days, at most PruneBatch of them at a time, and
// leaves the newer ones: 2,500 old keys take three calls, as the batch-keys job's run does, and the newer stay.
func TestPruneRemovesOldKeysInBatchesOf1000(t *testing.T) {
	d := dbtest.Open(t)
	ctx := context.Background()
	now := time.Now()
	old, fresh := now.AddDate(0, 0, -KeepDays-1), now.AddDate(0, 0, -1)
	if err := db.BeginFunc(ctx, d, func(tx *db.Tx) error {
		for _, rows := range []struct {
			prefix string
			count  int
			used   time.Time
		}{{"old", 2500, old}, {"new", 3, fresh}} {
			for i := 1; i <= rows.count; i++ {
				if _, err := tx.Exec(ctx, `INSERT INTO plugin_batch_operations (plugin_id, owner_id, key, digest, created_at, used_at)
					VALUES ('probe', NULL, $1, 'digest', $2, $3)`, fmt.Sprintf("%s/%d", rows.prefix, i), now, rows.used); err != nil {
					return err
				}
			}
		}
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	for i, want := range []int64{1000, 1000, 500, 0} {
		pruned, err := Prune(ctx, d, time.Now())
		if err != nil {
			t.Fatalf("Prune %d: %v", i+1, err)
		}
		if pruned != want {
			t.Errorf("Prune %d removed %d keys, want %d", i+1, pruned, want)
		}
	}
	var left int
	if err := d.QueryRow(ctx, "SELECT count(*) FROM plugin_batch_operations WHERE key LIKE 'new/%'").Scan(&left); err != nil || left != 3 {
		t.Errorf("%d newer keys are left (%v), want 3", left, err)
	}
}

// TestABatchIgnoresANoteAndAnswersNone checks that a plugin's create and update carrying a note commit, and that
// the answered rows carry no note.
func TestABatchIgnoresANoteAndAnswersNone(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	l := ledger.New(d)
	owner := dbtest.Adam
	b := Binding{Plugin: "probe", Owner: &owner, Today: "2026-01-31"}
	amount := sdk.Money{Amount: decimal.RequireFromString("10"), Currency: "EUR"}
	req := wire.NewTransaction{Type: "deposit", AccountID: dbtest.AdamMain.String(), Date: "2026-01-15", Amount: &amount,
		//lint:ignore SA1019 the batch must be shown to ignore a note a plugin still sends
		Note: "Coupon"}
	answer, err := Run(ctx, d, l, b, []wire.BatchOperation{{Op: "createTransaction", Key: "create/1", Transaction: &req}}, time.Now())
	if err != nil || answer.Refused != nil || len(answer.Results) != 1 || answer.Results[0].Transaction == nil {
		t.Fatalf("create batch = %+v, %v; want one created row", answer, err)
	}
	//lint:ignore SA1019 the batch must be shown to ignore a note a plugin still sends
	note := answer.Results[0].Transaction.Note
	if note != "" {
		t.Errorf("created row note = %q, want none", note)
	}
	created := answer.Results[0].Transaction
	edit := wire.NewTransaction{Type: created.Type, AccountID: created.AccountID, Date: created.Date,
		Amount: &created.Amount, Settlement: created.Settlement,
		//lint:ignore SA1019 the batch must be shown to ignore a note a plugin still sends
		Note: "Coupon"}
	answer, err = Run(ctx, d, l, b, []wire.BatchOperation{
		{Op: "updateTransaction", Key: "update/1", ID: created.ID, Transaction: &edit},
	}, time.Now())
	if err != nil || answer.Refused != nil || len(answer.Results) != 1 || answer.Results[0].Transaction == nil {
		t.Fatalf("update batch = %+v, %v; want one updated row", answer, err)
	}
	//lint:ignore SA1019 the batch must be shown to ignore a note a plugin still sends
	note = answer.Results[0].Transaction.Note
	if note != "" {
		t.Errorf("updated row note = %q, want none", note)
	}
}
