package fx

import (
	"errors"
	"testing"
	"time"

	"github.com/shopspring/decimal"
)

func TestRate(t *testing.T) {
	d := decimal.RequireFromString
	rates := Rates{
		// Thursday 19 and Friday 20 November 2026; nothing at the weekend.
		"USD": {{"2026-11-10", d("1.04")}, {"2026-11-19", d("1.05")}, {"2026-11-20", d("1.0512345678")}},
		"HUF": {{"2026-11-19", d("385.5")}, {"2026-11-20", d("386")}},
	}
	for _, c := range []struct {
		name, from, to, date string
		want, fxDate         string // want "" is Missing
	}{
		{"a rate of the day", "EUR", "USD", "2026-11-20", "1.0512345678", "2026-11-20"},
		{"the weekend takes Friday's", "EUR", "USD", "2026-11-22", "1.0512345678", "2026-11-20"},
		{"a day between two rates takes the earlier", "EUR", "USD", "2026-11-18", "1.04", "2026-11-10"},
		{"ten days old is still the rate", "EUR", "USD", "2026-11-30", "1.0512345678", "2026-11-20"},
		{"eleven days old is missing", "EUR", "USD", "2026-12-01", "", ""},
		{"before the first rate is missing", "EUR", "USD", "2026-11-09", "", ""},
		{"into the euro", "HUF", "EUR", "2026-11-20", "0.0025906735751295", "2026-11-20"},
		{"a cross rate goes through the euro", "USD", "HUF", "2026-11-20", "367.1873165356539753", "2026-11-20"},
		{"one leg missing is missing", "HUF", "USD", "2026-11-18", "", ""},
		{"the older leg dates the pair", "USD", "HUF", "2026-11-19", "367.1428571428571429", "2026-11-19"},
		{"a currency with no rates is missing", "EUR", "GBP", "2026-11-20", "", ""},
		{"euro to euro needs no rate", "EUR", "EUR", "2026-11-20", "1", "2026-11-20"},
	} {
		got, fxDate, err := rates.Rate(c.from, c.to, c.date)
		if c.want == "" {
			var m Missing
			if !errors.As(err, &m) || m != (Missing{c.from, c.to, c.date}) {
				t.Errorf("%s: got %s, %v; want Missing", c.name, got, err)
			}
			continue
		}
		if err != nil || !got.Equal(d(c.want)) || fxDate != c.fxDate {
			t.Errorf("%s: got %s on %s, %v; want %s on %s", c.name, got, fxDate, err, c.want, c.fxDate)
		}
	}
	if got := (Missing{"USD", "HUF", "2026-12-01"}).Error(); got != "No USD/HUF rate within ten days before 2026-12-01." {
		t.Errorf("Missing says %q", got)
	}
}

func TestWaitForToday(t *testing.T) {
	at := func(day, hour, minute int) time.Time { return time.Date(2026, 11, day, hour, minute, 0, 0, cet) }
	for _, c := range []struct {
		now  time.Time
		want string
	}{
		{at(20, 16, 29), ""},     // Friday, before the job's time
		{at(20, 16, 30), "wait"}, // the job's time
		{at(20, 20, 59), "wait"}, // still may come
		{at(20, 21, 0), "none"},  // no rate today
		{at(21, 17, 0), ""},      // Saturday
		{at(22, 22, 0), ""},      // Sunday
		{time.Date(2026, 11, 20, 15, 45, 0, 0, time.UTC), "wait"}, // 16:45 in Central European time
	} {
		if got := waitForToday(c.now); got != c.want {
			t.Errorf("waitForToday(%s) = %q, want %q", c.now, got, c.want)
		}
	}
}

func TestNext(t *testing.T) {
	d := func(s string) time.Time { v, _ := time.Parse(time.DateOnly, s); return v }
	st := state{today: d("2026-11-20"), want: d("2025-01-01"),
		from: map[string]time.Time{"USD": d("2026-11-10"), "HUF": d("2025-01-01"), "GBP": d("2024-06-01"), "JPY": d("2025-01-01")},
		to:   map[string]time.Time{"USD": d("2026-11-19"), "HUF": d("2026-01-31"), "GBP": d("2026-11-20"), "JPY": d("2026-11-20")}}
	for _, c := range []struct {
		currency   string
		start, end string // "" for nothing to fetch
	}{
		{"CHF", "2025-01-01", "2025-03-31"}, // new: from want, 90 days on
		{"USD", "2026-08-12", "2026-11-09"}, // back from its first day, 90 days, next to it
		{"HUF", "2026-02-01", "2026-05-01"}, // on from its last day
		{"GBP", "", ""},                     // fetched before want and to today
		{"JPY", "", ""},
	} {
		s, ok := st.next(c.currency)
		if c.start == "" {
			if ok {
				t.Errorf("%s: got %v, want nothing", c.currency, s)
			}
			continue
		}
		if !ok || !s.start.Equal(d(c.start)) || !s.end.Equal(d(c.end)) {
			t.Errorf("%s: got %v %v, want %s..%s", c.currency, s, ok, c.start, c.end)
		}
	}
	// Near today a chunk ends today, and back near want it starts at want.
	near := state{today: d("2026-11-20"), want: d("2026-11-10"), from: map[string]time.Time{"USD": d("2026-11-15")},
		to: map[string]time.Time{"USD": d("2026-11-20")}}
	if s, _ := near.next("CHF"); !s.end.Equal(d("2026-11-20")) {
		t.Errorf("a new currency near today fetches to %s", s.end)
	}
	if s, _ := near.next("USD"); !s.start.Equal(d("2026-11-10")) || !s.end.Equal(d("2026-11-14")) {
		t.Errorf("a back chunk near want = %v", s)
	}
}
