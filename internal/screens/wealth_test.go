package screens

import (
	"fmt"
	"strings"
	"testing"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/figures"
	"github.com/grodt-app/grodt/internal/format"
	"github.com/grodt-app/grodt/internal/fx"
)

var (
	long, kids     = uuid.NewV7(), uuid.NewV7()
	erste, swiss   = uuid.NewV7(), uuid.NewV7()
	emptyBrokerage = uuid.NewV7()
	main, franken  = uuid.NewV7(), uuid.NewV7()
	swissAccount   = uuid.NewV7()
	xyz, abc, qqq  = uuid.NewV7(), uuid.NewV7(), uuid.NewV7()
)

func wealthNames() *Names {
	return &Names{
		Portfolios: []api.Portfolio{{ID: long, Name: "Long", Currency: "EUR"},
			{ID: kids, Name: "Kids", Currency: "EUR", LongTerm: false}},
		Brokerages: []api.Choice{{ID: erste, Name: "Erste"}, {ID: swiss, Name: "Swissquote"}, {ID: emptyBrokerage, Name: "Empty"}},
		Accounts: []api.Account{{ID: main, BrokerageID: erste, Name: "Main", Currency: "EUR"},
			{ID: franken, BrokerageID: erste, Name: "Franken", Currency: "CHF"},
			{ID: swissAccount, BrokerageID: swiss, Name: "Swiss", Currency: "CHF"}},
		Name:        map[uuid.UUID]string{long: "Long", kids: "Kids", erste: "Erste", swiss: "Swissquote", emptyBrokerage: "Empty", main: "Main", franken: "Franken", swissAccount: "Swiss"},
		BrokerageOf: map[uuid.UUID]uuid.UUID{main: erste, franken: erste, swissAccount: swiss},
		Instruments: map[uuid.UUID]api.Instrument{xyz: instrument(xyz, "XYZ", "XYZ Corp", "CHF"),
			abc: instrument(abc, "ABC", "ABC Corp", "EUR"), qqq: instrument(qqq, "QQQ", "QQQ Inc", "USD")},
	}
}

// rowLines are rows as "<name>: <detail> | <value> | <return> <direction>", the partial flag after.
func rowLines(rows []api.ScreenRow) string {
	var out []string
	for _, r := range rows {
		line := r.Name + ": " + r.Detail + " | " + r.Value + " | " + r.Return.Text + " " + r.Return.Direction
		if r.Partial {
			line += " partial"
		}
		out = append(out, strings.ReplaceAll(line, "\u00a0", "_"))
	}
	return strings.Join(out, "\n")
}

// chartLine is a chart as "<change>, <return>, <n> points".
func chartLine(c api.Chart) string {
	return fmt.Sprintf("%s %s, %s %s, %d points", c.Change.Text, c.Change.Direction, c.Return.Text, c.Return.Direction, len(c.Points))
}

// Wealth shows the net worth, each portfolio in its own currency, and each brokerage in the home currency with its
// accounts counted.
func TestWealthShowsTheNetWorthAndEveryPortfolioAndBrokerage(t *testing.T) {
	t.Parallel()
	got, missing := Wealth(WealthInput{
		Base: Base{Format: format.For("en-GB"), Names: wealthNames()}, Currency: "EUR",
		Hero:       fig("1175", "1275", "150", "50"),
		Portfolios: []figures.Figures{fig("1175", "1275", "150", "50"), {Value: dec("100"), PaidIn: dec("100")}},
		Brokerages: []figures.Figures{{Value: dec("950"), PaidIn: dec("950")},
			{Value: dec("325"), PaidIn: dec("275"), Profit: dec("50"), Return: dec("0.1818")}, {Value: dec("0"), PaidIn: dec("0")}},
		Chart: ChartData{Dates: []string{"2026-11-01", "2026-11-02"}, Series: []figures.Figures{fig("1000", "1000", "0", "0"), fig("1100", "1000", "0", "100")}},
		Stale: true, FailedJobs: 2, NoProvider: true,
	})
	if missing {
		t.Error("the screen reports a missing rate with none")
	}
	if got.Hero.Value != "€1,175.00" || got.Hero.Partial {
		t.Errorf("the hero is %+v", got.Hero)
	}
	if want := "Long: EUR | €1,175.00 | +3.92% up\nKids: EUR | €100.00 | 0.00% flat"; rowLines(got.Portfolios) != want {
		t.Errorf("the portfolios are\n%s\nwant\n%s", rowLines(got.Portfolios), want)
	}
	if want := "Erste: 2 accounts | €950.00 | 0.00% flat\nSwissquote: 1 account | €325.00 | +18.18% up\nEmpty: No accounts | €0.00 | 0.00% flat"; rowLines(got.Brokerages) != want {
		t.Errorf("the brokerages are\n%s\nwant\n%s", rowLines(got.Brokerages), want)
	}
	if got.Stale != true || got.FailedJobs != 2 || got.NoProvider != true {
		t.Errorf("the data status is %+v", got)
	}
	if got.Incomplete != nil {
		t.Errorf("the screen is incomplete: %s", *got.Incomplete)
	}
	if want := "+€100.00 up, +10.00% up, 2 points"; chartLine(got.Chart) != want {
		t.Errorf("the chart is %s, want %s", chartLine(got.Chart), want)
	}
}

