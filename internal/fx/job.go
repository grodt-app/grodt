package fx

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/fx/q"
	"github.com/grodt-app/grodt/internal/jobs"
)

// Frankfurter is the address of the Frankfurter API, which serves the ECB's reference rates. No key.
const Frankfurter = "https://api.frankfurter.dev/v1/"

// Job is the core's fx job: weekdays at 16:30 Central European time, after the ECB publishes, it fetches the rates of
// the currencies in use (any account's, instrument's or portfolio's, and any user's home currency, except EUR) for the days not fetched
// yet. A currency is fetched from ten days before the earliest ledger date (or before today without one), so that
// every ledger date has a rate, and then up to today. Each call fetches one request's worth: at most 90 days, for the
// currencies that need the same days. The days fetched are kept per currency, so a day the ECB published nothing for
// is not asked again, and the work is worked out again at every call: a run needs no cursor or arguments.
type Job struct {
	DB     *db.DB
	URL    string           // Frankfurter's address, ending in "/"; tests point it at a fake
	Now    func() time.Time // the time the job decides by; tests fix it
	Client *http.Client     // the HTTP client the fetch sends with; nil means http.DefaultClient
}

// client is the HTTP client the job fetches with: Client, or http.DefaultClient without it.
func (j *Job) client() *http.Client {
	if j.Client != nil {
		return j.Client
	}
	return http.DefaultClient
}

// Schedule and TimeZone of the fx job.
const (
	Schedule = "30 16 * * 1-5"
	TimeZone = "Europe/Berlin"
)

var cet = mustLoad(TimeZone)

func mustLoad(name string) *time.Location {
	loc, err := time.LoadLocation(name)
	if err != nil {
		panic(err)
	}
	return loc
}

const (
	chunk = 90 // days per request
	// The ECB's first reference rates; nothing is fetched before.
	firstECBDay = "1999-01-04"
)

// state is what a call works from: today in Central European time, the currencies in use, the first day each
// should have, and the days fetched for each.
type state struct {
	now, today, want time.Time
	needed           []string
	from, to         map[string]time.Time // the days fetched: from from to to, without a gap; absent for none
}

func (j *Job) state(ctx context.Context) (st state, err error) {
	st.now = j.Now()
	st.today = day(st.now.In(cet))
	st.needed, err = q.New().UsedCurrencies(ctx, j.DB)
	if err != nil {
		return st, err
	}
	// The date aggregate is "" without a transaction, the day's text otherwise.
	earliest, err := q.New().EarliestTransactionDate(ctx, j.DB)
	if err != nil {
		return st, err
	}
	first := st.today
	if earliest != "" {
		at, err := time.Parse(time.DateOnly, earliest)
		if err != nil {
			return st, err
		}
		if at.Before(first) {
			first = at
		}
	}
	ecb, _ := time.Parse(time.DateOnly, firstECBDay)
	st.want = later(first.AddDate(0, 0, -10), ecb)
	st.from, st.to = map[string]time.Time{}, map[string]time.Time{}
	fetched, err := q.New().FetchedCurrencies(ctx, j.DB, st.needed)
	if err != nil {
		return st, err
	}
	for _, f := range fetched {
		st.from[f.Currency], st.to[f.Currency] = f.FetchedFrom.Time, f.FetchedTo.Time
	}
	return st, nil
}

// day is t's calendar date as midnight UTC, the form dates come from the database in.
func day(t time.Time) time.Time { return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC) }

