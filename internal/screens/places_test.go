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
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/splits"
)

func placeNames() *Names {
	return &Names{
		Brokerages: []api.Choice{{ID: erste, Name: "Erste"}, {ID: swiss, Name: "Swissquote"}},
		Portfolios: []api.Portfolio{{ID: long, Name: "Long", Currency: "EUR"}},
		Accounts: []api.Account{{ID: main, BrokerageID: erste, Name: "Main", Currency: "EUR"},
			{ID: franken, BrokerageID: erste, Name: "Franken", Currency: "CHF"},
			{ID: swissAccount, BrokerageID: swiss, Name: "Swiss", Currency: "CHF"}},
		Name:        map[uuid.UUID]string{erste: "Erste", swiss: "Swissquote", long: "Long", main: "Main", franken: "Franken", swissAccount: "Swiss"},
		BrokerageOf: map[uuid.UUID]uuid.UUID{main: erste, franken: erste, swissAccount: swiss},
		Instruments: map[uuid.UUID]api.Instrument{xyz: instrument(xyz, "XYZ", "XYZ Corp", "EUR")},
	}
}

// buyRow is an external buy of amount in currency on date in the account a.
func buyRow(a uuid.UUID, date, amount, currency string) api.Transaction {
	return api.Transaction{ID: uuid.NewV7(), AccountID: a, Type: ledger.Buy, Date: date, InstrumentID: &xyz,
		Amount: api.Money{Amount: dec(amount), Currency: currency}, Settlement: ledger.SettlementExternal}
}

// placeHolding is the place screens' holding of 4 XYZ at 12.50, stale, its figures 50 in both currencies.
func placeHolding() figures.Valued {
	v := priced(instrument(xyz, "XYZ", "XYZ Corp", "EUR"), "4", "12.5", "2026-11-06", "50", "50")
	v.Stale = true
	v.Native = amounts("50", "42.87", "7.13", "10.7175", "0", "0")
	v.Native.Return = ptr(dec("0.0713"))
	v.Reporting = amounts("50", "42.87", "7.13", "10.7175", "0", "0")
	v.Reporting.Return = ptr(dec("0.0713"))
	v.Holding = &figures.Holding{InstrumentID: xyz, Positions: []*figures.Position{
		{Key: figures.Key{Account: main, Portfolio: long}, Lots: []figures.Lot{
			{Opened: "2026-11-03", Quantity: dec("3"), Price: dec("10.123456"), Cost: dec("30.37")},
			{Opened: "2026-11-06", Quantity: dec("1"), Price: dec("12.5"), Cost: dec("12.5")},
		}},
	}}
	return v
}

func placeInput(currency string) PlaceInput {
	return PlaceInput{
		Base: Base{Format: format.For("en-GB"), Names: placeNames()}, Currency: currency,
		Cash:         []ledger.Cash{{AccountID: main, Amount: api.Money{Amount: dec("919.63"), Currency: "EUR"}}},
		Transactions: []api.Transaction{buyRow(main, "2026-11-06", "30.37", "EUR")},
		Holdings:     []figures.Valued{placeHolding()},
		Hero:         figures.Figures{Value: dec("50"), PaidIn: dec("1000"), Profit: dec("7.13"), Return: dec("0.00713")},
		Chart:        ChartData{Dates: []string{"2026-11-06"}, Series: []figures.Figures{{Value: dec("50"), PaidIn: dec("1000"), Profit: dec("7.13")}}},
	}
}

// holdingRowLines are holding rows as "<name>: <detail> | <value> | <gain> <direction> | stale <b> | partial <b>".
func holdingRowLines(rows []api.HoldingRow) string {
	var out []string
	for _, r := range rows {
		out = append(out, fmt.Sprintf("%s: %s | %s | %s %s | stale %t | partial %t", r.Name, r.Detail, r.Value,
			r.Gain.Text, r.Gain.Direction, r.Stale, r.Partial))
	}
	return strings.ReplaceAll(strings.Join(out, "\n"), "\u00a0", "_")
}

