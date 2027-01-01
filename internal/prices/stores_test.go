package prices

import (
	"context"
	"database/sql"
	"errors"
	"reflect"
	"testing"
	"time"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/prices/q"
)

// The stores of internal/prices on dbtest.Seed: one test per write, then the reads the code makes of them.

// at is a fixed time for a written column.
var at = time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)

// instrumentPrices returns the row of instrument_prices of the instrument id, with nil for a null time.
func instrumentPrices(t *testing.T, d *db.DB, id uuid.UUID) (rev int64, needsSymbol bool, checkedAt, failedAt *string) {
	t.Helper()
	var checked, failed sql.NullString
	if err := d.QueryRow(context.Background(),
		"SELECT rev, needs_symbol, checked_at, failed_at FROM instrument_prices WHERE instrument_id = $1", id).
		Scan(&rev, &needsSymbol, &checked, &failed); err != nil {
		t.Fatal(err)
	}
	if checked.Valid {
		checkedAt = &checked.String
	}
	if failed.Valid {
		failedAt = &failed.String
	}
	return rev, needsSymbol, checkedAt, failedAt
}

// providerCodes returns the codes of the instrument id by provider.
func providerCodes(t *testing.T, d *db.DB, id uuid.UUID) map[string]string {
	t.Helper()
	rows, err := q.New().ProviderCodes(context.Background(), d, id)
	if err != nil {
		t.Fatal(err)
	}
	codes := map[string]string{}
	for _, row := range rows {
		codes[row.ProviderID] = row.Code
	}
	return codes
}

// TestSetCodeReplacesTheCodeOfItsProvider: a code is written once per provider, a second write replaces it, and an empty
// code removes it. Each write makes the equity due in the next run, NewOnly runs included.
func TestSetCodeReplacesTheCodeOfItsProvider(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	dbtest.Exec(t, d, "INSERT INTO instrument_prices (instrument_id, checked_at) VALUES ($1, $2)", dbtest.VWCE, db.Time{Time: at})
	set := func(provider, code string) {
		t.Helper()
		if err := SetCode(ctx, d, dbtest.VWCE, provider, code); err != nil {
			t.Fatalf("SetCode(%q, %q): %v", provider, code, err)
		}
	}
	set("test.fake", "AAA")
	set("test.fake", "BBB") // ON CONFLICT (instrument_id, provider_id) replaces it
	set("other.provider", "CCC")
	if want := map[string]string{"test.fake": "BBB", "other.provider": "CCC"}; !reflect.DeepEqual(providerCodes(t, d, dbtest.VWCE), want) {
		t.Errorf("the codes = %v, want %v", providerCodes(t, d, dbtest.VWCE), want)
	}
	set("test.fake", "")
	if want := map[string]string{"other.provider": "CCC"}; !reflect.DeepEqual(providerCodes(t, d, dbtest.VWCE), want) {
		t.Errorf("the codes after removing one = %v, want %v", providerCodes(t, d, dbtest.VWCE), want)
	}
	if _, _, checkedAt, _ := instrumentPrices(t, d, dbtest.VWCE); checkedAt != nil {
		t.Errorf("the equity is checked at %s after a code was set, want it due", *checkedAt)
	}
}

// TestSetProviderOrderWritesEachPosition: the order is written from 1, and a new order replaces every row.
func TestSetProviderOrderWritesEachPosition(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	set := func(ids ...string) {
		t.Helper()
		if err := db.BeginFunc(ctx, d, func(tx *db.Tx) error { return SetProviderOrder(ctx, tx, ids) }); err != nil {
			t.Fatalf("SetProviderOrder(%v): %v", ids, err)
		}
	}
	set("a.one", "b.two")
	order, err := ProviderOrder(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]int{"a.one": 1, "b.two": 2}; !reflect.DeepEqual(order, want) {
		t.Errorf("the order = %v, want %v", order, want)
	}
	set("b.two")
	order, err = ProviderOrder(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]int{"b.two": 1}; !reflect.DeepEqual(order, want) {
		t.Errorf("the replaced order = %v, want %v", order, want)
	}
}

