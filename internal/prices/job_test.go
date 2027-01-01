package prices

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/jobs"
	"github.com/grodt-app/grodt/sdk/wire"
)

// callRecord is one request the fake Call received: the plugin and handler, and for history its code and from.
type callRecord struct {
	Plugin, Handler string
	Code, From      string
}

// dec parses a decimal price or split ratio for a test.
func dec(s string) decimal.Decimal { return decimal.RequireFromString(s) }

// testProvider returns the market-data provider with id (plugin.key) and name.
func testProvider(id, name string) api.MarketDataProvider {
	plugin, _, _ := strings.Cut(id, ".")
	return api.MarketDataProvider{ID: id, PluginID: plugin, Name: name}
}

// hold makes the instrument id held by Adam.
func hold(t *testing.T, d *db.DB, id uuid.UUID) {
	t.Helper()
	dbtest.Exec(t, d, "INSERT INTO instrument_additions (owner_id, instrument_id) VALUES ($1, $2)", dbtest.Adam, id)
}

// seedCode stores the code of providerID for the instrument id.
func seedCode(t *testing.T, d *db.DB, id uuid.UUID, providerID string) {
	t.Helper()
	dbtest.Exec(t, d, "INSERT INTO provider_codes (instrument_id, provider_id, code) VALUES ($1, $2, 'CODE')", id, providerID)
}

// newHeldEquity adds a held equity with no quote and the code of providerID, and returns its id.
func newHeldEquity(t *testing.T, d *db.DB, providerID string) uuid.UUID {
	t.Helper()
	id := uuid.NewV7()
	dbtest.Exec(t, d, "INSERT INTO instruments (id, kind, symbol, exchange, name, currency) VALUES ($1, 'equity', 'NEW', 'XETR', 'New', 'EUR')", id)
	hold(t, d, id)
	seedCode(t, d, id, providerID)
	return id
}

// runJob runs the prices job at now for the run created at created, with providers and a fake Call recording each
// request in calls and answering with answer.
func runJob(t *testing.T, d *db.DB, now, created time.Time, providers []api.MarketDataProvider, calls *[]callRecord,
	answer func(callRecord) (wire.History, error)) (jobs.Result, error) {
	t.Helper()
	job := &Job{
		DB:        d,
		Now:       func() time.Time { return now },
		Providers: func(context.Context) ([]api.MarketDataProvider, error) { return providers, nil },
		Call: func(_ context.Context, plugin, handler string, body []byte) ([]byte, error) {
			c := callRecord{Plugin: plugin, Handler: handler}
			if strings.HasSuffix(handler, "/history") {
				var req wire.HistoryRequest
				if err := json.Unmarshal(body, &req); err != nil {
					t.Fatalf("the history request body: %v", err)
				}
				c.Code, c.From = req.Code, req.From
			}
			*calls = append(*calls, c)
			h, err := answer(c)
			if err != nil {
				return nil, err
			}
			return json.Marshal(h)
		},
	}
	return job.Run(context.Background(), jobs.Call{Created: created})
}

// quoteAt returns the stored price text and provider of the instrument id on date, or "" when it has no quote that day.
func quoteAt(t *testing.T, d *db.DB, id uuid.UUID, date string) (price, provider string) {
	t.Helper()
	err := d.QueryRow(context.Background(), "SELECT price, provider_id FROM quotes WHERE instrument_id = $1 AND date = $2", id, date).
		Scan(&price, &provider)
	if err == db.ErrNoRows {
		return "", ""
	}
	if err != nil {
		t.Fatalf("reading the quote of %s on %s: %v", id, date, err)
	}
	return price, provider
}