// A missing rate makes the hero and the brokerage rows partial, is named once in the Partial line, and is reported so
// that the handler queues its backfill.
func TestWealthShowsWhatItLeavesOutAndReportsAMissingRate(t *testing.T) {
	t.Parallel()
	got, missing := Wealth(WealthInput{
		Base: Base{Format: format.For("en-GB"), Names: wealthNames()}, Currency: "EUR",
		Hero: figures.Figures{Value: dec("0"), PaidIn: dec("0"), Profit: dec("0"),
			Missing: []fx.Missing{{From: "USD", To: "EUR", Date: "2026-11-02"}}},
		Portfolios: []figures.Figures{{}, {}},
		Brokerages: []figures.Figures{{Missing: []fx.Missing{{From: "USD", To: "EUR", Date: "2026-11-02"}}}, {}, {}},
		Chart:      ChartData{Dates: []string{"2026-11-02"}, Series: []figures.Figures{{}}},
	})
	if !missing {
		t.Error("the screen does not report the missing rate")
	}
	if !got.Hero.Partial || !got.Brokerages[0].Partial {
		t.Errorf("the hero or the brokerage is not partial: %+v, %+v", got.Hero, got.Brokerages[0])
	}
	if got.Incomplete == nil {
		t.Fatal("the screen is not partial")
	}
	want := "Partial: no USD/EUR rate on 2 Nov 2026."
	if *got.Incomplete != want {
		t.Errorf("the partial line is %q, want %q", *got.Incomplete, want)
	}
}

// A holding the figures leave out whole is named once in the Partial line, with the first date its rate was missing.
func TestWealthNamesAHoldingLeftOutWhole(t *testing.T) {
	t.Parallel()
	leftOut := figures.LeftOut{Instrument: qqq, Missing: fx.Missing{From: "USD", To: "EUR", Date: "2026-10-20"}}
	got, missing := Wealth(WealthInput{Base: Base{Format: format.For("en-GB"), Names: wealthNames()}, Currency: "EUR",
		Hero:       figures.Figures{LeftOut: []figures.LeftOut{leftOut}},
		Portfolios: []figures.Figures{{}, {}},
		Brokerages: []figures.Figures{{LeftOut: []figures.LeftOut{leftOut}}, {}, {}},
		Chart:      ChartData{Dates: []string{"2026-11-02"}, Series: []figures.Figures{{}}},
	})
	if missing {
		t.Error("a holding left out whole is no missing rate for the backfill")
	}
	if !got.Hero.Partial || !got.Brokerages[0].Partial {
		t.Errorf("the hero or the brokerage is not partial: %+v, %+v", got.Hero, got.Brokerages[0])
	}
	if got.Incomplete == nil || *got.Incomplete != "Partial: QQQ Inc left out: no USD/EUR rate on 20 Oct 2026." {
		t.Errorf("the partial line is %v", got.Incomplete)
	}
}

// In hu-HU the figures are formatted there.
func TestWealthFormatsInTheUsersLocale(t *testing.T) {
	t.Parallel()
	got, _ := Wealth(WealthInput{Base: Base{Format: format.For("hu-HU"), Names: wealthNames()}, Currency: "EUR",
		Hero:       fig("1175", "1275", "150", "50"),
		Portfolios: []figures.Figures{{Value: dec("1175"), PaidIn: dec("1275"), Return: dec("0.0392")}, {}},
		Brokerages: []figures.Figures{{}, {}, {}},
		Chart:      ChartData{Dates: []string{"2026-11-01"}, Series: []figures.Figures{fig("1175", "1275", "0", "0")}},
	})
	if got.Hero.Value != "1175,00\u00a0EUR" {
		t.Errorf("in hu-HU the hero's value is %q, want 1175,00_EUR", got.Hero.Value)
	}
}
