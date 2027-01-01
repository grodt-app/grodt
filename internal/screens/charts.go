package screens

import (
	"net/url"
	"slices"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/figures"
)

// The charts of the screens: each screen endpoint with a chart takes its range in its own query,
// range= (one of figures.Ranges, ALL when left out), or from= and to= (to being today when left out), and
// answers the chart beside the rest of the screen.

// ChartQuery is the range a screen's chart is asked for: a range name, or the dates from and to.
type ChartQuery struct{ name, from, to string }

// CheckChart reads the chart's range from q, today being the user's, and returns the field and message of a
// range it refuses; both empty when it does not. The handler writes the message as its bad_request error.
func CheckChart(q url.Values, today string) (ChartQuery, string, string) {
	c := ChartQuery{name: q.Get("range"), from: q.Get("from"), to: q.Get("to")}
	if !q.Has("to") {
		c.to = today
	}
	switch {
	case q.Has("range") && (q.Has("from") || q.Has("to")):
		return c, "range", "cannot go with from and to."
	case q.Has("range") && !slices.Contains(figures.Ranges, c.name):
		return c, "range", "is not one of 1W, 1M, 3M, 6M, YTD, 1Y and ALL."
	case q.Has("range"):
		return c, "", ""
	case q.Has("to") && !q.Has("from"):
		return c, "from", "is required with to."
	case !q.Has("from"):
		c.name = "ALL"
		return c, "", ""
	case !api.IsDate(c.from):
		return c, "from", "is not a date as YYYY-MM-DD."
	case !api.IsDate(c.to):
		return c, "to", "is not a date as YYYY-MM-DD."
	case c.to > today:
		return c, "to", "is after today."
	case c.from > c.to:
		return c, "from", "is after to."
	default:
		return c, "", ""
	}
}

// Dates are the dates of the chart, first being the first date of what it shows ("" for none), where all starts.
func (c ChartQuery) Dates(first string) []string {
	from := c.from
	if c.name != "" {
		from = figures.Start(c.name, c.to, first)
	}
	return figures.Dates(from, c.to)
}

// ChartData are a chart's dates and the figures at the end of each.
type ChartData struct {
	Dates  []string
	Series []figures.Figures
}

// chartOf is the chart of series, the figures at the end of each of dates, in currency.
func (s *screen) chartOf(dates []string, series []figures.Figures, currency string) api.Chart {
	places := api.Minor(currency)
	out := api.Chart{Points: make([]api.ChartPoint, 0, len(series))}
	for i, f := range series {
		s.noteFigures(f)
		value := f.Value.Round(places)
		out.Points = append(out.Points, api.ChartPoint{Date: s.f.Date(dates[i]),
			Value: api.Amount{Amount: value, Text: s.f.Money(value, currency)}})
	}
	first, last := series[0], series[len(series)-1]
	change, ret := figures.RangeReturn(first, last)
	out.Change = s.money(change, currency)
	out.Return = s.percent(ret)
	parts := figures.RangeParts(first, last, places)
	p := &api.ChartParts{PaidIn: s.f.Money(parts.PaidIn, currency), Withdrawn: s.f.Money(parts.Withdrawn, currency),
		EndValue: s.f.Money(parts.End, currency)}
	if parts.HasStart {
		p.Start, p.StartValue = new(s.f.Date(dates[0])), new(s.f.Money(parts.Start, currency))
	}
	out.Parts = p
	return out
}

// hero is the figures fig of a scope in currency, as a screen shows them above its chart: its value, and whether it
// is partial.
func (s *screen) hero(fig figures.Figures, currency string) api.Hero {
	return api.Hero{Value: s.f.Money(fig.Value, currency), Partial: s.noteFigures(fig)}
}
