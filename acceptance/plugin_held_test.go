package acceptance

import (
	"fmt"
	"github.com/grodt-app/grodt/internal/apitest"
	"strings"
	"testing"
	"time"
)

// A plugin lists the instruments of the kinds it owns that its owner ever held, with the first and the last date
// held: from the same replay as Call.Positions, so the owner's own buys, sales and
// transfers count as well as its rows; the last date is "" while units are still held. Never an equity, an
// instrument of another plugin's kind, or another owner's; a call for no owner has no ledger. The probe's route held
// calls Call.HeldInstruments, and so does a job's call held (see testdata/probe).

// heldInstrument is an instrument as Call.HeldInstruments answers it.
type heldInstrument struct {
	InstrumentID string `json:"instrumentId"`
	Kind         string `json:"kind"`
	Symbol       string `json:"symbol"`
	Currency     string `json:"currency"`
	FirstHeld    string `json:"firstHeld"`
	LastHeld     string `json:"lastHeld"`
}

// heldOf asks the plugin id's route held for the instruments c's user ever held of its kinds.
func heldOf(t *testing.T, c *client, id string) []heldInstrument {
	t.Helper()
	return route[[]heldInstrument](t, c, id, "held", nil)
}

// describeHeld writes hs one line each, in their order, with the ids and dates that names names by their name.
func describeHeld(hs []heldInstrument, names map[string]string) string {
	name := func(s string) string {
		if n, ok := names[s]; ok {
			return n
		}
		return s
	}
	var lines []string
	for _, h := range hs {
		lines = append(lines, fmt.Sprintf("%s %s %s %s held from %s to %q", name(h.InstrumentID), h.Kind, h.Symbol, h.Currency,
			name(h.FirstHeld), name(h.LastHeld)))
	}
	return strings.Join(lines, "\n")
}