// The Account screen shows the account and its brokerage, its cash named by the account, its holdings and its latest
// transactions.
func TestAccountShowsThePlace(t *testing.T) {
	t.Parallel()
	account := api.Account{ID: main, BrokerageID: erste, Name: "Main", Currency: "EUR"}
	got, missing := Account(AccountInput{Place: placeInput("EUR"), Account: account,
		Brokerages: []api.Choice{{ID: erste, Name: "Erste"}}, Panels: []api.Panel{{PluginID: "p", Plugin: "Plugin", View: "v"}}})
	if missing {
		t.Error("the screen reports a missing rate with none")
	}
	if got.Account.ID != main || got.Brokerage.Name != "Erste" || len(got.Brokerages) != 1 || len(got.Panels) != 1 {
		t.Errorf("the account screen is %+v", got)
	}
	if len(got.Cash) != 1 || got.Cash[0].Name != "Main" || got.Cash[0].Value != "€919.63" {
		t.Errorf("the cash is %+v", got.Cash)
	}
	if want := "XYZ Corp: 4 × XYZ | €50.00 | +€7.13 up | stale true | partial false"; holdingRowLines(got.Holdings) != want {
		t.Errorf("the holdings are\n%s\nwant\n%s", holdingRowLines(got.Holdings), want)
	}
	if len(got.Transactions) != 1 || got.Transactions[0].Amount != "−€30.37" {
		t.Errorf("the transactions are %+v", got.Transactions)
	}
	if got.Incomplete != nil || len(got.Chart.Points) != 1 {
		t.Errorf("the screen is incomplete or its chart is wrong: %v %+v", got.Incomplete, got.Chart)
	}
}

// The Portfolio screen names its cash by account and brokerage, its other portfolios, its holdings and its
// allocation.
func TestPortfolioShowsThePlace(t *testing.T) {
	t.Parallel()
	got, missing := Portfolio(PortfolioInput{Place: placeInput("EUR"),
		Portfolio: api.Portfolio{ID: long, Name: "Long", Currency: "EUR"}, Others: []api.Choice{{ID: kids, Name: "Kids"}}})
	if missing {
		t.Error("the screen reports a missing rate with none")
	}
	if len(got.Others) != 1 || got.Others[0].Name != "Kids" {
		t.Errorf("the other portfolios are %+v", got.Others)
	}
	if got.Cash[0].Name != "Main · Erste" {
		t.Errorf("the cash is named %q, want Main · Erste", got.Cash[0].Name)
	}
	if want := "XYZ Corp: 4 × XYZ | €50.00 | +€7.13 up | stale true | partial false"; holdingRowLines(got.Holdings) != want {
		t.Errorf("the holdings are\n%s\nwant\n%s", holdingRowLines(got.Holdings), want)
	}
}

// A portfolio's classes are those with some value, in the user's number format.
func TestPortfolioAllocationListsOnlyClassesWithValue(t *testing.T) {
	t.Parallel()
	stocks := figures.Slice{Key: "stocks", Value: dec("6320"), Share: dec("0.632")}
	cash := figures.Slice{Key: "cash", Value: dec("3680"), Share: dec("0.368")}
	for _, c := range []struct {
		name   string
		locale string
		by     []figures.Slice
		want   string
	}{
		{"in en-GB", "en-GB", []figures.Slice{stocks, cash},
			"stocks: €6,320.00 | 63.20% | 0.632\n" +
				"cash: €3,680.00 | 36.80% | 0.368"},
		{"in hu-HU", "hu-HU", []figures.Slice{stocks, cash},
			"stocks: 6320,00_EUR | 63,20% | 0.632\n" +
				"cash: 3680,00_EUR | 36,80% | 0.368"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			in := placeInput("EUR")
			in.Format = format.For(c.locale)
			got, _ := Portfolio(PortfolioInput{Place: in, Portfolio: api.Portfolio{ID: long, Name: "Long", Currency: "EUR"},
				Allocation: Allocation{ByClass: c.by}})
			if got, want := allocationLines(got.Allocation.Classes), strings.ReplaceAll(c.want, "_", " "); got != want {
				t.Errorf("the classes are\n%s\nwant\n%s", got, want)
			}
		})
	}
}