// TestUpsertQuoteWritesOnlyANewOrChangedDay: a day is written once, a repeat writes nothing, and a new price or another
// provider replaces it.
func TestUpsertQuoteWritesOnlyANewOrChangedDay(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	put := func(price, provider string) int64 {
		t.Helper()
		n, err := q.New().UpsertQuote(ctx, d, q.UpsertQuoteParams{InstrumentID: dbtest.VWCE, Date: "2026-02-02",
			Price: db.Decimal{Decimal: decimal.RequireFromString(price)}, ProviderID: provider, FetchedAt: db.Time{Time: at}})
		if err != nil {
			t.Fatal(err)
		}
		return n
	}
	for _, c := range []struct {
		price, provider string
		want            int64
	}{
		{"100.5", "test.fake", 1},
		{"100.5", "test.fake", 0},
		{"101", "test.fake", 1},
		{"101", "test.other", 1},
	} {
		if got := put(c.price, c.provider); got != c.want {
			t.Errorf("upserting %s from %s wrote %d rows, want %d", c.price, c.provider, got, c.want)
		}
	}
	quotes, err := Quotes(ctx, d, dbtest.VWCE, "EUR", "2026-02-02", "2026-02-02")
	if err != nil {
		t.Fatal(err)
	}
	want := api.Quote{Date: "2026-02-02", Price: api.Money{Amount: decimal.RequireFromString("101"), Currency: "EUR"},
		ProviderID: "test.other", FetchedAt: at}
	if len(quotes) != 1 || !reflect.DeepEqual(quotes[0], want) {
		t.Errorf("the stored day = %+v, want %+v", quotes, want)
	}
}

// TestStoreQuotesMarksTheInstrumentFetched: a fetched instrument is stored with no failure and the rev added to its own.
func TestStoreQuotesMarksTheInstrumentFetched(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	store := func(rev int64) {
		t.Helper()
		if err := q.New().StoreQuotes(ctx, d, q.StoreQuotesParams{InstrumentID: dbtest.VWCE, Rev: rev,
			CheckedAt: &db.Time{Time: at}}); err != nil {
			t.Fatal(err)
		}
	}
	store(1)
	if rev, needs, checkedAt, failedAt := instrumentPrices(t, d, dbtest.VWCE); rev != 1 || needs || checkedAt == nil || failedAt != nil {
		t.Errorf("the fetched row = rev %d, needs %v, checked %v, failed %v; want rev 1, checked, no failure", rev, needs, checkedAt, failedAt)
	}
	// A failure before it is cleared, and the rev it is given is added to the one stored.
	if err := q.New().FailEquity(ctx, d, q.FailEquityParams{InstrumentID: dbtest.VWCE, FailedAt: &db.Time{Time: at}}); err != nil {
		t.Fatal(err)
	}
	store(2)
	if rev, _, _, failedAt := instrumentPrices(t, d, dbtest.VWCE); rev != 3 || failedAt != nil {
		t.Errorf("the row after a second store = rev %d, failed %v; want rev 3 and no failure", rev, failedAt)
	}
}

// TestCheckEquityClearsTheCheck: looking at an instrument without a price leaves it due, and keeps its other columns.
func TestCheckEquityClearsTheCheck(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	if err := q.New().StoreQuotes(ctx, d, q.StoreQuotesParams{InstrumentID: dbtest.VWCE, Rev: 1,
		CheckedAt: &db.Time{Time: at}}); err != nil {
		t.Fatal(err)
	}
	if err := q.New().CheckEquity(ctx, d, q.CheckEquityParams{InstrumentID: dbtest.VWCE}); err != nil {
		t.Fatal(err)
	}
	if rev, _, checkedAt, _ := instrumentPrices(t, d, dbtest.VWCE); rev != 1 || checkedAt != nil {
		t.Errorf("the checked row = rev %d, checked %v; want rev 1 and checked NULL", rev, checkedAt)
	}
}

// TestFailEquityRecordsTheFailure: the first failure writes the row, and a later one replaces its time.
func TestFailEquityRecordsTheFailure(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	for _, when := range []time.Time{at, at.Add(time.Hour)} {
		if err := q.New().FailEquity(ctx, d, q.FailEquityParams{InstrumentID: dbtest.VWCE, FailedAt: &db.Time{Time: when}}); err != nil {
			t.Fatal(err)
		}
		if _, _, _, failedAt := instrumentPrices(t, d, dbtest.VWCE); failedAt == nil || *failedAt != when.Format(db.TimeFormat) {
			t.Errorf("the failed row says %v, want %s", failedAt, when.Format(db.TimeFormat))
		}
	}
}

