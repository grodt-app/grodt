package acceptance

import (
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// Plugin-valued kinds: a plugin declares an instrument kind valued by itself, creates
// instruments of it through the ledger, and values every holding of it in one call per figure request, with every
// position, its lots and the dates the request needs. The probe values each unit of a lot at the lot's price plus 1 for
// each day since the lot opened (see testdata/probe/main.go).

// probeWithKinds installs the probe in a new plugin folder, for the servers the test starts, with the instrument kinds
// as its manifest declares them, and returns its folder.
func probeWithKinds(t *testing.T, kinds map[string]any) string {
	t.Helper()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	folder := installProbe(t, dir, "probe")
	editManifest(t, folder, func(m map[string]any) { m["instrumentKinds"] = kinds })
	return folder
}

// probeBond is the kind the probe declares in these tests, valued by itself.
var probeBond = map[string]any{"probe-bond": map[string]any{"valuation": "plugin"}}

// createKindInstrument asks the plugin id to create an instrument of kind for c's user through the SDK, and returns
// the status and the answer: the instrument's id, or the error.
func createKindInstrument(c *client, id, kind, symbol, currency, name string) (int, string) {
	var out struct {
		ID    string          `json:"id"`
		Error api.ErrorDetail `json:"error"`
	}
	status := c.Do("POST", "/api/v1/plugins/"+id+"/routes/instrument",
		map[string]any{"kind": kind, "symbol": symbol, "currency": currency, "name": name}, &out)
	if status != http.StatusOK {
		return status, out.Error.Message
	}
	return status, out.ID
}

// kindInstrument is createKindInstrument, failing unless it creates one.
func kindInstrument(t *testing.T, c *client, id, kind, symbol, currency, name string) string {
	t.Helper()
	status, got := createKindInstrument(c, id, kind, symbol, currency, name)
	if status != http.StatusOK || len(got) != 36 {
		t.Fatalf("%s creating %s %s = %d %s, want an id", id, kind, symbol, status, got)
	}
	return got
}

// valuations is what the probe's route valuations answers: how many valuation calls its process has had, and the last
// request.
type valuations struct {
	Calls   int               `json:"calls"`
	Storage []json.RawMessage `json:"storage"` // the answers of the last call's storage operations (shared_storage_test.go)
	Last    struct {
		Dates     []string `json:"dates"`
		Positions []struct {
			InstrumentID string `json:"instrumentId"`
			Symbol       string `json:"symbol"`
			Currency     string `json:"currency"`
			AccountID    string `json:"accountId"`
			PortfolioID  string `json:"portfolioId"`
			Lots         []struct {
				Transaction string `json:"transaction"`
				Key         string `json:"key"`
				Opened      string `json:"opened"`
				Since       string `json:"since"`
				Quantity    string `json:"quantity"`
				Price       string `json:"price"`
				Cost        string `json:"cost"`
				Closes      []struct {
					Date     string `json:"date"`
					Quantity string `json:"quantity"`
				} `json:"closes"`
			} `json:"lots"`
		} `json:"positions"`
	} `json:"last"`
}

func probeValuations(t *testing.T, c *client) valuations {
	t.Helper()
	return apitest.Must[valuations](c, "POST", "/api/v1/plugins/probe/routes/valuations", nil, http.StatusOK)
}

// oneCall checks that read made exactly one valuation call to the probe, and returns it.
func oneCall(t *testing.T, c *client, what string, read func()) valuations {
	t.Helper()
	before := probeValuations(t, c).Calls
	read()
	after := probeValuations(t, c)
	if after.Calls != before+1 {
		t.Errorf("%s made %d valuation calls to the probe, want 1", what, after.Calls-before)
	}
	return after
}

// The probe's kind, bought with explicit amounts (the cash paid is the truth), partly sold, and valued by the probe on
// every figure screen, today and over a chart's dates, in one call per request.
func TestAPluginValuedKindIsValuedByItsPluginOnEveryFigureScreenInOneCall(t *testing.T) {
	t.Parallel()
	probeWithKinds(t, probeBond)
	_, c := start(t) // its fx job reaches no rates service: everything is in euros
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	c.Want("PATCH", "/api/v1/me", api.MeUpdate{HomeCurrency: new("EUR")}, http.StatusOK)
	enable(t, c, "probe")
	end, _ := time.Parse(time.DateOnly, today)
	ago := func(days int) string { return end.AddDate(0, 0, -days).Format(time.DateOnly) }
	label := func(date string) string {
		d, _ := time.Parse(time.DateOnly, date)
		return apitest.EnGB(d)
	}

	bond := kindInstrument(t, c, "probe", "probe-bond", "PB2030", "EUR", "Probe Bond 2030")
	// The same identity again is the same instrument.
	apitest.Equal(t, "the id of PB2030 created again", kindInstrument(t, c, "probe", "probe-bond", "PB2030", "EUR", "Probe Bond 2030"), bond)
	// Only the kinds it owns: equity is the core's.
	if status, msg := createKindInstrument(c, "probe", "equity", "XYZ", "EUR", "XYZ"); status != http.StatusBadGateway ||
		!strings.Contains(msg, "probe owns no instrument kind equity") {
		t.Errorf("the probe creating an equity = %d %q", status, msg)
	}
	erste := apitest.AddBrokerage(t, c, "Erste")
	main := apitest.AddAccount(t, c, erste, "Main", "EUR")
	bonds := apitest.AddPortfolio(t, c, "Bonds", "EUR")
	apitest.PostTransaction(t, c, apitest.Entry("deposit", main, &bonds, ago(30), "10000", "EUR", ""))
	amount := func(a string) map[string]any {
		return map[string]any{"amount": map[string]any{"amount": a, "currency": "EUR"}}
	}
	first := apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", main, &bonds, ago(20), bond, "10", "100", "cash"), amount("1003.50")))
	second := apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", main, &bonds, ago(10), bond, "5", "102", "cash"), amount("512")))
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("sell", main, &bonds, ago(5), bond, "4", "104", "cash"), amount("420")))
	apitest.Equal(t, "the buy's amount", first.Amount.Amount, "1003.50")

	// Today: 6 units of the first lot at 100 + 20 and 5 of the second at 102 + 10, 1,280; cash 8,904.50.
	var h api.WealthScreen
	v := oneCall(t, c, "Wealth", func() { c.Do("GET", "/api/v1/screens/wealth?from="+ago(25)+"&to="+today, nil, &h) })
	var all api.WealthScreen
	oneCall(t, c, "Wealth without a range", func() { c.Do("GET", "/api/v1/screens/wealth", nil, &all) })
	if h.Hero.Value != "€10,184.50" || all.Chart.Change.Text != "+€184.50" || h.Hero.Partial || h.Incomplete != nil {
		t.Errorf("Wealth's hero is %+v, incomplete %v", h.Hero, apitest.OrDash(h.Incomplete))
	}
	apitest.WantHoldingList(t, c,
		"scope name: -",
		"holding Probe Bond 2030: 11 × PB2030 | €1,280.00 | +€165.90 up",
		"incomplete: -")
	// The chart, valued on each of its dates by the same call.
	points := map[string]string{}
	for _, p := range h.Chart.Points {
		points[p.Date] = p.Value.Text
	}
	for date, want := range map[string]string{ago(25): "€10,000.00", ago(20): "€9,996.50", ago(15): "€10,046.50",
		ago(5): "€10,129.50", today: "€10,184.50"} {
		apitest.Equal(t, "Wealth's chart on "+date, points[label(date)], want)
	}
	apitest.Equal(t, "Wealth's chart points", len(h.Chart.Points), 26)
	// One position, its two lots with what closed them, on the chart's 26 dates, today the last.
	dates := v.Last.Dates
	if len(dates) < 26 || len(v.Last.Positions) != 1 {
		t.Fatalf("the probe was asked for %d dates (%v) and %d positions", len(dates), dates, len(v.Last.Positions))
	}
	sorted := slices.Clone(dates)
	slices.Sort(sorted)
	for i, date := range sorted {
		_, err := time.Parse(time.DateOnly, date)
		if err != nil || dates[i] != date || (i > 0 && date == dates[i-1]) {
			t.Fatalf("the probe was asked for %d dates (%v) and %d positions", len(dates), dates, len(v.Last.Positions))
		}
	}
	chart := dates[len(dates)-26:]
	if chart[0] != ago(25) || chart[25] != today {
		t.Fatalf("the probe was asked for %d dates (%v) and %d positions", len(dates), dates, len(v.Last.Positions))
	}
	for i, date := range chart {
		if date != ago(25-i) {
			t.Fatalf("the probe was asked for %d dates (%v) and %d positions", len(dates), dates, len(v.Last.Positions))
		}
	}
	p := v.Last.Positions[0]
	got := fmt.Sprintf("%s %s %s %s %s", p.InstrumentID, p.Symbol, p.Currency, p.AccountID, p.PortfolioID)
	for _, l := range p.Lots {
		got += fmt.Sprintf("\nlot %s %s %s %s@%s cost %s, closes %v", l.Transaction, l.Opened, l.Since, l.Quantity, l.Price, l.Cost, l.Closes)
	}
	want := fmt.Sprintf("%s PB2030 EUR %s %s\nlot %s %s %s 10@100 cost 1003.5, closes [{%s 4}]\nlot %s %s %s 5@102 cost 512, closes []",
		bond, main.ID, bonds.ID, first.ID, ago(20), ago(20), ago(5), second.ID, ago(10), ago(10))
	apitest.Equal(t, "the probe was asked to value", got, want)

	// A chart of more than 400 days that ends before today: its 400 dates and today, still one call.
	v = oneCall(t, c, "Wealth over 800 days", func() { c.Do("GET", "/api/v1/screens/wealth?from="+ago(800)+"&to="+ago(1), nil, &h) })
	dates = v.Last.Dates
	has := map[string]bool{}
	for _, date := range dates {
		has[date] = true
	}
	wanted := map[string]bool{today: true}
	for i := 0; i < 400; i++ {
		wanted[ago(800-i*799/399)] = true
	}
	for i := 1; i < len(dates); i++ {
		if dates[i] == dates[i-1] {
			t.Errorf("Wealth over 800 days asked the probe for %s twice", dates[i])
		} else if dates[i] < dates[i-1] {
			t.Errorf("Wealth over 800 days asked the probe for %s before %s", dates[i], dates[i-1])
		}
	}
	for i := 0; i < 400; i++ {
		if date := ago(800 - i*799/399); !has[date] {
			t.Errorf("Wealth over 800 days is missing %s", date)
		}
	}
	if !has[today] {
		t.Errorf("Wealth over 800 days is missing %s", today)
	}
	for _, date := range dates {
		if !wanted[date] {
			t.Errorf("Wealth over 800 days asked the probe for the extra date %s", date)
		}
	}
	if len(h.Chart.Points) != 400 || h.Chart.Points[399].Value.Text != "€10,173.50" || h.Hero.Value != "€10,184.50" {
		t.Errorf("Wealth over 800 days: %d points, the last %s; hero %s", len(h.Chart.Points),
			h.Chart.Points[len(h.Chart.Points)-1].Value.Text, h.Hero.Value)
	}

	// The place screens: the holding at 1,280, its cost the open parts of its lots, 602.10 + 512.
	for name, path := range map[string]string{"Account": "/api/v1/screens/account/" + main.ID.String(),
		"Portfolio": "/api/v1/screens/portfolio/" + bonds.ID.String()} {
		var s struct {
			Holdings   []api.HoldingRow `json:"holdings"`
			Hero       api.Hero         `json:"hero"`
			Incomplete *string          `json:"incomplete"`
			Allocation *api.Allocation  `json:"allocation"`
		}
		oneCall(t, c, name, func() { c.Do("GET", path, nil, &s) })
		if len(s.Holdings) != 1 || s.Holdings[0].Value != "€1,280.00" || s.Holdings[0].Gain.Text != "+€165.90" ||
			s.Holdings[0].Partial || s.Hero.Value != "€10,184.50" || s.Incomplete != nil {
			t.Errorf("the %s screen shows %+v, hero %+v, incomplete %s", name, s.Holdings, s.Hero, apitest.OrDash(s.Incomplete))
		}
		if a := s.Allocation; a != nil && (len(a.Classes) != 2 || a.Classes[1].Key != "other" || a.Classes[1].Value != "€1,280.00") {
			t.Errorf("the portfolio's allocation by class is %+v", a.Classes)
		}
	}
	var b api.BrokerageScreen
	oneCall(t, c, "Brokerage", func() { c.Do("GET", "/api/v1/screens/brokerage/"+erste.ID.String(), nil, &b) })
	if b.Hero.Value != "€10,184.50" {
		t.Errorf("the Brokerage screen's hero is %+v", b.Hero)
	}
	var hs api.HoldingScreen
	oneCall(t, c, "Holding", func() { c.Do("GET", "/api/v1/screens/holding/"+bond, nil, &hs) })
	if hs.Figures == nil || hs.Figures.Value != "€1,280.00" || hs.Figures.Quantity != "11" || hs.Price != nil || hs.Incomplete != nil {
		t.Errorf("the Holding screen shows %+v, price %s, incomplete %s", hs.Figures, apitest.OrDash(hs.Price), apitest.OrDash(hs.Incomplete))
	}
	// The holdings: no unit price, valued by the plugin.
	oneCall(t, c, "the holdings", func() {
		items := apitest.HoldingsOf(t, c, "", today, "EUR").Items
		if len(items) != 1 || items[0].Price != nil || items[0].PriceSource == nil || *items[0].PriceSource != "plugin" ||
			apitest.DescribeFigures(items[0].Native) != "value 1280 EUR, cost 1114.1 EUR, avg 101.28181818 EUR, gain 165.9 EUR, realised 18.6 EUR, income 0 EUR" {
			t.Errorf("the holdings are %+v, native %s", items, apitest.DescribeFigures(items[0].Native))
		}
	})
}