// allocationLines are classes as "<key>: <value> | <share> | <ratio>".
func allocationLines(classes []api.AllocationSlice) string {
	var out []string
	for _, c := range classes {
		out = append(out, c.Key+": "+c.Value+" | "+c.Share+" | "+c.Ratio.String())
	}
	return strings.ReplaceAll(strings.Join(out, "\n"), "\u00a0", " ")
}

// The Brokerage screen lists its accounts by name and currency and shows its own cash.
func TestBrokerageShowsItsAccounts(t *testing.T) {
	t.Parallel()
	got, missing := Brokerage(BrokerageInput{Place: placeInput("EUR"), Brokerage: api.Brokerage{ID: erste, Name: "Erste"}})
	if missing {
		t.Error("the screen reports a missing rate with none")
	}
	if len(got.Accounts) != 2 || got.Accounts[0].Name != "Main" || got.Accounts[1].Name != "Franken" {
		t.Errorf("the accounts are %+v", got.Accounts)
	}
	if got.Accounts[0].Detail != "EUR" || got.Cash[0].Name != "Main" {
		t.Errorf("the accounts or the cash are %+v and %+v", got.Accounts, got.Cash)
	}
}

// The place screens are formatted in the user's locale: one field of each proves it.
func TestThePlaceScreensFormatInTheUsersLocale(t *testing.T) {
	t.Parallel()
	in := placeInput("EUR")
	in.Format = format.For("hu-HU")
	account, _ := Account(AccountInput{Place: in, Account: api.Account{ID: main, BrokerageID: erste, Name: "Main", Currency: "EUR"}})
	portfolio, _ := Portfolio(PortfolioInput{Place: in, Portfolio: api.Portfolio{ID: long, Name: "Long", Currency: "EUR"}})
	brokerage, _ := Brokerage(BrokerageInput{Place: in, Brokerage: api.Brokerage{ID: erste, Name: "Erste"}})
	holding, _ := HoldingScreen(HoldingScreenInput{Base: Base{Format: in.Format, Names: placeNames()}, Instrument: placeHolding().Instrument,
		Valued: placeHolding(), Transactions: in.Transactions, Currency: "EUR"})
	got := strings.ReplaceAll(strings.Join([]string{account.Cash[0].Value, account.Holdings[0].Gain.Text,
		account.Transactions[0].Detail, portfolio.Holdings[0].Value, brokerage.Transactions[0].Amount, holding.Figures.Value}, " | "), "\u00a0", "_")
	if want := "919,63_EUR | +7,13_EUR | 2026. nov. 6. · XYZ | 50,00_EUR | −30,37_EUR | 50,00_EUR"; got != want {
		t.Errorf("the screens in hu-HU are %q, want %q", got, want)
	}
}

// The Holding screen shows a holding in both currencies, its lots, its transactions and its price chart.
func TestHoldingScreenShowsTheHoldingInBothCurrencies(t *testing.T) {
	t.Parallel()
	equity := instrument(xyz, "XYZ", "XYZ Corp", "EUR")
	equity.Exchange = ptr("XETR")
	v := placeHolding()
	got, missing := HoldingScreen(HoldingScreenInput{Base: Base{Format: format.For("en-GB"), Names: placeNames()}, Instrument: equity, Valued: v,
		Transactions: []api.Transaction{buyRow(main, "2026-11-06", "12.5", "EUR")}, Currency: "EUR",
		Quotes:     []figures.Quote{{Date: "2026-11-03", Price: dec("10")}, {Date: "2026-11-06", Price: dec("12.5")}},
		PriceDates: []string{"2026-11-03", "2026-11-06"}})
	if missing {
		t.Error("the screen reports a missing rate with none")
	}
	if got.Listing != "XYZ · XETR · EUR" || got.LastTrade {
		t.Errorf("the listing is %q, last trade %v", got.Listing, got.LastTrade)
	}
	if got.Price == nil || *got.Price != "€12.50" || *got.PriceDate != "6 Nov 2026" {
		t.Errorf("the price is %+v on %+v", got.Price, got.PriceDate)
	}
	if got.Figures == nil || got.Figures.Value != "€50.00" || got.Figures.AvgPrice != "€10.7175" || got.Figures.Gain.Text != "+€7.13" {
		t.Errorf("the figures are %+v", got.Figures)
	}
	if len(got.Lots) != 2 || got.Lots[0].Place != "Main · Long" || got.Lots[0].Price != "€10.1235" {
		t.Errorf("the lots are %+v", got.Lots)
	}
	if got.Chart == nil || len(got.Chart.Points) != 2 || got.Chart.Change.Text != "+€2.50" {
		t.Errorf("the chart is %+v", got.Chart)
	}
	if got.Incomplete != nil {
		t.Errorf("the screen is incomplete: %s", *got.Incomplete)
	}
}

