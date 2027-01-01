package ledger_test

import (
	"errors"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/splits"
)

func TestAddSplitBothOwnersCountIt(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "10", "1200", ledger.SettlementExternal))
	createAs(t, l, dbtest.Eve, buy(dbtest.EveEveryday, nil, "2024-05-10", dbtest.VWCE, "20", "1200", ledger.SettlementExternal))

	split, err := l.AddSplit(ctx, dbtest.Adam, dbtest.VWCE, "2024-06-10", 10, 1, today)
	if err != nil {
		t.Fatalf("AddSplit() = %v", err)
	}
	if split.New != 10 || split.Old != 1 || split.Status != splits.Applied || split.Source != splits.UserSource ||
		split.Date != "2024-06-10" || split.InstrumentID != dbtest.VWCE {
		t.Errorf("AddSplit() = %+v, want an applied user split of 10:1 on 2024-06-10", split)
	}
	for _, owner := range []uuid.UUID{dbtest.Adam, dbtest.Eve} {
		if got := decisionFor(t, d, l, owner, dbtest.VWCE).Standing[split.ID]; got != splits.Counts {
			t.Errorf("the split stands %q for %s, want %q", got, owner, splits.Counts)
		}
	}
	for owner, want := range map[uuid.UUID]int64{dbtest.Adam: 100, dbtest.Eve: 200} {
		held, err := ledger.Held(ctx, d, owner)
		if err != nil {
			t.Fatal(err)
		}
		if got := held[dbtest.VWCE]; got.IntPart() != want {
			t.Errorf("Held(%s) = %s, want %d", owner, got, want)
		}
	}
}

func TestAddSplitReverseRefusesTheCallerAndWaitsForThem(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "80", "1200", ledger.SettlementExternal))
	mustCreate(t, l, sell(dbtest.AdamMain, nil, "2024-07-03", dbtest.VWCE, "80", "120", ledger.SettlementExternal))
	createAs(t, l, dbtest.Eve, buy(dbtest.EveEveryday, nil, "2024-05-10", dbtest.VWCE, "10", "1200", ledger.SettlementExternal))

	_, err := l.AddSplit(ctx, dbtest.Adam, dbtest.VWCE, "2024-06-10", 1, 8, today)
	wantShortfall(t, err, units(dbtest.AdamMain, nil, "2024-07-03", "70"))
	var short *ledger.Shortfall
	if !errors.As(err, &short) {
		t.Fatalf("AddSplit() = %v, want a *ledger.Shortfall", err)
	}
	if !short.SplitEdit {
		t.Error("the shortfall is not marked as a split edit's")
	}
	if !strings.HasSuffix(short.Error(), "Check the split, or your trades before and after it.") ||
		strings.Contains(short.Error(), "Record a buy") {
		t.Errorf("the shortfall says %q, want it to ask to check the split and the trades", short.Error())
	}
	if list := splitList(t, d, dbtest.VWCE); len(list) != 0 {
		t.Fatalf("after the refusal VWCE has %d splits, want none", len(list))
	}

	eveSplit, err := l.AddSplit(ctx, dbtest.Eve, dbtest.VWCE, "2024-06-10", 1, 8, today)
	if err != nil {
		t.Fatalf("Eve's AddSplit() = %v, want the split stored", err)
	}
	list := splitList(t, d, dbtest.VWCE)
	if len(list) != 1 || list[0].ID != eveSplit.ID {
		t.Fatalf("VWCE's splits = %+v, want Eve's split", list)
	}
	if got := decisionFor(t, d, l, dbtest.Adam, dbtest.VWCE).Standing[eveSplit.ID]; got != splits.Conflict {
		t.Errorf("the split stands %q for Adam, want %q", got, splits.Conflict)
	}
	if got := decisionFor(t, d, l, dbtest.Eve, dbtest.VWCE).Standing[eveSplit.ID]; got != splits.Counts {
		t.Errorf("the split stands %q for Eve, want %q", got, splits.Counts)
	}
}

