package acceptance

import (
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// describeHome writes the Home screen in lines: the total, each month line in order, and each year.
func describeHome(h api.HomeScreen) string {
	lines := []string{"total " + h.Total.Value}
	for _, l := range h.Month.Lines {
		portfolio := "No portfolio"
		if l.Portfolio != nil {
			portfolio = *l.Portfolio
		}
		status := "open"
		if l.Done {
			status = "done"
		}
		lines = append(lines, fmt.Sprintf("%s · %s · %s · %s", portfolio, l.Target, l.Period, status))
	}
	for _, y := range h.Years {
		lines = append(lines, fmt.Sprintf("%s invested %s growth %s", y.Year, y.Invested.Text, y.Growth.Text))
	}
	return strings.Join(lines, "\n")
}

// Home is the long-term habit screen through the API: its total counts only long-term money, its month lists an open
// line before a done one, and its years have the current year.
func TestHomeShowsTheLongTermHabit(t *testing.T) {
	t.Parallel()
	_, c := start(t)
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	c.Want("PATCH", "/api/v1/me", api.MeUpdate{HomeCurrency: new("EUR")}, http.StatusOK)

	erste := apitest.AddBrokerage(t, c, "Erste")
	main := apitest.AddAccount(t, c, erste, "Main", "EUR")
	growth := apitest.AddPortfolio(t, c, "Growth", "EUR")
	var other api.Portfolio
	if status := c.Do("POST", "/api/v1/portfolios",
		api.PortfolioCreate{Name: "Spending", Currency: "EUR", LongTerm: new(false)}, &other); status != http.StatusCreated {
		t.Fatalf("POST /portfolios = %d, want 201", status)
	}
	instrument := apitest.AddEquity(t, c, "VWCE", "XETR", "EUR", "Vanguard FTSE All-World")
	apitest.AddPlanLine(t, c, new(growth.ID.String()), "100", "EUR", "monthly")
	apitest.AddPlanLine(t, c, new(other.ID.String()), "100", "EUR", "monthly")
	apitest.PostTransaction(t, c, apitest.Entry("deposit", main, &other, today, "50", "EUR", ""))
	apitest.PostTransaction(t, c, apitest.Trade("buy", main, &growth, today, instrument, "1", "100", "external"))

	got := describeHome(apitest.Home(t, c))
	want := strings.Join([]string{
		"total €100.00",
		"Spending · €100.00 · monthly · open",
		"Growth · €100.00 · monthly · done",
		today[:4] + " invested €100.00 growth €0.00",
	}, "\n")
	if got != want {
		t.Errorf("Home is\n%s\nwant\n%s", got, want)
	}
}