// A price's change and points are at the prices' four decimals, not the currency's minor unit.
func TestHoldingScreenChartsAPriceToFourDecimals(t *testing.T) {
	t.Parallel()
	v := priced(instrument(xyz, "XYZ", "XYZ Corp", "EUR"), "1", "60.12345", "2026-11-20", "60.12345", "60.12345")
	v.Holding = &figures.Holding{InstrumentID: xyz}
	got, _ := HoldingScreen(HoldingScreenInput{Base: Base{Format: format.For("en-GB"), Names: placeNames()}, Instrument: v.Instrument, Valued: v,
		Currency: "EUR", Quotes: []figures.Quote{{Date: "2026-11-10", Price: dec("50")}, {Date: "2026-11-20", Price: dec("60.12345")}},
		PriceDates: []string{"2026-11-10", "2026-11-20"}})
	if got.Chart == nil || len(got.Chart.Points) != 2 {
		t.Fatalf("the chart is %+v", got.Chart)
	}
	if got.Chart.Change.Text != "+€10.1235" || got.Chart.Points[1].Value.Text != "€60.1235" ||
		got.Chart.Points[1].Value.Amount.String() != "60.1235" {
		t.Errorf("the chart is change %q, last point %+v", got.Chart.Change.Text, got.Chart.Points[1].Value)
	}
}

// A rate a holding's figures lack is named in the Partial line, and reported so that the handler queues its backfill.
func TestHoldingScreenNamesAMissingRate(t *testing.T) {
	t.Parallel()
	v := priced(instrument(xyz, "XYZ", "XYZ Corp", "USD"), "11", "110", "2026-11-02", "1210", "605")
	v.Holding = &figures.Holding{InstrumentID: xyz}
	v.Reporting = nil
	v.Missing = []fx.Missing{{From: "USD", To: "EUR", Date: "2026-11-20"}}
	got, missing := HoldingScreen(HoldingScreenInput{Base: Base{Format: format.For("en-GB"), Names: placeNames()}, Instrument: v.Instrument, Valued: v,
		Currency: "EUR"})
	if !missing {
		t.Error("the screen does not report the missing rate")
	}
	if got.Incomplete == nil || *got.Incomplete != "Partial: no USD/EUR rate on 20 Nov 2026." {
		t.Errorf("the partial line is %v", got.Incomplete)
	}
}

// A place lists no cash row whose amount rounds to zero: a currency at exactly zero, or under its minor unit.
func TestAPlaceLeavesOutCashThatRoundsToZero(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		cash []ledger.Cash
	}{
		{"a zero balance", []ledger.Cash{
			{AccountID: main, Amount: api.Money{Amount: dec("0"), Currency: "EUR"}},
			{AccountID: main, Amount: api.Money{Amount: dec("919.63"), Currency: "USD"}}}},
		{"under the minor unit", []ledger.Cash{
			{AccountID: main, Amount: api.Money{Amount: dec("0.004"), Currency: "EUR"}},
			{AccountID: main, Amount: api.Money{Amount: dec("919.63"), Currency: "USD"}}}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			in := placeInput("EUR")
			in.Cash = c.cash
			got, _ := Account(AccountInput{Place: in, Account: api.Account{ID: main, BrokerageID: erste, Name: "Main", Currency: "EUR"}})
			if len(got.Cash) != 1 || got.Cash[0].Currency != "USD" {
				t.Errorf("the cash is %+v, want only the dollars", got.Cash)
			}
		})
	}
}

