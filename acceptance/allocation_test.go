package acceptance

import (
	"slices"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/internal/apitest"
)

// A plugin's kind counts wholly in the asset class its manifest gives it, and as other when it gives none; an equity
// still counts by its stock share. The probe values each unit of a lot at the lot's price
// on the day the lot opened, so each holding bought today is worth what it cost.
func TestAPluginsKindCountsInTheAssetClassItsManifestGivesIt(t *testing.T) {
	t.Parallel()
	probeWithKinds(t, map[string]any{
		"probe-bond": map[string]any{"valuation": "plugin", "assetClass": "bonds"},
		"probe-misc": map[string]any{"valuation": "plugin"},
	})
	srv, c := start(t) // its fx job reaches no rates service: everything is in euros
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	enable(t, c, "probe")
	main := apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "Erste"), "Main", "EUR")
	p := apitest.AddPortfolio(t, c, "Core", "EUR")
	apitest.PostTransaction(t, c, apitest.Entry("deposit", main, &p, today, "10000", "EUR", ""))
	equity := addInstrument(t, srv, "equity", "AAA", "XETR", "EUR", "A Corp")
	apitest.PostTransaction(t, c, apitest.Trade("buy", main, &p, today, equity, "1", "5000", "cash"))
	for _, h := range []struct{ kind, symbol, name, price string }{
		{"probe-bond", "PB2030", "Probe Bond 2030", "3000"},
		{"probe-misc", "PM1", "Probe Misc", "1000"},
	} {
		id := kindInstrument(t, c, "probe", h.kind, h.symbol, "EUR", h.name)
		apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", main, &p, today, id, "1", h.price, "cash"),
			map[string]any{"amount": map[string]any{"amount": h.price, "currency": "EUR"}}))
	}

	apitest.WantScreen(t, "the allocation", apitest.Allocation(t, c, p),
		"partial false",
		"instrument A Corp: €5,000.00 | 50.00% | 0.5",
		"instrument Probe Bond 2030: €3,000.00 | 30.00% | 0.3",
		"instrument cash: €1,000.00 | 10.00% | 0.1",
		"instrument Probe Misc: €1,000.00 | 10.00% | 0.1",
		"class stocks: €5,000.00 | 50.00% | 0.5",
		"class bonds: €3,000.00 | 30.00% | 0.3",
		"class cash: €1,000.00 | 10.00% | 0.1",
		"class other: €1,000.00 | 10.00% | 0.1",
		"incomplete: -")
}

// An update that only gives a kind an asset class asks for nothing: the plugin keeps running at the new
// version, enabled, and its holdings count in the class from then on.
func TestAnUpdateThatGivesAKindAnAssetClassAsksForNothing(t *testing.T) {
	t.Parallel()
	folder := probeWithKinds(t, probeBond)
	_, c := start(t) // its fx job reaches no rates service: everything is in euros
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	enable(t, c, "probe")
	main := apitest.AddAccount(t, c, apitest.AddBrokerage(t, c, "Erste"), "Main", "EUR")
	p := apitest.AddPortfolio(t, c, "Bonds", "EUR")
	apitest.PostTransaction(t, c, apitest.Entry("deposit", main, &p, today, "4000", "EUR", ""))
	bond := kindInstrument(t, c, "probe", "probe-bond", "PB2030", "EUR", "Probe Bond 2030")
	apitest.PostTransaction(t, c, apitest.With(apitest.Trade("buy", main, &p, today, bond, "1", "3000", "cash"),
		map[string]any{"amount": map[string]any{"amount": "3000", "currency": "EUR"}}))
	classes := func() string {
		lines := strings.Split(apitest.Allocation(t, c, p), "\n")
		return strings.Join(slices.DeleteFunc(lines, func(l string) bool { return !strings.HasPrefix(l, "class") }), "\n")
	}
	apitest.WantScreen(t, "the allocation before the update", classes(),
		"class cash: €1,000.00 | 25.00% | 0.25",
		"class other: €3,000.00 | 75.00% | 0.75")
	before := callWhoami(t, c, "probe", nil)

	editManifest(t, folder, func(m map[string]any) {
		m["version"] = "1.1.0"
		m["instrumentKinds"] = map[string]any{"probe-bond": map[string]any{"valuation": "plugin", "assetClass": "bonds"}}
	})
	waitUntilGone(t, before.PID, "its manifest changed")
	waitForNewProcess(t, c, "probe", before.PID)
	if got := pluginStatus(t, c, "probe"); got.Status != "running" || got.Added != nil || got.Version == nil || *got.Version != "1.1.0" {
		t.Errorf("after the update, probe = %+v, want running at 1.1.0 with nothing added", got)
	}
	apitest.WantScreen(t, "the allocation after the update", classes(),
		"class bonds: €3,000.00 | 75.00% | 0.75",
		"class cash: €1,000.00 | 25.00% | 0.25")
}
