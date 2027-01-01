package fx

import (
	"context"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/fx/q"
	"github.com/grodt-app/grodt/internal/jobs"
)

// countingTransport is an http.DefaultTransport that counts the requests sent through it, so that a test sees that
// the job fetched through its Client.
type countingTransport struct{ n int }

func (c *countingTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	c.n++
	return http.DefaultTransport.RoundTrip(r)
}

// TestFetch asks a fake Frankfurter through the job's Client, and checks what it stored: a rate rounded to 10
// decimals, a 404 for today's range counted as no rate, and any other answer a failed call.
func TestFetch(t *testing.T) {
	t.Parallel()
	today := day(time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC))
	for _, c := range []struct {
		name     string
		status   int
		body     string
		start    time.Time
		wantRate string // "" for no rate stored
		wantTo   string // the day fx_currencies says was fetched to, "" for none
		wantErr  string
	}{
		{"a rate with more decimals is stored with 10", http.StatusOK,
			`{"rates":{"2026-11-20":{"USD":1.23456789012345}}}`, today, "1.2345678901", "2026-11-20", ""},
		{"a 404 for today is no rate, and today is asked again", http.StatusNotFound,
			`{"message":"not found"}`, today, "", "2026-11-19", ""},
		{"another status fails the call", http.StatusInternalServerError, `{}`, today, "", "",
			"fetching the rates: Frankfurter answered 500 Internal Server Error"},
		{"a 404 for a range before today fails the call", http.StatusNotFound,
			`{"message":"not found"}`, today.AddDate(0, 0, -10), "", "",
			"fetching the rates: Frankfurter answered 404 Not Found"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			d := dbtest.Open(t)
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(c.status)
				_, _ = io.WriteString(w, c.body)
			}))
			t.Cleanup(srv.Close)
			transport := &countingTransport{}
			j := &Job{DB: d, URL: srv.URL + "/", Client: &http.Client{Transport: transport}}

			err := j.fetch(ctx, state{today: today}, span{c.start, today}, []string{"USD"})
			if transport.n != 1 {
				t.Errorf("the job sent %d requests through its Client, want one", transport.n)
			}
			if c.wantErr != "" {
				if err == nil || err.Error() != c.wantErr {
					t.Fatalf("fetch = %v, want %q", err, c.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("fetch: %v", err)
			}
			rates, err := q.New().LoadRates(ctx, d, []string{"USD"})
			if err != nil {
				t.Fatal(err)
			}
			if c.wantRate == "" {
				if len(rates) != 0 {
					t.Errorf("stored %v, want no rate", rates)
				}
			} else if want := decimal.RequireFromString(c.wantRate); len(rates) != 1 || !rates[0].Rate.Equal(want) {
				t.Errorf("stored %v, want USD 2026-11-20 %s", rates, want)
			}
			fetched, err := q.New().FetchedCurrencies(ctx, d, []string{"USD"})
			if err != nil {
				t.Fatal(err)
			}
			got := ""
			if len(fetched) == 1 {
				got = fetched[0].FetchedTo.Time.Format(time.DateOnly)
			}
			if got != c.wantTo {
				t.Errorf("the days fetched to %s, want %s", got, c.wantTo)
			}
		})
	}
}