// TestNeedSymbolAsksForOne: the instrument needs a symbol, is checked now, and has no failure.
func TestNeedSymbolAsksForOne(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	if err := q.New().StoreQuotes(ctx, d, q.StoreQuotesParams{InstrumentID: dbtest.VWCE, Rev: 1,
		CheckedAt: &db.Time{Time: at}}); err != nil {
		t.Fatal(err)
	}
	if err := q.New().FailEquity(ctx, d, q.FailEquityParams{InstrumentID: dbtest.VWCE, FailedAt: &db.Time{Time: at}}); err != nil {
		t.Fatal(err)
	}
	if err := q.New().NeedSymbol(ctx, d, q.NeedSymbolParams{InstrumentID: dbtest.VWCE, CheckedAt: &db.Time{Time: at}}); err != nil {
		t.Fatal(err)
	}
	if _, needs, checkedAt, failedAt := instrumentPrices(t, d, dbtest.VWCE); !needs || checkedAt == nil || failedAt != nil {
		t.Errorf("the row = needs %v, checked %v, failed %v; want needs, checked, no failure", needs, checkedAt, failedAt)
	}
}

// TestQuotesReadsTheDaysAsked: the days from and to are both included, oldest first, and no bound reads them all.
func TestQuotesReadsTheDaysAsked(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	quotes, err := Quotes(ctx, d, dbtest.VWCE, "EUR", "2026-01-05", "2026-01-07")
	if err != nil {
		t.Fatal(err)
	}
	var days []string
	for _, quote := range quotes {
		days = append(days, quote.Date)
	}
	if want := []string{"2026-01-05", "2026-01-06", "2026-01-07"}; !reflect.DeepEqual(days, want) {
		t.Errorf("the days read = %v, want %v", days, want)
	}
	all, err := Quotes(ctx, d, dbtest.VWCE, "EUR", "", "")
	if err != nil {
		t.Fatal(err)
	}
	if len(all) == 0 {
		t.Fatal("no quotes read without a bound")
	}
	if all[0].Date != "2026-01-01" || all[len(all)-1].Date != "2026-01-30" {
		t.Errorf("the days without a bound run from %s to %s, want 2026-01-01 to 2026-01-30", all[0].Date, all[len(all)-1].Date)
	}
}

// TestStatusNamesTheInstrumentsTheOwnerSees: an instrument the owner added is read with its last quote's day and whether
// it needs a symbol; another owner's status has none.
func TestStatusNamesTheInstrumentsTheOwnerSees(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	dbtest.Exec(t, d, "INSERT INTO instrument_additions (owner_id, instrument_id) VALUES ($1, $2)", dbtest.Adam, dbtest.VWCE)
	status, err := Status(ctx, d, dbtest.Adam)
	if err != nil {
		t.Fatal(err)
	}
	fresh, ok := status[dbtest.VWCE]
	if !ok || fresh.Last == nil || *fresh.Last != "2026-01-30" || fresh.NeedsSymbol || len(status) != 1 {
		t.Errorf("Adam's status = %+v, want VWCE alone with its last quote on 2026-01-30", status)
	}
	if err := q.New().NeedSymbol(ctx, d, q.NeedSymbolParams{InstrumentID: dbtest.VWCE, CheckedAt: &db.Time{Time: at}}); err != nil {
		t.Fatal(err)
	}
	status, err = Status(ctx, d, dbtest.Adam)
	if err != nil {
		t.Fatal(err)
	}
	if fresh := status[dbtest.VWCE]; !fresh.NeedsSymbol {
		t.Errorf("VWCE's status = %+v, want it to need a symbol", fresh)
	}
	eve, err := Status(ctx, d, dbtest.Eve)
	if err != nil {
		t.Fatal(err)
	}
	if len(eve) != 0 {
		t.Errorf("Eve's status = %+v, want nothing", eve)
	}
}