// splitRowLines are split rows as their texts: day, date, ratio, units, reported, status, check, effect and trades.
func splitRowLines(rows []api.SplitRow) string {
	var out []string
	for _, r := range rows {
		text := func(p *string) string {
			if p == nil {
				return "null"
			}
			return *p
		}
		var trades []string
		for _, t := range r.Trades {
			trades = append(trades, t.Date+" "+t.From+" => "+t.To)
		}
		out = append(out, fmt.Sprintf("%s (%s) %d:%d reported %s status %s check %s effect %s trades [%s]",
			r.Day, r.Date, r.NewUnits, r.OldUnits, text(r.Reported), r.Status, text(r.Check), text(r.Effect),
			strings.Join(trades, "; ")))
	}
	return strings.ReplaceAll(strings.Join(out, "\n"), "\u00a0", " ")
}

// holdingWithSplits answers the Holding screen of placeHolding with the instrument's splits and unit rows.
func holdingWithSplits(h splits.History, rows []splits.Row) api.HoldingScreen {
	v := placeHolding()
	got, _ := HoldingScreen(HoldingScreenInput{Base: Base{Format: format.For("en-GB"), Names: placeNames()},
		Instrument: v.Instrument, Valued: v, Currency: "EUR", Splits: h, SplitRows: rows})
	return got
}

