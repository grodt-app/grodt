package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/places"
)

// getAs calls handler as the user u for a GET of path, whose last segment is the path's {id}, and decodes its answer
// into a T. An error the handler returns is written as the API answers it, so that a refusal is decoded as well.
func getAs[T any](t *testing.T, handler func(http.ResponseWriter, *http.Request) error, u user, path string) (T, *apiError) {
	t.Helper()
	var out T
	r := httptest.NewRequest(http.MethodGet, path, nil)
	parts := strings.Split(strings.Trim(r.URL.Path, "/"), "/")
	segment := parts[len(parts)-1]
	r.SetPathValue("id", segment)
	r.SetPathValue("instrumentId", segment)
	r = asUser(r, u)
	rec := httptest.NewRecorder()
	err := handler(rec, r)
	var e *apiError
	if err != nil {
		if !errors.As(err, &e) {
			t.Fatalf("GET %s = %v, want an API error", path, err)
		}
		return out, e
	}
	if rec.Code != http.StatusOK {
		t.Fatalf("GET %s = %d %s, want 200", path, rec.Code, rec.Body)
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("GET %s: %v in %s", path, err, rec.Body)
	}
	return out, nil
}

// TestTransactionsScreenIsWiredToTheLedger checks that the Transactions screen's handler reads the page the query
// asks for and answers the screen's months: its grouping, paging, filters, period and the user's locale.
func TestTransactionsScreenIsWiredToTheLedger(t *testing.T) {
	t.Parallel()
	s, _ := placeServer(t)
	aDepositIn(t, s, dbtest.AdamMain.String(), "", "2026-01-05", "1234.5", "EUR")
	if _, err := s.ledger.Create(context.Background(), dbtest.Adam, january31, "", api.TransactionCreate{
		Type: ledger.Buy, AccountID: dbtest.AdamMain.String(), Date: "2026-01-06",
		InstrumentID: new(dbtest.VWCE.String()), Quantity: new(decimal.RequireFromString("2")),
		Price: new(decimal.RequireFromString("100.5")), Settlement: new(ledger.SettlementExternal),
		Amount: &api.Money{Amount: decimal.RequireFromString("201"), Currency: "EUR"}}); err != nil {
		t.Fatal(err)
	}

	query := "/api/v1/screens/transactions?accountId=" + dbtest.AdamMain.String()
	out, e := getAs[api.TransactionsScreen](t, s.getTransactionsScreen, adamIn("EUR"), query)
	if e != nil {
		t.Fatalf("the Transactions screen = %+v, want 200", e)
	}
	if len(out.Months) != 1 || out.Months[0].Title != "January 2026" || len(out.Months[0].Rows) != 2 {
		t.Fatalf("the screen = %+v, want one month of two rows", out.Months)
	}
	if row := out.Months[0].Rows[0]; row.Type != ledger.Buy || row.Detail != "6 Jan 2026 · VWCE" || row.Amount != "−€201.00" {
		t.Errorf("the buy row = %+v", row)
	}
	if row := out.Months[0].Rows[1]; row.Type != ledger.Deposit || row.Detail != "5 Jan 2026" || row.Amount != "+€1,234.50" {
		t.Errorf("the deposit row = %+v", row)
	}
	// The next page starts after the first row, and the cursor it answers with ends the list.
	first, e := getAs[api.TransactionsScreen](t, s.getTransactionsScreen, adamIn("EUR"), query+"&limit=1")
	if e != nil || first.NextCursor == nil {
		t.Fatalf("the first page = %+v, %v; want a next cursor", first, e)
	}
	last, e := getAs[api.TransactionsScreen](t, s.getTransactionsScreen, adamIn("EUR"), query+"&limit=1&cursor="+*first.NextCursor)
	if e != nil || last.NextCursor != nil || len(last.Months) != 1 || len(last.Months[0].Rows) != 1 {
		t.Errorf("the last page = %+v, %v; want one row and no cursor", last, e)
	}
	// The filters and the period are the ledger's, and the month is the user's.
	filtered, e := getAs[api.TransactionsScreen](t, s.getTransactionsScreen, adamIn("EUR"), query+"&type=deposit")
	if e != nil || len(filtered.Months) != 1 || len(filtered.Months[0].Rows) != 1 || filtered.Months[0].Rows[0].Type != ledger.Deposit {
		t.Errorf("the deposits only = %+v, %v", filtered, e)
	}
	if year, e := getAs[api.TransactionsScreen](t, s.getTransactionsScreen, adamIn("EUR"), query+"&period=year"); e != nil || len(year.Months) != 1 {
		t.Errorf("the year = %+v, %v; want the same month", year, e)
	}
	hu := adamIn("EUR")
	hu.Locale = "hu-HU"
	if inHU, e := getAs[api.TransactionsScreen](t, s.getTransactionsScreen, hu, query); e != nil || inHU.Months[0].Title != "2026. január" {
		t.Errorf("in hu-HU the month = %+v, %v; want 2026. január", inHU.Months, e)
	}
	if _, e := getAs[api.TransactionsScreen](t, s.getTransactionsScreen, adamIn("EUR"), query+"&period=week"); e == nil ||
		e.status != http.StatusBadRequest || e.detail.Code != "bad_request" || e.detail.Fields["period"] == "" {
		t.Errorf("a period the screen does not know = %+v, want 400 bad_request on period", e)
	}

	// A transfer into another account is the receiving account's rows too, named from the other side.
	savings, err := places.CreateAccount(context.Background(), s.db, dbtest.Adam,
		api.AccountCreate{Name: "Savings", BrokerageID: dbtest.AdamErste.String(), Currency: "EUR"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.ledger.Transfer(context.Background(), dbtest.Adam, january31, "", api.TransferCreate{
		From: api.Place{AccountID: dbtest.AdamMain.String()}, To: api.Place{AccountID: savings.ID.String()}, Date: "2026-01-07",
		Amount: &api.Money{Amount: decimal.RequireFromString("100"), Currency: "EUR"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ledger.Create(context.Background(), dbtest.Adam, january31, "", api.TransactionCreate{
		Type: ledger.Buy, AccountID: dbtest.AdamMain.String(), PortfolioID: new(dbtest.AdamGrowth.String()), Date: "2026-01-06",
		InstrumentID: new(dbtest.VWCE.String()), Quantity: new(decimal.RequireFromString("1")),
		Price: new(decimal.RequireFromString("100")), Settlement: new(ledger.SettlementExternal),
		Amount: &api.Money{Amount: decimal.RequireFromString("100"), Currency: "EUR"}}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ledger.Transfer(context.Background(), dbtest.Adam, january31, "", api.TransferCreate{
		From: api.Place{AccountID: dbtest.AdamMain.String(), PortfolioID: new(dbtest.AdamGrowth.String())},
		To:   api.Place{AccountID: savings.ID.String()}, Date: "2026-01-08",
		InstrumentID: new(dbtest.VWCE.String()), Quantity: new(decimal.RequireFromString("1")),
		Price: new(decimal.RequireFromString("100"))}); err != nil {
		t.Fatal(err)
	}
	in, e := getAs[api.TransactionsScreen](t, s.getTransactionsScreen, adamIn("EUR"),
		"/api/v1/screens/transactions?accountId="+savings.ID.String())
	if e != nil || len(in.Months) != 1 || len(in.Months[0].Rows) != 2 {
		t.Fatalf("the receiving account's screen = %+v, %v, want its two incoming rows", in, e)
	}
	if row := in.Months[0].Rows[0]; row.Type != ledger.TransferIn || row.Detail != "8 Jan 2026 · from Main · Erste" || row.Amount != "+1 VWCE" {
		t.Errorf("the incoming units row = %+v", row)
	}
	if row := in.Months[0].Rows[1]; row.Type != ledger.TransferIn || row.Detail != "7 Jan 2026 · from Main · Erste" || row.Amount != "+€100.00" {
		t.Errorf("the incoming cash row = %+v", row)
	}
}

// TestTransactionScreenIsWiredToTheLedger checks that the Transaction screen's handler reads the path's transaction,
// answers the screen's figures and edit form, and answers not_found for an id that names none.
func TestTransactionScreenIsWiredToTheLedger(t *testing.T) {
	t.Parallel()
	s, _ := placeServer(t)
	buy, err := s.ledger.Create(context.Background(), dbtest.Adam, january31, "", api.TransactionCreate{
		Type: ledger.Buy, AccountID: dbtest.AdamMain.String(), Date: "2026-01-06",
		InstrumentID: new(dbtest.VWCE.String()), Quantity: new(decimal.RequireFromString("2")),
		Price: new(decimal.RequireFromString("123.456789")), Fees: new(decimal.RequireFromString("1.5")),
		Settlement: new(ledger.SettlementExternal),
		Amount:     &api.Money{Amount: decimal.RequireFromString("248.41"), Currency: "EUR"}})
	if err != nil {
		t.Fatal(err)
	}
	out, e := getAs[api.TransactionScreen](t, s.getTransactionScreen, adamIn("EUR"), "/api/v1/screens/transaction/"+buy.ID.String())
	if e != nil {
		t.Fatalf("the Transaction screen = %+v, want 200", e)
	}
	if out.Amount != "−€248.41" || out.Account.Name != "Main · Erste" || out.Instrument == nil || out.Instrument.Name != "VWCE · Vanguard FTSE All-World" {
		t.Errorf("the screen = %+v", out)
	}
	if out.Form.Transaction.Price == nil || out.Form.Transaction.Price.String() != "123.456789" || out.Form.Instrument == nil {
		t.Errorf("the form starts from %+v and %+v", out.Form.Transaction, out.Form.Instrument)
	}
	if _, e := getAs[api.TransactionScreen](t, s.getTransactionScreen, adamIn("EUR"), "/api/v1/screens/transaction/"+dbtest.AdamDollars.String()); e == nil ||
		e.status != http.StatusNotFound {
		t.Errorf("a transaction id that names none = %+v, want 404", e)
	}

	// A cash transfer's screen names its other side, and carries the other row's id.
	savings, err := places.CreateAccount(context.Background(), s.db, dbtest.Adam,
		api.AccountCreate{Name: "Savings", BrokerageID: dbtest.AdamErste.String(), Currency: "EUR"})
	if err != nil {
		t.Fatal(err)
	}
	aDepositIn(t, s, dbtest.AdamMain.String(), "", "2026-01-05", "200", "EUR")
	cash, err := s.ledger.Transfer(context.Background(), dbtest.Adam, january31, "", api.TransferCreate{
		From: api.Place{AccountID: dbtest.AdamMain.String()}, To: api.Place{AccountID: savings.ID.String()}, Date: "2026-01-07",
		Amount: &api.Money{Amount: decimal.RequireFromString("100"), Currency: "EUR"}})
	if err != nil {
		t.Fatal(err)
	}
	transfer, e := getAs[api.TransactionScreen](t, s.getTransactionScreen, adamIn("EUR"),
		"/api/v1/screens/transaction/"+cash.Out.ID.String())
	if e != nil {
		t.Fatalf("the cash transfer's screen = %+v, want 200", e)
	}
	if transfer.Amount != "−€100.00" || transfer.Counterpart == nil || transfer.Counterpart.ID != cash.In.ID ||
		transfer.Counterpart.Name != "Savings · Erste · No portfolio" {
		t.Errorf("the cash transfer's screen = %+v, want its counterpart and −€100.00", transfer)
	}

	// A transfer of units' screen shows its quantity as its amount, and the place they came from.
	if _, err := s.ledger.Create(context.Background(), dbtest.Adam, january31, "", api.TransactionCreate{
		Type: ledger.Buy, AccountID: dbtest.AdamMain.String(), PortfolioID: new(dbtest.AdamGrowth.String()), Date: "2026-01-06",
		InstrumentID: new(dbtest.VWCE.String()), Quantity: new(decimal.RequireFromString("1")),
		Price: new(decimal.RequireFromString("100")), Settlement: new(ledger.SettlementExternal),
		Amount: &api.Money{Amount: decimal.RequireFromString("100"), Currency: "EUR"}}); err != nil {
		t.Fatal(err)
	}
	units, err := s.ledger.Transfer(context.Background(), dbtest.Adam, january31, "", api.TransferCreate{
		From: api.Place{AccountID: dbtest.AdamMain.String(), PortfolioID: new(dbtest.AdamGrowth.String())},
		To:   api.Place{AccountID: dbtest.AdamMain.String()}, Date: "2026-01-08",
		InstrumentID: new(dbtest.VWCE.String()), Quantity: new(decimal.RequireFromString("1")),
		Price: new(decimal.RequireFromString("100"))})
	if err != nil {
		t.Fatal(err)
	}
	unitsScreen, e := getAs[api.TransactionScreen](t, s.getTransactionScreen, adamIn("EUR"),
		"/api/v1/screens/transaction/"+units.In.ID.String())
	if e != nil {
		t.Fatalf("the units transfer's screen = %+v, want 200", e)
	}
	if !unitsScreen.Units || unitsScreen.Amount != "+1 VWCE" || unitsScreen.Counterpart == nil ||
		unitsScreen.Counterpart.ID != units.Out.ID || unitsScreen.Counterpart.Name != "Main · Erste · Growth" {
		t.Errorf("the units transfer's screen = %+v, want +1 VWCE from Main · Erste · Growth", unitsScreen)
	}
}

// TestJobsScreenIsWiredToTheJobs checks that Data and jobs reads the stored data and the scheduler's jobs.
func TestJobsScreenIsWiredToTheJobs(t *testing.T) {
	t.Parallel()
	s, _ := placeServer(t)
	out, e := getAs[api.JobsScreen](t, s.getJobsScreen, adamIn("EUR"), "/api/v1/screens/jobs")
	if e != nil {
		t.Fatalf("the Data and jobs screen = %+v, want 200", e)
	}
	var data []string
	for _, l := range out.Data {
		data = append(data, l.Text)
	}
	if !strings.Contains(strings.Join(data, "\n"), "Exchange rates up to 31 Jan 2026") {
		t.Errorf("the data is %q, want the fixtures' rates", data)
	}
	seen := map[string]string{}
	for _, j := range out.Jobs {
		seen[j.ID] = j.Scope
	}
	if seen["fx"] != "system" || seen["housekeeping"] != "system" {
		t.Errorf("the jobs are %v, want the fx and housekeeping system jobs", seen)
	}
}

// TestHoldingsAreWiredToTheLedger checks that the holdings routes value the scope's holdings and list a holding's
// lots from the book's replay: the query's scope, currency and instrument, the fields they parse, a scope that holds
// none, the user's own name, and a holding with no quote that is valued at its latest trade, stale.
func TestHoldingsAreWiredToTheLedger(t *testing.T) {
	t.Parallel()
	s, d := placeServer(t)
	dbtest.Exec(t, d, "INSERT INTO instrument_prices (instrument_id, rev, checked_at) VALUES ($1, 1, $2)", dbtest.AAPL,
		db.Time{Time: fixedNow})
	if _, err := s.ledger.Create(context.Background(), dbtest.Adam, january31, "", api.TransactionCreate{
		Type: ledger.Buy, AccountID: dbtest.AdamDollars.String(), Date: "2026-01-02",
		InstrumentID: new(dbtest.AAPL.String()), Quantity: new(decimal.RequireFromString("2")),
		Price: new(decimal.RequireFromString("40")), Settlement: new(ledger.SettlementExternal),
		Amount: &api.Money{Amount: decimal.RequireFromString("80"), Currency: "USD"}}); err != nil {
		t.Fatal(err)
	}
	query := "/api/v1/holdings?accountId=" + dbtest.AdamDollars.String()
	out, e := getAs[api.Holdings](t, s.getHoldings, adamIn("EUR"), query)
	if e != nil {
		t.Fatalf("the holdings = %+v, want 200", e)
	}
	if out.Currency != "USD" || len(out.Items) != 1 {
		t.Fatalf("the holdings are %+v in %s, want one in USD", out.Items, out.Currency)
	}
	h := out.Items[0]
	if h.Instrument.Name != "Apple" || !h.Quantity.Equal(decimal.RequireFromString("2")) || h.Price == nil ||
		h.Price.Amount.String() != "200" || h.PriceDate == nil || *h.PriceDate != "2026-01-30" || h.Reporting == nil {
		t.Errorf("the holding = %+v, want Apple at the fixture's last quote", h)
	}
	detail, e := getAs[api.HoldingDetail](t, s.getHolding, adamIn("EUR"),
		"/api/v1/holdings/"+dbtest.AAPL.String()+"?accountId="+dbtest.AdamDollars.String())
	if e != nil {
		t.Fatalf("the holding = %+v, want 200", e)
	}
	if len(detail.Lots) != 1 || detail.Lots[0].Opened != "2026-01-02" || detail.Lots[0].Quantity.String() != "2" ||
		detail.Lots[0].Cost.String() != "USD 80.00" {
		t.Errorf("the lots = %+v, want the buy alone", detail.Lots)
	}

	// The query's currency override, next to a brokerage filter, values the two accounts' holdings in it.
	byBrokerage, e := getAs[api.Holdings](t, s.getHoldings, adamIn("EUR"),
		"/api/v1/holdings?currency=CHF&brokerageId="+dbtest.AdamErste.String())
	if e != nil || byBrokerage.Currency != "CHF" || len(byBrokerage.Items) != 1 {
		t.Fatalf("the holdings of Erste in CHF = %+v, %v, want Apple alone in CHF", byBrokerage, e)
	}
	if len(byBrokerage.Incomplete) != 1 || byBrokerage.Incomplete[0] != (api.MissingRate{From: "USD", To: "CHF", Date: "2026-01-31"}) {
		t.Errorf("the holdings in CHF are incomplete for %+v, want USD/CHF on 2026-01-31", byBrokerage.Incomplete)
	}
	// The instrument filter narrows the same read.
	if byInstrument, e := getAs[api.Holdings](t, s.getHoldings, adamIn("EUR"),
		"/api/v1/holdings?instrumentId="+dbtest.AAPL.String()); e != nil || len(byInstrument.Items) != 1 {
		t.Errorf("the holdings of AAPL = %+v, %v, want it alone", byInstrument, e)
	}
	// The fields the handler parses itself are bad_request when it cannot read them.
	for _, c := range []struct{ query, field string }{
		{"?currency=XXX", "currency"},
		{"?instrumentId=1", "instrumentId"},
	} {
		if _, e := getAs[api.Holdings](t, s.getHoldings, adamIn("EUR"), "/api/v1/holdings"+c.query); e == nil ||
			e.status != http.StatusBadRequest || e.detail.Code != "bad_request" || e.detail.Fields[c.field] == "" {
			t.Errorf("the holdings %s = %+v, want 400 bad_request on %s", c.query, e, c.field)
		}
	}
	// A scope that holds none has no holding to show.
	if _, e := getAs[api.HoldingDetail](t, s.getHolding, adamIn("EUR"),
		"/api/v1/holdings/"+dbtest.AAPL.String()+"?accountId="+dbtest.AdamMain.String()); e == nil || e.status != http.StatusNotFound {
		t.Errorf("the holding in an account that holds none = %+v, want 404", e)
	}
	// The user's own name for the instrument, as the holdings show it.
	rec := callAs(t, s, adamIn("EUR"), s.patchInstrument, http.MethodPatch,
		"/api/v1/instruments/"+dbtest.AAPL.String(), dbtest.AAPL.String(), map[string]any{"name": "Newton"})
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH the instrument = %d %s, want 200", rec.Code, rec.Body)
	}
	if renamed, e := getAs[api.Holdings](t, s.getHoldings, adamIn("EUR"),
		"/api/v1/holdings?instrumentId="+dbtest.AAPL.String()); e != nil || len(renamed.Items) != 1 || renamed.Items[0].Instrument.Name != "Newton" {
		t.Errorf("the holdings after the rename = %+v, %v; want Newton", renamed, e)
	}

	// Without a quote a holding is valued at its latest trade, and one that is older than five days is stale.
	dbtest.Exec(t, d, "DELETE FROM quotes WHERE instrument_id = $1", dbtest.AAPL)
	dbtest.Exec(t, d, "UPDATE instrument_prices SET rev = rev + 1 WHERE instrument_id = $1", dbtest.AAPL)
	traded, e := getAs[api.Holdings](t, s.getHoldings, adamIn("EUR"), query)
	if e != nil || len(traded.Items) != 1 {
		t.Fatalf("the holdings without a quote = %+v, %v", traded, e)
	}
	if h := traded.Items[0]; h.Price == nil || h.PriceSource == nil || *h.PriceSource != "trade" || h.PriceDate == nil ||
		*h.PriceDate != "2026-01-02" || !h.Stale {
		t.Errorf("the holding without a quote = %+v, want it at the trade of 2026-01-02, stale", h)
	}
}

// TestWealthHeroCountsEveryPortfolio checks that Wealth's hero counts a not-long-term portfolio as well as a long-term one.
func TestWealthHeroCountsEveryPortfolio(t *testing.T) {
	t.Parallel()
	s, d := placeServer(t)
	if _, err := places.UpdatePortfolio(context.Background(), d, dbtest.Adam, dbtest.AdamIncome,
		api.PortfolioUpdate{LongTerm: new(false)}, fixedNow); err != nil {
		t.Fatal(err)
	}
	aDepositIn(t, s, dbtest.AdamMain.String(), dbtest.AdamGrowth.String(), "2026-01-05", "100", "EUR")
	aDepositIn(t, s, dbtest.AdamMain.String(), dbtest.AdamIncome.String(), "2026-01-05", "50", "EUR")
	out, e := getAs[api.WealthScreen](t, s.getWealthScreen, adamIn("EUR"), "/api/v1/screens/wealth")
	if e != nil {
		t.Fatalf("the Wealth screen = %+v, want 200", e)
	}
	if out.Hero.Value != "€150.00" {
		t.Errorf("the hero value = %q, want €150.00", out.Hero.Value)
	}
}

// TestHomeCountsOnlyLongTermMoney checks that Home's total counts a long-term portfolio's money and not a
// not-long-term portfolio's.
func TestHomeCountsOnlyLongTermMoney(t *testing.T) {
	t.Parallel()
	s, d := placeServer(t)
	if _, err := places.UpdatePortfolio(context.Background(), d, dbtest.Adam, dbtest.AdamIncome,
		api.PortfolioUpdate{LongTerm: new(false)}, fixedNow); err != nil {
		t.Fatal(err)
	}
	aDepositIn(t, s, dbtest.AdamMain.String(), dbtest.AdamGrowth.String(), "2026-01-05", "100", "EUR")
	aDepositIn(t, s, dbtest.AdamMain.String(), dbtest.AdamIncome.String(), "2026-01-05", "50", "EUR")
	out, e := getAs[api.HomeScreen](t, s.getHomeScreen, adamIn("EUR"), "/api/v1/screens/home")
	if e != nil {
		t.Fatalf("the Home screen = %+v, want 200", e)
	}
	if out.Total.Value != "€100.00" {
		t.Errorf("the total = %q, want €100.00", out.Total.Value)
	}
}

// TestHomeCountsMoneyInNoPortfolio checks that a buy without a portfolio counts in Home's total.
func TestHomeCountsMoneyInNoPortfolio(t *testing.T) {
	t.Parallel()
	s, _ := placeServer(t)
	if _, err := s.ledger.Create(context.Background(), dbtest.Adam, january31, "", api.TransactionCreate{
		Type: ledger.Buy, AccountID: dbtest.AdamMain.String(), Date: "2026-01-05",
		InstrumentID: new(dbtest.VWCE.String()), Quantity: new(decimal.RequireFromString("1")),
		Price: new(decimal.RequireFromString("100")), Settlement: new(ledger.SettlementExternal),
		Amount: &api.Money{Amount: decimal.RequireFromString("100"), Currency: "EUR"}}); err != nil {
		t.Fatal(err)
	}
	out, e := getAs[api.HomeScreen](t, s.getHomeScreen, adamIn("EUR"), "/api/v1/screens/home")
	if e != nil {
		t.Fatalf("the Home screen = %+v, want 200", e)
	}
	if out.Total.Value != "€100.00" {
		t.Errorf("the total = %q, want €100.00", out.Total.Value)
	}
}

// TestHomeMarksALineDoneByABuyThisMonth checks that a plan line's month entry is done by a buy in it this month.
func TestHomeMarksALineDoneByABuyThisMonth(t *testing.T) {
	t.Parallel()
	s, d := placeServer(t)
	if _, err := places.CreatePlanLine(context.Background(), d, dbtest.Adam, api.PlanLineCreate{
		PortfolioID: new(dbtest.AdamGrowth.String()),
		Amount:      &api.Money{Amount: decimal.RequireFromString("100"), Currency: "EUR"},
		Period:      new("twiceAMonth"),
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := s.ledger.Create(context.Background(), dbtest.Adam, january31, "", api.TransactionCreate{
		Type: ledger.Buy, AccountID: dbtest.AdamMain.String(), PortfolioID: new(dbtest.AdamGrowth.String()),
		Date: "2026-01-31", InstrumentID: new(dbtest.VWCE.String()),
		Quantity: new(decimal.RequireFromString("1")), Price: new(decimal.RequireFromString("100")),
		Settlement: new(ledger.SettlementExternal),
		Amount:     &api.Money{Amount: decimal.RequireFromString("100"), Currency: "EUR"}}); err != nil {
		t.Fatal(err)
	}
	out, e := getAs[api.HomeScreen](t, s.getHomeScreen, adamIn("EUR"), "/api/v1/screens/home")
	if e != nil {
		t.Fatalf("the Home screen = %+v, want 200", e)
	}
	if len(out.Month.Lines) != 1 || !out.Month.Lines[0].Done || out.Month.Lines[0].SoFar != 1 {
		t.Errorf("the month's lines are %+v, want one line done with 1 so far", out.Month.Lines)
	}
}

// TestWealthScreenIsWiredToTheUser checks Wealth's refusals before it reads anything: it needs a time zone, which says
// which day is today, and a home currency.
func TestWealthScreenIsWiredToTheUser(t *testing.T) {
	t.Parallel()
	s, _ := placeServer(t)
	for _, c := range []struct {
		name  string
		u     user
		field string
	}{
		{"no time zone", user{ID: dbtest.Adam, Username: "Adam", HomeCurrency: new("EUR"), Locale: "en-GB"}, ""},
		{"no home currency", user{ID: dbtest.Adam, Username: "Adam", TimeZone: new("Europe/Budapest"), Locale: "en-GB"}, "currency"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			_, e := getAs[api.WealthScreen](t, s.getWealthScreen, c.u, "/api/v1/screens/wealth")
			if e == nil || e.status != http.StatusUnprocessableEntity || e.detail.Code != "validation_failed" {
				t.Fatalf("Wealth = %+v, want 422 validation_failed", e)
			}
			if c.field != "" && e.detail.Fields[c.field] == "" {
				t.Errorf("Wealth's fields = %v, want a message on %s", e.detail.Fields, c.field)
			}
		})
	}
}
