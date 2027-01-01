package apitest

import (
	"net/http"
	"net/url"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/shopspring/decimal"
)

// AddBrokerage creates a brokerage named name as the user of c.
func AddBrokerage(t testing.TB, c *Client, name string) api.Brokerage {
	t.Helper()
	var b api.Brokerage
	if status := c.Do("POST", "/api/v1/brokerages", api.BrokerageCreate{Name: name}, &b); status != http.StatusCreated {
		t.Fatalf("POST /brokerages %q = %d, want 201", name, status)
	}
	return b
}

// AddAccount creates an account named name in brokerage b as the user of c.
func AddAccount(t testing.TB, c *Client, b api.Brokerage, name, currency string) api.Account {
	t.Helper()
	var a api.Account
	req := api.AccountCreate{Name: name, BrokerageID: b.ID.String(), Currency: currency}
	if status := c.Do("POST", "/api/v1/accounts", req, &a); status != http.StatusCreated {
		t.Fatalf("POST /accounts %q = %d, want 201", name, status)
	}
	return a
}

// AddPortfolio creates a portfolio named name in currency, with no icon, as the user of c.
func AddPortfolio(t testing.TB, c *Client, name, currency string) api.Portfolio {
	t.Helper()
	var p api.Portfolio
	if status := c.Do("POST", "/api/v1/portfolios", api.PortfolioCreate{Name: name, Currency: currency}, &p); status != http.StatusCreated {
		t.Fatalf("POST /portfolios %q = %d, want 201", name, status)
	}
	return p
}

// AddPlanLine creates a plan line in portfolioID (nil for none), for amount in currency, every period ("" for
// monthly), as the user of c.
func AddPlanLine(t testing.TB, c *Client, portfolioID *string, amount, currency, period string) api.PlanLine {
	t.Helper()
	var line api.PlanLine
	req := api.PlanLineCreate{PortfolioID: portfolioID,
		Amount: &api.Money{Amount: decimal.RequireFromString(amount), Currency: currency}}
	if period != "" {
		req.Period = new(period)
	}
	if status := c.Do("POST", "/api/v1/plan-lines", req, &line); status != http.StatusCreated {
		t.Fatalf("POST /plan-lines %s %s = %d, want 201", amount, currency, status)
	}
	return line
}

// AddEquity adds the equity symbol to the user's list, and returns its id.
func AddEquity(t testing.TB, c *Client, symbol, exchange, currency, name string) string {
	t.Helper()
	req := api.InstrumentCandidate{Symbol: symbol, Exchange: exchange, Currency: currency, Name: name}
	return Must[api.Instrument](c, "POST", "/api/v1/instruments", req, http.StatusOK).ID.String()
}

// Money is an amount as the exact strings the wire carries.
type Money struct {
	Amount   string `json:"amount"`
	Currency string `json:"currency"`
}

// Txn is the wire shape of a transaction, with amounts as the exact strings sent.
type Txn struct {
	ID          string  `json:"id"`
	AccountID   string  `json:"accountId"`
	PortfolioID *string `json:"portfolioId"`
	Type        string  `json:"type"`
	Date        string  `json:"date"`
	// Instrument fields are nil but for a buy, a sell and an income that names an instrument.
	InstrumentID *string `json:"instrumentId"`
	Quantity     *string `json:"quantity"`
	Price        *string `json:"price"`
	Fees         *string `json:"fees"`
	Amount       Money   `json:"amount"`
	Settlement   string  `json:"settlement"`
	Source       string  `json:"source"`
	// Nil but for a row of a transfer.
	TransferID  *string      `json:"transferId"`
	Counterpart *Counterpart `json:"counterpart"`
	CreatedAt   string       `json:"createdAt"`
	UpdatedAt   string       `json:"updatedAt"`
}

// Counterpart is the other row of a transfer: its id, and the account and portfolio (nil for none) it is in.
type Counterpart struct {
	ID          string  `json:"id"`
	AccountID   string  `json:"accountId"`
	PortfolioID *string `json:"portfolioId"`
}

// Pair is the two rows of a transfer.
type Pair struct{ Out, In Txn }

// SetTimeZone sets the time zone of the user of c and returns their today in it.
func SetTimeZone(t testing.TB, c *Client, zone string) string {
	t.Helper()
	if status := c.Do("PATCH", "/api/v1/me", api.MeUpdate{TimeZone: &zone}, nil); status != http.StatusOK {
		t.Fatalf("PATCH /me timeZone %s = %d", zone, status)
	}
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	return time.Now().In(loc).Format(time.DateOnly)
}

// DepositBody is a deposit of amount currency into account a on date.
func DepositBody(a api.Account, date, amount, currency string) map[string]any {
	return map[string]any{"type": "deposit", "accountId": a.ID.String(), "date": date,
		"amount": map[string]any{"amount": amount, "currency": currency}}
}

// Entry is a transaction of type typ, of amount currency in account a on date, in portfolio p unless it is nil, with
// settlement unless it is "" (then the key is left out).
func Entry(typ string, a api.Account, p *api.Portfolio, date, amount, currency, settlement string) map[string]any {
	body := DepositBody(a, date, amount, currency)
	body["type"] = typ
	if p != nil {
		body["portfolioId"] = p.ID.String()
	}
	if settlement != "" {
		body["settlement"] = settlement
	}
	return body
}