func TestAPluginListsTheInstrumentsOfItsKindsItsOwnerEverHeld(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	apitest.WithTestJobs(t, envSetter(t))
	folder := probeWithCollections(t, dir, "probe", map[string]any{})
	editManifest(t, folder, func(m map[string]any) {
		m["instrumentKinds"] = map[string]any{"probe-bond": map[string]any{"valuation": "plugin"},
			"probe-note": map[string]any{"valuation": "plugin"}}
		m["jobs"] = map[string]any{"refresh": map[string]any{"scope": "system"}, "mine": map[string]any{"scope": "owner"}}
	})
	rival := probeWithCollections(t, dir, "rival", map[string]any{})
	editManifest(t, rival, func(m map[string]any) {
		m["name"] = "Rival"
		m["instrumentKinds"] = map[string]any{"rival-bond": map[string]any{"valuation": "plugin"}}
	})
	srv, c := start(t)
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	enable(t, c, "probe")
	enable(t, c, "rival")
	end, _ := time.Parse(time.DateOnly, today)
	ago := func(days int) string { return end.AddDate(0, 0, -days).Format(time.DateOnly) }
	amount := func(a string) map[string]any {
		return map[string]any{"amount": map[string]any{"amount": a, "currency": "EUR"}}
	}

	// Before any row, none; and an instrument the owner only added, never held, is not one.
	never := kindInstrument(t, c, "probe", "probe-bond", "PB2050", "EUR", "Probe Bond 2050")
	apitest.Equal(t, "the probe's held instruments before any row", heldOf(t, c, "probe"), []heldInstrument{})

	sold := kindInstrument(t, c, "probe", "probe-bond", "PB2025", "EUR", "Probe Bond 2025")
	again := kindInstrument(t, c, "probe", "probe-bond", "PB2030", "EUR", "Probe Bond 2030")
	day := kindInstrument(t, c, "probe", "probe-note", "PN2027", "EUR", "Probe Note 2027")
	rivalBond := kindInstrument(t, c, "rival", "rival-bond", "RB2040", "EUR", "Rival Bond 2040")
	xyz := addInstrument(t, srv, "equity", "XYZ", "XETR", "EUR", "XYZ Corp")
	main := apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "Erste"), "Main", "EUR")
	bonds := apitest.AddPortfolio(t, c, "Bonds", "EUR")
	other := apitest.AddPortfolio(t, c, "Other", "EUR")
	apitest.PostTransaction(t, c, apitest.Entry("deposit", main, &bonds, ago(40), "10000", "EUR", ""))

	// PB2025: the owner's own buy, a transfer of part of it to Other, and sales of all of it from both: held from the
	// buy to the last sale, not to the transfer.
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", main, &bonds, ago(30), sold, "10", "100", "cash"), amount("1000")))
	apitest.Transfer(t, c, apitest.With(apitest.UnitsBody(apitest.Place(main, &bonds), apitest.Place(main, &other), ago(20), sold, "4", "100"), amount("400")))
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("sell", main, &bonds, ago(15), sold, "6", "101", "cash"), amount("606")))
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("sell", main, &other, ago(12), sold, "4", "102", "cash"), amount("408")))
	// PB2030: the probe's buy, the owner's sale of all of it, and the owner's buy again: held now.
	mustCommit(t, c, "probe", false,
		createOp("buy/1", apitest.With(apitest.Trade("buy", main, &bonds, ago(25), again, "5", "100", "cash"), amount("500"))))
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("sell", main, &bonds, ago(18), again, "5", "100", "cash"), amount("500")))
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", main, &bonds, ago(5), again, "2", "100", "cash"), amount("200")))
	// PN2027, the probe's other kind: bought and sold the same day.
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", main, &bonds, ago(10), day, "1", "100", "cash"), amount("100")))
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("sell", main, &bonds, ago(10), day, "1", "100", "cash"), amount("100")))
	// An equity and the rival's kind, held and sold, one buy of it the probe's.
	apitest.PostTransaction(t, c, apitest.Trade("buy", main, &bonds, ago(30), xyz, "2", "50", "cash"))
	apitest.PostTransaction(t, c, apitest.Trade("sell", main, &bonds, ago(20), xyz, "2", "50", "cash"))
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", main, &bonds, ago(30), rivalBond, "1", "100", "cash"), amount("100")))
	mustCommit(t, c, "probe", false,
		createOp("rival/1", apitest.With(apitest.Trade("buy", main, &bonds, ago(15), rivalBond, "2", "100", "cash"), amount("200"))))
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("sell", main, &bonds, ago(3), rivalBond, "3", "100", "cash"), amount("300")))

	names := map[string]string{sold: "PB2025", again: "PB2030", day: "PN2027", never: "PB2050", rivalBond: "RB2040", xyz: "XYZ"}
	for d := range 41 {
		names[ago(d)] = fmt.Sprintf("-%dd", d)
	}
	want := `PB2025 probe-bond PB2025 EUR held from -30d to "-12d"
PB2030 probe-bond PB2030 EUR held from -25d to ""
PN2027 probe-note PN2027 EUR held from -10d to "-10d"`
	apitest.Equal(t, "the probe's held instruments", describeHeld(heldOf(t, c, "probe"), names), want)
	apitest.Equal(t, "the rival's held instruments", describeHeld(heldOf(t, c, "rival"), names), `RB2040 rival-bond RB2040 EUR held from -30d to "-3d"`)

	// Eve's probe lists Eve's, not Adam's; Adam's are as they were.
	eve := user(t, srv, "Eve")
	apitest.SetTimeZone(t, eve, "Europe/Budapest")
	enable(t, eve, "probe")
	apitest.Equal(t, "Eve's probe's held instruments", heldOf(t, eve, "probe"), []heldInstrument{})
	kindInstrument(t, eve, "probe", "probe-bond", "PB2025", "EUR", "Probe Bond 2025")
	evesAccount := apitest.AddAccount(t, eve, apitest.AddBrokerage(t, eve, "OTP"), "Eve's", "EUR")
	apitest.PostTransaction(t, eve, apitest.With(apitest.Trade("buy", evesAccount, nil, ago(1), sold, "1", "100", "external"), amount("100")))
	apitest.Equal(t, "Eve's held instruments", describeHeld(heldOf(t, eve, "probe"), names), `PB2025 probe-bond PB2025 EUR held from -1d to ""`)
	apitest.Equal(t, "Adam's held instruments after Eve's buy", describeHeld(heldOf(t, c, "probe"), names), want)
}