// TestNextSpan says which group of currencies a call fetches next: the one whose next days start latest, and of two
// with the same start, the one whose end is earlier.
func TestNextSpan(t *testing.T) {
	t.Parallel()
	date := func(s string) time.Time {
		d, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	for _, c := range []struct {
		name   string
		groups map[span][]string
		want   span
	}{
		{"one group", map[span][]string{
			{date("2006-01-01"), date("2006-04-01")}: {"USD"},
		}, span{date("2006-01-01"), date("2006-04-01")}},
		{"the latest start", map[span][]string{
			{date("2006-01-01"), date("2006-04-01")}: {"USD"},
			{date("2026-11-20"), date("2026-11-20")}: {"ISK"},
		}, span{date("2026-11-20"), date("2026-11-20")}},
		{"of the same start, the earlier end", map[span][]string{
			{date("2026-11-10"), date("2026-11-20")}: {"USD"},
			{date("2026-11-10"), date("2026-11-15")}: {"ISK"},
		}, span{date("2026-11-10"), date("2026-11-15")}},
	} {
		if got := nextSpan(c.groups); !got.start.Equal(c.want.start) || !got.end.Equal(c.want.end) {
			t.Errorf("%s: nextSpan = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestFetchAsksForUSDBesideTheOthers: USD is asked beside the currencies, which are the ones stored and marked
// fetched; when USD is already among them, it is asked once.
func TestFetchAsksForUSDBesideTheOthers(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	today := day(time.Date(2026, 11, 20, 0, 0, 0, 0, time.UTC))
	s := span{day(time.Date(2010, 1, 4, 0, 0, 0, 0, time.UTC)), day(time.Date(2010, 1, 8, 0, 0, 0, 0, time.UTC))}
	server := func(t *testing.T) (*Job, *string) {
		t.Helper()
		asked := new(string)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			*asked = r.URL.Query().Get("symbols")
			w.WriteHeader(http.StatusOK)
			_, _ = io.WriteString(w, `{"rates":{"2010-01-04":{"USD":1.4}}}`)
		}))
		t.Cleanup(srv.Close)
		return &Job{DB: dbtest.Open(t), URL: srv.URL + "/"}, asked
	}

	j, asked := server(t)
	if err := j.fetch(ctx, state{today: today}, s, []string{"ISK"}); err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if *asked != "ISK,USD" {
		t.Errorf("the symbols asked = %q, want %q", *asked, "ISK,USD")
	}
	rates, err := q.New().LoadRates(ctx, j.DB, []string{"ISK", "USD"})
	if err != nil {
		t.Fatal(err)
	}
	if len(rates) != 0 {
		t.Errorf("stored %v, want no rate", rates)
	}
	fetched, err := q.New().FetchedCurrencies(ctx, j.DB, []string{"ISK"})
	if err != nil {
		t.Fatal(err)
	}
	got := ""
	if len(fetched) == 1 {
		got = fetched[0].FetchedTo.Time.Format(time.DateOnly)
	}
	if got != "2010-01-08" {
		t.Errorf("ISK was fetched to %q, want 2010-01-08", got)
	}

	j, asked = server(t)
	if err := j.fetch(ctx, state{today: today}, s, []string{"USD"}); err != nil {
		t.Fatalf("fetch: %v", err)
	}
	if *asked != "USD" {
		t.Errorf("the symbols asked = %q, want %q", *asked, "USD")
	}
}

// TestState says what a call works from on the seeded ledger at a fixed time: the currencies in use, today in Central
// European time, the first day to have, and the days fetched so far.
func TestState(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := time.Date(2026, 11, 20, 17, 0, 0, 0, cet)
	j := &Job{DB: dbtest.Seed(t), Now: func() time.Time { return now }}

	st, err := j.state(ctx)
	if err != nil {
		t.Fatalf("state: %v", err)
	}
	date := func(s string) time.Time {
		d, err := time.Parse(time.DateOnly, s)
		if err != nil {
			t.Fatal(err)
		}
		return d
	}
	if fmt.Sprint(st.needed) != "[USD]" || !st.today.Equal(date("2026-11-20")) || !st.want.Equal(date("2026-11-10")) {
		t.Errorf("state = %+v, want USD needed, today 2026-11-20 and want 2026-11-10", st)
	}
	if !st.from["USD"].Equal(date("2026-01-01")) || !st.to["USD"].Equal(date("2026-01-31")) {
		t.Errorf("USD was fetched from %s to %s, want 2026-01-01 to 2026-01-31", st.from["USD"], st.to["USD"])
	}
	if s, ok := st.next("USD"); !ok || !s.start.Equal(date("2026-02-01")) || !s.end.Equal(date("2026-05-01")) {
		t.Errorf("next(USD) = %v, %v; want 2026-02-01..2026-05-01", s, ok)
	}
}

// resultText is a result's state and what it says: the summary of a done result, or the reason of one that waits.
func resultText(r jobs.Result) (state, text string) {
	text = r.Summary()
	if reason := r.Reason(); reason != "" {
		text = reason
	}
	return r.State(), text
}

// TestRun asks what one call does on the seeded ledger, whose AAPL needs USD: with today's rates fetched and no rate
// for today, it waits while the ECB may still publish, and finishes with a summary after 21:00; a provider's other
// answer is the call's error; and a rate already stored for today finishes the run.
func TestRun(t *testing.T) {
	t.Parallel()
	at := func(hour, minute int) time.Time { return time.Date(2026, 11, 20, hour, minute, 0, 0, cet) } // a Friday
	for _, c := range []struct {
		name      string
		now       time.Time
		fetchedTo string // the day USD was fetched to, from 2026-11-10; "" leaves the seed's January
		rate      string // the day of USD's rate to add; "" for none
		status    int    // the fake Frankfurter's answer
		wantState string // "" for a call that fails
		wantText  string // the summary, the reason, or the error
	}{
		{"waiting for today's rate", at(17, 0), "2026-11-20", "", http.StatusOK, "waiting", "Today's rates are not published yet."},
		{"no rate published today after 21:00", at(21, 0), "2026-11-20", "", http.StatusOK, "succeeded", "No rate published today."},
		{"another answer fails the call", at(17, 0), "", "", http.StatusInternalServerError, "",
			"fetching the rates: Frankfurter answered 500 Internal Server Error"},
		{"today's rate is stored", at(17, 0), "2026-11-20", "2026-11-20", http.StatusOK, "succeeded", "Rates up to 2026-11-20."},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			d := dbtest.Seed(t)
			if c.fetchedTo != "" {
				dbtest.Exec(t, d, "UPDATE fx_currencies SET fetched_from = '2026-11-10', fetched_to = $1 WHERE currency = 'USD'", c.fetchedTo)
			}
			if c.rate != "" {
				dbtest.Exec(t, d, "INSERT INTO fx_rates (currency, date, rate) VALUES ('USD', $1, '1.1')", c.rate)
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
				w.WriteHeader(c.status)
				_, _ = io.WriteString(w, `{"message":"nothing"}`)
			}))
			t.Cleanup(srv.Close)
			j := &Job{DB: d, URL: srv.URL + "/", Now: func() time.Time { return c.now }}

			res, err := j.Run(context.Background(), jobs.Call{})
			if c.wantState == "" {
				if err == nil || err.Error() != c.wantText {
					t.Fatalf("Run = %v, want the error %q", err, c.wantText)
				}
				return
			}
			if err != nil {
				t.Fatalf("Run: %v", err)
			}
			if state, text := resultText(res); state != c.wantState || text != c.wantText {
				t.Errorf("Run = %s %q, want %s %q", state, text, c.wantState, c.wantText)
			}
		})
	}
}