// TestIsEquity: only an equity is one, and an id that names nothing is not.
func TestIsEquity(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	bond := uuid.NewV7()
	dbtest.Exec(t, d, "INSERT INTO instruments (id, kind, symbol, name, currency) VALUES ($1, 'bond', 'HU1', 'Bond', 'EUR')", bond)
	for _, c := range []struct {
		name string
		id   uuid.UUID
		want bool
	}{
		{"VWCE, an equity", dbtest.VWCE, true},
		{"a bond", bond, false},
		{"an id that names nothing", uuid.NewV7(), false},
	} {
		n, err := q.New().IsEquity(ctx, d, c.id)
		if got := n != 0; err != nil || got != c.want {
			t.Errorf("IsEquity(%s) = %v, %v; want %v", c.name, got, err, c.want)
		}
	}
}

// TestNextEquityPicksAHeldEquityTheRunHasNotLookedAt: nothing held is ErrNoRows; a held equity comes with its last
// quote's day; one looked at since the run was created waits for the next run.
func TestNextEquityPicksAHeldEquityTheRunHasNotLookedAt(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	created := at
	next := func(created time.Time, newOnly bool) (q.NextEquityRow, error) {
		return q.New().NextEquity(ctx, d, q.NextEquityParams{Created: &db.Time{Time: created}, NewOnly: newOnly})
	}
	if _, err := next(created, false); !errors.Is(err, db.ErrNoRows) {
		t.Fatalf("NextEquity with nothing held = %v, want ErrNoRows", err)
	}
	dbtest.Exec(t, d, "INSERT INTO instrument_additions (owner_id, instrument_id) VALUES ($1, $2)", dbtest.Adam, dbtest.VWCE)
	e, err := next(created, false)
	if err != nil {
		t.Fatal(err)
	}
	if e.ID != dbtest.VWCE || e.Date == nil || *e.Date != "2026-01-30" || e.Open != 0 || e.Failed != 0 {
		t.Errorf("NextEquity = %+v, want VWCE with its last quote on 2026-01-30, closed and not failed", e)
	}
	if err := q.New().StoreQuotes(ctx, d, q.StoreQuotesParams{InstrumentID: dbtest.VWCE, Rev: 0,
		CheckedAt: &db.Time{Time: created.Add(time.Minute)}}); err != nil {
		t.Fatal(err)
	}
	if _, err := next(created, false); !errors.Is(err, db.ErrNoRows) {
		t.Errorf("NextEquity after a check since the run = %v, want ErrNoRows", err)
	}
	if _, err := next(created, true); !errors.Is(err, db.ErrNoRows) {
		t.Errorf("a NewOnly run's NextEquity = %v, want ErrNoRows", err)
	}
	// A NewOnly run looks at an instrument that is due again.
	if err := q.New().CheckEquity(ctx, d, q.CheckEquityParams{InstrumentID: dbtest.VWCE}); err != nil {
		t.Fatal(err)
	}
	if _, err := next(created, true); err != nil {
		t.Errorf("a NewOnly run's NextEquity of a due instrument = %v, want VWCE", err)
	}
}

// TestNextEquityTakesTheEquityCheckedLongestAgoFirst: of the held equities a run may look at, it takes the one checked
// longest ago, and one never checked comes before both.
func TestNextEquityTakesTheEquityCheckedLongestAgoFirst(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	created := at
	next := func() uuid.UUID {
		t.Helper()
		e, err := q.New().NextEquity(ctx, d, q.NextEquityParams{Created: &db.Time{Time: created}})
		if err != nil {
			t.Fatal(err)
		}
		return e.ID
	}
	other := uuid.NewV7()
	dbtest.Exec(t, d, "INSERT INTO instruments (id, kind, symbol, name, currency, exchange) VALUES ($1, 'equity', 'IWDA', 'iShares', 'EUR', 'XAMS')", other)
	for _, id := range []uuid.UUID{dbtest.VWCE, other} {
		dbtest.Exec(t, d, "INSERT INTO instrument_additions (owner_id, instrument_id) VALUES ($1, $2)", dbtest.Adam, id)
	}
	store := func(id uuid.UUID, checked time.Time) {
		t.Helper()
		if err := q.New().StoreQuotes(ctx, d, q.StoreQuotesParams{InstrumentID: id, Rev: 0,
			CheckedAt: &db.Time{Time: checked}}); err != nil {
			t.Fatal(err)
		}
	}
	store(dbtest.VWCE, at.Add(-time.Hour))
	store(other, at.Add(-2*time.Hour))
	if got := next(); got != other {
		t.Errorf("NextEquity = %s, want %s, the equity checked longest ago", got, other)
	}
	store(other, at.Add(-30*time.Minute))
	if got := next(); got != dbtest.VWCE {
		t.Errorf("NextEquity = %s, want %s, now the equity checked longest ago", got, dbtest.VWCE)
	}
	third := uuid.NewV7()
	dbtest.Exec(t, d, "INSERT INTO instruments (id, kind, symbol, name, currency, exchange) VALUES ($1, 'equity', 'EUNL', 'iShares Core', 'EUR', 'XETR')", third)
	dbtest.Exec(t, d, "INSERT INTO instrument_additions (owner_id, instrument_id) VALUES ($1, $2)", dbtest.Adam, third)
	if got := next(); got != third {
		t.Errorf("NextEquity = %s, want %s, the equity never checked", got, third)
	}
}