// chartLines are c's points, one line each with its date and value as shown and drawn, then its change and
// return; "no chart" for nil.
func chartLines(c *api.Chart) string {
	if c == nil {
		return "no chart"
	}
	var lines []string
	for _, p := range c.Points {
		lines = append(lines, fmt.Sprintf("%s %s (%s)", p.Date, p.Value.Text, p.Value.Amount))
	}
	return strings.Join(append(lines, fmt.Sprintf("change %s %s, return %s %s", c.Change.Text, c.Change.Direction,
		c.Return.Text, c.Return.Direction)), "\n")
}

// A plugin-valued holding's Holding screen charts its value over time, and its profit, from the figures, in the
// request's one valuation call. Its points are those of an account that holds nothing else, bought and sold
// from outside, so that the account's value is the holding's and its profit the holding's: on every date and range,
// valued or not. An equity's Holding screen keeps its price chart.
func TestAPluginValuedHoldingChartsItsValueAsItsAccountDoes(t *testing.T) {
	t.Parallel()
	folder := probeWithKinds(t, probeBond)
	srv, c := start(t) // its fx job reaches no rates service: everything is in euros
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	c.Want("PATCH", "/api/v1/me", api.MeUpdate{HomeCurrency: new("EUR")}, http.StatusOK)
	enable(t, c, "probe")
	end, _ := time.Parse(time.DateOnly, today)
	ago := func(days int) string { return end.AddDate(0, 0, -days).Format(time.DateOnly) }
	bond := kindInstrument(t, c, "probe", "probe-bond", "PB2030", "EUR", "Probe Bond 2030")
	erste := apitest.AddBrokerage(t, c, "Erste")
	main := apitest.AddAccount(t, c, erste, "Main", "EUR")
	other := apitest.AddAccount(t, c, erste, "Other", "EUR")
	amount := func(a string) map[string]any {
		return map[string]any{"amount": map[string]any{"amount": a, "currency": "EUR"}}
	}
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", main, nil, ago(20), bond, "10", "100", "external"), amount("1003.50")))
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", main, nil, ago(10), bond, "5", "102", "external"), amount("512")))
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("sell", main, nil, ago(5), bond, "4", "104", "external"), amount("420")))
	// An equity in another account, which Main's chart and the bond's leave out.
	xyz := addInstrument(t, srv, "equity", "XYZ", "XETR", "EUR", "XYZ Corp")
	apitest.PostTransaction(t, c, apitest.Entry("deposit", other, nil, ago(12), "1000", "EUR", ""))
	apitest.PostTransaction(t, c, apitest.Trade("buy", other, nil, ago(10), xyz, "10", "50", "cash"))
	dbtest.PutQuotes(t, openData(t, srv.DataDir), xyz, ago(10), ago(4), "50", false)
	dbtest.PutQuotes(t, openData(t, srv.DataDir), xyz, ago(3), today, "60", false)

	// same checks that the bond's Holding screen, in Main and in everything, charts what Main's does over the range
	// query asks for, in one valuation call each, and says what Main's says it leaves out; it returns the bond's chart.
	same := func(what, query string) *api.Chart {
		t.Helper()
		var a api.AccountScreen
		c.Do("GET", "/api/v1/screens/account/"+main.ID.String()+query, nil, &a)
		var hs api.HoldingScreen
		for _, scope := range []string{"?accountId=" + main.ID.String(), "?"} {
			oneCall(t, c, "the Holding screen "+what, func() {
				c.Do("GET", "/api/v1/screens/holding/"+bond+scope+strings.Replace(query, "?", "&", 1), nil, &hs)
			})
			apitest.Equal(t, "the bond's chart "+what+" in "+scope, chartLines(hs.Chart), chartLines(&a.Chart))
			apitest.Equal(t, "the bond's screen "+what+" in "+scope, apitest.OrDash(hs.Incomplete), apitest.OrDash(a.Incomplete))
		}
		return hs.Chart
	}
	// All of it, from the day before the first buy; a week; and between two dates before today.
	same("over all", "")
	week := same("over a week", "?range=1W")
	same("between two dates", "?from="+ago(25)+"&to="+ago(3))
	// A week: from 10 units at 100 + 13 and 5 at 102 + 3, 1,655, profit 1,655 − 1,515.50 paid; to 6 at 100 + 20 and 5
	// at 102 + 10, 1,280, profit 1,280 + 420 received − 1,515.50. The change's return is over the value at the start.
	apitest.Equal(t, "the bond's chart over a week", apitest.DescribeChart(week), strings.ReplaceAll(fmt.Sprintf("change +€45.00 up, return +2.72%% up, 8 points: %s €1,655.00 (1655) … %s €1,280.00 (1280)",
		apitest.EnGB(end.AddDate(0, 0, -7)), apitest.EnGB(end)), " ", "_"))

	// Without a value, as on the account's chart: left out of the value, and counted in the profit at its cost, so
	// that only the 18.60 realised is left (420 − 4/10 of 1,003.50).
	valueMode(t, folder, "probe-bond", "cannot PB2030 no rate yet")
	if got := apitest.DescribeChart(same("over a week without a value", "?range=1W")); !strings.HasSuffix(got, "_€0.00_(0)") {
		t.Errorf("the bond's chart over a week without a value is %s", got)
	}
	valueMode(t, folder, "probe-bond", "")

	// The equity's is its price, from its first quote, with no profit.
	var hs api.HoldingScreen
	c.Do("GET", "/api/v1/screens/holding/"+xyz, nil, &hs)
	apitest.Equal(t, "the equity's chart", apitest.DescribeChart(hs.Chart), strings.ReplaceAll(fmt.Sprintf("change +€10.00 up, return +20.00%% up, 11 points: %s €50.00 (50) … %s €60.00 (60)",
		apitest.EnGB(end.AddDate(0, 0, -10)), apitest.EnGB(end)), " ", "_"))
}