// Trade is a buy or a sell (typ) of quantity units of instrument at price, in account a and portfolio p (nil for
// none), on date, with settlement, and no fees or amount.
func Trade(typ string, a api.Account, p *api.Portfolio, date, instrument, quantity, price, settlement string) map[string]any {
	body := map[string]any{"type": typ, "accountId": a.ID.String(), "date": date, "instrumentId": instrument,
		"quantity": quantity, "price": price, "settlement": settlement}
	if p != nil {
		body["portfolioId"] = p.ID.String()
	}
	return body
}

// With is body with the keys of more set too.
func With(body map[string]any, more map[string]any) map[string]any {
	out := map[string]any{}
	for k, v := range body {
		out[k] = v
	}
	for k, v := range more {
		out[k] = v
	}
	return out
}

// PostTransaction posts body to /transactions as the user of c and checks for 201.
func PostTransaction(t testing.TB, c *Client, body map[string]any) Txn {
	t.Helper()
	var got Txn
	if status := c.Do("POST", "/api/v1/transactions", body, &got); status != http.StatusCreated {
		t.Fatalf("POST /transactions %v = %d, want 201", body, status)
	}
	return got
}

// Edit patches transaction x with body as the user of c, checks for 200, and returns the answer.
func Edit(t testing.TB, c *Client, x Txn, body map[string]any) Txn {
	t.Helper()
	var got Txn
	if status := c.Do("PATCH", "/api/v1/transactions/"+x.ID, body, &got); status != http.StatusOK {
		t.Fatalf("PATCH /transactions/%s %v = %d, want 200", x.ID, body, status)
	}
	return got
}

// Transactions lists all of path's transactions, following nextCursor through every page.
func Transactions(t testing.TB, c *Client, path string) []Txn {
	t.Helper()
	sep := "?"
	if strings.Contains(path, "?") {
		sep = "&"
	}
	all, next := page(t, c, path)
	for next != "" {
		var items []Txn
		items, next = page(t, c, path+sep+"cursor="+url.QueryEscape(next))
		all = append(all, items...)
	}
	return all
}

// page reads one page of path as the user of c: its items and its nextCursor, "" on the last page.
func page(t testing.TB, c *Client, path string) ([]Txn, string) {
	t.Helper()
	var list struct {
		Items      []Txn   `json:"items"`
		NextCursor *string `json:"nextCursor"`
	}
	if status := c.Do("GET", path, nil, &list); status != http.StatusOK || list.Items == nil {
		t.Fatalf("GET %s = %d %+v, want 200 with items", path, status, list)
	}
	if list.NextCursor == nil {
		return list.Items, ""
	}
	if *list.NextCursor == "" {
		t.Fatalf("GET %s answered an empty nextCursor; want null on the last page", path)
	}
	return list.Items, *list.NextCursor
}

// cashItem is the wire shape of one line of GET /cash.
type cashItem struct {
	AccountID string `json:"accountId"`
	Amount    Money  `json:"amount"`
}

// WantCash checks that GET path's cash is want, "accountId currency amount" lines, in order.
func WantCash(t testing.TB, c *Client, path string, want ...string) {
	t.Helper()
	if got := Cash(t, c, path); strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("GET %s =\n%s\nwant\n%s", path, strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

// Place is one side of a transfer: account a and portfolio p, nil for none.
func Place(a api.Account, p *api.Portfolio) map[string]any {
	side := map[string]any{"accountId": a.ID.String(), "portfolioId": nil}
	if p != nil {
		side["portfolioId"] = p.ID.String()
	}
	return side
}

// TransferBody is a transfer of amount currency from one place to another on date.
func TransferBody(from, to map[string]any, date, amount, currency string) map[string]any {
	return map[string]any{"from": from, "to": to, "date": date,
		"amount": map[string]any{"amount": amount, "currency": currency}}
}

// Transfer posts body to /transfers as the user of c, checks for 201 and that the answer is a pair of rows joined by
// one transfer id, each naming the other, with no instrument or quantity unless body moves units, and returns it.
func Transfer(t testing.TB, c *Client, body map[string]any) Pair {
	t.Helper()
	var got Pair
	if status := c.Do("POST", "/api/v1/transfers", body, &got); status != http.StatusCreated {
		t.Fatalf("POST /transfers %v = %d, want 201", body, status)
	}
	out, in := got.Out, got.In
	_, units := body["instrumentId"]
	if out.Type != "transferOut" || in.Type != "transferIn" || out.TransferID == nil || in.TransferID == nil ||
		*out.TransferID != *in.TransferID || out.ID == in.ID ||
		!reflect.DeepEqual(out.Counterpart, &Counterpart{in.ID, in.AccountID, in.PortfolioID}) ||
		!reflect.DeepEqual(in.Counterpart, &Counterpart{out.ID, out.AccountID, out.PortfolioID}) ||
		out.Settlement != "cash" || in.Settlement != "cash" ||
		!units && (out.InstrumentID != nil || in.InstrumentID != nil || out.Quantity != nil || in.Quantity != nil) {
		t.Errorf("POST /transfers = %+v, want a transferOut and a transferIn in cash that name each other", got)
	}
	return got
}
