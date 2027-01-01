package splits

import (
	"context"
	"errors"
	"testing"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
)

func TestReport(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	now := time.Date(2026, 1, 20, 12, 0, 0, 0, time.UTC)
	provider := "test.one"
	reported := []Reported{
		{Date: "2026-01-15", New: dec("1253"), Old: dec("1000")},
		{Date: "2026-01-05", New: dec("10"), Old: dec("1")},
	}
	added, err := Report(ctx, d, dbtest.VWCE, provider, reported, now)
	if err != nil || added != 2 {
		t.Fatalf("Report() = %d, %v; want 2, nil", added, err)
	}
	splits, err := Of(ctx, d, []uuid.UUID{dbtest.VWCE})
	if err != nil {
		t.Fatal(err)
	}
	list := splits[dbtest.VWCE]
	if len(list) != 2 {
		t.Fatalf("VWCE has %d splits, want 2", len(list))
	}
	first, second := list[0], list[1]
	n10, o1 := int64(10), int64(1)
	n1253, o1000 := int64(1253), int64(1000)
	date05, date15 := "2026-01-05", "2026-01-15"
	checkSplit(t, first, Split{ID: first.ID, InstrumentID: dbtest.VWCE, Date: "2026-01-05", New: 10, Old: 1,
		ReportedNew: &n10, ReportedOld: &o1, ReportedDate: &date05, Source: provider, Status: Applied})
	checkSplit(t, second, Split{ID: second.ID, InstrumentID: dbtest.VWCE, Date: "2026-01-15", New: 1253, Old: 1000,
		ReportedNew: &n1253, ReportedOld: &o1000, ReportedDate: &date15, Source: provider, Status: Asking})

	// The same again.
	added, err = Report(ctx, d, dbtest.VWCE, provider, reported, now.Add(time.Hour))
	if err != nil || added != 0 {
		t.Errorf("Report of the same splits = %d, %v; want 0, nil", added, err)
	}
	// 10:1 four days later, from another provider.
	added, err = Report(ctx, d, dbtest.VWCE, "test.two",
		[]Reported{{Date: "2026-01-09", New: dec("10"), Old: dec("1")}}, now)
	if err != nil || added != 0 {
		t.Errorf("Report four days later = %d, %v; want 0, nil", added, err)
	}
	// One after today.
	added, err = Report(ctx, d, dbtest.VWCE, "test.three",
		[]Reported{{Date: "2026-01-21", New: dec("10"), Old: dec("1")}}, now)
	if err != nil || added != 0 {
		t.Errorf("Report after today = %d, %v; want 0, nil", added, err)
	}
	// One near an Unchanged split: only the Unchanged split explains the skip.
	if err := SetUnchanged(ctx, d, second.ID, now); err != nil {
		t.Fatal(err)
	}
	added, err = Report(ctx, d, dbtest.VWCE, "test.four",
		[]Reported{{Date: "2026-01-18", New: dec("3"), Old: dec("1")}}, now)
	if err != nil || added != 0 {
		t.Errorf("Report near an Unchanged split = %d, %v; want 0, nil", added, err)
	}
	got, err := Get(ctx, d, second.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != Unchanged {
		t.Errorf("the status is %q, want %q", got.Status, Unchanged)
	}
	// The same report is stored when the Unchanged split is not there.
	without := dbtest.Seed(t)
	if added, err := Report(ctx, without, dbtest.VWCE, "test.one",
		[]Reported{{Date: "2026-01-05", New: dec("10"), Old: dec("1")}}, now); err != nil || added != 1 {
		t.Fatalf("Report on the fresh database = %d, %v; want 1, nil", added, err)
	}
	if added, err := Report(ctx, without, dbtest.VWCE, "test.four",
		[]Reported{{Date: "2026-01-18", New: dec("3"), Old: dec("1")}}, now); err != nil || added != 1 {
		t.Errorf("Report without the Unchanged split = %d, %v; want 1, nil", added, err)
	}

	// An invalid day, a ratio that is not one, and a day after today are skipped; a good one is added.
	added, err = Report(ctx, d, dbtest.AAPL, "test.one", []Reported{
		{Date: "2026-01-1", New: dec("10"), Old: dec("1")},
		{Date: "2026-01-08", New: dec("0"), Old: dec("1")},
		{Date: "2026-01-21", New: dec("10"), Old: dec("1")},
		{Date: "2026-01-09", New: dec("2"), Old: dec("1")},
	}, now)
	if err != nil || added != 1 {
		t.Errorf("Report with bad items = %d, %v; want 1, nil", added, err)
	}
}

func TestReportReportedDateAndRatio(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	now := time.Date(2026, 3, 1, 12, 0, 0, 0, time.UTC)
	if added, err := Report(ctx, d, dbtest.VWCE, "test.one",
		[]Reported{{Date: "2026-01-05", New: dec("10"), Old: dec("1")}}, now); err != nil || added != 1 {
		t.Fatalf("Report() = %d, %v; want 1, nil", added, err)
	}
	splits, err := Of(ctx, d, []uuid.UUID{dbtest.VWCE})
	if err != nil {
		t.Fatal(err)
	}
	split := splits[dbtest.VWCE][0]
	if err := Change(ctx, d, split.ID, "2026-02-20", 10, 1, now); err != nil {
		t.Fatal(err)
	}

	// Within 7 days of the reported date, though far from the corrected date.
	added, err := Report(ctx, d, dbtest.VWCE, "test.two",
		[]Reported{{Date: "2026-01-08", New: dec("3"), Old: dec("1")}}, now)
	if err != nil || added != 0 {
		t.Errorf("Report near a reported_date = %d, %v; want 0, nil", added, err)
	}
	// The same reduced ratio within 31 days of the corrected date, though far from the reported date.
	added, err = Report(ctx, d, dbtest.VWCE, "test.three",
		[]Reported{{Date: "2026-02-10", New: dec("20"), Old: dec("2")}}, now)
	if err != nil || added != 0 {
		t.Errorf("Report the same ratio within 31 days = %d, %v; want 0, nil", added, err)
	}

	// An unreduced ratio stored by Add is compared reduced too.
	unreduced := dbtest.Seed(t)
	if _, err := Add(ctx, unreduced, dbtest.VWCE, "2026-01-05", 20, 2, now); err != nil {
		t.Fatal(err)
	}
	added, err = Report(ctx, unreduced, dbtest.VWCE, "test.one",
		[]Reported{{Date: "2026-01-20", New: dec("10"), Old: dec("1")}}, now)
	if err != nil || added != 0 {
		t.Errorf("Report the same ratio as an unreduced stored one = %d, %v; want 0, nil", added, err)
	}
}

func TestReportUsesUTCToday(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	// 01:00 on 2026-01-21 at UTC+2 is 23:00 on 2026-01-20 UTC.
	now := time.Date(2026, 1, 21, 1, 0, 0, 0, time.FixedZone("UTC+2", 2*3600))
	if added, err := Report(ctx, d, dbtest.VWCE, "test.one",
		[]Reported{{Date: "2026-01-21", New: dec("10"), Old: dec("1")}}, now); err != nil || added != 0 {
		t.Errorf("Report on tomorrow in UTC = %d, %v; want 0, nil", added, err)
	}
	if added, err := Report(ctx, d, dbtest.VWCE, "test.one",
		[]Reported{{Date: "2026-01-20", New: dec("10"), Old: dec("1")}}, now); err != nil || added != 1 {
		t.Errorf("Report on today in UTC = %d, %v; want 1, nil", added, err)
	}
}

func checkSplit(t *testing.T, got, want Split) {
	t.Helper()
	if got.ID != want.ID || got.InstrumentID != want.InstrumentID || got.Date != want.Date ||
		got.New != want.New || got.Old != want.Old || got.Source != want.Source || got.Status != want.Status {
		t.Errorf("split = %+v, want %+v", got, want)
	}
	if (got.ReportedNew == nil) != (want.ReportedNew == nil) ||
		(got.ReportedNew != nil && *got.ReportedNew != *want.ReportedNew) ||
		(got.ReportedOld == nil) != (want.ReportedOld == nil) ||
		(got.ReportedOld != nil && *got.ReportedOld != *want.ReportedOld) ||
		(got.ReportedDate == nil) != (want.ReportedDate == nil) ||
		(got.ReportedDate != nil && *got.ReportedDate != *want.ReportedDate) {
		t.Errorf("split reported = %v, %v, %v; want %v, %v, %v",
			got.ReportedNew, got.ReportedOld, got.ReportedDate, want.ReportedNew, want.ReportedOld, want.ReportedDate)
	}
}

func TestAddAndSameDay(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	now := time.Date(2026, 1, 20, 12, 0, 0, 0, time.UTC)
	got, err := Add(ctx, d, dbtest.VWCE, "2026-02-10", 4, 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if got.ID == (uuid.UUID{}) || got.InstrumentID != dbtest.VWCE || got.Date != "2026-02-10" ||
		got.New != 4 || got.Old != 1 || got.ReportedNew != nil || got.ReportedOld != nil || got.ReportedDate != nil ||
		got.Source != UserSource || got.Status != Applied {
		t.Errorf("Add returned %+v, want a new user split of 4:1 on 2026-02-10", got)
	}
	if _, err := Add(ctx, d, dbtest.VWCE, "2026-02-10", 5, 1, now.Add(time.Hour)); !errors.Is(err, ErrSameDay) {
		t.Errorf("Add the same day = %v, want ErrSameDay", err)
	}
	stored, err := Get(ctx, d, got.ID)
	if err != nil {
		t.Fatal(err)
	}
	checkSplit(t, stored, got)

	if err := SetUnchanged(ctx, d, got.ID, now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	replaced, err := Add(ctx, d, dbtest.VWCE, "2026-02-10", 5, 1, now.Add(3*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if replaced.ID != got.ID || replaced.New != 5 || replaced.Old != 1 || replaced.Status != Applied ||
		replaced.Source != UserSource || replaced.ReportedNew != nil || replaced.ReportedOld != nil ||
		replaced.ReportedDate != nil {
		t.Errorf("Add over an Unchanged split = %+v, want the same split applied at 5:1", replaced)
	}
}

func TestChangeSameDay(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	now := time.Date(2026, 1, 20, 12, 0, 0, 0, time.UTC)
	first, err := Add(ctx, d, dbtest.VWCE, "2026-02-10", 4, 1, now)
	if err != nil {
		t.Fatal(err)
	}
	second, err := Add(ctx, d, dbtest.VWCE, "2026-02-15", 2, 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := SetUnchanged(ctx, d, second.ID, now); err != nil {
		t.Fatal(err)
	}
	if err := Change(ctx, d, first.ID, "2026-02-15", 3, 1, now.Add(time.Hour)); !errors.Is(err, ErrSameDay) {
		t.Errorf("Change onto another split's day = %v, want ErrSameDay", err)
	}
	got, err := Get(ctx, d, first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Date != "2026-02-10" {
		t.Errorf("the failed Change left date %q, want 2026-02-10", got.Date)
	}
}

func TestOfOrdersByDate(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	now := time.Date(2026, 1, 20, 12, 0, 0, 0, time.UTC)
	if _, err := Add(ctx, d, dbtest.VWCE, "2026-02-10", 4, 1, now); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(ctx, d, dbtest.VWCE, "2026-01-15", 2, 1, now); err != nil {
		t.Fatal(err)
	}
	if _, err := Add(ctx, d, dbtest.AAPL, "2026-03-01", 3, 1, now); err != nil {
		t.Fatal(err)
	}
	got, err := Of(ctx, d, []uuid.UUID{dbtest.VWCE, dbtest.AAPL})
	if err != nil {
		t.Fatal(err)
	}
	if len(got[dbtest.VWCE]) != 2 || got[dbtest.VWCE][0].Date != "2026-01-15" || got[dbtest.VWCE][1].Date != "2026-02-10" {
		t.Errorf("VWCE splits = %+v, want ascending by date", got[dbtest.VWCE])
	}
	if len(got[dbtest.AAPL]) != 1 || got[dbtest.AAPL][0].Date != "2026-03-01" {
		t.Errorf("AAPL splits = %+v, want one on 2026-03-01", got[dbtest.AAPL])
	}
	empty, err := Of(ctx, d, nil)
	if err != nil || len(empty) != 0 {
		t.Errorf("Of(nil) = %v, %v; want an empty map, nil", empty, err)
	}
}

func TestChangeUnkeeps(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	now := time.Date(2026, 1, 20, 12, 0, 0, 0, time.UTC)
	got, err := Add(ctx, d, dbtest.VWCE, "2026-02-10", 4, 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := Keep(ctx, d, dbtest.Adam, got.ID); err != nil {
		t.Fatal(err)
	}
	if err := Change(ctx, d, got.ID, "2026-02-11", 3, 1, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	changed, err := Get(ctx, d, got.ID)
	if err != nil {
		t.Fatal(err)
	}
	if changed.Date != "2026-02-11" || changed.New != 3 || changed.Old != 1 || changed.Status != Applied {
		t.Errorf("Change left %+v, want 3:1 Applied on 2026-02-11", changed)
	}
	kept, err := Kept(ctx, d, dbtest.Adam)
	if err != nil {
		t.Fatal(err)
	}
	if kept[got.ID] {
		t.Error("Change left the split kept")
	}

	// A provider's split keeps its source and reported ratio when changed.
	added, err := Report(ctx, d, dbtest.AAPL, "test.one",
		[]Reported{{Date: "2026-01-10", New: dec("1253"), Old: dec("1000")}}, now)
	if err != nil || added != 1 {
		t.Fatalf("Report() = %d, %v; want 1, nil", added, err)
	}
	splits, err := Of(ctx, d, []uuid.UUID{dbtest.AAPL})
	if err != nil {
		t.Fatal(err)
	}
	providerSplit := splits[dbtest.AAPL][0]
	if err := Keep(ctx, d, dbtest.Eve, providerSplit.ID); err != nil {
		t.Fatal(err)
	}
	if err := Change(ctx, d, providerSplit.ID, "2026-01-11", 2, 1, now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	changed, err = Get(ctx, d, providerSplit.ID)
	if err != nil {
		t.Fatal(err)
	}
	if changed.Date != "2026-01-11" || changed.New != 2 || changed.Old != 1 || changed.Status != Applied ||
		changed.Source != "test.one" || changed.ReportedNew == nil || *changed.ReportedNew != 1253 ||
		changed.ReportedOld == nil || *changed.ReportedOld != 1000 ||
		changed.ReportedDate == nil || *changed.ReportedDate != "2026-01-10" {
		t.Errorf("Change of a provider's split left %+v", changed)
	}
	kept, err = Kept(ctx, d, dbtest.Eve)
	if err != nil {
		t.Fatal(err)
	}
	if kept[providerSplit.ID] {
		t.Error("Change of a provider's split left it kept")
	}
}

func TestSetUnchangedUnkeeps(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	now := time.Date(2026, 1, 20, 12, 0, 0, 0, time.UTC)
	userSplit, err := Add(ctx, d, dbtest.VWCE, "2026-02-10", 4, 1, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := Keep(ctx, d, dbtest.Adam, userSplit.ID); err != nil {
		t.Fatal(err)
	}
	if err := SetUnchanged(ctx, d, userSplit.ID, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, err := Get(ctx, d, userSplit.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != Unchanged {
		t.Errorf("the user split's status = %q, want unchanged", got.Status)
	}
	kept, err := Kept(ctx, d, dbtest.Adam)
	if err != nil {
		t.Fatal(err)
	}
	if kept[userSplit.ID] {
		t.Error("SetUnchanged left the split kept")
	}

	if added, err := Report(ctx, d, dbtest.AAPL, "test.one",
		[]Reported{{Date: "2026-01-10", New: dec("1253"), Old: dec("1000")}}, now); err != nil || added != 1 {
		t.Fatalf("Report() = %d, %v; want 1, nil", added, err)
	}
	splits, err := Of(ctx, d, []uuid.UUID{dbtest.AAPL})
	if err != nil {
		t.Fatal(err)
	}
	providerSplit := splits[dbtest.AAPL][0]
	if err := Keep(ctx, d, dbtest.Eve, providerSplit.ID); err != nil {
		t.Fatal(err)
	}
	if err := SetUnchanged(ctx, d, providerSplit.ID, now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, err = Get(ctx, d, providerSplit.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Status != Unchanged {
		t.Errorf("the provider split's status = %q, want unchanged", got.Status)
	}
	kept, err = Kept(ctx, d, dbtest.Eve)
	if err != nil {
		t.Fatal(err)
	}
	if kept[providerSplit.ID] {
		t.Error("SetUnchanged of a provider's split left it kept")
	}
}

func TestRemoveOfBothSources(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	now := time.Date(2026, 1, 20, 12, 0, 0, 0, time.UTC)

	userSplit, err := Add(ctx, d, dbtest.VWCE, "2026-02-10", 4, 1, now)
	if err != nil {
		t.Fatal(err)
	}
	for _, owner := range []uuid.UUID{dbtest.Adam, dbtest.Eve} {
		if err := Keep(ctx, d, owner, userSplit.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := Remove(ctx, d, userSplit.ID, now.Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if _, err := Get(ctx, d, userSplit.ID); !errors.Is(err, db.ErrNoRows) {
		t.Errorf("Get after removing a user split = %v, want db.ErrNoRows", err)
	}
	for _, owner := range []uuid.UUID{dbtest.Adam, dbtest.Eve} {
		kept, err := Kept(ctx, d, owner)
		if err != nil {
			t.Fatal(err)
		}
		if kept[userSplit.ID] {
			t.Errorf("Remove left the user split kept by %s", owner)
		}
	}

	if added, err := Report(ctx, d, dbtest.AAPL, "test.one",
		[]Reported{{Date: "2026-01-05", New: dec("10"), Old: dec("1")}}, now); err != nil || added != 1 {
		t.Fatalf("Report() = %d, %v; want 1, nil", added, err)
	}
	splits, err := Of(ctx, d, []uuid.UUID{dbtest.AAPL})
	if err != nil {
		t.Fatal(err)
	}
	providerSplit := splits[dbtest.AAPL][0]
	for _, owner := range []uuid.UUID{dbtest.Adam, dbtest.Eve} {
		if err := Keep(ctx, d, owner, providerSplit.ID); err != nil {
			t.Fatal(err)
		}
	}
	if err := Remove(ctx, d, providerSplit.ID, now.Add(2*time.Hour)); err != nil {
		t.Fatal(err)
	}
	got, err := Get(ctx, d, providerSplit.ID)
	if err != nil {
		t.Fatalf("Get after removing a provider split: %v", err)
	}
	if got.Status != Unchanged {
		t.Errorf("the provider split's status after Remove = %q, want unchanged", got.Status)
	}
	for _, owner := range []uuid.UUID{dbtest.Adam, dbtest.Eve} {
		kept, err := Kept(ctx, d, owner)
		if err != nil {
			t.Fatal(err)
		}
		if kept[providerSplit.ID] {
			t.Errorf("Remove left the provider split kept by %s", owner)
		}
	}
}

func TestKeptAndUnkeep(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	now := time.Date(2026, 1, 20, 12, 0, 0, 0, time.UTC)
	split, err := Add(ctx, d, dbtest.VWCE, "2026-02-10", 4, 1, now)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 2; i++ {
		if err := Keep(ctx, d, dbtest.Adam, split.ID); err != nil {
			t.Errorf("Keep %d: %v", i+1, err)
		}
	}
	if err := Keep(ctx, d, dbtest.Eve, split.ID); err != nil {
		t.Fatal(err)
	}
	for _, owner := range []uuid.UUID{dbtest.Adam, dbtest.Eve} {
		kept, err := Kept(ctx, d, owner)
		if err != nil {
			t.Fatal(err)
		}
		if !kept[split.ID] {
			t.Errorf("Kept(%s) does not hold the kept split", owner)
		}
	}
	if err := Unkeep(ctx, d, split.ID); err != nil {
		t.Fatal(err)
	}
	for _, owner := range []uuid.UUID{dbtest.Adam, dbtest.Eve} {
		kept, err := Kept(ctx, d, owner)
		if err != nil {
			t.Fatal(err)
		}
		if kept[split.ID] {
			t.Errorf("Unkeep left the split kept by %s", owner)
		}
	}
}

func TestQuotes(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	dbtest.Exec(t, d, "INSERT INTO instrument_prices (instrument_id, as_traded) VALUES ($1, 0)", dbtest.VWCE)
	quote, err := Quotes(ctx, d, dbtest.VWCE)
	if err != nil {
		t.Fatal(err)
	}
	if price, ok := quote("2026-01-05"); ok {
		t.Errorf("as_traded 0 answered %s, want none", price)
	}

	dbtest.Exec(t, d, "DELETE FROM quotes WHERE instrument_id = $1", dbtest.AAPL)
	dbtest.Exec(t, d, `INSERT INTO quotes (instrument_id, date, price, provider_id, fetched_at)
		VALUES ($1, '2026-03-01', '10.00', 'test.fake', '2026-03-02T00:00:00.000000Z'),
			($1, '2026-03-05', '20.00', 'test.fake', '2026-03-06T00:00:00.000000Z')`, dbtest.AAPL)
	dbtest.Exec(t, d, "INSERT INTO instrument_prices (instrument_id, as_traded) VALUES ($1, 1)", dbtest.AAPL)
	quote, err = Quotes(ctx, d, dbtest.AAPL)
	if err != nil {
		t.Fatal(err)
	}
	for _, tt := range []struct {
		date string
		want string
		ok   bool
	}{
		{"2026-02-28", "", false},
		{"2026-03-01", "10.00", true},
		{"2026-03-04", "10.00", true},
		{"2026-03-05", "20.00", true},
		{"2026-03-12", "20.00", true},
		{"2026-03-13", "", false},
	} {
		got, ok := quote(tt.date)
		if ok != tt.ok || ok && !got.Equal(dec(tt.want)) {
			t.Errorf("quote(%s) = %s, %v; want %q, %v", tt.date, got, ok, tt.want, tt.ok)
		}
	}
}
