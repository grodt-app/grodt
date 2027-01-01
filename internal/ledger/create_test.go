package ledger_test

import (
	"errors"
	"reflect"
	"testing"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/ledger"
)

// TestADepositIsStoredAndReadBack checks that Create stores a deposit with every field, and Get reads it back as it
// was created.
func TestADepositIsStoredAndReadBack(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	req := deposit(dbtest.AdamMain, &dbtest.AdamGrowth, "2026-01-02", "100", "EUR")

	created, err := l.Create(ctx, dbtest.Adam, today, "", req)
	if err != nil {
		t.Fatal(err)
	}
	if created.ID == (uuid.UUID{}) || created.AccountID != dbtest.AdamMain || created.PortfolioID == nil ||
		*created.PortfolioID != dbtest.AdamGrowth || created.Type != ledger.Deposit || created.Date != "2026-01-02" ||
		!created.Amount.Amount.Equal(decimal.RequireFromString("100")) || created.Amount.Currency != "EUR" ||
		created.Settlement != ledger.SettlementCash || created.Source != ledger.User ||
		created.InstrumentID != nil || created.Quantity != nil ||
		created.Price != nil || created.Fees != nil || created.TransferID != nil || created.Counterpart != nil ||
		created.CreatedAt.IsZero() || !created.UpdatedAt.Equal(created.CreatedAt) {
		t.Errorf("created %+v, want a cash deposit by the user of EUR 100 on 2026-01-02 in Growth", created)
	}

	got, err := l.Get(ctx, dbtest.Adam, created.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, created) {
		t.Errorf("Get = %+v, want the created row %+v", got, created)
	}
}

// TestAmountsAreStoredExactly checks that an amount keeps its exact decimal value through the store, with the values
// that binary floating point cannot: 0.1 + 0.2 and twenty significant digits.
func TestAmountsAreStoredExactly(t *testing.T) {
	t.Parallel()
	for _, amount := range []string{"0.10", "0.20", "99999999999999999999.12345678", "0.87654322", "0.00000001"} {
		t.Run(amount, func(t *testing.T) {
			t.Parallel()
			d := dbtest.Seed(t)
			l := ledgerOf(t, d)
			created := mustCreate(t, l, deposit(dbtest.AdamMain, nil, "2026-01-02", amount, "USD"))
			want := decimal.RequireFromString(amount)
			if !created.Amount.Amount.Equal(want) || created.Amount.Amount.String() != want.String() {
				t.Errorf("stored %s, want %s exactly", created.Amount.Amount, want)
			}
			got, err := l.Get(ctx, dbtest.Adam, created.ID)
			if err != nil {
				t.Fatal(err)
			}
			if !got.Amount.Amount.Equal(want) || got.Amount.Amount.String() != want.String() {
				t.Errorf("read back %s, want %s exactly", got.Amount.Amount, want)
			}
		})
	}
}

// TestARepeatedIdempotencyKeyReturnsTheFirstRow checks that a second create under a key creates nothing, answers the
// first transaction whatever its body says, and that ByKey finds it.
func TestARepeatedIdempotencyKeyReturnsTheFirstRow(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	first := mustCreateAs(t, l, "retry-1", deposit(dbtest.AdamMain, nil, "2026-01-02", "10", "EUR"))

	// The key decides, whatever the body: the retry answers the first transaction.
	again, err := l.Create(ctx, dbtest.Adam, today, "retry-1", deposit(dbtest.AdamMain, nil, "2026-01-02", "99", "USD"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again, first) {
		t.Errorf("the repeat = %+v, want the first %+v", again, first)
	}
	if got := countRows(t, d); got != "1" {
		t.Errorf("%s rows after the repeat, want 1", got)
	}

	var byKey api.Transaction
	var found bool
	if err := l.Write(ctx, dbtest.Adam, ledger.User, func(w *ledger.Writer) error {
		var err error
		byKey, found, err = w.ByKey(ctx, "retry-1")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	if !found || !reflect.DeepEqual(byKey, first) {
		t.Errorf("ByKey = %+v, %v; want the first %+v", byKey, found, first)
	}
}

// TestATransferIdempotencyKeyReturnsTheFirstPair checks that a second transfer under a key writes nothing and answers
// the first pair, and that a key a plain transaction took is no transfer's.
func TestATransferIdempotencyKeyReturnsTheFirstPair(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	mustCreate(t, l, deposit(dbtest.AdamMain, nil, "2026-01-10", "100", "EUR"))
	req := cashTransfer(place(dbtest.AdamMain, nil), place(dbtest.AdamDollars, nil), "2026-01-15", "10", "EUR")

	first, err := l.Transfer(ctx, dbtest.Adam, today, "t-1", req)
	if err != nil {
		t.Fatal(err)
	}
	again, err := l.Transfer(ctx, dbtest.Adam, today, "t-1", req)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(again, first) {
		t.Errorf("the repeated transfer = %+v, want the first pair %+v", again, first)
	}
	if got := countRows(t, d); got != "3" { // the deposit and the pair
		t.Errorf("%s rows after the repeat, want 3", got)
	}

	// A key a plain transaction took is no transfer's.
	mustCreateAs(t, l, "d-1", deposit(dbtest.AdamMain, nil, "2026-01-10", "1", "EUR"))
	if _, err := l.Transfer(ctx, dbtest.Adam, today, "d-1", req); !errors.Is(err, ledger.ErrKeyTaken) {
		t.Errorf("a transfer under a plain transaction's key = %v, want ErrKeyTaken", err)
	}
	if got := countRows(t, d); got != "4" {
		t.Errorf("%s rows after the refusal, want 4", got)
	}
}

// TestARefusedWriteLeavesNoRow checks that a write a guard refuses changes nothing: a withdrawal with no cash to cover
// it leaves no row and no key.
func TestARefusedWriteLeavesNoRow(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)

	_, err := l.Create(ctx, dbtest.Adam, today, "w-1", withdrawal(dbtest.AdamMain, nil, "2026-01-10", "10", "EUR"))
	var short *ledger.Shortfall
	if !errors.As(err, &short) {
		t.Fatalf("Create = %v, want the cash guard's shortfall", err)
	}
	if short.AccountID != dbtest.AdamMain || short.PortfolioID != nil || short.Date != "2026-01-10" ||
		short.Amount == nil || short.Amount.Currency != "EUR" || !short.Amount.Amount.Equal(decimal.RequireFromString("10")) {
		t.Errorf("shortfall %+v, want EUR 10 short in Main without a portfolio at the end of 2026-01-10", short)
	}
	if got := countRows(t, d); got != "0" {
		t.Errorf("%s rows after the refused write, want 0", got)
	}
}
