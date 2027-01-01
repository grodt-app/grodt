package apitest

import (
	"encoding/json"
	"net/http"
	"reflect"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
)

// Cash reads path's cash as "accountId currency amount" lines, in order.
func Cash(t testing.TB, c *Client, path string) []string {
	t.Helper()
	var list struct {
		Items      []cashItem `json:"items"`
		NextCursor *string    `json:"nextCursor"`
	}
	if status := c.Do("GET", path, nil, &list); status != http.StatusOK || list.Items == nil || list.NextCursor != nil {
		t.Fatalf("GET %s = %d %+v, want 200 with items and no cursor", path, status, list)
	}
	lines := []string{}
	for _, item := range list.Items {
		lines = append(lines, item.AccountID+" "+item.Amount.Currency+" "+item.Amount.Amount)
	}
	return lines
}

// Get reads transaction x afresh.
func Get(t testing.TB, c *Client, x Txn) Txn {
	t.Helper()
	var got Txn
	if status := c.Do("GET", "/api/v1/transactions/"+x.ID, nil, &got); status != http.StatusOK {
		t.Fatalf("GET /transactions/%s = %d", x.ID, status)
	}
	return got
}

// RichLedger is a ledger worth deleting from: accounts A and B; portfolio P, the one deleted, Q, its target, and R;
// cash in EUR and USD; buys and sells of X; and transfers of cash and of units between the accounts and between the
// portfolios, among them pairs between P and Q, and between P and no portfolio, inside A.
type RichLedger struct {
	Bank    api.Brokerage
	A, B    api.Account
	P, Q, R api.Portfolio
	X       string
	// The transfers with a row in P (or, for bToP, into it), by what they move: rows a delete of P or of A leaves alone.
	PToB, PToQ, PToQUSD, PToQUnits, PToBUnits, NoneToP, BToP Pair
}

// NewRichLedger builds a RichLedger as the user of c; suffix keeps the names of several apart.
func NewRichLedger(t testing.TB, c *Client, suffix string) RichLedger {
	t.Helper()
	var l RichLedger
	l.Bank = AddBrokerage(t, c, "Bank "+suffix)
	l.A = AddAccount(t, c, l.Bank, "A", "EUR")
	l.B = AddAccount(t, c, l.Bank, "B", "EUR")
	l.P = AddPortfolio(t, c, "P "+suffix, "EUR")
	l.Q = AddPortfolio(t, c, "Q "+suffix, "EUR")
	l.R = AddPortfolio(t, c, "R "+suffix, "EUR")
	l.X = AddEquity(t, c, "X"+suffix, "XAMS", "EUR", "X "+suffix)
	a, b, p, q, r := l.A, l.B, &l.P, &l.Q, &l.R
	for _, body := range []map[string]any{
		Entry("deposit", a, p, "2026-01-02", "1000", "EUR", ""),
		Entry("deposit", a, p, "2026-01-02", "500", "USD", ""),
		Entry("deposit", a, nil, "2026-01-02", "300", "EUR", ""),
		Entry("deposit", b, p, "2026-01-02", "10", "EUR", ""),
		Entry("deposit", b, r, "2026-01-02", "200", "EUR", ""),
		Trade("buy", a, p, "2026-01-03", l.X, "10", "20", "cash"),
		Trade("buy", b, r, "2026-01-03", l.X, "5", "10", "external"),
		Trade("sell", a, p, "2026-01-05", l.X, "3", "25", "cash"),
	} {
		PostTransaction(t, c, body)
	}
	l.PToB = Transfer(t, c, TransferBody(Place(a, p), Place(b, r), "2026-01-04", "100", "EUR"))
	l.PToQ = Transfer(t, c, TransferBody(Place(a, p), Place(a, q), "2026-01-04", "50", "EUR"))
	l.PToQUSD = Transfer(t, c, TransferBody(Place(a, p), Place(a, q), "2026-01-04", "20", "USD"))
	l.PToQUnits = Transfer(t, c, UnitsBody(Place(a, p), Place(a, q), "2026-01-06", l.X, "2", "20"))
	l.PToBUnits = Transfer(t, c, UnitsBody(Place(a, p), Place(b, nil), "2026-01-06", l.X, "1", "20"))
	l.NoneToP = Transfer(t, c, TransferBody(Place(a, nil), Place(a, p), "2026-01-07", "40", "EUR"))
	l.BToP = Transfer(t, c, UnitsBody(Place(b, r), Place(a, p), "2026-01-08", l.X, "2", "10"))
	// Q spends what P sent it inside A, so that a removed pair matters to Q's groups.
	PostTransaction(t, c, Entry("withdrawal", a, q, "2026-01-09", "30", "EUR", ""))
	PostTransaction(t, c, Trade("sell", a, q, "2026-01-10", l.X, "1", "20", "cash"))
	return l
}

