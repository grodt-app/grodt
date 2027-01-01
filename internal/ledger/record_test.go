package ledger_test

import (
	"reflect"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/ledger"
)

// transactionItem wraps req as one item of a batch.
func transactionItem(req api.TransactionCreate) api.BatchItem {
	return api.BatchItem{Transaction: &req}
}

// transferItem wraps req as one item of a batch.
func transferItem(req api.TransferCreate) api.BatchItem {
	return api.BatchItem{Transfer: &req}
}

// TestABatchWritesAllItsItemsInOrder checks that a batch writes every item in the order given, so that a buy can
// spend the cash an exchange before it brought, and answers them in that order.
func TestABatchWritesAllItsItemsInOrder(t *testing.T) {
	t.Parallel()
	t.Run("a deposit then two buys in two accounts", func(t *testing.T) {
		t.Parallel()
		d := dbtest.Seed(t)
		l := ledgerOf(t, d)
		req := api.TransactionBatch{Items: []api.BatchItem{
			transactionItem(deposit(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-10", "1000", "EUR")),
			transactionItem(buy(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-11", dbtest.VWCE, "1", "100",
				ledger.SettlementExternal)),
			transactionItem(buy(dbtest.AdamDollars, nil, "2026-01-12", dbtest.VWCE, "2", "50",
				ledger.SettlementExternal)),
		}}
		answer, err := l.Batch(ctx, dbtest.Adam, today, "", req)
		if err != nil {
			t.Fatalf("Batch = %v, want the three items written", err)
		}
		if len(answer.Items) != 3 {
			t.Fatalf("answer has %d items, want 3", len(answer.Items))
		}
		wantTypes := []string{ledger.Deposit, ledger.Buy, ledger.Buy}
		wantAccounts := []string{dbtest.AdamMain.String(), dbtest.AdamMain.String(), dbtest.AdamDollars.String()}
		for i, item := range answer.Items {
			if item.Transaction == nil || item.Transfer != nil {
				t.Fatalf("answer item %d = %+v, want a transaction only", i, item)
			}
			if item.Transaction.Type != wantTypes[i] || item.Transaction.AccountID.String() != wantAccounts[i] {
				t.Errorf("answer item %d = %s in %s, want %s in %s", i, item.Transaction.Type,
					item.Transaction.AccountID, wantTypes[i], wantAccounts[i])
			}
			got, err := l.Get(ctx, dbtest.Adam, item.Transaction.ID)
			if err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, *item.Transaction) {
				t.Errorf("Get item %d = %+v, want the answer's row %+v", i, got, *item.Transaction)
			}
		}
		if answer.Items[0].Transaction.ID == answer.Items[1].Transaction.ID ||
			answer.Items[1].Transaction.ID == answer.Items[2].Transaction.ID ||
			answer.Items[0].Transaction.ID == answer.Items[2].Transaction.ID {
			t.Errorf("answer ids %v, want three distinct rows", idsOf([]api.Transaction{
				*answer.Items[0].Transaction, *answer.Items[1].Transaction, *answer.Items[2].Transaction}))
		}
		if rows := allRows(t, l); len(rows) != 3 {
			t.Errorf("%d rows, want 3", len(rows))
		}
	})

	t.Run("an exchange then a buy from its cash", func(t *testing.T) {
		t.Parallel()
		d := dbtest.Seed(t)
		l := ledgerOf(t, d)
		here := place(dbtest.AdamMain, &dbtest.AdamGrowth)
		mustCreate(t, l, deposit(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-10", "100000", "HUF"))
		req := api.TransactionBatch{Items: []api.BatchItem{
			transferItem(exchangeTransfer(here, here, "2026-01-15", money("100000", "HUF"), money("250", "EUR"))),
			transactionItem(buy(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-16", dbtest.VWCE, "2.5", "100",
				ledger.SettlementCash)),
		}}
		answer, err := l.Batch(ctx, dbtest.Adam, today, "", req)
		if err != nil {
			t.Fatalf("Batch = %v, want the exchange and the buy written", err)
		}
		if len(answer.Items) != 2 {
			t.Fatalf("answer has %d items, want 2", len(answer.Items))
		}
		exchange := answer.Items[0].Transfer
		if exchange == nil || answer.Items[0].Transaction != nil {
			t.Fatalf("answer item 0 = %+v, want a transfer only", answer.Items[0])
		}
		if exchange.Out.Type != ledger.TransferOut || exchange.In.Type != ledger.TransferIn {
			t.Errorf("exchange types %s and %s, want transferOut and transferIn", exchange.Out.Type, exchange.In.Type)
		}
		if exchange.Out.Amount.Currency != "HUF" || exchange.Out.Amount.Amount.String() != "100000" ||
			exchange.In.Amount.Currency != "EUR" || exchange.In.Amount.Amount.String() != "250" {
			t.Errorf("exchange amounts %s and %s, want 100000 HUF and 250 EUR", exchange.Out.Amount, exchange.In.Amount)
		}
		bought := answer.Items[1].Transaction
		if bought == nil || answer.Items[1].Transfer != nil {
			t.Fatalf("answer item 1 = %+v, want a transaction only", answer.Items[1])
		}
		if bought.Type != ledger.Buy || bought.AccountID != dbtest.AdamMain ||
			bought.Amount.Currency != "EUR" || bought.Amount.Amount.String() != "250" {
			t.Errorf("buy = %+v, want a buy of EUR 250 in Main", bought)
		}
		if got := countRows(t, d); got != "4" {
			t.Errorf("%s rows, want 4: the seed's deposit, the exchange's two and the buy", got)
		}
	})
}

// TestABatchRefusedWritesNothing checks that a batch with an item the ledger refuses writes none of its items, and
// names the item and its field.
func TestABatchRefusedWritesNothing(t *testing.T) {
	t.Parallel()
	valid := transactionItem(deposit(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-10", "1000", "EUR"))
	aboveCash := transactionItem(buy(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-10", dbtest.VWCE, "2", "100",
		ledger.SettlementCash))
	unknown := transactionItem(api.TransactionCreate{Type: ledger.Deposit, AccountID: "00000000-0000-7000-8000-00000000ffff",
		Date: "2026-01-10", Amount: money("10", "EUR")})
	both := transactionItem(deposit(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-10", "10", "EUR"))
	both.Transfer = &api.TransferCreate{From: place(dbtest.AdamMain, nil), To: place(dbtest.AdamDollars, nil),
		Date: "2026-01-10", Amount: money("10", "EUR")}
	many := make([]api.BatchItem, 201)
	for i := range many {
		many[i] = valid
	}
	tests := []struct {
		name   string
		items  []api.BatchItem
		code   string
		fields map[string]string
	}{
		{
			name: "the second item's deposit with amount 0",
			items: []api.BatchItem{valid, transactionItem(deposit(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-10",
				"0", "EUR"))},
			code:   "invalid",
			fields: map[string]string{"items.1.transaction.amount.amount": "Must be greater than zero."},
		},
		{
			name:  "a buy above the cash",
			items: []api.BatchItem{aboveCash},
			code:  "insufficient_cash",
		},
		{
			name:   "an unknown account in item 1",
			items:  []api.BatchItem{valid, unknown},
			code:   "no_such_account",
			fields: map[string]string{"items.1.transaction.accountId": "There is no such account."},
		},
		{
			name:   "no items",
			items:  nil,
			code:   "invalid",
			fields: map[string]string{"items": "Send at least one transaction."},
		},
		{
			name:   "201 items",
			items:  many,
			code:   "invalid",
			fields: map[string]string{"items": "Send at most 200 transactions at once."},
		},
		{
			name:   "items with neither and both set",
			items:  []api.BatchItem{{}, both},
			code:   "invalid",
			fields: map[string]string{"items.0": "Set either transaction or transfer.", "items.1": "Set either transaction or transfer."},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			d := dbtest.Seed(t)
			l := ledgerOf(t, d)
			before := countRows(t, d)
			_, err := l.Batch(ctx, dbtest.Adam, today, "", api.TransactionBatch{Items: tt.items})
			if err == nil {
				t.Fatal("Batch = nil, want a refusal")
			}
			r, ok := ledger.RefusalOf(err)
			if !ok {
				t.Fatalf("RefusalOf(%v) = no refusal", err)
			}
			if r.Code != tt.code {
				t.Errorf("code %q, want %q", r.Code, tt.code)
			}
			if tt.code == "insufficient_cash" {
				if len(r.Fields) != 1 || r.Fields["items.0"] == "" || r.Fields["items.0"] != r.Message {
					t.Errorf("fields %v, want items.0 to be the refusal's message %q", r.Fields, r.Message)
				}
			} else if !reflect.DeepEqual(r.Fields, tt.fields) {
				t.Errorf("fields %v, want %v", r.Fields, tt.fields)
			}
			if after := countRows(t, d); after != before || after != "0" {
				t.Errorf("%s rows after the refusal, want none: the first item was written too", after)
			}
		})
	}
}

// TestImportTakesUpTo5000Items checks that Import accepts 201 items where Batch stops at 200, and that Import refuses
// 5001 with the import message and writes nothing.
func TestImportTakesUpTo5000Items(t *testing.T) {
	t.Parallel()
	item := transactionItem(deposit(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-10", "1", "EUR"))
	items := func(n int) []api.BatchItem {
		out := make([]api.BatchItem, n)
		for i := range out {
			out[i] = item
		}
		return out
	}
	t.Run("import writes 201 items", func(t *testing.T) {
		t.Parallel()
		d := dbtest.Seed(t)
		l := ledgerOf(t, d)
		answer, err := l.Import(ctx, dbtest.Adam, today, "", api.TransactionBatch{Items: items(201)})
		if err != nil {
			t.Fatalf("Import 201 items = %v", err)
		}
		if len(answer.Items) != 201 {
			t.Errorf("answer has %d items, want 201", len(answer.Items))
		}
		if got := countRows(t, d); got != "201" {
			t.Errorf("%s rows, want 201", got)
		}
	})
	t.Run("import refuses 5001 items with the import message", func(t *testing.T) {
		t.Parallel()
		d := dbtest.Seed(t)
		l := ledgerOf(t, d)
		_, err := l.Import(ctx, dbtest.Adam, today, "", api.TransactionBatch{Items: items(5001)})
		r, ok := ledger.RefusalOf(err)
		if !ok || r.Code != "invalid" || r.Fields["items"] != "Import at most 5000 rows at once. Split the file." {
			t.Errorf("Import 5001 = %v (%+v), want invalid on items with the import message", err, r)
		}
		if got := countRows(t, d); got != "0" {
			t.Errorf("%s rows, want none", got)
		}
	})
	t.Run("batch still refuses 201 items", func(t *testing.T) {
		t.Parallel()
		d := dbtest.Seed(t)
		l := ledgerOf(t, d)
		_, err := l.Batch(ctx, dbtest.Adam, today, "", api.TransactionBatch{Items: items(201)})
		r, ok := ledger.RefusalOf(err)
		if !ok || r.Code != "invalid" || r.Fields["items"] != "Send at most 200 transactions at once." {
			t.Errorf("Batch 201 = %v (%+v), want invalid on items with the batch message", err, r)
		}
	})
}

// TestABatchRepeatedWithItsKeyWritesNothing checks that repeating a batch with the same Idempotency-Key writes
// nothing and answers the same rows.
func TestABatchRepeatedWithItsKeyWritesNothing(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	req := api.TransactionBatch{Items: []api.BatchItem{
		transactionItem(deposit(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-10", "1000", "EUR")),
		transferItem(cashTransfer(place(dbtest.AdamMain, &dbtest.AdamGrowth), place(dbtest.AdamMain, nil),
			"2026-01-15", "30", "EUR")),
	}}
	first, err := l.Batch(ctx, dbtest.Adam, today, "k", req)
	if err != nil {
		t.Fatalf("first Batch = %v", err)
	}
	if len(first.Items) != 2 || first.Items[0].Transaction == nil || first.Items[1].Transfer == nil {
		t.Fatalf("first answer = %+v, want a transaction and a transfer", first)
	}
	rows := countRows(t, d)
	second, err := l.Batch(ctx, dbtest.Adam, today, "k", req)
	if err != nil {
		t.Fatalf("second Batch = %v", err)
	}
	if len(second.Items) != 2 {
		t.Fatalf("second answer has %d items, want 2", len(second.Items))
	}
	if second.Items[0].Transaction == nil || second.Items[0].Transaction.ID != first.Items[0].Transaction.ID {
		t.Errorf("second transaction = %+v, want the first's id %s", second.Items[0].Transaction,
			first.Items[0].Transaction.ID)
	}
	if second.Items[1].Transfer == nil ||
		second.Items[1].Transfer.Out.ID != first.Items[1].Transfer.Out.ID ||
		second.Items[1].Transfer.In.ID != first.Items[1].Transfer.In.ID {
		t.Errorf("second transfer = %+v, want the first pair", second.Items[1].Transfer)
	}
	if after := countRows(t, d); after != rows {
		t.Errorf("%s rows after the repeat, want %s", after, rows)
	}
	if rows != "3" {
		t.Errorf("%s rows after the first batch, want 3: the deposit and the transfer's pair", rows)
	}
}
