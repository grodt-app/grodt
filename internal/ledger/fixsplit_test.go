package ledger_test

import (
	"errors"
	"reflect"
	"testing"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/ledger"
)

func TestFixSplitAdjustsATrade(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	traded(t, d)
	addQuote(t, d, "2024-05-10", "1208.88")
	l := ledgerOf(t, d)
	req := buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "100", "120.89", ledger.SettlementExternal)
	req.Fees, req.Amount = dec("1"), money("12089", "EUR")
	bought := mustCreate(t, l, req)
	split := addUserSplit(t, d, dbtest.VWCE, "2024-06-10", 10, 1)

	n, err := l.FixSplit(ctx, dbtest.Adam, split.ID, today)
	if err != nil || n != 1 {
		t.Fatalf("FixSplit() = %d, %v; want 1, nil", n, err)
	}
	got, err := l.Get(ctx, dbtest.Adam, bought.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Quantity == nil || !got.Quantity.Equal(decimal.RequireFromString("10")) {
		t.Errorf("quantity = %v, want 10", got.Quantity)
	}
	if got.Price == nil || !got.Price.Equal(decimal.RequireFromString("1208.9")) {
		t.Errorf("price = %v, want 1208.9", got.Price)
	}
	if !got.Amount.Amount.Equal(decimal.RequireFromString("12089")) || got.Amount.Currency != "EUR" {
		t.Errorf("amount = %+v, want EUR 12089", got.Amount)
	}
	if got.Fees == nil || !got.Fees.Equal(decimal.RequireFromString("1")) {
		t.Errorf("fees = %v, want 1", got.Fees)
	}
	if got.Date != bought.Date || got.AccountID != bought.AccountID || got.Settlement != bought.Settlement {
		t.Errorf("row = %+v, want the date, account and settlement unchanged", got)
	}
	if !got.CreatedAt.Equal(bought.CreatedAt) {
		t.Errorf("created_at = %v, want %v", got.CreatedAt, bought.CreatedAt)
	}
	if !got.UpdatedAt.Equal(clock) {
		t.Errorf("updated_at = %v, want %v", got.UpdatedAt, clock)
	}
	if n, err := l.FixSplit(ctx, dbtest.Adam, split.ID, today); err != nil || n != 0 {
		t.Errorf("the second FixSplit() = %d, %v; want 0, nil", n, err)
	}
}

func TestFixSplitChangesOnlyAdjustedRows(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	traded(t, d)
	addQuote(t, d, "2024-05-10", "1208.88")
	l := ledgerOf(t, d)
	first := mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "10", "120.89", ledger.SettlementExternal))
	second := mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "20", "120.89", ledger.SettlementExternal))
	normal := mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "5", "1208.88", ledger.SettlementExternal))
	split := addUserSplit(t, d, dbtest.VWCE, "2024-06-10", 10, 1)

	n, err := l.FixSplit(ctx, dbtest.Adam, split.ID, today)
	if err != nil || n != 2 {
		t.Fatalf("FixSplit() = %d, %v; want 2, nil", n, err)
	}
	for _, tt := range []struct {
		id       uuid.UUID
		quantity string
		price    string
	}{
		{first.ID, "1", "1208.9"},
		{second.ID, "2", "1208.9"},
	} {
		got, err := l.Get(ctx, dbtest.Adam, tt.id)
		if err != nil {
			t.Fatal(err)
		}
		if got.Quantity == nil || !got.Quantity.Equal(decimal.RequireFromString(tt.quantity)) ||
			got.Price == nil || !got.Price.Equal(decimal.RequireFromString(tt.price)) {
			t.Errorf("row %s = %s @ %v, want %s @ %s", tt.id, got.Quantity, got.Price, tt.quantity, tt.price)
		}
	}
	got, err := l.Get(ctx, dbtest.Adam, normal.ID)
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(got, normal) {
		t.Errorf("the normal row = %+v, want it unchanged: %+v", got, normal)
	}
}