// Snapshot is everything a refused or failed delete must leave as it was.
func Snapshot(t testing.TB, c *Client) string {
	t.Helper()
	accounts := Must[any](c, "GET", "/api/v1/accounts", nil, http.StatusOK)
	portfolios := Must[any](c, "GET", "/api/v1/portfolios", nil, http.StatusOK)
	b, err := json.Marshal([]any{accounts, portfolios, Transactions(t, c, "/api/v1/transactions"), Cash(t, c, "/api/v1/cash")})
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// Unchanged checks that GET answers want for its transaction.
func Unchanged(t testing.TB, c *Client, want Txn) {
	t.Helper()
	var got Txn
	if status := c.Do("GET", "/api/v1/transactions/"+want.ID, nil, &got); status != http.StatusOK || !reflect.DeepEqual(got, want) {
		t.Errorf("GET /transactions/%s = %d %+v, want it unchanged: %+v", want.ID, status, got, want)
	}
}

// UnitsBody is a transfer of quantity units of instrument, carried at price, from one place to another on date.
func UnitsBody(from, to map[string]any, date, instrument, quantity, price string) map[string]any {
	return map[string]any{"from": from, "to": to, "date": date, "instrumentId": instrument, "quantity": quantity,
		"price": price}
}

// UnitsMatch checks that x is a row of instrument, quantity and price whose amount is want.
func UnitsMatch(x Txn, instrument, quantity, price string, want Money) bool {
	return x.InstrumentID != nil && *x.InstrumentID == instrument && x.Quantity != nil && *x.Quantity == quantity &&
		x.Price != nil && *x.Price == price && x.Fees == nil && x.Amount == want
}

// WantUnitsShort sends body (unless nil) with method to path and checks that the quantity guard refuses it, saying
// that the position of instrument in account a and portfolio p (nil for none) would be quantity units short at the
// end of date. It returns the refusal.
func WantUnitsShort(t testing.TB, c *Client, method, path string, body map[string]any, a api.Account, p *api.Portfolio, instrument, date, quantity string) api.ErrorDetail {
	t.Helper()
	var e ErrorBody
	var send any
	if body != nil {
		send = body
	}
	status := c.Do(method, path, send, &e)
	var portfolio *string
	if p != nil {
		id := p.ID.String()
		portfolio = &id
	}
	s := e.Error.Shortfall
	var got *string
	if s != nil && s.PortfolioID != nil {
		id := s.PortfolioID.String()
		got = &id
	}
	if status != http.StatusUnprocessableEntity || e.Error.Code != "insufficient_quantity" || s == nil ||
		s.AccountID != a.ID || !reflect.DeepEqual(got, portfolio) || s.Date != date || s.Amount != nil ||
		s.InstrumentID == nil || s.InstrumentID.String() != instrument || s.Quantity == nil ||
		s.Quantity.String() != quantity || e.Error.Fields != nil {
		t.Errorf("%s %s %v = %d %+v (shortfall %+v), want 422 insufficient_quantity: %s units of %s short on %s in portfolio %v",
			method, path, body, status, e, s, quantity, instrument, date, portfolio)
	}
	return e.Error
}

// DeletePortfolio deletes p with body, and checks for 204.
func DeletePortfolio(t testing.TB, c *Client, p api.Portfolio, body map[string]any) {
	t.Helper()
	if status := c.Do("DELETE", "/api/v1/portfolios/"+p.ID.String(), body, nil); status != http.StatusNoContent {
		t.Fatalf("DELETE portfolio %s %v = %d, want 204", p.Name, body, status)
	}
}