// Income a holding paid and that was put back into it is not new money in its own figures: a buy of it from
// cash on the day of its income in cash, in the same account and portfolio, is a reinvestment up to the income's
// amount, neither paid in nor withdrawn, so that its return is that of an account that holds only it. More of the buy
// is paid in and more of the income withdrawn, as before. The account's figures and every profit are unchanged.
func TestAHoldingsReinvestedIncomeIsNotNewMoney(t *testing.T) {
	t.Parallel()
	probeWithKinds(t, probeBond)
	_, c := start(t) // its fx job reaches no rates service: everything is in euros
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	c.Want("PATCH", "/api/v1/me", api.MeUpdate{HomeCurrency: new("EUR")}, http.StatusOK)
	enable(t, c, "probe")
	end, _ := time.Parse(time.DateOnly, today)
	ago := func(days int) string { return end.AddDate(0, 0, -days).Format(time.DateOnly) }
	paid := func(a string) map[string]any {
		return map[string]any{"amount": map[string]any{"amount": a, "currency": "EUR"}}
	}
	bond := kindInstrument(t, c, "probe", "probe-bond", "PB2030", "EUR", "Probe Bond 2030")
	erste := apitest.AddBrokerage(t, c, "Erste")
	// Each account buys 10 units at 100 from cash 20 days ago, worth 120 each today, and is paid 30 on them 10 days ago.
	account := func(name string) api.Account {
		a := apitest.AddAccount(t, c, erste, name, "EUR")
		apitest.PostTransaction(t, c, apitest.Entry("deposit", a, nil, ago(20), "1000", "EUR", ""))
		apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", a, nil, ago(20), bond, "10", "100", "cash"), paid("1000")))
		apitest.PostTransaction(t, c, apitest.With(apitest.Entry("income", a, nil, ago(10), "30", "EUR", "cash"), map[string]any{"instrumentId": bond}))
		return a
	}
	// 1. The whole coupon put back: 0.3 units at 100, worth 110 each today. 1,233 for 1,000 paid in: +233, +23.30%,
	// where 1,030 paid in and 30 withdrawn gave +22.62%.
	reinvested := account("Reinvested")
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", reinvested, nil, ago(10), bond, "0.3", "100", "cash"), paid("30")))
	// 2. A buy larger than the coupon: 0.5 units, 20 of them from cash deposited that day. 1,255 for 1,020 paid in:
	// +235, +23.04%, where 1,050 paid in and 30 withdrawn gave +22.38%.
	larger := account("Larger")
	apitest.PostTransaction(t, c, apitest.Entry("deposit", larger, nil, ago(10), "20", "EUR", ""))
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", larger, nil, ago(10), bond, "0.5", "100", "cash"), paid("50")))
	// 3. A coupon kept as cash: withdrawn from the holding, 1,200 + 30 for 1,000: +230, +23.00%, as before.
	kept := account("Kept")

	for _, x := range []struct {
		a                   api.Account
		paidIn, profit, ret string
		sameChart           bool // the account holds no cash at the end of a day, so that its chart is the holding's
	}{
		{reinvested, "€1,000.00", "+€233.00", "+23.30%", true},
		{larger, "€1,020.00", "+€235.00", "+23.04%", true},
		{kept, "€1,000.00", "+€230.00", "+23.00%", false},
	} {
		var a api.AccountScreen
		c.Do("GET", "/api/v1/screens/account/"+x.a.ID.String(), nil, &a)
		apitest.Equal(t, x.a.Name+"'s hero", fmt.Sprintf("paid in %s, profit %s, return %s", a.Chart.Parts.PaidIn, a.Chart.Change.Text, a.Chart.Return.Text),
			fmt.Sprintf("paid in %s, profit %s, return %s", x.paidIn, x.profit, x.ret))
		var hs api.HoldingScreen
		c.Do("GET", "/api/v1/screens/holding/"+bond+"?accountId="+x.a.ID.String(), nil, &hs)
		if hs.Chart == nil {
			t.Fatalf("the bond in %s has no chart", x.a.Name)
		}
		// Over all of it, from nothing: the change is the profit, and the return the profit ÷ paid in.
		apitest.Equal(t, "the bond's chart in "+x.a.Name, hs.Chart.Change.Text+" "+hs.Chart.Return.Text, x.profit+" "+x.ret)
		apitest.Equal(t, x.a.Name+"'s chart change", a.Chart.Change.Text+" "+a.Chart.Return.Text, x.profit+" "+x.ret)
		if x.sameChart {
			apitest.Equal(t, "the bond's chart in "+x.a.Name, chartLines(hs.Chart), chartLines(&a.Chart))
		}
	}

	// In everything, the three: worth 3,688, with 30 in cash 3,718 for 3,020 paid in, +698, +23.11%, the holding's as
	// the net worth's; it was 3,080 paid in, +22.66%.
	var home api.WealthScreen
	c.Do("GET", "/api/v1/screens/wealth", nil, &home)
	apitest.Equal(t, "Wealth's hero", home.Chart.Parts.PaidIn+" "+home.Chart.Change.Text+" "+home.Chart.Return.Text, "€3,020.00 +€698.00 +23.11%")
	list := apitest.Must[api.HoldingListScreen](c, "GET", "/api/v1/screens/holdings", nil, http.StatusOK)
	i := slices.IndexFunc(list.Holdings, func(r api.HoldingRow) bool { return r.ID.String() == bond })
	if i < 0 || list.Holdings[i].Value != "€3,688.00" {
		t.Errorf("the Holdings screen lists %+v, want the bond worth €3,688.00", list.Holdings)
	}
	var hs api.HoldingScreen
	c.Do("GET", "/api/v1/screens/holding/"+bond, nil, &hs)
	if hs.Chart == nil || hs.Chart.Change.Text+" "+hs.Chart.Return.Text != "+€698.00 +23.11%" {
		t.Errorf("the bond's chart in everything is %s, want a change of +€698.00 at +23.11%%", apitest.DescribeChart(hs.Chart))
	}
}