// Each check's row shows its exact texts: an asking split reports what the provider sent and has no effect, an adjusted,
// added or conflict split stands as it is, and a counted split with adjusted rows lists them unless the owner kept it.
func TestHoldingScreenListsSplitsWithTheirChecks(t *testing.T) {
	t.Parallel()
	split := func(date string, newUnits, oldUnits int64, status string) splits.Split {
		return splits.Split{ID: uuid.NewV7(), InstrumentID: xyz, Date: date, New: newUnits, Old: oldUnits,
			Source: splits.UserSource, Status: status}
	}
	row := func(date, change, price string) splits.Row {
		return splits.Row{ID: uuid.NewV7(), Account: main, Portfolio: long, Date: date, Change: dec(change),
			Price: ptr(dec(price))}
	}
	asking := split("2024-06-10", 1253, 1000, splits.Asking)
	asking.ReportedNew, asking.ReportedOld = ptr(int64(1253)), ptr(int64(1000))
	asking.Source = "yahoo"
	adjusted := split("2024-06-10", 10, 1, splits.Applied)
	adjustedBuy := row("2024-05-10", "100", "120.89")
	adjustedTrade := splits.Trade{Row: adjustedBuy.ID, New: 10, Old: 1}
	added := split("2024-06-10", 10, 1, splits.Applied)
	addedBuy := row("2024-05-10", "10", "100")
	addedRow := row("2024-06-10", "90", "0")
	reverseAdded := split("2024-06-10", 1, 8, splits.Applied)
	reverseBuy := row("2024-05-10", "80", "100")
	reverseSale := row("2024-06-10", "-70", "0")
	conflict := split("2024-06-10", 1, 8, splits.Applied)
	conflictBuy := row("2024-05-10", "80", "100")
	counting := split("2024-06-10", 10, 1, splits.Applied)
	countingBuy := row("2024-05-10", "100", "120.89")
	countingTrade := splits.Trade{Row: countingBuy.ID, New: 10, Old: 1}
	plain := split("2024-06-10", 10, 1, splits.Applied)
	plainBuy := row("2024-05-10", "15", "10")
	for _, tt := range []struct {
		name string
		h    splits.History
		rows []splits.Row
		want string
	}{
		{
			name: "asking",
			h:    splits.History{Splits: []splits.Split{asking}},
			rows: []splits.Row{row("2024-05-10", "15", "10")},
			want: "2024-06-10 (10 Jun 2024) 1253:1000 reported 1253:1000 status asking check asking effect null trades []",
		},
		{
			name: "adjusted",
			h: splits.History{Splits: []splits.Split{adjusted}, Decision: splits.Decision{
				Standing: map[uuid.UUID]splits.Standing{adjusted.ID: splits.Adjusted},
				Adjusted: []splits.Trade{adjustedTrade}}},
			rows: []splits.Row{adjustedBuy},
			want: "2024-06-10 (10 Jun 2024) 10:1 reported null status applied check adjusted effect null trades " +
				"[10 May 2024 100 at €120.89 => 10 at €1,208.90]",
		},
		{
			name: "added forward, a price-0 buy",
			h: splits.History{Splits: []splits.Split{added}, Decision: splits.Decision{
				Standing: map[uuid.UUID]splits.Standing{added.ID: splits.Added}, Added: []uuid.UUID{addedRow.ID}}},
			rows: []splits.Row{addedBuy, addedRow},
			want: "2024-06-10 (10 Jun 2024) 10:1 reported null status applied check added effect null trades " +
				"[10 Jun 2024 90 at €0.00 => ]",
		},
		{
			name: "added reverse, a price-0 sale",
			h: splits.History{Splits: []splits.Split{reverseAdded}, Decision: splits.Decision{
				Standing: map[uuid.UUID]splits.Standing{reverseAdded.ID: splits.Added}, Added: []uuid.UUID{reverseSale.ID}}},
			rows: []splits.Row{reverseBuy, reverseSale},
			want: "2024-06-10 (10 Jun 2024) 1:8 reported null status applied check added effect null trades " +
				"[10 Jun 2024 70 at €0.00 => ]",
		},
		{
			name: "conflict",
			h: splits.History{Splits: []splits.Split{conflict}, Decision: splits.Decision{
				Standing: map[uuid.UUID]splits.Standing{conflict.ID: splits.Conflict}}},
			rows: []splits.Row{conflictBuy},
			want: "2024-06-10 (10 Jun 2024) 1:8 reported null status applied check conflict effect null trades []",
		},
		{
			name: "counts with adjusted rows not kept",
			h: splits.History{Splits: []splits.Split{counting}, Decision: splits.Decision{
				Standing: map[uuid.UUID]splits.Standing{counting.ID: splits.Counts},
				Adjusted: []splits.Trade{countingTrade}}},
			rows: []splits.Row{countingBuy},
			want: "2024-06-10 (10 Jun 2024) 10:1 reported null status applied check adjusted effect 100 → 1,000 trades " +
				"[10 May 2024 100 at €120.89 => 10 at €1,208.90]",
		},
		{
			name: "counts with adjusted rows kept",
			h: splits.History{Splits: []splits.Split{counting}, Decision: splits.Decision{
				Standing: map[uuid.UUID]splits.Standing{counting.ID: splits.Counts},
				Adjusted: []splits.Trade{countingTrade}}, Kept: map[uuid.UUID]bool{counting.ID: true}},
			rows: []splits.Row{countingBuy},
			want: "2024-06-10 (10 Jun 2024) 10:1 reported null status applied check null effect 100 → 1,000 trades []",
		},
		{
			name: "counts with nothing waiting",
			h: splits.History{Splits: []splits.Split{plain}, Decision: splits.Decision{
				Standing: map[uuid.UUID]splits.Standing{plain.ID: splits.Counts}}},
			rows: []splits.Row{plainBuy},
			want: "2024-06-10 (10 Jun 2024) 10:1 reported null status applied check null effect 15 → 150 trades []",
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			got := holdingWithSplits(tt.h, tt.rows)
			if got.Splits == nil || len(got.Splits) != 1 {
				t.Fatalf("the splits are %+v, want one", got.Splits)
			}
			if got, want := splitRowLines(got.Splits), tt.want; got != want {
				t.Errorf("the split row is\n%s\nwant\n%s", got, want)
			}
			if got.Splits[0].Trades == nil {
				t.Error("the trades are null, want a list")
			}
		})
	}
}