func TestFixSplitOfMultipleSplits(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	traded(t, d)
	addQuote(t, d, "2021-07-19", "751.19")
	l := ledgerOf(t, d)
	bought := mustCreate(t, l, buy(dbtest.AdamMain, nil, "2021-07-19", dbtest.VWCE, "40", "18.78", ledger.SettlementExternal))
	addUserSplit(t, d, dbtest.VWCE, "2021-07-20", 4, 1)
	split := addUserSplit(t, d, dbtest.VWCE, "2021-07-21", 10, 1)

	n, err := l.FixSplit(ctx, dbtest.Adam, split.ID, today)
	if err != nil || n != 1 {
		t.Fatalf("FixSplit() = %d, %v; want 1, nil", n, err)
	}
	got, err := l.Get(ctx, dbtest.Adam, bought.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Quantity == nil || !got.Quantity.Equal(decimal.RequireFromString("1")) ||
		got.Price == nil || !got.Price.Equal(decimal.RequireFromString("751.2")) {
		t.Errorf("row = %v @ %v, want 1 @ 751.2", got.Quantity, got.Price)
	}
	if !got.Amount.Amount.Equal(decimal.RequireFromString("751.2")) {
		t.Errorf("amount = %s, want 751.2", got.Amount.Amount)
	}
}

func TestFixSplitChangesBothRowsOfAUnitTransfer(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	traded(t, d)
	addQuote(t, d, "2024-05-01", "1208.88")
	addQuote(t, d, "2024-05-10", "1208.88")
	l := ledgerOf(t, d)
	mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-01", dbtest.VWCE, "100", "120.89", ledger.SettlementExternal))
	pair := mustTransfer(t, l, unitsTransfer(place(dbtest.AdamMain, nil), place(dbtest.AdamDollars, nil),
		"2024-05-10", dbtest.VWCE, "40", "120.89"))
	split := addUserSplit(t, d, dbtest.VWCE, "2024-06-10", 10, 1)

	n, err := l.FixSplit(ctx, dbtest.Adam, split.ID, today)
	if err != nil || n != 3 {
		t.Fatalf("FixSplit() = %d, %v; want 3, nil", n, err)
	}
	for _, row := range []api.Transaction{pair.Out, pair.In} {
		got, err := l.Get(ctx, dbtest.Adam, row.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Quantity == nil || !got.Quantity.Equal(decimal.RequireFromString("4")) ||
			got.Price == nil || !got.Price.Equal(decimal.RequireFromString("1208.9")) {
			t.Errorf("transfer row %s = %v @ %v, want 4 @ 1208.9", row.ID, got.Quantity, got.Price)
		}
		if got.TransferID == nil || *got.TransferID != *row.TransferID {
			t.Errorf("transfer row %s lost its transfer id", row.ID)
		}
	}
}

func TestFixSplitDeletesAPriceZeroBuy(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "10", "1200", ledger.SettlementExternal))
	added := mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-06-10", dbtest.VWCE, "90", "0", ledger.SettlementExternal))
	split := addUserSplit(t, d, dbtest.VWCE, "2024-06-10", 10, 1)

	n, err := l.FixSplit(ctx, dbtest.Adam, split.ID, today)
	if err != nil || n != 1 {
		t.Fatalf("FixSplit() = %d, %v; want 1, nil", n, err)
	}
	if _, err := l.Get(ctx, dbtest.Adam, added.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("Get(the price-0 buy) = %v, want ErrNotFound", err)
	}
	held, err := ledger.Held(ctx, d, dbtest.Adam)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := held[dbtest.VWCE], decimal.NewFromInt(100); !got.Equal(want) {
		t.Errorf("Held = %s, want %s", got, want)
	}
	if n, err := l.FixSplit(ctx, dbtest.Adam, split.ID, today); err != nil || n != 0 {
		t.Errorf("the second FixSplit() = %d, %v; want 0, nil", n, err)
	}
}

func TestFixSplitDeletesAPriceZeroReverseSale(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "80", "1200", ledger.SettlementExternal))
	split := addUserSplit(t, d, dbtest.VWCE, "2024-06-10", 1, 8)
	added := mustCreate(t, l, sell(dbtest.AdamMain, nil, "2024-06-10", dbtest.VWCE, "70", "0", ledger.SettlementExternal))

	n, err := l.FixSplit(ctx, dbtest.Adam, split.ID, today)
	if err != nil || n != 1 {
		t.Fatalf("FixSplit() = %d, %v; want 1, nil", n, err)
	}
	if _, err := l.Get(ctx, dbtest.Adam, added.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("Get(the price-0 sale) = %v, want ErrNotFound", err)
	}
	held, err := ledger.Held(ctx, d, dbtest.Adam)
	if err != nil {
		t.Fatal(err)
	}
	if got, want := held[dbtest.VWCE], decimal.NewFromInt(10); !got.Equal(want) {
		t.Errorf("Held = %s, want %s", got, want)
	}
	if n, err := l.FixSplit(ctx, dbtest.Adam, split.ID, today); err != nil || n != 0 {
		t.Errorf("the second FixSplit() = %d, %v; want 0, nil", n, err)
	}
}