func TestSplitEditRefusedForAnotherOwnersDependentTrade(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "10", "1200", ledger.SettlementExternal))
	createAs(t, l, dbtest.Eve, buy(dbtest.EveEveryday, nil, "2024-05-10", dbtest.VWCE, "10", "1200", ledger.SettlementExternal))
	split, err := l.AddSplit(ctx, dbtest.Adam, dbtest.VWCE, "2024-06-10", 10, 1, today)
	if err != nil {
		t.Fatal(err)
	}
	createAs(t, l, dbtest.Eve, sell(dbtest.EveEveryday, nil, "2024-07-03", dbtest.VWCE, "50", "120", ledger.SettlementExternal))

	if _, err := l.ChangeSplit(ctx, dbtest.Adam, split.ID, "2024-06-10", 2, 1, today); !errors.Is(err, ledger.ErrSplitNeeded) {
		t.Errorf("ChangeSplit to 2:1 = %v, want ErrSplitNeeded", err)
	}
	got, err := splits.Get(ctx, d, split.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.New != 10 || got.Old != 1 || got.Date != "2024-06-10" || got.Status != splits.Applied {
		t.Errorf("after the refused change the split = %+v, want 10:1 Applied on 2024-06-10", got)
	}
	if err := l.RemoveSplit(ctx, dbtest.Adam, split.ID); !errors.Is(err, ledger.ErrSplitNeeded) {
		t.Errorf("RemoveSplit() = %v, want ErrSplitNeeded", err)
	}
	if got, err = splits.Get(ctx, d, split.ID); err != nil || got.Status != splits.Applied {
		t.Errorf("after the refused remove splits.Get() = %+v, %v; want it Applied", got, err)
	}
	changed, err := l.ChangeSplit(ctx, dbtest.Adam, split.ID, "2024-06-10", 20, 1, today)
	if err != nil {
		t.Fatalf("ChangeSplit to 20:1 = %v, want it to pass", err)
	}
	if changed.New != 20 || changed.Old != 1 {
		t.Errorf("ChangeSplit to 20:1 answered %+v", changed)
	}
}

func TestRemoveSplitRefusesWhenTheCallersOwnTradesDependOnIt(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "10", "1200", ledger.SettlementExternal))
	split, err := l.AddSplit(ctx, dbtest.Adam, dbtest.VWCE, "2024-06-10", 10, 1, today)
	if err != nil {
		t.Fatal(err)
	}
	mustCreate(t, l, sell(dbtest.AdamMain, nil, "2024-07-03", dbtest.VWCE, "100", "120", ledger.SettlementExternal))
	if err := l.RemoveSplit(ctx, dbtest.Adam, split.ID); !errors.Is(err, ledger.ErrSplitNeeded) {
		t.Errorf("RemoveSplit() with the caller's own dependent sale = %v, want ErrSplitNeeded", err)
	}
	if got, err := splits.Get(ctx, d, split.ID); err != nil || got.Status != splits.Applied {
		t.Errorf("after the refused remove splits.Get() = %+v, %v; want it Applied", got, err)
	}
}