// quoteDays returns the stored quote days of the instrument id, ascending.
func quoteDays(t *testing.T, d *db.DB, id uuid.UUID) []string {
	t.Helper()
	rows, err := d.Query(context.Background(), "SELECT date FROM quotes WHERE instrument_id = $1 ORDER BY date", id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var date string
		if err := rows.Scan(&date); err != nil {
			t.Fatal(err)
		}
		out = append(out, date)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// splitLines returns the stored splits of the instrument id as "<date> <new>:<old> <source> <status>", by date.
func splitLines(t *testing.T, d *db.DB, id uuid.UUID) []string {
	t.Helper()
	rows, err := d.Query(context.Background(),
		"SELECT date, new_units, old_units, source, status FROM instrument_splits WHERE instrument_id = $1 ORDER BY date", id)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var date, source, status string
		var n, o int64
		if err := rows.Scan(&date, &n, &o, &source, &status); err != nil {
			t.Fatal(err)
		}
		out = append(out, date+" "+decimal.NewFromInt(n).String()+":"+decimal.NewFromInt(o).String()+" "+source+" "+status)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

// pricesState returns the instrument's rev and as_traded (0 without a row), and its checked_at.
func pricesState(t *testing.T, d *db.DB, id uuid.UUID) (rev, asTraded int64, checkedAt sql.NullString) {
	t.Helper()
	err := d.QueryRow(context.Background(),
		"SELECT coalesce((SELECT rev FROM instrument_prices WHERE instrument_id = $1), 0), "+
			"coalesce((SELECT as_traded FROM instrument_prices WHERE instrument_id = $1), 0), "+
			"(SELECT checked_at FROM instrument_prices WHERE instrument_id = $1)", id).Scan(&rev, &asTraded, &checkedAt)
	if err != nil {
		t.Fatalf("reading instrument_prices of %s: %v", id, err)
	}
	return rev, asTraded, checkedAt
}

// wantLines fails unless got equals want.
func wantLines(t *testing.T, what string, got, want []string) {
	t.Helper()
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("%s:\n%s\nwant:\n%s", what, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestJobAsksFromTenDaysBeforeTheLastQuote(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	hold(t, d, dbtest.VWCE)
	seedCode(t, d, dbtest.VWCE, "test.fake")
	now := time.Date(2026, 2, 2, 12, 0, 0, 0, time.UTC)
	var calls []callRecord
	_, err := runJob(t, d, now, now.Add(-time.Hour), []api.MarketDataProvider{testProvider("test.fake", "Fake")}, &calls,
		func(callRecord) (wire.History, error) {
			return wire.History{Quotes: []wire.Quote{{Date: "2026-02-02", Price: dec("105")}}}, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	want := []callRecord{{Plugin: "test", Handler: "market-data/fake/history", Code: "CODE", From: "2026-01-20"}}
	if strings.Join(callStrings(calls), " ") != strings.Join(callStrings(want), " ") {
		t.Errorf("the calls = %v, want %v", calls, want)
	}
}

// callStrings turns recorded requests into strings for comparing.
func callStrings(calls []callRecord) []string {
	out := make([]string, len(calls))
	for i, c := range calls {
		out[i] = c.Plugin + " " + c.Handler + " " + c.Code + " " + c.From
	}
	return out
}

func TestJobDropsDaysBeforeKeep(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	hold(t, d, dbtest.VWCE)
	seedCode(t, d, dbtest.VWCE, "test.other")
	now := time.Date(2026, 2, 2, 12, 0, 0, 0, time.UTC)
	var calls []callRecord
	_, err := runJob(t, d, now, now.Add(-time.Hour), []api.MarketDataProvider{testProvider("test.other", "Other")}, &calls,
		func(callRecord) (wire.History, error) {
			return wire.History{Quotes: []wire.Quote{
				{Date: "2026-01-26", Price: dec("-1")},
				{Date: "2026-02-02", Price: dec("105")},
			}}, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	// The last quote was 2026-01-30, fetched after that day, so keep is 2026-01-31: the answer's 2026-01-26 is dropped.
	price, by := quoteAt(t, d, dbtest.VWCE, "2026-01-26")
	if !dec(price).Equal(dec("100")) || by != "test.fake" {
		t.Errorf("the stored 2026-01-26 = %s by %s, want 100 by test.fake", price, by)
	}
	price, by = quoteAt(t, d, dbtest.VWCE, "2026-02-02")
	if !dec(price).Equal(dec("105")) || by != "test.other" {
		t.Errorf("the stored 2026-02-02 = %s by %s, want 105 by test.other", price, by)
	}
}

func TestJobSplitsNilLeavesAsTradedZero(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	id := newHeldEquity(t, d, "test.fake")
	now := time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)
	var calls []callRecord
	_, err := runJob(t, d, now, now.Add(-time.Hour), []api.MarketDataProvider{testProvider("test.fake", "Fake")}, &calls,
		func(callRecord) (wire.History, error) {
			return wire.History{Quotes: []wire.Quote{{Date: "2026-02-27", Price: dec("123.45")}}}, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	rev, asTraded, _ := pricesState(t, d, id)
	if rev != 1 || asTraded != 0 {
		t.Errorf("after an answer with splits nil: rev %d, as_traded %d; want rev 1, as_traded 0", rev, asTraded)
	}
	if got := splitLines(t, d, id); len(got) != 0 {
		t.Errorf("the splits stored = %v, want none", got)
	}
	if got := quoteDays(t, d, id); strings.Join(got, " ") != "2026-02-27" {
		t.Errorf("the stored days = %v, want 2026-02-27", got)
	}
}

func TestJobFirstFetchWithEmptySplitsSetsAsTraded(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	id := newHeldEquity(t, d, "test.fake")
	now := time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)
	var calls []callRecord
	empty := []wire.Split{}
	_, err := runJob(t, d, now, now.Add(-time.Hour), []api.MarketDataProvider{testProvider("test.fake", "Fake")}, &calls,
		func(callRecord) (wire.History, error) {
			return wire.History{Quotes: []wire.Quote{{Date: "2026-02-27", Price: dec("123.45")}}, Splits: &empty}, nil
		})
	if err != nil {
		t.Fatal(err)
	}
	_, asTraded, _ := pricesState(t, d, id)
	if asTraded != 1 {
		t.Errorf("after a first fetch with splits []: as_traded %d, want 1", asTraded)
	}
	if got := splitLines(t, d, id); len(got) != 0 {
		t.Errorf("the splits stored = %v, want none", got)
	}
	if got := quoteDays(t, d, id); strings.Join(got, " ") != "2026-02-27" {
		t.Errorf("the stored days = %v, want 2026-02-27", got)
	}
}

func TestJobReportsSplitsOnceOverTwoRuns(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	id := newHeldEquity(t, d, "test.fake")
	now := time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)
	reported := []wire.Split{
		{Date: "2026-01-15", New: dec("10"), Old: dec("1")},
		{Date: "2026-02-01", New: dec("1253"), Old: dec("1000")},
	}
	answer := func(callRecord) (wire.History, error) {
		return wire.History{Quotes: []wire.Quote{{Date: "2026-02-27", Price: dec("120.5")}}, Splits: &reported}, nil
	}
	providers := []api.MarketDataProvider{testProvider("test.fake", "Fake")}
	var calls []callRecord
	if _, err := runJob(t, d, now, now.Add(-time.Hour), providers, &calls, answer); err != nil {
		t.Fatal(err)
	}
	want := []string{"2026-01-15 10:1 test.fake applied", "2026-02-01 1253:1000 test.fake asking"}
	wantLines(t, "the splits after the first run", splitLines(t, d, id), want)
	if len(calls) != 1 {
		t.Fatalf("the first run's %d calls = %v, want one", len(calls), calls)
	}
	calls = nil
	if _, err := runJob(t, d, now, now.Add(time.Minute), providers, &calls, answer); err != nil {
		t.Fatal(err)
	}
	wantLines(t, "the splits after the second run", splitLines(t, d, id), want)
	if len(calls) != 1 {
		t.Errorf("the second run's %d calls = %v, want one", len(calls), calls)
	}
}

// seedOldQuotes stores two quotes by the old source and an as_traded 0 row with rev 5 for the instrument id.
func seedOldQuotes(t *testing.T, d *db.DB, id uuid.UUID) {
	t.Helper()
	dbtest.Exec(t, d, `INSERT INTO quotes (instrument_id, date, price, provider_id, fetched_at) VALUES
		($1, '2024-06-07', '120.888', 'test.old', '2024-06-07T20:00:00.000000Z'),
		($1, '2024-06-05', '100', 'test.old', '2024-06-05T20:00:00.000000Z')`, id)
	dbtest.Exec(t, d, "INSERT INTO instrument_prices (instrument_id, rev, as_traded) VALUES ($1, 5, 0)", id)
}

func TestJobStoresQuotesAndSplitsTogether(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	id := newHeldEquity(t, d, "test.fake")
	now := time.Date(2026, 3, 2, 12, 0, 0, 0, time.UTC)
	reported := []wire.Split{{Date: "2026-02-01", New: dec("10"), Old: dec("1")}}
	var calls []callRecord
	_, err := runJob(t, d, now, now.Add(-time.Hour), []api.MarketDataProvider{testProvider("test.fake", "Fake")}, &calls,
		func(callRecord) (wire.History, error) {
			return wire.History{Splits: &reported, Quotes: []wire.Quote{
				{Date: "2026-02-27", Price: dec("10")},
				{Date: "2026-02-27", Price: dec("11")},
			}}, nil
		})
	if err == nil {
		t.Fatal("the run with a failing checkQuotes succeeded, want an error")
	}
	if got := quoteDays(t, d, id); len(got) != 0 {
		t.Errorf("the stored days = %v, want none", got)
	}
	if got := splitLines(t, d, id); len(got) != 0 {
		t.Errorf("the stored splits = %v, want none", got)
	}
	if _, asTraded, _ := pricesState(t, d, id); asTraded != 0 {
		t.Errorf("as_traded after a failing checkQuotes = %d, want 0", asTraded)
	}
}

// TestJobWholeRefetchDropsQuotesAndRaisesRevision: an equity with stored quotes not known to be as traded whose
// provider reports a split after their oldest day asks again for everything, drops all its stored quotes, stores the
// answer's quotes and the split, sets as_traded and raises the revision; the next run asks once only.
func TestJobWholeRefetchDropsQuotesAndRaisesRevision(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	id := newHeldEquity(t, d, "test.fake")
	seedOldQuotes(t, d, id)
	now := time.Date(2024, 6, 12, 12, 0, 0, 0, time.UTC)
	reported := []wire.Split{{Date: "2024-06-10", New: dec("10"), Old: dec("1")}}
	answer := func(c callRecord) (wire.History, error) {
		if c.From == "" {
			return wire.History{Splits: &reported, Quotes: []wire.Quote{{Date: "2024-06-07", Price: dec("1208.88")}}}, nil
		}
		return wire.History{Splits: &reported, Quotes: []wire.Quote{{Date: "2024-06-07", Price: dec("120.888")}}}, nil
	}
	providers := []api.MarketDataProvider{testProvider("test.fake", "Fake")}
	var calls []callRecord
	if _, err := runJob(t, d, now, now.Add(-time.Hour), providers, &calls, answer); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || calls[0].From != "2024-05-28" || calls[1].From != "" {
		t.Fatalf("the calls = %v, want from 2024-05-28 then from \"\"", callStrings(calls))
	}
	if got := quoteDays(t, d, id); strings.Join(got, " ") != "2024-06-07" {
		t.Errorf("the stored days = %v, want only 2024-06-07 (the old stored day gone)", got)
	}
	if price, by := quoteAt(t, d, id, "2024-06-07"); !dec(price).Equal(dec("1208.88")) || by != "test.fake" {
		t.Errorf("the stored 2024-06-07 = %s by %s, want 1208.88 by test.fake", price, by)
	}
	rev, asTraded, _ := pricesState(t, d, id)
	if rev != 6 || asTraded != 1 {
		t.Errorf("after the refetch: rev %d, as_traded %d; want rev 6 (raised from 5), as_traded 1", rev, asTraded)
	}
	wantLines(t, "the stored splits", splitLines(t, d, id), []string{"2024-06-10 10:1 test.fake applied"})
	calls = nil
	if _, err := runJob(t, d, now, now.Add(time.Minute), providers, &calls, answer); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 1 || calls[0].From != "2024-05-28" {
		t.Errorf("the next run's calls = %v, want one from 2024-05-28", callStrings(calls))
	}
}

// TestJobWholeRefetchKeepsAnUnlistedStoredDay: when the answer reports no split after the oldest stored quote's day,
// the refetch stores its quotes without dropping a stored day the answer does not have.
func TestJobWholeRefetchKeepsAnUnlistedStoredDay(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	id := newHeldEquity(t, d, "test.fake")
	seedOldQuotes(t, d, id)
	now := time.Date(2024, 6, 12, 12, 0, 0, 0, time.UTC)
	empty := []wire.Split{}
	answer := func(callRecord) (wire.History, error) {
		return wire.History{Splits: &empty, Quotes: []wire.Quote{{Date: "2024-06-07", Price: dec("1208.88")}}}, nil
	}
	var calls []callRecord
	if _, err := runJob(t, d, now, now.Add(-time.Hour), []api.MarketDataProvider{testProvider("test.fake", "Fake")}, &calls, answer); err != nil {
		t.Fatal(err)
	}
	if len(calls) != 2 || calls[1].From != "" {
		t.Errorf("the calls = %v, want two, the second from \"\"", callStrings(calls))
	}
	wantLines(t, "the stored days", quoteDays(t, d, id), []string{"2024-06-05", "2024-06-07"})
	if price, by := quoteAt(t, d, id, "2024-06-05"); !dec(price).Equal(dec("100")) || by != "test.old" {
		t.Errorf("the stored 2024-06-05 = %s by %s, want 100 by test.old", price, by)
	}
	if price, by := quoteAt(t, d, id, "2024-06-07"); !dec(price).Equal(dec("1208.88")) || by != "test.fake" {
		t.Errorf("the stored 2024-06-07 = %s by %s, want 1208.88 by test.fake", price, by)
	}
	if rev, asTraded, _ := pricesState(t, d, id); rev != 6 || asTraded != 1 {
		t.Errorf("after the refetch: rev %d, as_traded %d; want rev 6, as_traded 1", rev, asTraded)
	}
}

// TestJobWholeRefetchThrottledStoresNothing: a throttled second answer waits without changing any quote, split,
// status or the check time, so the next call starts the equity again.
func TestJobWholeRefetchThrottledStoresNothing(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	id := newHeldEquity(t, d, "test.fake")
	seedOldQuotes(t, d, id)
	now := time.Date(2024, 6, 12, 12, 0, 0, 0, time.UTC)
	retry := now.Add(time.Hour)
	reported := []wire.Split{{Date: "2024-06-10", New: dec("10"), Old: dec("1")}}
	answer := func(c callRecord) (wire.History, error) {
		if c.From == "" {
			return wire.History{RetryAt: &retry, Reason: "throttled"}, nil
		}
		return wire.History{Splits: &reported, Quotes: []wire.Quote{{Date: "2024-06-07", Price: dec("120.888")}}}, nil
	}
	var calls []callRecord
	res, err := runJob(t, d, now, now.Add(-time.Hour), []api.MarketDataProvider{testProvider("test.fake", "Fake")}, &calls, answer)
	if err != nil {
		t.Fatal(err)
	}
	if res.State() != jobs.StateWaiting {
		t.Errorf("the result state = %q, want waiting", res.State())
	}
	if len(calls) != 2 || calls[1].From != "" {
		t.Errorf("the calls = %v, want two, the second from \"\"", callStrings(calls))
	}
	wantLines(t, "the stored days", quoteDays(t, d, id), []string{"2024-06-05", "2024-06-07"})
	if price, by := quoteAt(t, d, id, "2024-06-07"); !dec(price).Equal(dec("120.888")) || by != "test.old" {
		t.Errorf("the stored 2024-06-07 = %s by %s, want 120.888 by test.old", price, by)
	}
	if rev, asTraded, checkedAt := pricesState(t, d, id); rev != 5 || asTraded != 0 || checkedAt.Valid {
		t.Errorf("after the throttle: rev %d, as_traded %d, checked_at %v; want rev 5, as_traded 0, checked_at NULL", rev, asTraded, checkedAt)
	}
	if got := splitLines(t, d, id); len(got) != 0 {
		t.Errorf("the stored splits = %v, want none", got)
	}
}

// TestJobWholeRefetchErrorAsksNextProvider: when the second answer fails, that provider failed and nothing from it is
// stored; the next provider is asked.
func TestJobWholeRefetchErrorAsksNextProvider(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	id := newHeldEquity(t, d, "first.fake")
	seedCode(t, d, id, "second.fake")
	seedOldQuotes(t, d, id)
	now := time.Date(2024, 6, 12, 12, 0, 0, 0, time.UTC)
	reported := []wire.Split{{Date: "2024-06-10", New: dec("10"), Old: dec("1")}}
	answer := func(c callRecord) (wire.History, error) {
		switch c.Plugin {
		case "first":
			if c.From == "" {
				return wire.History{}, errors.New("it is down")
			}
			return wire.History{Splits: &reported, Quotes: []wire.Quote{{Date: "2024-06-11", Price: dec("111")}}}, nil
		case "second":
			return wire.History{Quotes: []wire.Quote{{Date: "2024-06-10", Price: dec("999")}}}, nil
		default:
			return wire.History{}, errors.New("unexpected provider")
		}
	}
	providers := []api.MarketDataProvider{testProvider("first.fake", "First"), testProvider("second.fake", "Second")}
	var calls []callRecord
	if _, err := runJob(t, d, now, now.Add(-time.Hour), providers, &calls, answer); err != nil {
		t.Fatal(err)
	}
	wantCalls := []string{
		"first market-data/fake/history CODE 2024-05-28",
		"first market-data/fake/history CODE ",
		"second market-data/fake/history CODE 2024-05-28",
	}
	wantLines(t, "the calls", callStrings(calls), wantCalls)
	wantLines(t, "the stored days", quoteDays(t, d, id), []string{"2024-06-05", "2024-06-07", "2024-06-10"})
	if price, by := quoteAt(t, d, id, "2024-06-10"); !dec(price).Equal(dec("999")) || by != "second.fake" {
		t.Errorf("the stored 2024-06-10 = %s by %s, want 999 by second.fake", price, by)
	}
	if price, by := quoteAt(t, d, id, "2024-06-07"); !dec(price).Equal(dec("120.888")) || by != "test.old" {
		t.Errorf("the stored 2024-06-07 = %s by %s, want 120.888 by test.old", price, by)
	}
	if got := splitLines(t, d, id); len(got) != 0 {
		t.Errorf("the stored splits = %v, want none from the failed first provider", got)
	}
	if _, asTraded, _ := pricesState(t, d, id); asTraded != 0 {
		t.Errorf("as_traded after the second provider's answer with splits nil = %d, want 0", asTraded)
	}
}

// TestJobWholeRefetchFailureKeepsTheNextProvidersWindow: when the first provider's whole refetch fails checkQuotes,
// the next provider is still kept to Window's days: a stored day inside the 10 days before the last quote keeps its
// price and provider, the new day is stored and as_traded stays 0.
func TestJobWholeRefetchFailureKeepsTheNextProvidersWindow(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	id := newHeldEquity(t, d, "first.fake")
	seedCode(t, d, id, "second.fake")
	seedOldQuotes(t, d, id)
	now := time.Date(2024, 6, 12, 12, 0, 0, 0, time.UTC)
	reported := []wire.Split{{Date: "2024-06-10", New: dec("10"), Old: dec("1")}}
	answer := func(c callRecord) (wire.History, error) {
		switch c.Plugin {
		case "first":
			if c.From == "" {
				return wire.History{Splits: &reported, Quotes: []wire.Quote{
					{Date: "2024-06-07", Price: dec("1000")},
					{Date: "2024-06-07", Price: dec("1001")},
				}}, nil
			}
			return wire.History{Splits: &reported}, nil
		case "second":
			return wire.History{Quotes: []wire.Quote{
				{Date: "2024-06-05", Price: dec("200")},
				{Date: "2024-06-10", Price: dec("999")},
			}}, nil
		default:
			return wire.History{}, errors.New("unexpected provider")
		}
	}
	providers := []api.MarketDataProvider{testProvider("first.fake", "First"), testProvider("second.fake", "Second")}
	var calls []callRecord
	if _, err := runJob(t, d, now, now.Add(-time.Hour), providers, &calls, answer); err != nil {
		t.Fatal(err)
	}
	if price, by := quoteAt(t, d, id, "2024-06-05"); !dec(price).Equal(dec("100")) || by != "test.old" {
		t.Errorf("the stored 2024-06-05 = %s by %s, want 100 by test.old", price, by)
	}
	if price, by := quoteAt(t, d, id, "2024-06-07"); !dec(price).Equal(dec("120.888")) || by != "test.old" {
		t.Errorf("the stored 2024-06-07 = %s by %s, want 120.888 by test.old", price, by)
	}
	if price, by := quoteAt(t, d, id, "2024-06-10"); !dec(price).Equal(dec("999")) || by != "second.fake" {
		t.Errorf("the stored 2024-06-10 = %s by %s, want 999 by second.fake", price, by)
	}
	if _, asTraded, _ := pricesState(t, d, id); asTraded != 0 {
		t.Errorf("as_traded = %d, want 0", asTraded)
	}
}
