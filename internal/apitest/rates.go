package apitest

import (
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/fx"
)

// FakeRates stands in for Frankfurter (GRODT_TEST_FX_URL), as the live API answered on 2026-11-23:
// GET /{start}..{end}?base=EUR&symbols=A,B answers 404 with notFound when start is after its today, the day of now in
// UTC; otherwise, for each weekday up to the last published day, from the last one on or before start (so a range with
// no rate, such as a weekend or today before the ECB publishes, gets the last rate before it) to end, a rate for each
// symbol. It records what it was asked, as "start..end symbols".
type FakeRates struct {
	mu        sync.Mutex
	today     string // its today: the day of now in UTC
	published string
	asked     []string
	held      chan struct{} // while not nil, each request waits until it is closed
	status    int           // while not 0, every request is answered with it: notFound for 404, an error otherwise
	url       string
	setEnv    func(key, value string) // of the test's servers, or nil
}

// notFound is Frankfurter's answer, with 404, to a range that starts after its today. Checked on the live API on
// 2026-11-23: 2026-11-24..2026-11-24 answered 404 with exactly this body and Content-Type
// application/json; charset=utf-8, as did 1999-01-01..1999-01-03, before its first rate, which the job never asks.
// A past range with no rate, such as 2026-11-21..2026-11-22 (a weekend), answered 200 with the last rate before it:
// {"amount":1.0,"base":"EUR","start_date":"2026-11-20","end_date":"2026-11-20","rates":{"2026-11-20":{"HUF":373.55}}}.
const notFound = `{"message":"not found"}`

// fakeRateOf is the rate the fake publishes for a currency, every day.
var fakeRateOf = map[string]string{"USD": "1.0512345678", "HUF": "385.25"}

// WithFakeRates starts a fake Frankfurter, which has published up to the date published, and returns it with a function
// that makes an in-process server fetch from it. A test of a running binary passes setEnv, which gives it the fake's
// address, and applies nothing. now is a fixed time in RFC 3339 that the fake and the server decide by (GRODT_TEST_NOW),
// or "" for the real clock: the fake decides by the real day and the server's clock is left alone.
func WithFakeRates(t testing.TB, now, published string, setEnv func(key, value string)) (*FakeRates, func(*Config)) {
	t.Helper()
	f := &FakeRates{published: published, setEnv: setEnv}
	var at time.Time
	if now == "" {
		f.today = time.Now().UTC().Format(time.DateOnly)
	} else {
		var err error
		at, err = time.Parse(time.RFC3339, now)
		if err != nil {
			t.Fatal(err)
		}
		f.today = at.UTC().Format(time.DateOnly)
	}
	srv := httptest.NewServer(http.HandlerFunc(f.Serve))
	t.Cleanup(srv.Close)
	f.url = srv.URL + "/"
	if setEnv != nil {
		setEnv("GRODT_TEST_FX_URL", f.url)
	}
	if now != "" {
		f.SetNow(t, now)
	}
	configure := func(c *Config) {
		c.FX = &fx.Job{DB: c.DB, URL: f.url}
		if now != "" {
			c.Now = func() time.Time { return at }
		}
		c.TestJobs = t.TempDir()
	}
	return f, configure
}

// SetNow makes the fake, and the servers the test starts from here on, decide as if it were now (RFC 3339;
// GRODT_TEST_NOW), and the fake's today the day of now in UTC, as Frankfurter's.
func (f *FakeRates) SetNow(t testing.TB, now string) {
	t.Helper()
	at, err := time.Parse(time.RFC3339, now)
	if err != nil {
		t.Fatal(err)
	}
	if f.setEnv != nil {
		f.setEnv("GRODT_TEST_NOW", now)
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	f.today = at.UTC().Format(time.DateOnly)
}

// Serve answers one request as Frankfurter would.
func (f *FakeRates) Serve(w http.ResponseWriter, r *http.Request) {
	start, end, ok := strings.Cut(strings.TrimPrefix(r.URL.Path, "/"), "..")
	_, err1 := time.Parse(time.DateOnly, start)
	to, err2 := time.Parse(time.DateOnly, end)
	symbols := strings.Split(r.URL.Query().Get("symbols"), ",")
	if !ok || err1 != nil || err2 != nil || r.URL.Query().Get("base") != "EUR" {
		http.Error(w, `{"message":"bad request"}`, http.StatusBadRequest)
		return
	}
	f.mu.Lock()
	f.asked = append(f.asked, start+".."+end+" "+strings.Join(symbols, ","))
	today, published, held, status := f.today, f.published, f.held, f.status
	f.mu.Unlock()
	if held != nil {
		<-held
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	switch {
	case status == http.StatusNotFound || status == 0 && start > today:
		w.WriteHeader(http.StatusNotFound)
		fmt.Fprint(w, notFound)
		return
	case status != 0:
		w.WriteHeader(status)
		fmt.Fprint(w, `{"message":"something went wrong"}`)
		return
	}
	first, _ := time.Parse(time.DateOnly, min(start, published))
	for first.Weekday() == time.Saturday || first.Weekday() == time.Sunday {
		first = first.AddDate(0, 0, -1)
	}
	var days []string
	for d := first; !d.After(to) && d.Format(time.DateOnly) <= published; d = d.AddDate(0, 0, 1) {
		if d.Weekday() == time.Saturday || d.Weekday() == time.Sunday {
			continue
		}
		var rates []string
		for _, s := range symbols {
			rate, ok := fakeRateOf[s]
			if !ok {
				rate = "2"
			}
			rates = append(rates, fmt.Sprintf("%q:%s", s, rate))
		}
		days = append(days, fmt.Sprintf("%q:{%s}", d.Format(time.DateOnly), strings.Join(rates, ",")))
	}
	fmt.Fprintf(w, `{"amount":1.0,"base":"EUR","start_date":%q,"end_date":%q,"rates":{%s}}`, first.Format(time.DateOnly), end, strings.Join(days, ","))
}

// Hold makes every request wait, once recorded, until the function it returns is called, which the test's end also
// does.
func (f *FakeRates) Hold(t testing.TB) func() {
	f.mu.Lock()
	defer f.mu.Unlock()
	held := make(chan struct{})
	f.held = held
	var once sync.Once
	release := func() {
		once.Do(func() {
			f.mu.Lock()
			f.held = nil
			f.mu.Unlock()
			close(held)
		})
	}
	t.Cleanup(release)
	return release
}

// Answer makes the fake answer every request with status (with notFound for 404), or as Frankfurter again with 0.
func (f *FakeRates) Answer(status int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.status = status
}

// Publish makes the fake publish up to the date day.
func (f *FakeRates) Publish(day string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.published = day
}

// Requests returns what the fake was asked, as "start..end symbols", oldest first.
func (f *FakeRates) Requests() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return slices.Clone(f.asked)
}

// FXSetUp starts a server, sets up its first user and waits for the fx run every fresh install starts with, which
// has nothing to fetch yet.
func FXSetUp(t testing.TB, configure ...func(*Config)) (*Server, *Client) {
	t.Helper()
	s, c := Start(t, configure...)
	s.StartJobs(t)
	Eventually(t, 15*time.Second, "the fx run every fresh install starts with to finish", func() (bool, string) {
		j := ListJobs(t, c)["fx"]
		return j.Last != nil && j.Active == nil, fmt.Sprintf("%+v", j)
	})
	return s, c
}