// A split before the first trade or after everything was sold is absent from the Holding screen, and the newest listed
// split comes first; the kept split leaves no fraction waiting.
func TestHoldingScreenLeavesOutSplitsNotHeldAndKeptFractions(t *testing.T) {
	t.Parallel()
	split := func(date string, newUnits, oldUnits int64) splits.Split {
		return splits.Split{ID: uuid.NewV7(), InstrumentID: xyz, Date: date, New: newUnits, Old: oldUnits,
			Source: splits.UserSource, Status: splits.Applied}
	}
	row := func(date, change, price string) splits.Row {
		return splits.Row{ID: uuid.NewV7(), Account: main, Portfolio: long, Date: date, Change: dec(change),
			Price: ptr(dec(price))}
	}
	before := split("2024-05-01", 10, 1)
	after := split("2024-06-10", 10, 1)
	buy := row("2024-05-10", "10", "100")
	sell := row("2024-06-01", "-10", "110")
	h := splits.History{Splits: []splits.Split{before, after}, Decision: splits.Decision{
		Standing: map[uuid.UUID]splits.Standing{before.ID: splits.Counts, after.ID: splits.Counts}}}
	if got := holdingWithSplits(h, []splits.Row{buy}); len(got.Splits) != 1 || got.Splits[0].ID != after.ID {
		t.Errorf("before the first trade the splits are %+v, want only the newer", got.Splits)
	}
	if got := holdingWithSplits(h, []splits.Row{buy, sell}); len(got.Splits) != 0 || got.Splits == nil {
		t.Errorf("after everything was sold the splits are %+v, want none", got.Splits)
	}

	older, newer := split("2024-05-01", 2, 1), split("2024-06-10", 2, 1)
	early := row("2024-04-01", "10", "100")
	h = splits.History{Splits: []splits.Split{older, newer}, Decision: splits.Decision{
		Standing: map[uuid.UUID]splits.Standing{older.ID: splits.Counts, newer.ID: splits.Counts}}}
	got := holdingWithSplits(h, []splits.Row{early})
	if len(got.Splits) != 2 || got.Splits[0].ID != newer.ID || got.Splits[1].ID != older.ID {
		t.Errorf("the splits are %+v, want the newest first", got.Splits)
	}

	reverse := split("2024-06-10", 1, 8)
	buy100 := row("2024-05-10", "100", "10")
	h = splits.History{Splits: []splits.Split{reverse}, Decision: splits.Decision{
		Standing: map[uuid.UUID]splits.Standing{reverse.ID: splits.Counts}}}
	got = holdingWithSplits(h, []splits.Row{buy100})
	if got.Splits[0].Check != nil {
		t.Errorf("the counting split's check is %q, want null", *got.Splits[0].Check)
	}
	if got.Fraction == nil {
		t.Fatal("the reverse split's fraction is null, want 0.5 in Main")
	}
	f := got.Fraction
	if f.SplitID != reverse.ID || f.AccountID != main || f.PortfolioID == nil || *f.PortfolioID != long ||
		f.Account != "Main" || f.Day != "2024-06-10" || f.Date != "10 Jun 2024" || f.Quantity != "0.5" || f.Text != "0.5" {
		t.Errorf("the fraction is %+v, want 0.5 in Main on 2024-06-10", f)
	}

	h.Kept = map[uuid.UUID]bool{reverse.ID: true}
	got = holdingWithSplits(h, []splits.Row{buy100})
	if got.Splits[0].Check != nil || got.Fraction != nil {
		t.Errorf("the kept split has check %v and fraction %+v, want null and null", got.Splits[0].Check, got.Fraction)
	}
}

// A list of holdings marks a row whose instrument has a split waiting for the user, as its Valued carries it.
func TestHoldingListMarksRowsWhoseSplitWaits(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name       string
		checkSplit bool
	}{
		{"waiting", true},
		{"nothing waiting", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			v := placeHolding()
			v.CheckSplit = c.checkSplit
			in := HoldingListInput{Base: Base{Format: format.For("en-GB"), Names: placeNames()}, Currency: "EUR",
				Holdings: []figures.Valued{v}, ClassesOf: func(figures.Valued) []string { return nil }}
			got, _ := HoldingList(in)
			if len(got.Holdings) != 1 || got.Holdings[0].CheckSplit != c.checkSplit {
				t.Errorf("the holding rows are %+v, want checkSplit %v", got.Holdings, c.checkSplit)
			}
			place := placeInput("EUR")
			place.Holdings = []figures.Valued{v}
			account, _ := Account(AccountInput{Place: place,
				Account: api.Account{ID: main, BrokerageID: erste, Name: "Main", Currency: "EUR"}})
			if len(account.Holdings) != 1 || account.Holdings[0].CheckSplit != c.checkSplit {
				t.Errorf("the account's holding row is %+v, want checkSplit %v", account.Holdings, c.checkSplit)
			}
		})
	}
}

