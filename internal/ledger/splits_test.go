package ledger_test

import (
	"errors"
	"testing"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/splits"
)

func TestTheQuantityGuardCountsSplits(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T, reverse bool) (*db.DB, *ledger.Ledger) {
		t.Helper()
		d := dbtest.Seed(t)
		l := ledgerOf(t, d)
		if reverse {
			mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "80", "1200", ledger.SettlementExternal))
			addUserSplit(t, d, dbtest.VWCE, "2024-06-10", 1, 8)
		} else {
			mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "10", "1200", ledger.SettlementExternal))
			addUserSplit(t, d, dbtest.VWCE, "2024-06-10", 10, 1)
		}
		return d, l
	}

	t.Run("a forward split's new units cover a sale on its day", func(t *testing.T) {
		t.Parallel()
		_, l := setup(t, false)
		mustCreate(t, l, sell(dbtest.AdamMain, nil, "2024-06-10", dbtest.VWCE, "100", "120", ledger.SettlementExternal))
	})
	t.Run("Held counts the split before and after the sale", func(t *testing.T) {
		t.Parallel()
		d, l := setup(t, false)
		held, err := ledger.Held(ctx, d, dbtest.Adam)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := held[dbtest.VWCE], decimal.NewFromInt(100); !got.Equal(want) {
			t.Errorf("Held before the sale = %s, want %s", got, want)
		}
		mustCreate(t, l, sell(dbtest.AdamMain, nil, "2024-06-10", dbtest.VWCE, "100", "120", ledger.SettlementExternal))
		held, err = ledger.Held(ctx, d, dbtest.Adam)
		if err != nil {
			t.Fatal(err)
		}
		if got := held[dbtest.VWCE]; !got.IsZero() {
			t.Errorf("Held after the sale = %s, want 0", got)
		}
	})
	t.Run("an oversell of one is refused", func(t *testing.T) {
		t.Parallel()
		_, l := setup(t, false)
		_, err := l.Create(ctx, dbtest.Adam, today, "", sell(dbtest.AdamMain, nil, "2024-06-10", dbtest.VWCE, "101", "120", ledger.SettlementExternal))
		wantShortfall(t, err, units(dbtest.AdamMain, nil, "2024-06-10", "1"))
	})
	t.Run("a reverse split holds 10 of 80", func(t *testing.T) {
		t.Parallel()
		d, _ := setup(t, true)
		held, err := ledger.Held(ctx, d, dbtest.Adam)
		if err != nil {
			t.Fatal(err)
		}
		if got, want := held[dbtest.VWCE], decimal.NewFromInt(10); !got.Equal(want) {
			t.Errorf("Held = %s, want %s", got, want)
		}
	})
	t.Run("a reverse split's sale of 20 is refused short 10", func(t *testing.T) {
		t.Parallel()
		_, l := setup(t, true)
		_, err := l.Create(ctx, dbtest.Adam, today, "", sell(dbtest.AdamMain, nil, "2024-07-03", dbtest.VWCE, "20", "120", ledger.SettlementExternal))
		wantShortfall(t, err, units(dbtest.AdamMain, nil, "2024-07-03", "10"))
	})
}

func TestDeletingABuyAfterASplitIsRefused(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	bought := mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "10", "1200", ledger.SettlementExternal))
	addUserSplit(t, d, dbtest.VWCE, "2024-06-10", 10, 1)
	mustCreate(t, l, sell(dbtest.AdamMain, nil, "2024-07-03", dbtest.VWCE, "50", "120", ledger.SettlementExternal))
	err := l.Delete(ctx, dbtest.Adam, bought.ID)
	wantShortfall(t, err, units(dbtest.AdamMain, nil, "2024-07-03", "50"))
}

