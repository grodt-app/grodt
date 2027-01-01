package server

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/ledger"
)

// TestHoldingListScreenIsWiredToTheBook checks that the Holdings screen lists every holding of the query's scope,
// values it in the scope's currency, names the scope, and answers the scope filters as the routes that take one do.
func TestHoldingListScreenIsWiredToTheBook(t *testing.T) {
	t.Parallel()
	s, _ := placeServer(t)
	buy := func(account string, id uuid.UUID, quantity, price, currency string) {
		q, p := decimal.RequireFromString(quantity), decimal.RequireFromString(price)
		if _, err := s.ledger.Create(context.Background(), dbtest.Adam, january31, "", api.TransactionCreate{
			Type: ledger.Buy, AccountID: account, Date: "2026-01-02",
			InstrumentID: new(id.String()), Quantity: &q, Price: &p,
			Settlement: new(ledger.SettlementExternal),
			Amount:     &api.Money{Amount: q.Mul(p), Currency: currency}}); err != nil {
			t.Fatal(err)
		}
	}
	buy(dbtest.AdamMain.String(), dbtest.VWCE, "2", "100", "EUR")
	buy(dbtest.AdamDollars.String(), dbtest.AAPL, "3", "200", "USD")

	// Without a filter: every holding of the user, and no scope's name.
	all, e := getAs[api.HoldingListScreen](t, s.getHoldingListScreen, adamIn("EUR"), "/api/v1/screens/holdings")
	if e != nil {
		t.Fatalf("the Holdings screen = %+v, want 200", e)
	}
	ids := map[uuid.UUID]bool{}
	for _, h := range all.Holdings {
		ids[h.ID] = true
	}
	if len(all.Holdings) != 2 || !ids[dbtest.VWCE] || !ids[dbtest.AAPL] || all.ScopeName != nil {
		t.Errorf("the holdings are %+v, scope name %v; want both instruments and no scope name", all.Holdings, all.ScopeName)
	}

	// One account's holdings, in its own currency and under its name, whatever the user's home currency.
	main, e := getAs[api.HoldingListScreen](t, s.getHoldingListScreen, adamIn("USD"),
		"/api/v1/screens/holdings?accountId="+dbtest.AdamMain.String())
	if e != nil {
		t.Fatalf("Main's holdings = %+v, want 200", e)
	}
	if len(main.Holdings) != 1 || main.Holdings[0].ID != dbtest.VWCE || main.Holdings[0].Value != "€200.00" ||
		main.ScopeName == nil || *main.ScopeName != "Main" {
		t.Errorf("Main's holdings are %+v, scope name %v; want VWCE alone at €200.00", main.Holdings, main.ScopeName)
	}
	// Its order by value and its asset classes hold the equity it buys, and only it.
	if len(main.AssetClasses) != 1 || main.AssetClasses[0].Class != "stocks" || len(main.AssetClasses[0].IDs) != 1 ||
		main.AssetClasses[0].IDs[0] != dbtest.VWCE || len(main.ByValue) != 1 || main.ByValue[0] != dbtest.VWCE {
		t.Errorf("Main's asset classes are %+v, by value %v; want stocks holding VWCE alone", main.AssetClasses, main.ByValue)
	}

	// A scope filter that is not an id is bad_request, naming the field.
	if _, e := getAs[api.HoldingListScreen](t, s.getHoldingListScreen, adamIn("EUR"),
		"/api/v1/screens/holdings?portfolioId=x"); e == nil || e.status != http.StatusBadRequest ||
		e.detail.Code != "bad_request" || e.detail.Fields["portfolioId"] == "" ||
		!strings.Contains(e.detail.Message, "is not an id.") {
		t.Errorf("a portfolio id that is not one = %+v, want 400 bad_request on portfolioId", e)
	}

	// Another user's account is not found, naming the field.
	if _, e := getAs[api.HoldingListScreen](t, s.getHoldingListScreen, adamIn("EUR"),
		"/api/v1/screens/holdings?accountId="+dbtest.EveEveryday.String()); e == nil || e.status != http.StatusNotFound ||
		e.detail.Code != "not_found" || e.detail.Fields["accountId"] == "" {
		t.Errorf("another user's account = %+v, want 404 not_found on accountId", e)
	}
}