// A transaction row says "Paid out" for what was paid out of the account, and a buy never says "Paid from outside".
func TestTransactionRowsSayPaidOutButNotPaidFromOutside(t *testing.T) {
	t.Parallel()
	s := &screen{f: format.For("en-GB"), n: placeNames()}
	for _, c := range []struct{ typ, want string }{
		{ledger.Buy, "6 Nov 2026 · XYZ"},
		{ledger.Sell, "6 Nov 2026 · XYZ · Paid out"},
	} {
		tx := api.Transaction{ID: uuid.NewV7(), AccountID: main, Type: c.typ, Date: "2026-11-06", InstrumentID: &xyz,
			Amount: api.Money{Amount: dec("30.37"), Currency: "EUR"}, Settlement: ledger.SettlementExternal}
		if got := s.transaction(tx).Detail; got != c.want {
			t.Errorf("a %s's detail is %q, want %q", c.typ, got, c.want)
		}
	}
	exchange := api.Transaction{ID: uuid.NewV7(), AccountID: main, Type: ledger.TransferIn, Date: "2026-11-06",
		Amount: api.Money{Amount: dec("250"), Currency: "EUR"}}
	exchange.PortfolioID = &long
	exchange.Counterpart = &api.Counterpart{ID: uuid.NewV7(), AccountID: main, PortfolioID: &long,
		Amount: api.Money{Amount: dec("250"), Currency: "EUR"}}
	if got, want := s.transaction(exchange).Detail, "6 Nov 2026"; got != want {
		t.Errorf("an exchange in one place has detail %q, want %q", got, want)
	}
}

// An exchange row in one place has its two amounts in its detail, out first whichever row it is, and as its exchange;
// a plain transfer has no exchange.
func TestTransactionRowsShowAnExchange(t *testing.T) {
	t.Parallel()
	f := format.For("en-GB")
	s := &screen{f: f, n: placeNames()}
	paid := api.Money{Amount: dec("40000"), Currency: "HUF"}
	got := api.Money{Amount: dec("100.12"), Currency: "EUR"}
	wantExchange := f.Money(paid.Amount, paid.Currency) + " → " + f.Money(got.Amount, got.Currency)
	wantDetail := f.Date("2026-11-06") + " · " + wantExchange
	out := api.Transaction{ID: uuid.NewV7(), AccountID: main, PortfolioID: &long, Type: ledger.TransferOut, Date: "2026-11-06",
		Amount: paid, Counterpart: &api.Counterpart{ID: uuid.NewV7(), AccountID: main, PortfolioID: &long, Amount: got}}
	in := api.Transaction{ID: uuid.NewV7(), AccountID: main, PortfolioID: &long, Type: ledger.TransferIn, Date: "2026-11-06",
		Amount: got, Counterpart: &api.Counterpart{ID: uuid.NewV7(), AccountID: main, PortfolioID: &long, Amount: paid}}
	for _, tx := range []api.Transaction{out, in} {
		row := s.transaction(tx)
		if row.Detail != wantDetail {
			t.Errorf("the %s row's detail is %q, want %q", tx.Type, row.Detail, wantDetail)
		}
		if row.Exchange == nil || *row.Exchange != wantExchange {
			t.Errorf("the %s row's exchange is %v, want %q", tx.Type, row.Exchange, wantExchange)
		}
	}
	plainPaid := api.Money{Amount: dec("100"), Currency: "EUR"}
	plainGot := api.Money{Amount: dec("100"), Currency: "EUR"}
	plain := api.Transaction{ID: uuid.NewV7(), AccountID: main, Type: ledger.TransferOut, Date: "2026-11-06",
		Amount: plainPaid, Counterpart: &api.Counterpart{ID: uuid.NewV7(), AccountID: franken, Amount: plainGot}}
	if row := s.transaction(plain); row.Exchange != nil {
		t.Errorf("a plain transfer has exchange %q, want null", *row.Exchange)
	}
}