// valueMode makes the probe's valuation of kind do what line says (see testdata/probe/main.go).
func valueMode(t *testing.T, folder, kind, line string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(folder, "valuation-"+kind), []byte(line+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
}

// heroLine is a screen's hero in one line, as wantWealth writes Wealth's.
func heroLine(h api.Hero, c api.Chart) string {
	partial := ""
	if h.Partial {
		partial = " (partial)"
	}
	return fmt.Sprintf("hero%s: %s | paid in %s | withdrawn %s | profit %s %s | return %s %s", partial, h.Value, c.Parts.PaidIn,
		c.Parts.Withdrawn, c.Change.Text, c.Change.Direction, c.Return.Text, c.Return.Direction)
}

// A holding the plugin cannot value, one it values below zero, a plugin that fails, one that does not answer in time
// and one that is down each leave the holding without a value, and the figures say which instrument they lack and why.
// Its value and gain read as unknown, not as 0 and its whole cost lost; the totals leave it out of their value, and
// their profit and return count it at its cost, as neither gained nor lost.
// A negative value is refused as any answer that does not fit is; zero is
// a value: a defaulted bond may be worth nothing.
// measures time: it asserts a 5 s timeout takes 5-8 s
func TestAHoldingItsPluginCannotValueMakesTheFiguresPartialNamingIt(t *testing.T) {
	folder := probeWithKinds(t, probeBond)
	_, c := start(t)
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	c.Want("PATCH", "/api/v1/me", api.MeUpdate{HomeCurrency: new("EUR")}, http.StatusOK)
	enable(t, c, "probe")
	end, _ := time.Parse(time.DateOnly, today)
	ago := func(days int) string { return end.AddDate(0, 0, -days).Format(time.DateOnly) }
	b2030 := kindInstrument(t, c, "probe", "probe-bond", "PB2030", "EUR", "Probe Bond 2030")
	b2035 := kindInstrument(t, c, "probe", "probe-bond", "PB2035", "EUR", "Probe Bond 2035")
	erste := apitest.AddBrokerage(t, c, "Erste")
	main := apitest.AddAccount(t, c, erste, "Main", "EUR")
	bonds := apitest.AddPortfolio(t, c, "Bonds", "EUR")
	amount := func(a string) map[string]any {
		return map[string]any{"amount": map[string]any{"amount": a, "currency": "EUR"}}
	}
	apitest.PostTransaction(t, c, apitest.Entry("deposit", main, &bonds, ago(30), "1000", "EUR", ""))
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", main, &bonds, ago(10), b2030, "1", "100", "cash"), amount("100")))
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", main, &bonds, ago(10), b2035, "2", "100", "cash"), amount("200")))

	apitest.WantWealth(t, c,
		"hero: €1,030.00 | paid in €1,000.00 | withdrawn €0.00 | profit +€30.00 up | return +3.00% up",
		"portfolio Bonds: EUR | €1,030.00 | +3.00% up",
		"brokerage Erste: 1 account | €1,030.00 | +3.00% up",
		"incomplete: -")
	apitest.WantHoldingList(t, c,
		"scope name: -",
		"holding Probe Bond 2030: 1 × PB2030 | €110.00 | +€10.00 up",
		"holding Probe Bond 2035: 2 × PB2035 | €220.00 | +€20.00 up",
		"incomplete: -")

	// One holding unvalued: the totals leave it out of their value, and count it at its cost. Both unvalued: 700 cash,
	// their profit and return 0.
	oneUnvalued := []string{
		"hero (partial): €810.00 | paid in €1,000.00 | withdrawn €0.00 | profit +€10.00 up | return +1.00% up",
		"portfolio Bonds (partial): EUR | €810.00 | +1.00% up",
		"brokerage Erste (partial): 1 account | €810.00 | +1.00% up",
	}
	oneUnvaluedHoldings := []string{
		"holding Probe Bond 2030: 1 × PB2030 | €110.00 | +€10.00 up",
		"holding Probe Bond 2035 (partial): 2 × PB2035 | – | – flat",
	}
	bothUnvalued := []string{
		"hero (partial): €700.00 | paid in €1,000.00 | withdrawn €0.00 | profit €0.00 flat | return 0.00% flat",
		"portfolio Bonds (partial): EUR | €700.00 | 0.00% flat",
		"brokerage Erste (partial): 1 account | €700.00 | 0.00% flat",
	}
	bothUnvaluedHoldings := []string{
		"holding Probe Bond 2030 (partial): 1 × PB2030 | – | – flat",
		"holding Probe Bond 2035 (partial): 2 × PB2035 | – | – flat",
	}
	const cannot = "Partial: no value for Probe Bond 2035: probe cannot value it (no rate yet)."
	const negative = "Partial: no value for Probe Bond 2035: probe answered a value below zero."
	const failed = "Partial: no value for Probe Bond 2030: probe failed: probe has no rates yet; no value for Probe Bond 2035: probe failed: probe has no rates yet."
	const unanswered = "Partial: no value for Probe Bond 2030: probe did not answer within 5s; no value for Probe Bond 2035: probe did not answer within 5s."
	const down = "Partial: no value for Probe Bond 2030: probe is not running; no value for Probe Bond 2035: probe is not running."

	// The Account, Portfolio and Brokerage screens say what Wealth does, with their week's chart; the Holding screen and
	// GET /holdings hold no value for it.
	cannotScreens := func() {
		for name, path := range map[string]string{"Account": "/api/v1/screens/account/" + main.ID.String() + "?range=1W",
			"Portfolio": "/api/v1/screens/portfolio/" + bonds.ID.String() + "?range=1W",
			"Brokerage": "/api/v1/screens/brokerage/" + erste.ID.String() + "?range=1W"} {
			var s struct {
				Holdings   []api.HoldingRow `json:"holdings"`
				Hero       api.Hero         `json:"hero"`
				Chart      api.Chart        `json:"chart"`
				Incomplete *string          `json:"incomplete"`
			}
			c.Do("GET", path, nil, &s)
			var all struct {
				Hero  api.Hero  `json:"hero"`
				Chart api.Chart `json:"chart"`
			}
			c.Do("GET", strings.TrimSuffix(path, "?range=1W"), nil, &all)
			apitest.Equal(t, "the "+name+" screen's hero", heroLine(all.Hero, all.Chart), oneUnvalued[0])
			if s.Incomplete == nil || *s.Incomplete != cannot {
				t.Errorf("the %s screen's incomplete is %s", name, apitest.OrDash(s.Incomplete))
			}
			var rows []string
			for _, h := range s.Holdings {
				rows = append(rows, fmt.Sprintf("%s | %s | %s %s | partial %t", h.Name, h.Value, h.Gain.Text, h.Gain.Direction, h.Partial))
			}
			if want := "Probe Bond 2030 | €110.00 | +€10.00 up | partial false\nProbe Bond 2035 | – | – flat | partial true"; name != "Brokerage" &&
				strings.Join(rows, "\n") != want {
				t.Errorf("the %s screen's holdings are\n%s\nwant\n%s", name, strings.Join(rows, "\n"), want)
			}
			// The chart, a week: at its start 700 cash and PB2030 at 103, profit 3; today 810, profit 10. Its return is
			// the change over the value at the start with PB2035 at its cost, 7 ÷ 1,003.
			last := s.Chart.Points[len(s.Chart.Points)-1]
			apitest.Equal(t, "the "+name+" screen's chart", fmt.Sprintf("%d points, last %s, change %s, return %s", len(s.Chart.Points), last.Value.Text,
				s.Chart.Change.Text, s.Chart.Return.Text), "8 points, last €810.00, change +€7.00, return +0.70%")
		}
		if got := apitest.HoldingScreen(t, c, b2035, ""); !strings.HasPrefix(got,
			"Probe Bond 2035 (PB2035 · EUR): price - on -, last trade false\nvalue – | quantity 2 | cost €200.00 | avg €100.00 | gain – flat | realised €0.00 flat | income €0.00\n") ||
			!strings.HasSuffix(got, "incomplete: "+cannot) {
			t.Errorf("the Holding screen is\n%s", got)
		}
		// GET /holdings: no value and no gain, rather than 0 and −200.
		items := apitest.HoldingsOf(t, c, "", today, "EUR").Items
		if len(items) != 2 || apitest.DescribeFigures(items[1].Native) != "value -, cost 200 EUR, avg 100 EUR, gain -, realised 0 EUR, income 0 EUR" ||
			apitest.DescribeFigures(items[1].Reporting) != apitest.DescribeFigures(items[1].Native) || items[1].PriceSource != nil {
			t.Errorf("the holdings are %+v, PB2035 native %s", items, apitest.DescribeFigures(items[1].Native))
		}
	}
	// A negative value is refused; zero is a value, its whole cost lost.
	negativeThenZero := func() {
		if got := apitest.HoldingScreen(t, c, b2035, ""); !strings.Contains(got, "\nvalue – | quantity 2 | cost €200.00 | avg €100.00 | gain – flat |") ||
			!strings.HasSuffix(got, "incomplete: "+negative) {
			t.Errorf("the Holding screen is\n%s", got)
		}
		valueMode(t, folder, "probe-bond", "value PB2035 0")
		apitest.WantWealth(t, c,
			"hero: €810.00 | paid in €1,000.00 | withdrawn €0.00 | profit -€190.00 down | return -19.00% down",
			"portfolio Bonds: EUR | €810.00 | -19.00% down",
			"brokerage Erste: 1 account | €810.00 | -19.00% down",
			"incomplete: -")
		apitest.WantHoldingList(t, c,
			"scope name: -",
			"holding Probe Bond 2030: 1 × PB2030 | €110.00 | +€10.00 up",
			"holding Probe Bond 2035: 2 × PB2035 | €0.00 | -€200.00 down",
			"incomplete: -")
	}
	// Down: its process cannot start again.
	crash := func() {
		if err := os.WriteFile(filepath.Join(folder, "misbehave"), []byte("api-3"), 0o644); err != nil {
			t.Fatal(err)
		}
		c.Want("POST", "/api/v1/plugins/probe/routes/crash", nil, http.StatusOK)
		waitForPlugin(t, c, "probe", 5*time.Second, func(p api.Plugin) bool { return p.Status == "failed" })
	}
	downHolding := func() {
		if got := apitest.HoldingScreen(t, c, b2030, ""); !strings.Contains(got, "\nvalue – | quantity 1 | cost €100.00 | avg €100.00 | gain – flat |") {
			t.Errorf("the Holding screen with the plugin down is\n%s", got)
		}
	}

	for _, mode := range []struct {
		name, answer string // answer is the first line of the probe's valuation file
		lines        []string
		holdings     []string
		incomplete   string
		before       func()
		check        func()
	}{
		{"cannot", "cannot PB2035 no rate yet", oneUnvalued, oneUnvaluedHoldings, cannot, nil, cannotScreens},
		{"negative", "value PB2035 -5", oneUnvalued, oneUnvaluedHoldings, negative, nil, negativeThenZero},
		{"fail", "fail probe has no rates yet", bothUnvalued, bothUnvaluedHoldings, failed, nil, nil},
		{"hang", "hang", bothUnvalued, bothUnvaluedHoldings, unanswered, nil, nil},
		{"down", "", bothUnvalued, bothUnvaluedHoldings, down, crash, downHolding},
	} {
		if mode.before != nil {
			mode.before()
		}
		valueMode(t, folder, "probe-bond", mode.answer)
		began := time.Now()
		apitest.WantWealth(t, c, append(mode.lines, "incomplete: "+mode.incomplete)...)
		took := time.Since(began)
		apitest.WantHoldingList(t, c, append(append([]string{"scope name: -"}, mode.holdings...), "incomplete: "+mode.incomplete)...)
		if mode.name == "hang" {
			if took < 5*time.Second || took > 8*time.Second {
				t.Errorf("Wealth took %v with a plugin that does not answer, want about 5s", took)
			}
		}
		if mode.check != nil {
			mode.check()
		}
	}
}

// A kind belongs to the first plugin enabled for it, and stays so: another that declares it can neither create
// instruments of it nor value them, and the owner values them even while the other runs.
func TestAKindIsOwnedByTheFirstPluginEnabledForIt(t *testing.T) {
	t.Parallel()
	probe := probeWithKinds(t, probeBond)
	rival := filepath.Join(filepath.Dir(probe), "rival")
	if err := os.CopyFS(rival, os.DirFS(probe)); err != nil {
		t.Fatal(err)
	}
	editManifest(t, rival, func(m map[string]any) { m["id"], m["name"] = "rival", "Rival" })
	clearRan(t, rival)
	_, c := start(t)
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	c.Want("PATCH", "/api/v1/me", api.MeUpdate{HomeCurrency: new("EUR")}, http.StatusOK)

	enable(t, c, "rival")
	enable(t, c, "probe")
	if status, msg := createKindInstrument(c, "probe", "probe-bond", "PB2030", "EUR", "Probe Bond 2030"); status != http.StatusBadGateway ||
		!strings.Contains(msg, "probe owns no instrument kind probe-bond: rival does") {
		t.Errorf("the probe creating an instrument of rival's kind = %d %q", status, msg)
	}
	bond := kindInstrument(t, c, "rival", "probe-bond", "PB2030", "EUR", "Probe Bond 2030")
	main := apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "Erste"), "Main", "EUR")
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", main, nil, today, bond, "1", "100", "external"),
		map[string]any{"amount": map[string]any{"amount": "100", "currency": "EUR"}}))
	before := probeValuations(t, c).Calls
	apitest.WantWealth(t, c,
		"hero: €100.00 | paid in €100.00 | withdrawn €0.00 | profit €0.00 flat | return 0.00% flat",
		"brokerage Erste: 1 account | €100.00 | 0.00% flat",
		"incomplete: -")
	apitest.WantHoldingList(t, c,
		"scope name: -",
		"holding Probe Bond 2030: 1 × PB2030 | €100.00 | €0.00 flat",
		"incomplete: -")
	apitest.Equal(t, "the probe's valuation calls", probeValuations(t, c).Calls, before)

	// Disabled, rival still owns the kind, though the probe runs and declares it.
	c.Want("POST", "/api/v1/plugins/rival/disable", nil, http.StatusOK)
	apitest.WantWealth(t, c,
		"hero (partial): €0.00 | paid in €100.00 | withdrawn €0.00 | profit €0.00 flat | return 0.00% flat",
		"brokerage Erste (partial): 1 account | €0.00 | 0.00% flat",
		"incomplete: Partial: no value for Probe Bond 2030: rival is not enabled.")
	apitest.WantHoldingList(t, c,
		"scope name: -",
		"holding Probe Bond 2030 (partial): 1 × PB2030 | – | – flat",
		"incomplete: Partial: no value for Probe Bond 2030: rival is not enabled.")
	c.Want("POST", "/api/v1/plugins/probe/routes/whoami", nil, http.StatusOK)
}