func TestRemoveReportedSplitIsUnchangedAndNotReportedAgain(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "10", "1200", ledger.SettlementExternal))
	reported := []splits.Reported{{Date: "2024-06-10", New: decimal.RequireFromString("10"), Old: decimal.RequireFromString("1")}}
	if added, err := splits.Report(ctx, d, dbtest.VWCE, "test.one", reported, clock); err != nil || added != 1 {
		t.Fatalf("Report() = %d, %v; want 1, nil", added, err)
	}
	list := splitList(t, d, dbtest.VWCE)
	if len(list) != 1 {
		t.Fatalf("VWCE's splits = %+v, want one", list)
	}
	id := list[0].ID
	if err := l.RemoveSplit(ctx, dbtest.Adam, id); err != nil {
		t.Fatalf("RemoveSplit() = %v", err)
	}
	got, err := splits.Get(ctx, d, id)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != splits.Unchanged {
		t.Errorf("the removed reported split's status = %q, want %q", got.Status, splits.Unchanged)
	}
	before := dbtest.Strings(t, d, "SELECT updated_at FROM instrument_splits WHERE id = $1", id)[0]
	l.Now = func() time.Time { return clock.Add(time.Hour) }
	if err := l.RemoveSplit(ctx, dbtest.Adam, id); err != nil {
		t.Errorf("RemoveSplit() of an Unchanged split = %v, want nil", err)
	}
	if after := dbtest.Strings(t, d, "SELECT updated_at FROM instrument_splits WHERE id = $1", id)[0]; after != before {
		t.Errorf("RemoveSplit() of an Unchanged split changed updated_at from %s to %s", before, after)
	}
	if added, err := splits.Report(ctx, d, dbtest.VWCE, "test.one", reported, clock.Add(2*time.Hour)); err != nil || added != 0 {
		t.Errorf("Report() after the remove = %d, %v; want 0, nil", added, err)
	}
	if list := splitList(t, d, dbtest.VWCE); len(list) != 1 || list[0].ID != id || list[0].Status != splits.Unchanged {
		t.Errorf("VWCE's splits after the report = %+v, want the one Unchanged split", list)
	}
}

func TestRemoveUserSplitDeletesIt(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "10", "1200", ledger.SettlementExternal))
	split, err := l.AddSplit(ctx, dbtest.Adam, dbtest.VWCE, "2024-06-10", 10, 1, today)
	if err != nil {
		t.Fatal(err)
	}
	if err := l.RemoveSplit(ctx, dbtest.Adam, split.ID); err != nil {
		t.Fatalf("RemoveSplit() = %v", err)
	}
	if _, err := splits.Get(ctx, d, split.ID); !errors.Is(err, db.ErrNoRows) {
		t.Errorf("splits.Get() after the remove = %v, want db.ErrNoRows", err)
	}
	if list := splitList(t, d, dbtest.VWCE); len(list) != 0 {
		t.Errorf("VWCE's splits = %+v, want none", list)
	}
}

func TestAddSplitStoresTheRatioReduced(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "10", "1200", ledger.SettlementExternal))
	split, err := l.AddSplit(ctx, dbtest.Adam, dbtest.VWCE, "2024-06-10", 20, 2, today)
	if err != nil {
		t.Fatal(err)
	}
	if split.New != 10 || split.Old != 1 {
		t.Errorf("AddSplit(20:2) = %d:%d, want 10:1", split.New, split.Old)
	}
	got, err := splits.Get(ctx, d, split.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.New != 10 || got.Old != 1 {
		t.Errorf("stored ratio = %d:%d, want 10:1", got.New, got.Old)
	}
}

