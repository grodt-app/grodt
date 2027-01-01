package splits

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/dbtest"
)

func TestDecided(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	now := time.Date(2026, 1, 25, 12, 0, 0, 0, time.UTC)

	makeRow := func(date, change, price string) Row {
		return Row{ID: uuid.NewV7(), Account: dbtest.AdamMain, Date: date, Change: dec(change), Price: ptrDec(price)}
	}
	rows := map[uuid.UUID][]Row{dbtest.VWCE: {makeRow("2026-01-05", "10", "10")}}

	got, err := Decided(ctx, d, dbtest.Adam, rows)
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 0 {
		t.Fatalf("Decided with no splits = %v, want an empty map", got)
	}

	dbtest.Exec(t, d, "INSERT INTO instrument_prices (instrument_id, as_traded) VALUES ($1, 1)", dbtest.VWCE)
	split, err := Add(ctx, d, dbtest.VWCE, "2026-01-20", 10, 1, now)
	if err != nil {
		t.Fatal(err)
	}

	adamRows := map[uuid.UUID][]Row{dbtest.VWCE: {makeRow("2026-01-05", "10", "10")}}
	got, err = Decided(ctx, d, dbtest.Adam, adamRows)
	if err != nil {
		t.Fatal(err)
	}
	adam := got[dbtest.VWCE]
	if len(adam.Splits) != 1 || adam.Splits[0].ID != split.ID {
		t.Fatalf("Adam's splits = %+v, want the split %s", adam.Splits, split.ID)
	}
	if got := adam.Decision.Standing[split.ID]; got != Adjusted {
		t.Errorf("Adam's split stands %q, want %q", got, Adjusted)
	}

	eveNormal := map[uuid.UUID][]Row{dbtest.VWCE: {makeRow("2026-01-05", "10", "100")}}
	got, err = Decided(ctx, d, dbtest.Eve, eveNormal)
	if err != nil {
		t.Fatal(err)
	}
	if got := got[dbtest.VWCE].Decision.Standing[split.ID]; got != Counts {
		t.Errorf("Eve's normal trade stands %q, want %q", got, Counts)
	}

	eveRows := map[uuid.UUID][]Row{dbtest.VWCE: {makeRow("2026-01-05", "10", "10")}}
	got, err = Decided(ctx, d, dbtest.Eve, eveRows)
	if err != nil {
		t.Fatal(err)
	}
	if got := got[dbtest.VWCE].Decision.Standing[split.ID]; got != Adjusted {
		t.Fatalf("Eve's adjusted trade stands %q, want %q", got, Adjusted)
	}
	if err := Keep(ctx, d, dbtest.Adam, split.ID); err != nil {
		t.Fatal(err)
	}
	got, err = Decided(ctx, d, dbtest.Adam, adamRows)
	if err != nil {
		t.Fatal(err)
	}
	if got := got[dbtest.VWCE].Decision.Standing[split.ID]; got != Counts {
		t.Errorf("Adam's kept split stands %q, want %q", got, Counts)
	}
	if !got[dbtest.VWCE].Kept[split.ID] {
		t.Errorf("Adam's kept map = %v, want the split kept", got[dbtest.VWCE].Kept)
	}
	got, err = Decided(ctx, d, dbtest.Eve, eveRows)
	if err != nil {
		t.Fatal(err)
	}
	if got := got[dbtest.VWCE].Decision.Standing[split.ID]; got != Adjusted {
		t.Errorf("Eve's split after Adam kept it stands %q, want %q", got, Adjusted)
	}
	if got[dbtest.VWCE].Kept[split.ID] {
		t.Errorf("Eve's kept map = %v, want it empty", got[dbtest.VWCE].Kept)
	}
}

func TestListed(t *testing.T) {
	t.Parallel()
	split := func(date string) Split {
		return Split{ID: uuid.NewV7(), Date: date, New: 10, Old: 1, Status: Applied}
	}
	history := func(list ...Split) History {
		standing := map[uuid.UUID]Standing{}
		for _, s := range list {
			standing[s.ID] = Counts
		}
		return History{Splits: list, Decision: Decision{Standing: standing}}
	}
	row := func(date, change string) Row {
		return Row{ID: uuid.NewV7(), Account: uuid.NewV7(), Date: date, Change: dec(change)}
	}
	ids := func(list []Split) []uuid.UUID {
		out := make([]uuid.UUID, len(list))
		for i, s := range list {
			out[i] = s.ID
		}
		return out
	}
	same := func(got, want []uuid.UUID) bool {
		if len(got) != len(want) {
			return false
		}
		for i := range got {
			if got[i] != want[i] {
				return false
			}
		}
		return true
	}

	before, onBuy, afterSold := split("2024-01-15"), split("2024-02-01"), split("2024-03-15")
	h := history(before, onBuy, afterSold)
	rows := []Row{row("2024-02-01", "10"), row("2024-03-01", "-10")}
	if got := ids(h.Listed(rows)); len(got) != 0 {
		t.Errorf("Listed = %v before the first buy, on its day or after everything was sold, want none", got)
	}

	whileFlat, held, afterRebuy := split("2024-03-15"), split("2024-04-15"), split("2024-05-01")
	h = history(whileFlat, held, afterRebuy)
	rows = []Row{row("2024-02-01", "10"), row("2024-03-01", "-10"), row("2024-04-01", "10")}
	want := []uuid.UUID{afterRebuy.ID, held.ID}
	if got := ids(h.Listed(rows)); !same(got, want) {
		t.Errorf("Listed = %v, want %v (the newest first, not the split while flat)", got, want)
	}
}

func TestHistoryReadsWithItsSplits(t *testing.T) {
	t.Parallel()
	account := uuid.NewV7()
	split := appliedSplit("2024-06-10", 10, 1)
	rows := []Row{
		{ID: uuid.NewV7(), Account: account, Date: "2024-05-10", Change: dec("10")},
		{ID: uuid.NewV7(), Account: account, Date: "2024-07-03", Change: dec("-5")},
	}
	h := History{Splits: []Split{split}, Decision: Decision{Standing: map[uuid.UUID]Standing{split.ID: Counts}}}
	if got, want := h.Total(rows, ""), dec("95"); !got.Equal(want) {
		t.Errorf("History.Total = %s, want %s", got, want)
	}
	if got, want := h.Price(dec("100"), "2024-05-10", "2024-06-10"), dec("10"); !got.Equal(want) {
		t.Errorf("History.Price = %s, want %s", got, want)
	}
	if got, want := h.TradePrice(dec("100"), "2024-05-10", "2024-06-10"), dec("10"); !got.Equal(want) {
		t.Errorf("History.TradePrice = %s, want %s", got, want)
	}

	var zero History
	if got, want := zero.Total(rows, ""), dec("5"); !got.Equal(want) {
		t.Errorf("zero History.Total = %s, want %s", got, want)
	}
	if got, want := zero.Price(dec("100"), "2024-05-10", "2024-06-10"), dec("100"); !got.Equal(want) {
		t.Errorf("zero History.Price = %s, want %s", got, want)
	}
	if got, want := zero.TradePrice(dec("100"), "2024-05-10", "2024-06-10"), dec("100"); !got.Equal(want) {
		t.Errorf("zero History.TradePrice = %s, want %s", got, want)
	}
}