// A buy or a sale of a plugin-valued kind gives its amount, the cash paid or received: its price may be no price of a
// unit, as a bond's is a percentage of par, so quantity × price is no amount. An edit keeps the
// amount of a buy or a sale without one sent only when the row was already a buy or a sale of a plugin-valued kind and
// still is: an equity's buy or an income that becomes a buy of the bond has no cash paid for the bond, and is refused
// on amount, as a new buy of it is; a bond's buy that becomes an equity's is computed again. Editing the quantity, the
// price or the fees of a buy of such a kind without an amount keeps the amount stored: it is the cash paid, which
// quantity × price does not give (review C1).
func TestABuyOrASaleOrAnEditOfAPluginValuedKindNeedsItsAmount(t *testing.T) {
	t.Parallel()
	probeWithKinds(t, probeBond)
	srv, c := start(t)
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	c.Want("PATCH", "/api/v1/me", api.MeUpdate{HomeCurrency: new("EUR")}, http.StatusOK)
	enable(t, c, "probe")
	b2030 := kindInstrument(t, c, "probe", "probe-bond", "PB2030", "EUR", "Probe Bond 2030")
	b2035 := kindInstrument(t, c, "probe", "probe-bond", "PB2035", "EUR", "Probe Bond 2035")
	xyz := addInstrument(t, srv, "equity", "XYZ", "XETR", "EUR", "XYZ Corp")
	main := apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "Erste"), "Main", "EUR")
	apitest.PostTransaction(t, c, apitest.Entry("deposit", main, nil, today, "10000", "EUR", ""))
	amount := func(a string) map[string]any {
		return map[string]any{"amount": map[string]any{"amount": a, "currency": "EUR"}}
	}
	refused := func(what string, x apitest.Txn, body map[string]any) {
		t.Helper()
		c.WantInvalid(t, "PATCH", "/api/v1/transactions/"+x.ID, body, "amount", "A holding valued by its plugin needs the amount paid.")
		apitest.Unchanged(t, c, x)
	}

	// An equity's buy of 500 edited onto the bond: no amount kept, refused; with one, it is stored.
	equity := apitest.PostTransaction(t, c, apitest.Trade("buy", main, nil, today, xyz, "10", "50", "cash"))
	refused("an equity's buy edited onto PB2030", equity, map[string]any{"instrumentId": b2030})
	refused("an equity's buy edited onto PB2030 at another price", equity, map[string]any{"instrumentId": b2030, "price": "100"})
	edited := apitest.Edit(t, c, equity, apitest.With(map[string]any{"instrumentId": b2030, "price": "100"}, amount("1003.5")))
	apitest.Equal(t, "the buy edited onto PB2030 with an amount", edited.Amount, apitest.Money{Amount: "1003.50", Currency: "EUR"})

	// An income of 30 edited into a buy of the bond: refused without an amount; with one, stored.
	income := apitest.PostTransaction(t, c, apitest.With(apitest.Entry("income", main, nil, today, "30", "EUR", "cash"), map[string]any{"instrumentId": xyz}))
	toBuy := map[string]any{"type": "buy", "instrumentId": b2035, "quantity": "2", "price": "99"}
	refused("an income edited into a buy of PB2035", income, toBuy)
	edited = apitest.Edit(t, c, income, apitest.With(toBuy, amount("199.20")))
	apitest.Equal(t, "the income edited into a buy's type", edited.Type, "buy")
	apitest.Equal(t, "the income edited into a buy's amount", edited.Amount, apitest.Money{Amount: "199.20", Currency: "EUR"})

	// A bond's buy edited onto another bond keeps the cash paid; onto the equity, its amount is quantity × price.
	bond := apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", main, nil, today, b2030, "5", "100", "cash"), amount("512")))
	apitest.Equal(t, "PB2030's buy edited onto PB2035", apitest.Edit(t, c, bond, map[string]any{"instrumentId": b2035}).Amount, apitest.Money{Amount: "512.00", Currency: "EUR"})
	bond = apitest.Edit(t, c, bond, map[string]any{"instrumentId": xyz})
	apitest.Equal(t, "the buy edited onto XYZ", bond.Amount, apitest.Money{Amount: "500.00", Currency: "EUR"})
	refused("XYZ's buy, once PB2030's, edited back onto PB2030", bond, map[string]any{"instrumentId": b2030})

	// The figures: cash 10,000 − 1,003.50 − 199.20 − 500; PB2030 10 × 100 and PB2035 2 × 99 as the probe values them
	// today, at a loss of what was paid over that; XYZ 5 at its last trade, 100.
	apitest.WantWealth(t, c,
		"hero: €9,995.30 | paid in €10,000.00 | withdrawn €0.00 | profit -€4.70 down | return -0.05% down",
		"brokerage Erste: 1 account | €9,995.30 | -0.05% down",
		"incomplete: -")
	apitest.WantHoldingList(t, c,
		"scope name: -",
		"holding Probe Bond 2030: 10 × PB2030 | €1,000.00 | -€3.50 down",
		"holding Probe Bond 2035: 2 × PB2035 | €198.00 | -€1.20 down",
		"holding XYZ Corp: 5 × XYZ | €500.00 | €0.00 flat",
		"incomplete: -")

	// A new buy and a sale of the bond need their amounts: what was paid, and what was received.
	for typ, want := range map[string]string{"buy": "A holding valued by its plugin needs the amount paid.",
		"sell": "A holding valued by its plugin needs the amount received."} {
		c.WantInvalid(t, "POST", "/api/v1/transactions", apitest.Trade(typ, main, nil, today, b2030, "10", "100", "cash"), "amount", want)
	}
	bought := apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", main, nil, today, b2030, "10", "100", "cash"), amount("1003.50")))
	apitest.Equal(t, "the buy's amount", bought.Amount.Amount, "1003.50")
	sold := apitest.PostTransaction(t, c, apitest.With(apitest.Trade("sell", main, nil, today, b2030, "4", "101", "cash"), amount("405")))
	apitest.Equal(t, "the sale's amount", sold.Amount.Amount, "405.00")

	// An edit of a buy of the bond that sends no amount keeps the cash paid; one that sends one stores it; an equity's
	// amount is quantity × price.
	kept := apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", main, nil, today, b2030, "10", "100", "cash"), amount("1003.50")))
	for _, body := range []map[string]any{{"quantity": "12"}, {"price": "101"}, {"fees": "2"}} {
		apitest.Equal(t, "the amount after editing "+fmt.Sprint(body), apitest.Edit(t, c, kept, body).Amount.Amount, "1003.50")
	}
	apitest.Equal(t, "the amount after editing it", apitest.Edit(t, c, kept, amount("1010")).Amount.Amount, "1010.00")
	equityBuy := apitest.PostTransaction(t, c, apitest.Trade("buy", main, nil, today, xyz, "10", "100", "cash"))
	apitest.Equal(t, "an equity's amount after editing its quantity", apitest.Edit(t, c, equityBuy, map[string]any{"quantity": "12"}).Amount.Amount, "1200.00")
}

