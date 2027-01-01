package acceptance

import (
	"net/http"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// A split a market-data provider reports is stored on the instrument's first prices fetch, counts for
// Eve's holding by itself when its ratio is clear, and shows on her Holding screen and over the net worth chart in
// the quotes' own scale. A second split with an unclear ratio waits for her as asking, marks what she holds with
// checkSplit, and once she removes it, stays unchanged through later prices runs.
// The providers are the probe's market, its first reporting splits through Prices (the file splits-first), its second
// off.
func TestSplitsAProviderReports(t *testing.T) {
	t.Parallel()
	apitest.WithTestJobs(t, envSetter(t))
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	market := installProbe(t, dir, "market")
	switchHistory(t, market, "second", "fail")
	splitsFile := filepath.Join(market, "splits-first")
	writeSplits := func(lines ...string) {
		t.Helper()
		content := ""
		for _, line := range lines {
			content += line + "\n"
		}
		if err := os.WriteFile(splitsFile, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	writeSplits("2026-11-10 10:1")

	srv := startServer(t, dbtest.New(t))
	adam := apitest.NewClient(t, srv.URL)
	setUp(t, srv, adam)
	apitest.WaitIdle(t, adam, "prices")
	enable(t, adam, "market")
	waitForPlugin(t, adam, "market", 5*time.Second, func(p api.Plugin) bool { return p.Status == "running" })
	createUser(t, srv.DataDir, "Eve", apitest.Password)
	eve := newClientAs(t, srv, "Eve", apitest.Password)
	eve.Want("PATCH", "/api/v1/me", api.MeUpdate{HomeCurrency: new("EUR"), TimeZone: new("Europe/Budapest")}, http.StatusOK)

	account := apitest.AddAccount(t, eve, apitest.AddBrokerage(t, eve, "Bank"), "Shares", "EUR")
	vwce := addEquity(t, eve, "VWCE", "XETR", "EUR", "Vanguard FTSE All-World").ID.String()
	apitest.PostTransaction(t, eve, apitest.Trade("buy", account, nil, "2026-11-03", vwce, "10", "103.12345678", "external"))
	apitest.WaitIdle(t, adam, "prices")

	holding := func() api.HoldingScreen {
		t.Helper()
		return apitest.Must[api.HoldingScreen](eve, "GET", "/api/v1/screens/holding/"+vwce, nil, http.StatusOK)
	}
	splitOn := func(h api.HoldingScreen, day string) *api.SplitRow {
		t.Helper()
		for i := range h.Splits {
			if h.Splits[i].Day == day {
				return &h.Splits[i]
			}
		}
		return nil
	}

	// 10 units bought before the 10:1 split become 100, and the 13 Nov quote is (100.12345678 + 13) / 10 =
	// 11.312345678, so the holding is worth 100 × 11.312345678 = 1131.2345678, shown as €1,131.23.
	h := holding()
	if h.Figures == nil || h.Figures.Quantity != "100" || h.Figures.Value != "€1,131.23" {
		t.Errorf("Eve's holding figures = %+v, want quantity 100 and value €1,131.23", h.Figures)
	}
	if len(h.Splits) != 1 {
		t.Fatalf("Eve's holding splits = %+v, want one", h.Splits)
	}
	sp := h.Splits[0]
	if sp.Day != "2026-11-10" || sp.NewUnits != 10 || sp.OldUnits != 1 || sp.Ratio != "10:1" ||
		sp.Reported == nil || *sp.Reported != "10:1" || sp.Status != "applied" || sp.Check != nil ||
		sp.Effect == nil || *sp.Effect != "10 → 100" {
		t.Errorf("Eve's split row = %+v, want an applied reported 10:1 split on 2026-11-10 with effect 10 → 100 and no check", sp)
	}

	// Net worth around the split is the quote's own change: 10 × 109.12345678 = 1091.2345678 on 9 Nov, and
	// 100 × 11.112345678 = 1111.2345678 on 11 Nov, €1,091.23 to €1,111.23, +€20.00, not tenfold.
	var home api.WealthScreen
	if status := eve.Do("GET", "/api/v1/screens/wealth?from=2026-11-09&to=2026-11-11", nil, &home); status != http.StatusOK {
		t.Fatalf("GET /screens/wealth around the split = %d, want 200", status)
	}
	if len(home.Chart.Points) != 3 {
		t.Fatalf("Eve's net worth chart around the split has %d points, want 3: %+v", len(home.Chart.Points), home.Chart.Points)
	}
	if got := home.Chart.Points[0].Value.Text; got != "€1,091.23" {
		t.Errorf("Eve's net worth on 2026-11-09 = %s, want €1,091.23", got)
	}
	if got := home.Chart.Points[2].Value.Text; got != "€1,111.23" {
		t.Errorf("Eve's net worth on 2026-11-11 = %s, want €1,111.23", got)
	}
	if got := home.Chart.Change.Text; got != "+€20.00" {
		t.Errorf("Eve's net worth change across the split = %s, want +€20.00", got)
	}

	// The same 10:1 split reported a few days off (2026-11-12) is taken for the same split: still one row, 100 units.
	writeSplits("2026-11-10 10:1", "2026-11-12 10:1")
	apitest.RunNow(t, adam, "prices", http.StatusCreated)
	apitest.WaitIdle(t, adam, "prices")
	h = holding()
	if h.Figures == nil || h.Figures.Quantity != "100" || len(h.Splits) != 1 || h.Splits[0].ID != sp.ID {
		t.Errorf("Eve's holding with the same split a few days off: figures %+v, splits %+v; want 100 units and the one split %s",
			h.Figures, h.Splits, sp.ID)
	}

	// The provider also reports an unclear 1253:1000 split ten days later: it waits for Eve as asking, changes no
	// units, and marks her holding in the list.
	writeSplits("2026-11-10 10:1", "2026-11-20 1253:1000")
	apitest.RunNow(t, adam, "prices", http.StatusCreated)
	apitest.WaitIdle(t, adam, "prices")
	h = holding()
	if h.Figures == nil || h.Figures.Quantity != "100" {
		t.Errorf("Eve's holding figures with the asking split = %+v, want quantity 100", h.Figures)
	}
	if len(h.Splits) != 2 {
		t.Fatalf("Eve's holding splits with the asking split = %+v, want two", h.Splits)
	}
	asking := splitOn(h, "2026-11-20")
	if asking == nil || asking.NewUnits != 1253 || asking.OldUnits != 1000 || asking.Ratio != "1253:1000" ||
		asking.Reported == nil || *asking.Reported != "1253:1000" || asking.Status != "asking" ||
		asking.Check == nil || *asking.Check != "asking" || asking.Effect != nil {
		t.Errorf("Eve's asking split row = %+v, want a reported 1253:1000 split on 2026-11-20 asking with no effect", asking)
	}
	list := apitest.Must[api.HoldingListScreen](eve, "GET", "/api/v1/screens/holdings", nil, http.StatusOK)
	if len(list.Holdings) != 1 || !list.Holdings[0].CheckSplit {
		t.Errorf("Eve's holdings list with the asking split = %+v, want one row with checkSplit", list.Holdings)
	}

	// Removed, it stays as unchanged with no check, and a later run does not bring it back.
	if asking == nil {
		t.Fatal("the asking split row was not found to remove")
	}
	eve.Want("DELETE", "/api/v1/splits/"+asking.ID.String(), nil, http.StatusNoContent)
	h = holding()
	removed := splitOn(h, "2026-11-20")
	if removed == nil || removed.Status != "unchanged" || removed.Check != nil {
		t.Errorf("Eve's split row after DELETE = %+v, want unchanged with no check", removed)
	}
	apitest.RunNow(t, adam, "prices", http.StatusCreated)
	apitest.WaitIdle(t, adam, "prices")
	h = holding()
	again := splitOn(h, "2026-11-20")
	if len(h.Splits) != 2 || again == nil || again.ID != asking.ID || again.Status != "unchanged" || again.Check != nil {
		t.Errorf("Eve's splits after another run = %+v, want the unchanged split still there with no check", h.Splits)
	}
}
