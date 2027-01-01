package acceptance

import (
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// A plugin reads its owner's positions in the instrument kinds it owns at the end of a date, from the replay that
// values them, so the owner's own buys, sales and transfers count as well as its rows; never
// an equity, an instrument of another plugin's kind, or another owner's. Each lot carries the key its row was created
// under when the plugin's batch created it, there and in the valuation call, so that the plugin finds what it put
// under the same key in the same batch. The probe's route positions, a job's call positions and its view verb
// positions call Call.Positions (see testdata/probe).

// openPosition is a position as Call.Positions answers it.
type openPosition struct {
	InstrumentID string     `json:"instrumentId"`
	Symbol       string     `json:"symbol"`
	Currency     string     `json:"currency"`
	AccountID    string     `json:"accountId"`
	PortfolioID  string     `json:"portfolioId"`
	Quantity     string     `json:"quantity"`
	Lots         []lotState `json:"lots"`
}

// lotState is a lot as the SDK hands it to a plugin.
type lotState struct {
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
}

// positionsOf asks the plugin id's route positions for the positions of c's user on date.
func positionsOf(t *testing.T, c *client, id, date string) []openPosition {
	t.Helper()
	return route[[]openPosition](t, c, id, "positions", date)
}

// describePositions writes ps one line each, sorted, with the ids and dates that names names by their name.
func describePositions(ps []openPosition, names map[string]string) string {
	name := func(s string) string {
		if n, ok := names[s]; ok {
			return n
		}
		return s
	}
	var lines []string
	for _, p := range ps {
		line := fmt.Sprintf("%s %s %s/%s %s:", name(p.InstrumentID), p.Currency, name(p.AccountID), name(p.PortfolioID), p.Quantity)
		for _, l := range p.Lots {
			var closes []string
			for _, c := range l.Closes {
				closes = append(closes, name(c.Date)+" "+c.Quantity)
			}
			line += fmt.Sprintf(" lot %s key %q opened %s since %s %s@%s cost %s closes [%s];", name(l.Transaction), l.Key,
				name(l.Opened), name(l.Since), l.Quantity, l.Price, l.Cost, strings.Join(closes, ", "))
		}
		lines = append(lines, line)
	}
	slices.Sort(lines)
	return strings.Join(lines, "\n")
}

func TestAPluginReadsItsOwnersPositionsOfItsKindsWithEachLotsCreationKey(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	apitest.WithTestJobs(t, envSetter(t))
	folder := probeWithCollections(t, dir, "probe", map[string]any{"purchases": map[string]any{}})
	editManifest(t, folder, func(m map[string]any) {
		m["instrumentKinds"] = map[string]any{"probe-bond": map[string]any{"valuation": "plugin", "panel": "panel"}}
		m["jobs"] = map[string]any{"refresh": map[string]any{"scope": "system"}, "mine": map[string]any{"scope": "owner"}}
	})
	rival := probeWithCollections(t, dir, "rival", map[string]any{})
	editManifest(t, rival, func(m map[string]any) {
		m["name"] = "Rival"
		m["instrumentKinds"] = map[string]any{"rival-bond": map[string]any{"valuation": "plugin"}}
	})
	srv, c := start(t)
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	c.Want("PATCH", "/api/v1/me", api.MeUpdate{HomeCurrency: new("EUR")}, http.StatusOK)
	enable(t, c, "probe")
	enable(t, c, "rival")
	end, _ := time.Parse(time.DateOnly, today)
	ago := func(days int) string { return end.AddDate(0, 0, -days).Format(time.DateOnly) }
	amount := func(a string) map[string]any {
		return map[string]any{"amount": map[string]any{"amount": a, "currency": "EUR"}}
	}

	bond := kindInstrument(t, c, "probe", "probe-bond", "PB2030", "EUR", "Probe Bond 2030")
	rivalBond := kindInstrument(t, c, "rival", "rival-bond", "RB2040", "EUR", "Rival Bond 2040")
	xyz := addInstrument(t, srv, "equity", "XYZ", "XETR", "EUR", "XYZ Corp")
	main := apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "Erste"), "Main", "EUR")
	bonds := apitest.AddPortfolio(t, c, "Bonds", "EUR")
	other := apitest.AddPortfolio(t, c, "Other", "EUR")
	apitest.PostTransaction(t, c, apitest.Entry("deposit", main, &bonds, ago(30), "10000", "EUR", ""))

	// The probe's purchase: the buy and its details in one batch, the document under the buy's document key.
	written := mustCommit(t, c, "probe", false,
		createOp("buy/1", apitest.With(apitest.Trade("buy", main, &bonds, ago(20), bond, "10", "100", "cash"), amount("1003.50"))),
		putOp("purchases", "buy/1", `{"accrued": "3.50"}`))
	purchase := written.Results[0].Transaction.ID
	// The user's own buy, transfer of 4 units to Other (FIFO: from the probe's lot) and partial sale of 3.
	second := apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", main, &bonds, ago(10), bond, "5", "102", "cash"), amount("512")))
	apitest.Transfer(t, c, apitest.With(apitest.UnitsBody(apitest.Place(main, &bonds), apitest.Place(main, &other), ago(8), bond, "4", "101"), amount("410.2")))
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("sell", main, &bonds, ago(5), bond, "3", "104", "cash"), amount("315")))
	// An equity and the rival's kind, one buy of it the probe's.
	apitest.PostTransaction(t, c, apitest.Trade("buy", main, &bonds, ago(20), xyz, "2", "50", "cash"))
	rivalUsers := apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", main, &bonds, ago(20), rivalBond, "1", "100", "cash"), amount("100")))
	rivalProbes := mustCommit(t, c, "probe", false,
		createOp("rival/1", apitest.With(apitest.Trade("buy", main, &bonds, ago(15), rivalBond, "2", "100", "cash"), amount("200")))).
		Results[0].Transaction.ID

	names := map[string]string{bond: "PB2030", rivalBond: "RB2040", main.ID.String(): "Main", bonds.ID.String(): "Bonds",
		other.ID.String(): "Other", purchase: "purchase", second.ID: "second", rivalUsers.ID: "rivalUsers",
		rivalProbes: "rivalProbes"}
	for _, d := range []int{30, 25, 20, 15, 10, 9, 8, 5, 0} {
		names[ago(d)] = fmt.Sprintf("-%dd", d)
	}

	// Today: the probe's lot in both portfolios, with its key, the user's buy without one; nothing of XYZ or RB2040.
	want := `PB2030 EUR Main/Bonds 8: lot purchase key "buy/1" opened -20d since -20d 10@100 cost 1003.5 closes [-8d 4, -5d 3]; lot second key "" opened -10d since -10d 5@102 cost 512 closes [];
PB2030 EUR Main/Other 4: lot purchase key "buy/1" opened -20d since -8d 4@100 cost 401.4 closes [];`
	apitest.Equal(t, "the probe's positions today", describePositions(positionsOf(t, c, "probe", today), names), want)
	// The day before the transfer, and before anything.
	apitest.Equal(t, "the probe's positions on -9d", describePositions(positionsOf(t, c, "probe", ago(9)), names),
		`PB2030 EUR Main/Bonds 15: lot purchase key "buy/1" opened -20d since -20d 10@100 cost 1003.5 closes []; lot second key "" opened -10d since -10d 5@102 cost 512 closes [];`)
	apitest.Equal(t, "the probe's positions before any buy", positionsOf(t, c, "probe", ago(25)), []openPosition{})
	// The probe finds its purchase's details by the lot's key.
	if g := getDocument(t, c, "probe", "purchases", positionsOf(t, c, "probe", today)[0].Lots[0].Key); !g.Found ||
		!sameJSON(t, g.Document, []byte(`{"accrued": "3.50"}`)) {
		t.Errorf("the document under the lot's key = %+v", g)
	}
	// The rival sees its kind only, and not the key of the probe's row.
	apitest.Equal(t, "the rival's positions today", describePositions(positionsOf(t, c, "rival", today), names),
		`RB2040 EUR Main/Bonds 3: lot rivalUsers key "" opened -20d since -20d 1@100 cost 100 closes []; lot rivalProbes key "" opened -15d since -15d 2@100 cost 200 closes [];`)

	// The valuation call carries the keys too.
	v := oneCall(t, c, "Wealth", func() { c.Do("GET", "/api/v1/screens/wealth", nil, &api.WealthScreen{}) })
	var keys []string
	for _, p := range v.Last.Positions {
		for _, l := range p.Lots {
			keys = append(keys, fmt.Sprintf("%s/%s %s %q", names[p.PortfolioID], names[l.Transaction], l.Since, l.Key))
		}
	}
	slices.Sort(keys)
	apitest.Equal(t, "the valuation call's lots", strings.Join(keys, "; "), fmt.Sprintf(`Bonds/purchase %s "buy/1"; Bonds/second %s ""; Other/purchase %s "buy/1"`,
		ago(20), ago(10), ago(8)))

	// An owner job reads them, and a view.
	fromJob := probeJob[[]openPosition](t, c, folder, "probe.mine", "call positions", fmt.Sprintf("%q", ago(9)))
	apitest.Equal(t, "the owner job's positions", describePositions(fromJob, names), describePositions(positionsOf(t, c, "probe", ago(9)), names))
	viewMode(t, folder, "panel", "positions "+today)
	status, view := callView(c, "probe", "panel", map[string]string{"instrumentId": bond})
	if status != http.StatusOK || !strings.Contains(string(view), "PB2030 8: [3 buy/1] [5 ]") ||
		!strings.Contains(string(view), "PB2030 4: [4 buy/1]") || strings.Contains(string(view), "RB2040") ||
		strings.Contains(string(view), "XYZ") {
		t.Errorf("the panel reading positions = %d %s", status, view)
	}

	// A date that is not one is refused.
	status, _, e := apitest.Call[api.ErrorDetail](c, "POST", "/api/v1/plugins/probe/routes/positions", "yesterday")
	if status != http.StatusBadGateway || !strings.Contains(e.Message, `"yesterday" is not a date`) {
		t.Errorf("the positions on yesterday = %d %+v", status, e)
	}

	// Eve's probe sees Eve's positions, not Adam's; Adam's are as they were.
	eve := user(t, srv, "Eve")
	apitest.SetTimeZone(t, eve, "Europe/Budapest")
	enable(t, eve, "probe")
	apitest.Equal(t, "Eve's probe's positions", positionsOf(t, eve, "probe", today), []openPosition{})
	kindInstrument(t, eve, "probe", "probe-bond", "PB2030", "EUR", "Probe Bond 2030")
	evesAccount := apitest.AddAccount(t, eve, apitest.AddBrokerage(t, eve, "OTP"), "Eve's", "EUR")
	evesBuy := apitest.PostTransaction(t, eve, apitest.With(apitest.Trade("buy", evesAccount, nil, ago(1), bond, "1", "100", "external"), amount("100")))
	names[evesAccount.ID.String()], names[evesBuy.ID] = "Eve's", "evesBuy"
	eves := fmt.Sprintf(`PB2030 EUR Eve's/ 1: lot evesBuy key "" opened %s since %s 1@100 cost 100 closes [];`, ago(1), ago(1))
	apitest.Equal(t, "Eve's positions", describePositions(positionsOf(t, eve, "probe", today), names), eves)
	apitest.Equal(t, "Adam's positions after Eve's buy", describePositions(positionsOf(t, c, "probe", today), names), want)
}