func TestSplitEditInvalidFields(t *testing.T) {
	t.Parallel()
	cases := []struct {
		name, date  string
		n, o        int64
		field, text string
	}{
		{"no day", "", 10, 1, "date", "Use a date like 2024-06-10."},
		{"not a day", "2024-02-30", 10, 1, "date", "Use a date like 2024-06-10."},
		{"in the future", "2026-02-01", 10, 1, "date", "The date is in the future."},
		{"newUnits zero", "2024-06-10", 0, 1, "newUnits", "Use a whole number above 0."},
		{"oldUnits zero", "2024-06-10", 10, 0, "oldUnits", "Use a whole number above 0."},
		{"newUnits negative", "2024-06-10", -1, 1, "newUnits", "Use a whole number above 0."},
		{"oldUnits too big", "2024-06-10", 10, 1000001, "oldUnits", "Use a whole number above 0."},
		{"newUnits too big", "2024-06-10", 1000001, 1, "newUnits", "Use a whole number above 0."},
		{"equal", "2024-06-10", 5, 5, "newUnits", "The two numbers are the same, so nothing changes."},
	}

	t.Run("add", func(t *testing.T) {
		d := dbtest.Seed(t)
		l := ledgerOf(t, d)
		mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "10", "1200", ledger.SettlementExternal))
		for _, c := range cases {
			_, err := l.AddSplit(ctx, dbtest.Adam, dbtest.VWCE, c.date, c.n, c.o, today)
			var got ledger.Invalid
			if !errors.As(err, &got) {
				t.Errorf("%s: AddSplit() = %v, want Invalid", c.name, err)
				continue
			}
			if want := (ledger.Invalid{c.field: c.text}); !reflect.DeepEqual(got, want) {
				t.Errorf("%s: AddSplit() Invalid = %v, want %v", c.name, got, want)
			}
		}
		if list := splitList(t, d, dbtest.VWCE); len(list) != 0 {
			t.Errorf("invalid adds stored %+v, want none", list)
		}
	})

	t.Run("change", func(t *testing.T) {
		d := dbtest.Seed(t)
		l := ledgerOf(t, d)
		mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "10", "1200", ledger.SettlementExternal))
		existing, err := splits.Add(ctx, d, dbtest.VWCE, "2024-07-01", 2, 1, clock)
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range cases {
			_, err := l.ChangeSplit(ctx, dbtest.Adam, existing.ID, c.date, c.n, c.o, today)
			var got ledger.Invalid
			if !errors.As(err, &got) {
				t.Errorf("%s: ChangeSplit() = %v, want Invalid", c.name, err)
				continue
			}
			if want := (ledger.Invalid{c.field: c.text}); !reflect.DeepEqual(got, want) {
				t.Errorf("%s: ChangeSplit() Invalid = %v, want %v", c.name, got, want)
			}
		}
		got, err := splits.Get(ctx, d, existing.ID)
		if err != nil {
			t.Fatal(err)
		}
		if got.Date != "2024-07-01" || got.New != 2 || got.Old != 1 {
			t.Errorf("invalid changes left the split %+v, want 2:1 on 2024-07-01", got)
		}
	})
}

func TestSplitEditsNotFoundWhenInstrumentIsUnseenOrSplitMissing(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "10", "1200", ledger.SettlementExternal))
	split, err := l.AddSplit(ctx, dbtest.Adam, dbtest.VWCE, "2024-06-10", 10, 1, today)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := l.AddSplit(ctx, dbtest.Eve, dbtest.VWCE, "2024-07-01", 2, 1, today); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("Eve's AddSplit() = %v, want ErrNotFound", err)
	}
	if _, err := l.ChangeSplit(ctx, dbtest.Eve, split.ID, "2024-07-01", 2, 1, today); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("Eve's ChangeSplit() = %v, want ErrNotFound", err)
	}
	if err := l.RemoveSplit(ctx, dbtest.Eve, split.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("Eve's RemoveSplit() = %v, want ErrNotFound", err)
	}
	if err := l.KeepSplit(ctx, dbtest.Eve, split.ID); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("Eve's KeepSplit() = %v, want ErrNotFound", err)
	}

	unknown := uuid.NewV7()
	if _, err := l.AddSplit(ctx, dbtest.Adam, unknown, "2024-07-01", 2, 1, today); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("AddSplit(unknown instrument) = %v, want ErrNotFound", err)
	}
	if _, err := l.ChangeSplit(ctx, dbtest.Adam, unknown, "2024-07-01", 2, 1, today); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("ChangeSplit(unknown split) = %v, want ErrNotFound", err)
	}
	if err := l.RemoveSplit(ctx, dbtest.Adam, unknown); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("RemoveSplit(unknown split) = %v, want ErrNotFound", err)
	}
	if err := l.KeepSplit(ctx, dbtest.Adam, unknown); !errors.Is(err, ledger.ErrNotFound) {
		t.Errorf("KeepSplit(unknown split) = %v, want ErrNotFound", err)
	}

	list := splitList(t, d, dbtest.VWCE)
	if len(list) != 1 || list[0].ID != split.ID || list[0].New != 10 || list[0].Old != 1 || list[0].Status != splits.Applied {
		t.Errorf("VWCE's splits = %+v, want Adam's split unchanged", list)
	}
}

