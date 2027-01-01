package screens

import (
	"testing"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/figures"
	"github.com/grodt-app/grodt/internal/format"
)

// homeBase is a Home input's base, the en-GB format and the fixture names, and a one-point chart to build on.
func homeBase() HomeInput {
	return HomeInput{Base: Base{Format: format.For("en-GB"), Names: wealthNames()}, Currency: "EUR",
		Chart: ChartData{Dates: []string{"2026-11-01"}, Series: []figures.Figures{fig("1000", "1000", "0", "0")}},
		Today: "2026-12-31"}
}

// TestHomeGrowthSplitsTheValueIntoInvestedAndGrowth checks that a point's invested is paid in less withdrawn and its
// growth is the value less that.
func TestHomeGrowthSplitsTheValueIntoInvestedAndGrowth(t *testing.T) {
	t.Parallel()
	in := homeBase()
	in.Chart = ChartData{Dates: []string{"2026-11-01"}, Series: []figures.Figures{fig("1200", "1100", "100", "200")}}
	got, _ := Home(in)
	if len(got.Growth) != 1 {
		t.Fatalf("the growth has %d points, want 1", len(got.Growth))
	}
	p := got.Growth[0]
	if p.Value.Amount.String() != "1200" || p.Value.Text != "€1,200.00" ||
		p.Invested.Amount.String() != "1000" || p.Invested.Text != "€1,000.00" ||
		p.Growth.Amount.String() != "200" || p.Growth.Text != "€200.00" {
		t.Errorf("the point is %+v, want value 1200, invested 1000 and growth 200", p)
	}
}

// TestHomeYearsAreTheChangeOfEachYear checks the years come oldest first, each with what was invested and the profit
// it gained during the year.
func TestHomeYearsAreTheChangeOfEachYear(t *testing.T) {
	t.Parallel()
	in := homeBase()
	in.YearEnds = []string{"2024-12-31", "2025-12-31", "2026-12-31"}
	in.YearSeries = []figures.Figures{
		fig("1000", "1000", "0", "0"),
		fig("1500", "1500", "100", "100"),
		fig("1800", "1500", "100", "400"),
	}
	got, _ := Home(in)
	if len(got.Years) != 2 {
		t.Fatalf("the years are %+v, want 2", got.Years)
	}
	want := []struct{ year, invested, growth string }{
		{"2025", "400", "100"},
		{"2026", "0", "300"},
	}
	for i, w := range want {
		y := got.Years[i]
		if y.Year != w.year || y.Invested.Amount.String() != w.invested || y.Growth.Amount.String() != w.growth {
			t.Errorf("year %d is %+v, want %s invested %s growth %s", i, y, w.year, w.invested, w.growth)
		}
	}
	if got.Years[0].Invested.Text != "€400.00" || got.Years[0].Growth.Text != "€100.00" ||
		got.Years[1].Invested.Text != "€0.00" || got.Years[1].Growth.Text != "€300.00" {
		t.Errorf("the years' texts are %+v", got.Years)
	}
}

// TestHomeHasNoYearsWithoutHistory checks that an empty series gives an empty years list, not nil.
func TestHomeHasNoYearsWithoutHistory(t *testing.T) {
	t.Parallel()
	got, _ := Home(homeBase())
	if got.Years == nil || len(got.Years) != 0 {
		t.Errorf("the years are %#v, want an empty list", got.Years)
	}
}

// TestHomeListsOpenLinesBeforeDoneOnes checks the plan lists open lines first, then done ones, each in plan order, and
// leaves out lines not shown this month.
func TestHomeListsOpenLinesBeforeDoneOnes(t *testing.T) {
	t.Parallel()
	in := homeBase()
	a, b, c, d := uuid.NewV7(), uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
	line := func(id uuid.UUID) api.PlanLine {
		return api.PlanLine{ID: id, Amount: api.Money{Amount: dec("100"), Currency: "EUR"}, Period: "monthly"}
	}
	in.Lines = []api.PlanLine{line(a), line(b), line(c), line(d)}
	in.Month = []figures.LineMonth{{Shown: true, Done: true}, {Shown: true}, {Shown: true}, {}}
	got, _ := Home(in)
	if !got.Month.HasPlan {
		t.Error("the month has no plan with four lines")
	}
	want := []uuid.UUID{b, c, a}
	if len(got.Month.Lines) != len(want) {
		t.Fatalf("the month's lines are %+v, want %d", got.Month.Lines, len(want))
	}
	for i, id := range want {
		if got.Month.Lines[i].ID != id {
			t.Errorf("line %d is %s, want %s", i, got.Month.Lines[i].ID, id)
		}
	}
}