func TestASplitWhoseCountingWouldGoBelowZero(t *testing.T) {
	t.Parallel()
	setup := func(t *testing.T) (*db.DB, *ledger.Ledger) {
		t.Helper()
		d := dbtest.Seed(t)
		l := ledgerOf(t, d)
		mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "80", "1200", ledger.SettlementExternal))
		mustCreate(t, l, sell(dbtest.AdamMain, nil, "2024-07-03", dbtest.VWCE, "80", "120", ledger.SettlementExternal))
		addUserSplit(t, d, dbtest.VWCE, "2024-06-10", 1, 8)
		return d, l
	}
	t.Run("Held is 0", func(t *testing.T) {
		t.Parallel()
		d, _ := setup(t)
		held, err := ledger.Held(ctx, d, dbtest.Adam)
		if err != nil {
			t.Fatal(err)
		}
		if got := held[dbtest.VWCE]; !got.IsZero() {
			t.Errorf("Held = %s, want 0", got)
		}
	})
	t.Run("a new buy passes", func(t *testing.T) {
		t.Parallel()
		_, l := setup(t)
		mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-08-01", dbtest.VWCE, "1", "12", ledger.SettlementExternal))
	})
	t.Run("a sale of 1 is refused", func(t *testing.T) {
		t.Parallel()
		_, l := setup(t)
		_, err := l.Create(ctx, dbtest.Adam, today, "", sell(dbtest.AdamMain, nil, "2024-08-01", dbtest.VWCE, "1", "12", ledger.SettlementExternal))
		wantShortfall(t, err, units(dbtest.AdamMain, nil, "2024-08-01", "1"))
	})
}

func TestTwoAccountsAreTwoPositionsWithASplit(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "10", "1200", ledger.SettlementExternal))
	addUserSplit(t, d, dbtest.VWCE, "2024-06-10", 10, 1)
	_, err := l.Create(ctx, dbtest.Adam, today, "", sell(dbtest.AdamDollars, nil, "2024-07-03", dbtest.VWCE, "100", "120", ledger.SettlementExternal))
	wantShortfall(t, err, units(dbtest.AdamDollars, nil, "2024-07-03", "100"))
}

func TestCashShortfallComesFirstWithASplit(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	bought := mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "10", "1200", ledger.SettlementExternal))
	addUserSplit(t, d, dbtest.VWCE, "2024-06-10", 10, 1)
	mustCreate(t, l, sell(dbtest.AdamMain, nil, "2024-07-03", dbtest.VWCE, "50", "120", ledger.SettlementExternal))
	_, err := l.Update(ctx, dbtest.Adam, bought.ID, today, api.TransactionUpdate{
		Date: ptr("2024-08-01"), Settlement: ptr(ledger.SettlementCash),
	})
	wantShortfall(t, err, cash(dbtest.AdamMain, nil, "2024-08-01", "12000"))
}

// addUserSplit adds an applied user split of instrument on date with ratio n:o to d and returns it.
func addUserSplit(t *testing.T, d *db.DB, instrument uuid.UUID, date string, n, o int64) splits.Split {
	t.Helper()
	s, err := splits.Add(ctx, d, instrument, date, n, o, clock)
	if err != nil {
		t.Fatalf("adding the split of %s on %s: %v", instrument, date, err)
	}
	return s
}

// wantShortfall fails t unless err is a *ledger.Shortfall with want's group, day and quantity or cash.
func wantShortfall(t *testing.T, err error, want *ledger.Shortfall) {
	t.Helper()
	var short *ledger.Shortfall
	if !errors.As(err, &short) {
		t.Fatalf("the refusal = %v, want a shortfall %+v", err, want)
	}
	if short.AccountID != want.AccountID || !sameUUID(short.PortfolioID, want.PortfolioID) ||
		short.Date != want.Date || !sameUUID(short.InstrumentID, want.InstrumentID) {
		t.Errorf("shortfall = %+v, want %+v", short, want)
	}
	if (want.Amount == nil) != (short.Amount == nil) || (want.Quantity == nil) != (short.Quantity == nil) {
		t.Errorf("shortfall = %+v, want %+v", short, want)
		return
	}
	if want.Amount != nil && (!short.Amount.Amount.Equal(want.Amount.Amount) || short.Amount.Currency != want.Amount.Currency) {
		t.Errorf("shortfall amount = %+v, want %+v", short.Amount, want.Amount)
	}
	if want.Quantity != nil && !short.Quantity.Equal(*want.Quantity) {
		t.Errorf("shortfall quantity = %s, want %s", short.Quantity, want.Quantity)
	}
}
