package apitest

import (
	"fmt"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
)

// WantScreen checks that got, which a screen helper described, is want, a line each.
func WantScreen(t testing.TB, name, got string, want ...string) {
	t.Helper()
	Equal(t, name, got, strings.Join(want, "\n"))
}

// Allocation describes the Portfolio screen's allocation of p, one slice a line, and its Incomplete line; a no-break
// space shows as "_".
func Allocation(t testing.TB, c *Client, p api.Portfolio) string {
	t.Helper()
	s := Must[api.PortfolioScreen](c, "GET", "/api/v1/screens/portfolio/"+p.ID.String(), nil, http.StatusOK)
	lines := []string{fmt.Sprintf("partial %t", s.Allocation.Partial)}
	for _, list := range []struct {
		by     string
		slices []api.AllocationSlice
	}{{"instrument", s.Allocation.Instruments}, {"class", s.Allocation.Classes}} {
		for _, x := range list.slices {
			name := x.Key
			if x.Name != nil {
				name = *x.Name
			}
			lines = append(lines, fmt.Sprintf("%s %s: %s | %s | %s", list.by, name, x.Value, x.Share, x.Ratio))
		}
	}
	lines = append(lines, "incomplete: "+OrDash(s.Incomplete))
	return strings.ReplaceAll(strings.Join(lines, "\n"), "\u00a0", "_")
}

// HoldingScreen describes the Holding screen of instrument in the scope query, with the parts it shares with the other
// screens.
func HoldingScreen(t testing.TB, c *Client, instrument, query string) string {
	t.Helper()
	s := Must[api.HoldingScreen](c, "GET", "/api/v1/screens/holding/"+instrument+query, nil, http.StatusOK)
	lines := []string{fmt.Sprintf("%s (%s): price %s on %s, last trade %t", s.Instrument.Name, s.Listing, OrDash(s.Price),
		OrDash(s.PriceDate), s.LastTrade)}
	if f := s.Figures; f != nil {
		lines = append(lines, fmt.Sprintf("value %s | quantity %s | cost %s | avg %s | gain %s %s | realised %s %s | income %s",
			f.Value, f.Quantity, f.Cost, f.AvgPrice, f.Gain.Text, f.Gain.Direction, f.RealisedGain.Text,
			f.RealisedGain.Direction, f.Income))
	}
	for _, l := range s.Lots {
		lines = append(lines, fmt.Sprintf("lot %s | %s | %s at %s | cost %s", l.Opened, l.Place, l.Quantity, l.Price, l.Cost))
	}
	return DescribeParts(lines, nil, nil, s.Transactions, s.Incomplete)
}

// DescribeParts describes the parts the screens of a place share, one line each; a no-break space shows as "_", so
// that a want can say where one is.
func DescribeParts(head []string, cash []api.CashRow, holdings []api.HoldingRow, txs []api.TransactionRow, incomplete *string) string {
	lines := head
	for _, c := range cash {
		lines = append(lines, fmt.Sprintf("cash %s %s: %s", c.Name, c.Currency, c.Value))
	}
	for _, h := range holdings {
		lines = append(lines, fmt.Sprintf("holding %s: %s | %s | %s %s | stale %t | partial %t", h.Name, h.Detail, h.Value,
			h.Gain.Text, h.Gain.Direction, h.Stale, h.Partial))
	}
	for _, tx := range txs {
		lines = append(lines, fmt.Sprintf("%s: %s | %s", tx.Type, tx.Detail, tx.Amount))
	}
	lines = append(lines, "incomplete: "+OrDash(incomplete))
	return strings.ReplaceAll(strings.Join(lines, "\n"), "\u00a0", "_")
}

// EnGB is d as en-GB writes a date.
func EnGB(d time.Time) string { return strings.Replace(d.Format("2 Jan 2006"), "Sep ", "Sept ", 1) }

// DescribeChart is c in one line: its change and return, its number of points, and its first and last point.
func DescribeChart(c *api.Chart) string {
	if c == nil {
		return "no chart"
	}
	point := func(p api.ChartPoint) string {
		return p.Date + " " + p.Value.Text + " (" + p.Value.Amount.String() + ")"
	}
	return strings.ReplaceAll(fmt.Sprintf("change %s %s, return %s %s, %d points: %s … %s", c.Change.Text, c.Change.Direction,
		c.Return.Text, c.Return.Direction, len(c.Points), point(c.Points[0]), point(c.Points[len(c.Points)-1])), " ", "_")
}

// DescribeMoney is m as "amount currency", or "-" for nil.
func DescribeMoney(m *api.Money) string {
	if m == nil {
		return "-"
	}
	return m.Amount.String() + " " + m.Currency
}

// DescribeFigures is f in one line, or "missing" for nil.
func DescribeFigures(f *api.HoldingFigures) string {
	if f == nil {
		return "missing"
	}
	return fmt.Sprintf("value %s, cost %s, avg %s, gain %s, realised %s, income %s", DescribeMoney(f.Value),
		DescribeMoney(&f.Cost), DescribeMoney(f.AvgPrice), DescribeMoney(f.Gain), DescribeMoney(&f.RealisedGain),
		DescribeMoney(&f.Income))
}

// HoldingsOf answers GET /api/v1/holdings with query as c's user, checking that it is as of today in currency.
func HoldingsOf(t testing.TB, c *Client, query, today, currency string) api.Holdings {
	t.Helper()
	var h api.Holdings
	if status := c.Do("GET", "/api/v1/holdings"+query, nil, &h); status != http.StatusOK || h.Items == nil || h.Incomplete == nil {
		t.Fatalf("GET /api/v1/holdings%s = %d %+v", query, status, h)
	}
	if h.AsOf != today || h.Currency != currency {
		t.Errorf("GET /api/v1/holdings%s is as of %s in %s, want %s in %s", query, h.AsOf, h.Currency, today, currency)
	}
	return h
}