func TestFixSplitRefusesAFixThatLeavesALaterSaleShort(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	traded(t, d)
	addQuote(t, d, "2024-05-10", "1208.88")
	l := ledgerOf(t, d)
	adjusted := mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "100", "120.89", ledger.SettlementExternal))
	mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "10", "1208.88", ledger.SettlementExternal))
	split := addUserSplit(t, d, dbtest.VWCE, "2024-06-10", 10, 1)
	mustCreate(t, l, sell(dbtest.AdamMain, nil, "2024-07-03", dbtest.VWCE, "500", "121", ledger.SettlementExternal))
	before := allRows(t, l)

	_, err := l.FixSplit(ctx, dbtest.Adam, split.ID, today)
	wantShortfall(t, err, units(dbtest.AdamMain, nil, "2024-07-03", "300"))
	got, err := l.Get(ctx, dbtest.Adam, adjusted.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Quantity == nil || !got.Quantity.Equal(decimal.RequireFromString("100")) ||
		got.Price == nil || !got.Price.Equal(decimal.RequireFromString("120.89")) {
		t.Errorf("the adjusted row = %v @ %v, want 100 @ 120.89 unchanged", got.Quantity, got.Price)
	}
	if after := allRows(t, l); !reflect.DeepEqual(after, before) {
		t.Errorf("after the refusal the rows changed, want them unchanged")
	}
}

func TestFixSplitNotFound(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	if n, err := l.FixSplit(ctx, dbtest.Adam, uuid.NewV7(), today); n != 0 || !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("FixSplit(unknown) = %d, %v; want 0, ErrNotFound", n, err)
	}
}

func TestFixSplitMarksAPluginsRowUserModified(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	traded(t, d)
	addQuote(t, d, "2024-05-10", "1208.88")
	l := ledgerOf(t, d)
	const plugin = "test.plugin"
	if err := l.Write(ctx, dbtest.Adam, plugin, func(w *ledger.Writer) error {
		_, _, err := w.Create(ctx, today, "", buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "100", "120.89", ledger.SettlementExternal))
		return err
	}); err != nil {
		t.Fatal(err)
	}
	split := addUserSplit(t, d, dbtest.VWCE, "2024-06-10", 10, 1)
	if n, err := l.FixSplit(ctx, dbtest.Adam, split.ID, today); err != nil || n != 1 {
		t.Fatalf("FixSplit() = %d, %v; want 1, nil", n, err)
	}
	owned, _, err := l.Own(ctx, dbtest.Adam, plugin, ledger.Filter{}, "", 10)
	if err != nil {
		t.Fatal(err)
	}
	if len(owned) != 1 || !owned[0].UserModified {
		t.Errorf("the plugin's rows = %+v, want the fixed row user-modified", owned)
	}
	if !owned[0].UpdatedAt.Equal(clock) {
		t.Errorf("updated_at = %v, want %v", owned[0].UpdatedAt, clock)
	}
}

// traded makes instrument's quotes the closes as traded, so the split rules read them.
func traded(t *testing.T, d *db.DB) {
	t.Helper()
	dbtest.Exec(t, d, "INSERT INTO instrument_prices (instrument_id, as_traded) VALUES ($1, 1)", dbtest.VWCE)
}

// addQuote inserts a quote of VWCE on date at price into d.
func addQuote(t *testing.T, d *db.DB, date, price string) {
	t.Helper()
	dbtest.Exec(t, d, `INSERT INTO quotes (instrument_id, date, price, provider_id, fetched_at)
		VALUES ($1, $2, $3, 'test.fake', '2026-02-01T00:00:00.000000Z')`, dbtest.VWCE, date, price)
}