// An instrument kind added by an update asks for confirmation, as anything else a manifest asks for does,
// and the update claims no kind until it is confirmed: a plugin enabled meanwhile that declares the kind owns it.
func TestAKindAddedByAnUpdateWaitsUntilItIsConfirmed(t *testing.T) {
	t.Parallel()
	probe := probeWithKinds(t, map[string]any{})
	rival := filepath.Join(filepath.Dir(probe), "rival")
	if err := os.CopyFS(rival, os.DirFS(probe)); err != nil {
		t.Fatal(err)
	}
	editManifest(t, rival, func(m map[string]any) { m["id"], m["name"], m["instrumentKinds"] = "rival", "Rival", probeBond })
	clearRan(t, rival)
	_, c := start(t)
	enable(t, c, "probe")
	before := callWhoami(t, c, "probe", nil)

	editManifest(t, probe, func(m map[string]any) {
		m["version"] = "1.1.0"
		m["instrumentKinds"] = probeBond
	})
	p := waitForPlugin(t, c, "probe", 5*time.Second, func(p api.Plugin) bool { return p.Status == "unconfirmed" })
	if p.Added == nil || !slices.Equal(p.Added.InstrumentKinds, []string{"probe-bond"}) ||
		len(p.Added.Jobs)+len(p.Added.Settings)+len(p.Added.Collections) != 0 {
		t.Errorf("the update asks for %+v, want the instrument kind probe-bond only", p.Added)
	}
	if p.Asks == nil || !slices.Equal(p.Asks.InstrumentKinds, []string{"probe-bond"}) {
		t.Errorf("the updated probe asks for %+v, want the instrument kind probe-bond among it", p.Asks)
	}
	waitUntilGone(t, before.PID, "its update asked for more")
	routeUnavailable(t, c, "probe", "before its new kind was confirmed")

	// Unconfirmed, the probe's update has not claimed the kind: rival, enabled now, owns it.
	enable(t, c, "rival")
	kindInstrument(t, c, "rival", "probe-bond", "PB2030", "EUR", "Probe Bond 2030")
	if p := enable(t, c, "probe"); p.Status != "running" || p.Added != nil {
		t.Fatalf("confirming the update answered %+v, want running", p)
	}
	if status, msg := createKindInstrument(c, "probe", "probe-bond", "PB2035", "EUR", "Probe Bond 2035"); status != http.StatusBadGateway ||
		!strings.Contains(msg, "probe owns no instrument kind probe-bond: rival does") {
		t.Errorf("the probe, confirmed after rival was enabled, creating an instrument of the kind = %d %q", status, msg)
	}
}