func TestAddSplitRefusesANonEquity(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	bond, err := l.CreateInstrument(ctx, "bond", "BND", "", "Bond", "EUR")
	if err != nil {
		t.Fatal(err)
	}
	mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", bond, "1", "100", ledger.SettlementExternal))
	_, err = l.AddSplit(ctx, dbtest.Adam, bond, "2024-06-10", 10, 1, today)
	var got ledger.Invalid
	if !errors.As(err, &got) {
		t.Fatalf("AddSplit(bond) = %v, want Invalid", err)
	}
	if want := (ledger.Invalid{"instrumentId": "Only shares and funds can split."}); !reflect.DeepEqual(got, want) {
		t.Errorf("AddSplit(bond) Invalid = %v, want %v", got, want)
	}
	if list := splitList(t, d, bond); len(list) != 0 {
		t.Errorf("the bond has splits %+v, want none", list)
	}
}

func TestSplitSameDayOnAddAndChange(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "10", "1200", ledger.SettlementExternal))
	first, err := l.AddSplit(ctx, dbtest.Adam, dbtest.VWCE, "2024-06-10", 10, 1, today)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.AddSplit(ctx, dbtest.Adam, dbtest.VWCE, "2024-06-10", 2, 1, today); !errors.Is(err, ledger.ErrSplitThatDay) {
		t.Errorf("AddSplit() on the same day = %v, want ErrSplitThatDay", err)
	}
	if _, err := l.AddSplit(ctx, dbtest.Adam, dbtest.VWCE, "2024-07-01", 2, 1, today); err != nil {
		t.Fatal(err)
	}
	if _, err := l.ChangeSplit(ctx, dbtest.Adam, first.ID, "2024-07-01", 5, 1, today); !errors.Is(err, ledger.ErrSplitThatDay) {
		t.Errorf("ChangeSplit() onto another split's day = %v, want ErrSplitThatDay", err)
	}
	got, err := splits.Get(ctx, d, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Date != "2024-06-10" || got.New != 10 || got.Old != 1 {
		t.Errorf("after the refused change the split = %+v, want 10:1 on 2024-06-10", got)
	}
}

func TestKeepSplit(t *testing.T) {
	t.Parallel()
	t.Run("a split that is not applied changes nothing", func(t *testing.T) {
		d := dbtest.Seed(t)
		l := ledgerOf(t, d)
		mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "10", "1200", ledger.SettlementExternal))
		reported := []splits.Reported{{Date: "2024-06-10", New: decimal.RequireFromString("1253"), Old: decimal.RequireFromString("1000")}}
		if added, err := splits.Report(ctx, d, dbtest.VWCE, "test.one", reported, clock); err != nil || added != 1 {
			t.Fatalf("Report() = %d, %v; want 1, nil", added, err)
		}
		list := splitList(t, d, dbtest.VWCE)
		if len(list) != 1 || list[0].Status != splits.Asking {
			t.Fatalf("VWCE's splits = %+v, want one Asking", list)
		}
		if err := l.KeepSplit(ctx, dbtest.Adam, list[0].ID); err != nil {
			t.Fatalf("KeepSplit(Asking) = %v, want nil", err)
		}
		kept, err := splits.Kept(ctx, d, dbtest.Adam)
		if err != nil {
			t.Fatal(err)
		}
		if kept[list[0].ID] {
			t.Error("KeepSplit of an Asking split kept it")
		}
		if got, err := splits.Get(ctx, d, list[0].ID); err != nil || got.Status != splits.Asking {
			t.Errorf("KeepSplit of an Asking split left %+v, %v; want it Asking", got, err)
		}
	})

	t.Run("an applied split is kept", func(t *testing.T) {
		d := dbtest.Seed(t)
		l := ledgerOf(t, d)
		mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "10", "1200", ledger.SettlementExternal))
		split, err := l.AddSplit(ctx, dbtest.Adam, dbtest.VWCE, "2024-06-10", 10, 1, today)
		if err != nil {
			t.Fatal(err)
		}
		if err := l.KeepSplit(ctx, dbtest.Adam, split.ID); err != nil {
			t.Fatalf("KeepSplit() = %v", err)
		}
		kept, err := splits.Kept(ctx, d, dbtest.Adam)
		if err != nil {
			t.Fatal(err)
		}
		if !kept[split.ID] {
			t.Error("KeepSplit of an Applied split did not keep it")
		}
	})
}