// Wealth answers GET /api/v1/screens/wealth as c's user, described one line per part: the hero, each row, and the
// line naming what is left out.
func Wealth(t testing.TB, c *Client) string {
	t.Helper()
	var h api.WealthScreen
	if status := c.Do("GET", "/api/v1/screens/wealth", nil, &h); status != http.StatusOK || h.Portfolios == nil || h.Brokerages == nil {
		t.Fatalf("GET /api/v1/screens/wealth = %d %+v", status, h)
	}
	flags := func(partial bool) string {
		if partial {
			return " (partial)"
		}
		return ""
	}
	lines := []string{fmt.Sprintf("hero%s: %s | paid in %s | withdrawn %s | profit %s | return %s", flags(h.Hero.Partial),
		h.Hero.Value, h.Chart.Parts.PaidIn, h.Chart.Parts.Withdrawn, signed(h.Chart.Change), signed(h.Chart.Return))}
	for _, part := range []struct {
		kind string
		rows []api.ScreenRow
	}{{"portfolio", h.Portfolios}, {"brokerage", h.Brokerages}} {
		for _, r := range part.rows {
			lines = append(lines, fmt.Sprintf("%s %s%s: %s | %s | %s", part.kind, r.Name, flags(r.Partial), r.Detail,
				r.Value, signed(r.Return)))
		}
	}
	lines = append(lines, "incomplete: "+OrDash(h.Incomplete))
	// A no-break space shows as "_", so that a want can say where one is.
	return strings.ReplaceAll(strings.Join(lines, "\n"), "\u00a0", "_")
}

// signed is a figure with its direction, as a screen shows it.
func signed(s api.Signed) string { return s.Text + " " + s.Direction }

// HoldingList answers GET /api/v1/screens/holdings as c's user, described the way Home described its holding rows: the
// scope's name, one line per holding, and the line naming what is left out.
func HoldingList(t testing.TB, c *Client) string {
	t.Helper()
	var h api.HoldingListScreen
	if status := c.Do("GET", "/api/v1/screens/holdings", nil, &h); status != http.StatusOK || h.Holdings == nil {
		t.Fatalf("GET /api/v1/screens/holdings = %d %+v", status, h)
	}
	lines := []string{"scope name: " + OrDash(h.ScopeName)}
	for _, r := range h.Holdings {
		partial := ""
		if r.Partial {
			partial = " (partial)"
		}
		lines = append(lines, fmt.Sprintf("holding %s%s: %s | %s | %s", r.Name, partial, r.Detail, r.Value, signed(r.Gain)))
	}
	lines = append(lines, "incomplete: "+OrDash(h.Incomplete))
	return strings.ReplaceAll(strings.Join(lines, "\n"), "\u00a0", "_")
}

// WantHoldingList fails unless the Holdings screen is want, a line each.
func WantHoldingList(t testing.TB, c *Client, want ...string) {
	t.Helper()
	if got := HoldingList(t, c); got != strings.Join(want, "\n") {
		t.Errorf("the Holdings screen is\n%s\nwant\n%s", got, strings.Join(want, "\n"))
	}
}

// Home answers GET /api/v1/screens/home as c's user, failing unless it is 200.
func Home(t testing.TB, c *Client) api.HomeScreen {
	t.Helper()
	var h api.HomeScreen
	if status := c.Do("GET", "/api/v1/screens/home", nil, &h); status != http.StatusOK {
		t.Fatalf("GET /api/v1/screens/home = %d %+v", status, h)
	}
	return h
}

// WantWealth fails unless Wealth is want, a line each.
func WantWealth(t testing.TB, c *Client, want ...string) {
	t.Helper()
	if got := Wealth(t, c); got != strings.Join(want, "\n") {
		t.Errorf("Wealth is\n%s\nwant\n%s", got, strings.Join(want, "\n"))
	}
}

// NbspShown shows a no-break space as "_", so that a want can say where one is.
func NbspShown(s string) string { return strings.ReplaceAll(s, "\u00a0", "_") }

// TransactionScreen describes GET /api/v1/screens/transaction/{id} as c's user on one line, and returns it too.
func TransactionScreen(t testing.TB, c *Client, id string) (string, api.TransactionScreen) {
	t.Helper()
	var s api.TransactionScreen
	if status := c.Do("GET", "/api/v1/screens/transaction/"+id, nil, &s); status != http.StatusOK {
		t.Fatalf("GET /api/v1/screens/transaction/%s = %d", id, status)
	}
	link := func(l *api.Choice) string {
		if l == nil {
			return "-"
		}
		return l.Name
	}
	units := ""
	if s.Units {
		units = " (units)"
	}
	return NbspShown(fmt.Sprintf("%s%s %s on %s | %s | portfolio %s | other %s | %s | quantity %s | price %s | fees %s | %s",
		s.Type, units, s.Amount, s.Date, s.Account.Name, link(s.Portfolio), link(s.Counterpart), link(s.Instrument),
		OrDash(s.Quantity), OrDash(s.Price), OrDash(s.Fees), s.Settlement)), s
}

// OrDash is s, or "-" for nil.
func OrDash(s *string) string {
	if s == nil {
		return "-"
	}
	return *s
}