// TestHomeLineCarriesItsPortfolio checks a line names its portfolio and its icon, a line without one has neither, and
// each carries its target as text.
func TestHomeLineCarriesItsPortfolio(t *testing.T) {
	t.Parallel()
	in := homeBase()
	p := uuid.NewV7()
	in.Names = &Names{Portfolios: []api.Portfolio{{ID: p, Name: "Growth", Icon: new("house"), Currency: "EUR"}}}
	in.Lines = []api.PlanLine{
		{ID: uuid.NewV7(), PortfolioID: &p, Amount: api.Money{Amount: dec("150"), Currency: "EUR"}, Period: "monthly"},
		{ID: uuid.NewV7(), Amount: api.Money{Amount: dec("250"), Currency: "EUR"}, Period: "weekly"},
	}
	in.Month = []figures.LineMonth{{Shown: true}, {Shown: true}}
	got, _ := Home(in)
	if len(got.Month.Lines) != 2 {
		t.Fatalf("the month's lines are %+v, want 2", got.Month.Lines)
	}
	first := got.Month.Lines[0]
	if first.Portfolio == nil || *first.Portfolio != "Growth" || first.Icon == nil || *first.Icon != "house" ||
		first.Target != "€150.00" || first.Period != "monthly" || first.PortfolioID == nil || *first.PortfolioID != p {
		t.Errorf("the portfolio line is %+v, want Growth with house and €150.00", first)
	}
	second := got.Month.Lines[1]
	if second.Portfolio != nil || second.Icon != nil || second.PortfolioID != nil ||
		second.Target != "€250.00" || second.Period != "weekly" {
		t.Errorf("the line without a portfolio is %+v, want no portfolio, icon or id and €250.00", second)
	}
}

// TestHomeMonthIsNamedAfterToday checks the month's name is today's, and that with no lines it has no plan.
func TestHomeMonthIsNamedAfterToday(t *testing.T) {
	t.Parallel()
	got, _ := Home(homeBase())
	if got.Month.Name != "December" {
		t.Errorf("the month is %q, want December", got.Month.Name)
	}
	if got.Month.HasPlan {
		t.Error("the month has a plan with no lines")
	}
	if got.Month.Lines == nil || len(got.Month.Lines) != 0 {
		t.Errorf("the month's lines are %#v, want an empty list", got.Month.Lines)
	}
}

// TestHomeChartHasNoPoints checks the chart keeps its change, return and parts, but Growth draws the points, so the
// chart's own list is empty.
func TestHomeChartHasNoPoints(t *testing.T) {
	t.Parallel()
	in := homeBase()
	in.Chart = ChartData{Dates: []string{"2026-11-01", "2026-11-02"},
		Series: []figures.Figures{fig("1000", "1000", "0", "0"), fig("1100", "1000", "0", "100")}}
	got, _ := Home(in)
	if got.Chart.Points == nil || len(got.Chart.Points) != 0 {
		t.Errorf("the chart's points are %#v, want an empty list", got.Chart.Points)
	}
	if got.Chart.Change.Text != "+€100.00" || got.Chart.Return.Text != "+10.00%" || got.Chart.Parts == nil {
		t.Errorf("the chart is %+v, want a change, return and parts", got.Chart)
	}
	if got.Chart.Parts.PaidIn != "€0.00" || got.Chart.Parts.Withdrawn != "€0.00" || got.Chart.Parts.EndValue != "€1,100.00" {
		t.Errorf("the chart's parts are %+v", got.Chart.Parts)
	}
}
