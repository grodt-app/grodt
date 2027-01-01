package screens

import (
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/figures"
)

// HomeInput is what Home is built from: the user's formatter, their places and instruments, the long-term figures
// today, over the chart's dates and at each year's end, and this month's plan lines and where they stand.
type HomeInput struct {
	Base
	Currency   string            // the home currency, which the total and the chart are in
	Total      figures.Figures   // the long-term total today
	Chart      ChartData         // the long-term total over the chart's dates
	YearEnds   []string          // the day before the first year, then each year's end, the last being today
	YearSeries []figures.Figures // the long-term figures at each of YearEnds
	Lines      []api.PlanLine    // this month's plan lines, in plan order
	Month      []figures.LineMonth
	Today      string
	Stale      bool
	FailedJobs int
	NoProvider bool
}

// Home answers Home: the long-term total and its growth since the start, this month's plan and year by year. It also
// says whether a rate was missing, so that the handler queues its backfill.
func Home(in HomeInput) (api.HomeScreen, bool) {
	s := &screen{f: in.Format, n: in.Names, reasons: in.Unvalued}
	out := api.HomeScreen{Stale: in.Stale, FailedJobs: in.FailedJobs, NoProvider: in.NoProvider,
		Growth: []api.GrowthPoint{}, Years: []api.GrowthYear{}}
	out.Total = s.hero(in.Total, in.Currency)
	out.Chart = s.chartOf(in.Chart.Dates, in.Chart.Series, in.Currency)
	out.Chart.Points = []api.ChartPoint{}
	places := api.Minor(in.Currency)
	for i, f := range in.Chart.Series {
		s.noteFigures(f)
		value := f.Value.Round(places)
		invested := f.PaidIn.Sub(f.Withdrawn).Round(places)
		growth := value.Sub(invested)
		out.Growth = append(out.Growth, api.GrowthPoint{
			Date:     s.f.Date(in.Chart.Dates[i]),
			Value:    api.Amount{Amount: value, Text: s.f.Money(value, in.Currency)},
			Invested: api.Amount{Amount: invested, Text: s.f.Money(invested, in.Currency)},
			Growth:   api.Amount{Amount: growth, Text: s.f.Money(growth, in.Currency)},
		})
	}
	for i := 1; i < len(in.YearSeries); i++ {
		prev, cur := in.YearSeries[i-1], in.YearSeries[i]
		invested := cur.PaidIn.Sub(cur.Withdrawn).Sub(prev.PaidIn.Sub(prev.Withdrawn)).Round(places)
		change, _ := figures.RangeReturn(prev, cur)
		growth := change.Round(places)
		s.noteFigures(cur)
		year, _ := time.Parse(time.DateOnly, in.YearEnds[i])
		out.Years = append(out.Years, api.GrowthYear{
			Year:     year.Format("2006"),
			Invested: api.Amount{Amount: invested, Text: s.f.Money(invested, in.Currency)},
			Growth:   api.Amount{Amount: growth, Text: s.f.Money(growth, in.Currency)},
		})
	}
	open, done := []api.MonthLine{}, []api.MonthLine{}
	for i, line := range in.Lines {
		if !in.Month[i].Shown {
			continue
		}
		ml := api.MonthLine{ID: line.ID, PortfolioID: line.PortfolioID,
			Target: s.f.Money(line.Amount.Amount, line.Amount.Currency), Period: line.Period,
			Done: in.Month[i].Done, SoFar: in.Month[i].SoFar}
		if line.PortfolioID != nil {
			for _, p := range s.n.Portfolios {
				if p.ID == *line.PortfolioID {
					ml.Portfolio, ml.Icon = new(p.Name), p.Icon
					break
				}
			}
		}
		if ml.Done {
			done = append(done, ml)
		} else {
			open = append(open, ml)
		}
	}
	out.Month = api.PlanMonth{Name: s.f.MonthName(in.Today), HasPlan: len(in.Lines) > 0, Lines: append(open, done...)}
	out.Incomplete = s.close()
	return out, s.missingRate()
}