func earlier(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// span is a range of days, both included.
type span struct{ start, end time.Time }

// next returns the days to fetch next for currency c, if any: back from the days fetched to want, or on from them to
// today, at most chunk days, always next to the days fetched so that they stay without a gap.
func (st state) next(c string) (span, bool) {
	from, ok := st.from[c]
	switch {
	case !ok:
		return span{st.want, earlier(st.want.AddDate(0, 0, chunk-1), st.today)}, true
	case from.After(st.want):
		return span{later(st.want, from.AddDate(0, 0, -chunk)), from.AddDate(0, 0, -1)}, true
	case st.to[c].Before(st.today):
		to := st.to[c]
		return span{to.AddDate(0, 0, 1), earlier(to.AddDate(0, 0, chunk), st.today)}, true
	}
	return span{}, false
}

// BackfillDue says whether a currency in use has no rates fetched yet, or none back to ten days before the earliest
// ledger date: what a write that introduces a new currency, or a row before the first stored rate, leaves behind.
func (j *Job) BackfillDue(ctx context.Context) (bool, error) {
	st, err := j.state(ctx)
	if err != nil {
		return false, err
	}
	for _, c := range st.needed {
		if from, ok := st.from[c]; !ok || from.After(st.want) {
			return true, nil
		}
	}
	return false, nil
}

// Run is the job's handler: one call fetches the next days of the currencies whose next days start latest, so that a
// backfill that keeps failing never keeps today's rates from being fetched, and continues, until every currency is
// fetched to today. Then, when today's rates are not stored, it waits for them while the ECB may still publish (see
// waitForToday).
func (j *Job) Run(ctx context.Context, _ jobs.Call) (jobs.Result, error) {
	st, err := j.state(ctx)
	if err != nil {
		return jobs.Result{}, err
	}
	if len(st.needed) == 0 {
		return jobs.Done("Nothing to fetch: no account, instrument, portfolio or user uses a currency other than the euro."), nil
	}
	groups := map[span][]string{}
	for _, c := range st.needed {
		if s, ok := st.next(c); ok {
			groups[s] = append(groups[s], c)
		}
	}
	if len(groups) > 0 {
		first := nextSpan(groups)
		if err := j.fetch(ctx, st, first, groups[first]); err != nil {
			return jobs.Result{}, err
		}
		if len(groups) > 1 || first.end.Before(st.today) {
			return jobs.Continue(nil, 0), nil
		}
	}
	// The date aggregate is "" when no rate is stored, the day's text otherwise.
	latest, err := q.New().LatestDateOf(ctx, j.DB, st.needed)
	if err != nil {
		return jobs.Result{}, err
	}
	today := st.today.Format(time.DateOnly)
	if latest != "" && latest == today {
		return jobs.Done("Rates up to " + today + "."), nil
	}
	switch waitForToday(st.now) {
	case "wait":
		// The real clock, not j.Now: the scheduler calls again by it.
		return jobs.NotReady(time.Now().Add(30*time.Minute), "Today's rates are not published yet."), nil
	case "none":
		return jobs.Done("No rate published today."), nil
	}
	if latest == "" {
		return jobs.Done("No rates published yet."), nil
	}
	return jobs.Done("Rates up to " + latest + "."), nil
}

// nextSpan returns the span of the group to fetch next: the span whose start is latest, and of two with the same start,
// the one whose end is earlier.
func nextSpan(groups map[span][]string) span {
	var first span
	for s := range groups {
		if first.start.IsZero() || s.start.After(first.start) || s.start.Equal(first.start) && s.end.Before(first.end) {
			first = s
		}
	}
	return first
}

// waitForToday says what a missing rate for today means at now, in Central European time: "wait" on a weekday from
// 16:30, the job's time, after the ECB publishes, until 21:00; "none" on a weekday after 21:00, when no rate was
// published today (an ECB holiday); "" before 16:30 and at weekends, when none is expected yet or at all.
func waitForToday(now time.Time) string {
	now = now.In(cet)
	if now.Weekday() == time.Saturday || now.Weekday() == time.Sunday {
		return ""
	}
	switch minutes := now.Hour()*60 + now.Minute(); {
	case minutes >= 21*60:
		return "none"
	case minutes >= 16*60+30:
		return "wait"
	}
	return ""
}

// noRateIn says whether resp is Frankfurter's answer to a range that starts after its today: 404 with
// {"message":"not found"}. Its day is UTC's, so from midnight Central European time until midnight UTC the job's
// today alone gets it; a past range with no rate gets 200 with the last rate before it. Any other 404 is
// not this answer.
func noRateIn(resp *http.Response) bool {
	var body struct {
		Message string `json:"message"`
	}
	return resp.StatusCode == http.StatusNotFound &&
		json.NewDecoder(io.LimitReader(resp.Body, 4<<10)).Decode(&body) == nil && body.Message == "not found"
}

// fetch asks Frankfurter for the rates of currencies over s and stores them: a rate that is new or changed is written,
// raising its currency's fxRev, and the days of s count as fetched, except today while its rate is missing. A range
// from today that Frankfurter has no rate in (noRateIn) is fetched with none; the same answer for a range that starts
// earlier fails, so that a Frankfurter answering 404 to everything does not count past days as fetched.
func (j *Job) fetch(ctx context.Context, st state, s span, currencies []string) error {
	symbols := strings.Join(currencies, ",")
	if !slices.Contains(currencies, "USD") {
		// USD has a rate on every ECB day: asked beside the others, a past range without a rate of theirs answers 200,
		// not 404, and counts as fetched.
		symbols += ",USD"
	}
	url := fmt.Sprintf("%s%s..%s?base=EUR&symbols=%s", j.URL, s.start.Format(time.DateOnly), s.end.Format(time.DateOnly), symbols)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	resp, err := j.client().Do(req)
	if err != nil {
		return fmt.Errorf("fetching the rates: %w", err)
	}
	defer resp.Body.Close()
	// Rates are read as the text of their JSON numbers, never through a float.
	var body struct {
		Rates map[string]map[string]json.Number `json:"rates"`
	}
	switch {
	case resp.StatusCode == http.StatusOK:
		if err := json.NewDecoder(io.LimitReader(resp.Body, 4<<20)).Decode(&body); err != nil {
			return fmt.Errorf("reading the rates: %w", err)
		}
	case s.start.Before(st.today) || !noRateIn(resp):
		return fmt.Errorf("fetching the rates: Frankfurter answered %s", resp.Status)
	}
	dates := map[string][]string{}
	rates := map[string][]decimal.Decimal{}
	for date, byCurrency := range body.Rates {
		if d, err := time.Parse(time.DateOnly, date); err != nil || d.After(st.today) {
			return fmt.Errorf("reading the rates: %q is not a date up to today", date)
		}
		for c, n := range byCurrency {
			if !slices.Contains(currencies, c) {
				continue
			}
			r, err := decimal.NewFromString(n.String())
			if err != nil || !r.IsPositive() {
				return fmt.Errorf("reading the rates: %s on %s is %q, not a rate", c, date, n)
			}
			dates[c] = append(dates[c], date)
			rates[c] = append(rates[c], r.Round(10))
		}
	}
	return db.BeginFunc(ctx, j.DB, func(tx *db.Tx) error {
		for _, c := range currencies {
			var changed int64
			for i, date := range dates[c] {
				n, err := q.New().UpsertRate(ctx, tx, q.UpsertRateParams{Currency: c, Date: date, Rate: db.Decimal{Decimal: rates[c][i]}})
				if err != nil {
					return err
				}
				changed += n
			}
			fetched := s.end
			if !s.end.Before(st.today) && !slices.Contains(dates[c], st.today.Format(time.DateOnly)) {
				fetched = st.today.AddDate(0, 0, -1) // asked again until it is published
			}
			var rev int
			if changed > 0 {
				rev = 1
			}
			if err := q.New().UpsertFetchedDays(ctx, tx, q.UpsertFetchedDaysParams{Currency: c, Rev: int64(rev),
				FetchedFrom: db.Time{Time: s.start}, FetchedTo: db.Time{Time: fetched}}); err != nil {
				return err
			}
		}
		return nil
	})
}
