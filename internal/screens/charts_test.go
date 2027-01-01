package screens

import (
	"net/url"
	"os"
	"strconv"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/figures"
	"github.com/grodt-app/grodt/internal/format"
)

// CheckChart reads the chart's range, and refuses what it cannot read with the query field and its message.
func TestCheckChart(t *testing.T) {
	t.Parallel()
	const today = "2026-11-21"
	for _, c := range []struct{ name, query, field, message string }{
		{"all by default", "", "", ""},
		{"a range", "range=1W", "", ""},
		{"dates", "from=2026-11-01&to=2026-11-10", "", ""},
		{"to alone is after today", "to=2026-11-10", "from", "is required with to."},
		{"a range with dates", "range=1M&from=2026-11-01", "range", "cannot go with from and to."},
		{"an unknown range", "range=2W", "range", "is not one of 1W, 1M, 3M, 6M, YTD, 1Y and ALL."},
		{"a bad from", "from=yesterday", "from", "is not a date as YYYY-MM-DD."},
		{"a bad to", "from=2026-11-01&to=tomorrow", "to", "is not a date as YYYY-MM-DD."},
		{"a to after today", "from=2026-11-01&to=2026-11-22", "to", "is after today."},
		{"from after to", "from=2026-11-02&to=2026-11-01", "from", "is after to."},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			q, _ := url.ParseQuery(c.query)
			_, field, message := CheckChart(q, today)
			if field != c.field || message != c.message {
				t.Errorf("CheckChart(%q) = %q, %q; want %q, %q", c.query, field, message, c.field, c.message)
			}
		})
	}
}

// tenYearSeries are 400 dates' figures, the last of a ten-year chart: one for each of figures' dates.
func tenYearSeries() ChartData {
	dates := make([]string, 400)
	series := make([]figures.Figures, 400)
	for i := range dates {
		dates[i] = time.Date(2016, 11, 21, 0, 0, 0, 0, time.UTC).AddDate(0, 0, i*9).Format(time.DateOnly)
		series[i] = fig("1000", "900", "0", itoa(i))
	}
	return ChartData{Dates: dates, Series: series}
}

// itoa is i as a decimal string, without a package.
func itoa(i int) string { return strconv.Itoa(i) }

// A ten-year chart's 400 points are built in under 100 ms.
// measures time: it runs only when GRODT_PERF is set (README.md).
func TestATenYearChartAnswersInUnder100ms(t *testing.T) {
	if os.Getenv("GRODT_PERF") == "" {
		t.Skip("a performance test: run it with GRODT_PERF=1 (see README.md)")
	}
	s := &screen{f: format.For("en-GB")}
	data := tenYearSeries()
	began := time.Now()
	out := s.chartOf(data.Dates, data.Series, "EUR")
	if took := time.Since(began); took > 100*time.Millisecond {
		t.Errorf("a ten-year chart takes %v, want under 100 ms", took)
	}
	if len(out.Points) != 400 {
		t.Errorf("the chart has %d points, want 400", len(out.Points))
	}
}

// BenchmarkATenYearChart measures building a ten-year chart's 400 points.
func BenchmarkATenYearChart(b *testing.B) {
	s := &screen{f: format.For("en-GB")}
	data := tenYearSeries()
	for b.Loop() {
		s.chartOf(data.Dates, data.Series, "EUR")
	}
}

// Dates are the chart's dates: every day, or 400 evenly spaced, from the range's start or the first date.
func TestChartDates(t *testing.T) {
	t.Parallel()
	q, field, _ := CheckChart(url.Values{"range": {"1W"}}, "2026-11-21")
	if field != "" {
		t.Fatal(field)
	}
	dates := q.Dates("2026-01-01")
	if len(dates) != 8 || dates[0] != "2026-11-14" || dates[7] != "2026-11-21" {
		t.Errorf("a week's dates are %v", dates)
	}
	q, _, _ = CheckChart(nil, "2026-11-21")
	if dates := q.Dates("2026-11-20"); len(dates) != 3 || dates[0] != "2026-11-19" {
		t.Errorf("all from the first date is %v", dates)
	}
}

// A place chart's parts are what its change is made of: the first day and the value at its end, what was paid in and
// withdrawn after it, and the value on the last day, as the user's text. A scope with nothing at the start has no
// start.
func TestAPlaceChartsParts(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name                   string
		first, last            figures.Figures
		start, startValue      *string
		paidIn, withdrawn, end string
	}{
		{"from a value", fig("1000", "500", "0", "500"), fig("1300", "700", "50", "650"),
			ptr("3 Nov 2026"), ptr("€1,000.00"), "€200.00", "€50.00", "€1,300.00"},
		{"from nothing", fig("0", "0", "0", "0"), fig("110", "100", "0", "10"),
			nil, nil, "€100.00", "€0.00", "€110.00"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s := &screen{f: format.For("en-GB")}
			got := s.chartOf([]string{"2026-11-03", "2026-11-06"}, []figures.Figures{c.first, c.last}, "EUR")
			p := got.Parts
			if p == nil {
				t.Fatal("the chart has no parts")
			}
			same := func(got, want *string) bool {
				if got == nil || want == nil {
					return got == nil && want == nil
				}
				return *got == *want
			}
			if !same(p.Start, c.start) || !same(p.StartValue, c.startValue) || p.PaidIn != c.paidIn ||
				p.Withdrawn != c.withdrawn || p.EndValue != c.end {
				t.Errorf("the parts are %+v, want start %v, start value %v, paid in %s, withdrawn %s, end %s", p, c.start,
					c.startValue, c.paidIn, c.withdrawn, c.end)
			}
		})
	}
}

// A price chart has no parts: its change is the price's.
func TestAPriceChartHasNoParts(t *testing.T) {
	t.Parallel()
	v := priced(instrument(xyz, "XYZ", "XYZ Corp", "EUR"), "1", "60", "2026-11-20", "60", "60")
	v.Holding = &figures.Holding{InstrumentID: xyz}
	got, _ := HoldingScreen(HoldingScreenInput{Base: Base{Format: format.For("en-GB"), Names: placeNames()},
		Instrument: v.Instrument, Valued: v, Currency: "EUR",
		Quotes:     []figures.Quote{{Date: "2026-11-10", Price: dec("50")}, {Date: "2026-11-20", Price: dec("60")}},
		PriceDates: []string{"2026-11-10", "2026-11-20"}})
	if got.Chart == nil || got.Chart.Parts != nil {
		t.Errorf("the price chart is %+v, want no parts", got.Chart)
	}
}