func TestKeepSplitRefusesASplitThatLeavesTheCallerShort(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	l := ledgerOf(t, d)
	traded(t, d)
	addQuote(t, d, "2024-05-10", "120")
	mustCreate(t, l, buy(dbtest.AdamMain, nil, "2024-05-10", dbtest.VWCE, "10", "960", ledger.SettlementExternal))
	split, err := splits.Add(ctx, d, dbtest.VWCE, "2024-06-10", 1, 8, clock)
	if err != nil {
		t.Fatal(err)
	}
	mustCreate(t, l, sell(dbtest.AdamMain, nil, "2024-07-03", dbtest.VWCE, "10", "960", ledger.SettlementExternal))
	if got := decisionFor(t, d, l, dbtest.Adam, dbtest.VWCE).Standing[split.ID]; got != splits.Adjusted {
		t.Fatalf("before keeping the split stands %q for Adam, want %q", got, splits.Adjusted)
	}

	err = l.KeepSplit(ctx, dbtest.Adam, split.ID)
	wantShortfall(t, err, units(dbtest.AdamMain, nil, "2024-07-03", "8.75"))
	var short *ledger.Shortfall
	if !errors.As(err, &short) {
		t.Fatalf("KeepSplit() = %v, want a *ledger.Shortfall", err)
	}
	if !short.SplitEdit {
		t.Error("the shortfall is not marked as a split edit's")
	}
	if !strings.HasSuffix(short.Error(), "Check the split, or your trades before and after it.") {
		t.Errorf("the shortfall says %q, want it to ask to check the split and the trades", short.Error())
	}
	kept, err := splits.Kept(ctx, d, dbtest.Adam)
	if err != nil {
		t.Fatal(err)
	}
	if kept[split.ID] {
		t.Error("the refused KeepSplit kept the split")
	}
	if got, err := splits.Get(ctx, d, split.ID); err != nil || got.Status != splits.Applied {
		t.Errorf("after the refused keep splits.Get() = %+v, %v; want it Applied", got, err)
	}
}

// createAs creates req in owner's ledger, and fails the test on its error.
func createAs(t *testing.T, l *ledger.Ledger, owner uuid.UUID, req api.TransactionCreate) api.Transaction {
	t.Helper()
	created, err := l.Create(ctx, owner, today, "", req)
	if err != nil {
		t.Fatalf("creating %+v for %s: %v", req, owner, err)
	}
	return created
}

// splitList is instrument's splits, ascending by date.
func splitList(t *testing.T, d *db.DB, instrument uuid.UUID) []splits.Split {
	t.Helper()
	all, err := splits.Of(ctx, d, []uuid.UUID{instrument})
	if err != nil {
		t.Fatal(err)
	}
	return all[instrument]
}

// decisionFor is how instrument's splits stand for owner of owner's unit rows, as the ledger reads them.
func decisionFor(t *testing.T, d *db.DB, l *ledger.Ledger, owner, instrument uuid.UUID) splits.Decision {
	t.Helper()
	items, _, err := l.List(ctx, owner, ledger.Filter{InstrumentID: &instrument}, "", 200)
	if err != nil {
		t.Fatal(err)
	}
	rows := ledger.SplitRows(items)[instrument]
	sort.SliceStable(rows, func(i, j int) bool {
		if rows[i].Date != rows[j].Date {
			return rows[i].Date < rows[j].Date
		}
		return rows[i].ID.String() < rows[j].ID.String()
	})
	histories, err := splits.Decided(ctx, d, owner, map[uuid.UUID][]splits.Row{instrument: rows})
	if err != nil {
		t.Fatal(err)
	}
	return histories[instrument].Decision
}