// A transfer of units of a plugin-valued kind gives its amount, what the units moved are worth, as a buy gives the
// cash paid: its price may be no price of a unit, as a bond's is a percentage of par, so quantity × price is no amount.
// Both rows carry it, an edit keeps it unless it sends another, and a scope that holds one side counts it as money in
// or out. The moved lots keep their own cost. An equity's stays quantity × price.
func TestATransferOfUnitsOfAPluginValuedKindCarriesItsAmount(t *testing.T) {
	t.Parallel()
	probeWithKinds(t, probeBond)
	srv, c := start(t)
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	c.Want("PATCH", "/api/v1/me", api.MeUpdate{HomeCurrency: new("EUR")}, http.StatusOK)
	enable(t, c, "probe")
	end, _ := time.Parse(time.DateOnly, today)
	ago := func(days int) string { return end.AddDate(0, 0, -days).Format(time.DateOnly) }
	bond := kindInstrument(t, c, "probe", "probe-bond", "PB2030", "EUR", "Probe Bond 2030")
	xyz := addInstrument(t, srv, "equity", "XYZ", "XETR", "EUR", "XYZ Corp")
	main := apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "Erste"), "Main", "EUR")
	bonds := apitest.AddPortfolio(t, c, "Bonds", "EUR")
	other := apitest.AddPortfolio(t, c, "Other", "EUR")
	amount := func(a, currency string) map[string]any {
		return map[string]any{"amount": map[string]any{"amount": a, "currency": currency}}
	}
	apitest.PostTransaction(t, c, apitest.Entry("deposit", main, &bonds, ago(30), "10000", "EUR", ""))
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", main, &bonds, ago(20), bond, "10", "100", "cash"), amount("1003.50", "EUR")))
	apitest.PostTransaction(t, c, apitest.Trade("buy", main, &bonds, ago(20), xyz, "10", "50", "cash"))
	units := apitest.UnitsBody(apitest.Place(main, &bonds), apitest.Place(main, &other), ago(10), bond, "4", "101")

	// Without an amount, or with one in another currency than the instrument's, it is refused.
	count := len(apitest.Transactions(t, c, "/api/v1/transactions"))
	c.WantInvalid(t, "POST", "/api/v1/transfers", units, "amount", "A holding valued by its plugin needs the amount the units moved are worth.")
	c.WantError(t, "POST", "/api/v1/transfers", apitest.With(units, amount("410.20", "HUF")), http.StatusUnprocessableEntity,
		"validation_failed", "amount.currency")
	c.WantError(t, "POST", "/api/v1/transfers", apitest.With(units, amount("-1", "EUR")), http.StatusUnprocessableEntity,
		"validation_failed", "amount.amount")
	apitest.Equal(t, "the transactions after the refusals", len(apitest.Transactions(t, c, "/api/v1/transactions")), count)

	// With one, both rows carry it, not 4 × 101; the list shows it.
	p := apitest.Transfer(t, c, apitest.With(units, amount("410.2", "EUR")))
	for _, x := range append(apitest.Transactions(t, c, "/api/v1/transactions?type=transferIn&type=transferOut"), p.Out, p.In) {
		if !apitest.UnitsMatch(x, bond, "4", "101", apitest.Money{Amount: "410.20", Currency: "EUR"}) {
			t.Errorf("row %+v, want 4 PB2030 at 101 for 410.20 EUR", x)
		}
	}
	// Other holds one side: the amount is paid in there and withdrawn from Bonds. The moved lot keeps its cost, 4 ÷ 10
	// of 1,003.50, and the probe values it at 100 + 20 a unit.
	portfolio := func(p api.Portfolio) string {
		t.Helper()
		var s struct {
			Holdings []api.HoldingRow `json:"holdings"`
			Hero     api.Hero         `json:"hero"`
			Chart    api.Chart        `json:"chart"`
		}
		c.Do("GET", "/api/v1/screens/portfolio/"+p.ID.String(), nil, &s)
		lines := []string{heroLine(s.Hero, s.Chart)}
		for _, h := range s.Holdings {
			lines = append(lines, fmt.Sprintf("%s | %s | %s", h.Name, h.Value, h.Gain.Text))
		}
		return strings.Join(lines, "\n")
	}
	wantPortfolio := func(p api.Portfolio, want ...string) {
		t.Helper()
		if got := portfolio(p); got != strings.Join(want, "\n") {
			t.Errorf("the %s screen is\n%s\nwant\n%s", p.Name, got, strings.Join(want, "\n"))
		}
	}
	wantPortfolio(other,
		"hero: €480.00 | paid in €410.20 | withdrawn €0.00 | profit +€69.80 up | return +17.02% up",
		"Probe Bond 2030 | €480.00 | +€78.60")

	// An edit of its quantity, its price or its instrument (the same, its id in capitals) keeps the amount, on both rows;
	// one that sends an amount changes both.
	for _, step := range []struct {
		edit apitest.Txn
		body map[string]any
		want func(x apitest.Txn) bool
	}{
		{p.In, map[string]any{"quantity": "5"}, func(x apitest.Txn) bool {
			return apitest.UnitsMatch(x, bond, "5", "101", apitest.Money{Amount: "410.20", Currency: "EUR"})
		}},
		{p.Out, map[string]any{"price": "102"}, func(x apitest.Txn) bool {
			return apitest.UnitsMatch(x, bond, "5", "102", apitest.Money{Amount: "410.20", Currency: "EUR"})
		}},
		{p.In, map[string]any{"instrumentId": strings.ToUpper(bond)}, func(x apitest.Txn) bool {
			return apitest.UnitsMatch(x, bond, "5", "102", apitest.Money{Amount: "410.20", Currency: "EUR"})
		}},
		{p.Out, amount("512.75", "EUR"), func(x apitest.Txn) bool {
			return apitest.UnitsMatch(x, bond, "5", "102", apitest.Money{Amount: "512.75", Currency: "EUR"})
		}},
	} {
		edited := apitest.Edit(t, c, step.edit, step.body)
		if out, in := apitest.Get(t, c, p.Out), apitest.Get(t, c, p.In); !step.want(edited) || !step.want(out) || !step.want(in) {
			t.Errorf("after %v on the %s: out %+v, in %+v", step.body, step.edit.Type, out, in)
		}
	}
	c.WantError(t, "PATCH", "/api/v1/transactions/"+p.In.ID, amount("1", "HUF"), http.StatusUnprocessableEntity,
		"validation_failed", "amount.currency")
	c.WantError(t, "PATCH", "/api/v1/transactions/"+p.In.ID, amount("-1", "EUR"), http.StatusUnprocessableEntity,
		"validation_failed", "amount.amount")
	wantPortfolio(other,
		"hero: €600.00 | paid in €512.75 | withdrawn €0.00 | profit +€87.25 up | return +17.02% up",
		"Probe Bond 2030 | €600.00 | +€98.25")
	wantPortfolio(bonds,
		"hero: €9,596.50 | paid in €10,000.00 | withdrawn €512.75 | profit +€109.25 up | return +1.09% up",
		"Probe Bond 2030 | €600.00 | +€98.25",
		"XYZ Corp | €500.00 | €0.00")

	// An equity's amount stays quantity × price: it takes none, on a create or an edit, and an edit computes it again.
	// One that becomes a transfer of the bond needs the bond's amount.
	q := apitest.Transfer(t, c, apitest.UnitsBody(apitest.Place(main, &bonds), apitest.Place(main, &other), ago(10), xyz, "2", "55"))
	if !apitest.UnitsMatch(q.In, xyz, "2", "55", apitest.Money{Amount: "110.00", Currency: "EUR"}) {
		t.Errorf("the transfer of XYZ: %+v", q.In)
	}
	c.WantError(t, "POST", "/api/v1/transfers", apitest.With(apitest.UnitsBody(apitest.Place(main, &bonds), apitest.Place(main, &other), ago(10), xyz, "2", "55"),
		amount("120", "EUR")), http.StatusUnprocessableEntity, "validation_failed", "instrumentId")
	c.WantError(t, "PATCH", "/api/v1/transactions/"+q.Out.ID, amount("120", "EUR"), http.StatusUnprocessableEntity,
		"validation_failed", "amount.amount")
	if got := apitest.Edit(t, c, q.Out, map[string]any{"price": "60"}); !apitest.UnitsMatch(got, xyz, "2", "60", apitest.Money{Amount: "120.00", Currency: "EUR"}) {
		t.Errorf("the transfer of XYZ at 60: %+v", got)
	}
	c.WantError(t, "PATCH", "/api/v1/transactions/"+q.Out.ID, map[string]any{"instrumentId": bond},
		http.StatusUnprocessableEntity, "validation_failed", "amount")
}