// TestNextEquityAnswersAsTradedAndOldestDay: a held equity's row without instrument_prices answers as_traded 0, and its
// oldest quote's day; with the row it answers its as_traded.
func TestNextEquityAnswersAsTradedAndOldestDay(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	dbtest.Exec(t, d, "INSERT INTO instrument_additions (owner_id, instrument_id) VALUES ($1, $2)", dbtest.Adam, dbtest.VWCE)
	next := func() q.NextEquityRow {
		t.Helper()
		e, err := q.New().NextEquity(ctx, d, q.NextEquityParams{Created: &db.Time{Time: at}})
		if err != nil {
			t.Fatal(err)
		}
		return e
	}
	e := next()
	if e.AsTraded != 0 || e.Oldest != "2026-01-01" {
		t.Errorf("NextEquity without a row = as_traded %d, oldest %q; want 0 and 2026-01-01", e.AsTraded, e.Oldest)
	}
	dbtest.Exec(t, d, "INSERT INTO instrument_prices (instrument_id, as_traded) VALUES ($1, 1)", dbtest.VWCE)
	e = next()
	if e.AsTraded != 1 || e.Oldest != "2026-01-01" {
		t.Errorf("NextEquity with as_traded 1 = as_traded %d, oldest %q; want 1 and 2026-01-01", e.AsTraded, e.Oldest)
	}
}

// TestEquitySummaryCountsTheHeldEquities: it counts the equities the job fetches, those needing a symbol, those that
// failed since the run was created, and the latest quote of any.
func TestEquitySummaryCountsTheHeldEquities(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	summary := func() q.EquitySummaryRow {
		t.Helper()
		got, err := q.New().EquitySummary(ctx, d, &db.Time{Time: at})
		if err != nil {
			t.Fatal(err)
		}
		return got
	}
	if got := summary(); got.N != 0 || got.Latest != "2026-01-30" {
		t.Errorf("the summary with nothing held = %+v, want no equity and the latest quote on 2026-01-30", got)
	}
	dbtest.Exec(t, d, "INSERT INTO instrument_additions (owner_id, instrument_id) VALUES ($1, $2)", dbtest.Adam, dbtest.VWCE)
	if got := summary(); got.N != 1 || got.NeedsSymbol != 0 || got.Failed != 0 || got.Unfetched != 0 {
		t.Errorf("the summary of the held VWCE = %+v, want one fetched equity", got)
	}
	if err := q.New().NeedSymbol(ctx, d, q.NeedSymbolParams{InstrumentID: dbtest.VWCE, CheckedAt: &db.Time{Time: at}}); err != nil {
		t.Fatal(err)
	}
	if got := summary(); got.NeedsSymbol != 1 || got.Unfetched != 1 {
		t.Errorf("the summary of the equity needing a symbol = %+v, want one needing a symbol", got)
	}
	if err := q.New().FailEquity(ctx, d, q.FailEquityParams{InstrumentID: dbtest.VWCE, FailedAt: &db.Time{Time: at}}); err != nil {
		t.Fatal(err)
	}
	if got := summary(); got.Failed != 1 {
		t.Errorf("the summary after a failure = %+v, want one failed", got)
	}
}