// An instrument says whether its kind is valued by its plugin, in every answer that names one, so that the
// transaction form asks for the amount of a buy, a sale or a transfer of units of it. A transfer of units
// of such a kind shows on its Transaction screen what the units moved are worth; one of an equity has no such line.
func TestAnInstrumentSaysWhetherItsPluginValuesIt(t *testing.T) {
	t.Parallel()
	probeWithKinds(t, probeBond)
	srv, c := start(t)
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	enable(t, c, "probe")
	bond := kindInstrument(t, c, "probe", "probe-bond", "PB2030", "EUR", "Probe Bond 2030")
	xyz := addInstrument(t, srv, "equity", "XYZ", "XETR", "EUR", "XYZ Corp")
	main := apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "Erste"), "Main", "EUR")
	second := apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "OTP"), "Second", "EUR")
	valued := func(where string, i api.Instrument) {
		t.Helper()
		apitest.Equal(t, where+" says "+i.Symbol+" is valued by its plugin", i.ValuedByPlugin, i.ID.String() == bond)
	}

	// The user sees the equity once their ledger names it.
	apitest.PostTransaction(t, c, apitest.Entry("deposit", main, nil, today, "2000", "EUR", ""))
	apitest.PostTransaction(t, c, apitest.Trade("buy", main, nil, today, xyz, "2", "50", "cash"))
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", main, nil, today, bond, "10", "100.35", "cash"),
		map[string]any{"amount": map[string]any{"amount": "1003.50", "currency": "EUR"}}))
	l := apitest.Must[api.List[api.Instrument]](c, "GET", "/api/v1/instruments", nil, http.StatusOK)
	apitest.Equal(t, "the number of instruments", len(l.Items), 2)
	for _, i := range l.Items {
		valued("GET /instruments", i)
		valued("GET /instruments/{id}", apitest.Must[api.Instrument](c, "GET", "/api/v1/instruments/"+i.ID.String(), nil, http.StatusOK))
	}

	worth := func(id string) string {
		t.Helper()
		_, s := apitest.TransactionScreen(t, c, id)
		valued("the Transaction screen's form", *s.Form.Instrument)
		return apitest.OrDash(s.Worth)
	}
	p := apitest.Transfer(t, c, apitest.With(apitest.UnitsBody(apitest.Place(main, nil), apitest.Place(second, nil), today, bond, "4", "101"),
		map[string]any{"amount": map[string]any{"amount": "410.2", "currency": "EUR"}}))
	for _, x := range []apitest.Txn{p.Out, p.In} {
		apitest.Equal(t, "the Transaction screen of the "+x.Type+" of PB2030", worth(x.ID), "€410.20")
	}
	q := apitest.Transfer(t, c, apitest.UnitsBody(apitest.Place(main, nil), apitest.Place(second, nil), today, xyz, "1", "55"))
	apitest.Equal(t, "the Transaction screen of a transfer of XYZ", worth(q.Out.ID), "-")
}
