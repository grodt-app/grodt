package server

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/ledger"
)

// january31 is the fixed clock's day in Europe/Budapest: the last day of the seed's month of quotes and rates.
const january31 = "2026-01-31"

// fixedNow is the server's clock in these tests.
var fixedNow = time.Date(2026, 1, 31, 10, 0, 0, 0, time.UTC)

// testServer is a server on the fixtures, with Adam's ledger and the fixed clock.
func testServer(t *testing.T) (*Server, *db.DB) {
	t.Helper()
	d := dbtest.Seed(t)
	s := &Server{db: d, ledger: ledger.New(d), now: func() time.Time { return fixedNow }}
	s.ledger.Now = s.now
	return s, d
}

// asUser is r as the logged-in user u's request.
func asUser(r *http.Request, u user) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), userKey{}, u))
}

// adam is the fixture user, with a time zone to say his today.
func adam() user {
	return user{ID: dbtest.Adam, Username: "Adam", TimeZone: new("Europe/Budapest")}
}

// aDeposit is a valid deposit request of amount currency in account on date.
func aDeposit(account uuid.UUID, date, amount, currency string) api.TransactionCreate {
	return api.TransactionCreate{Type: ledger.Deposit, AccountID: account.String(), Date: date,
		Amount: &api.Money{Amount: decimal.RequireFromString(amount), Currency: currency}}
}

// postAs posts body (a request type of internal/api) to /api/v1/transactions as u and calls the handler.
func postAs(t *testing.T, s *Server, u user, header http.Header, body any) *apiError {
	t.Helper()
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	return postAsRaw(t, s, u, header, string(encoded))
}

// postAsRaw is postAs for a body written out, to send what the decoder must refuse.
func postAsRaw(t *testing.T, s *Server, u user, header http.Header, body string) *apiError {
	t.Helper()
	r := httptest.NewRequest(http.MethodPost, "/api/v1/transactions", strings.NewReader(body))
	r = asUser(r, u)
	for key, values := range header {
		r.Header[key] = values
	}
	var e *apiError
	if err := s.postTransaction(httptest.NewRecorder(), r); err != nil {
		if !errors.As(err, &e) {
			t.Fatalf("postTransaction = %v, want an API error", err)
		}
	}
	return e
}

// TestGetTransactionsAnswersThePageAndItsCursor checks the page's JSON: its items and that nextCursor is a cursor on a
// page with more rows and null on the last.
func TestGetTransactionsAnswersThePageAndItsCursor(t *testing.T) {
	t.Parallel()
	s, d := testServer(t)
	l := ledger.New(d)
	for _, req := range []api.TransactionCreate{
		aDeposit(dbtest.AdamMain, "2026-01-02", "10", "EUR"),
		aDeposit(dbtest.AdamMain, "2026-01-03", "20", "EUR"),
	} {
		if _, err := l.Create(context.Background(), dbtest.Adam, january31, "", req); err != nil {
			t.Fatal(err)
		}
	}
	get := func(query string) ([]api.Transaction, *string, string) {
		t.Helper()
		rec := httptest.NewRecorder()
		r := asUser(httptest.NewRequest(http.MethodGet, "/api/v1/transactions"+query, nil), adam())
		if err := s.getTransactions(rec, r); err != nil {
			t.Fatalf("getTransactions %s = %v", query, err)
		}
		var list struct {
			Items      []api.Transaction `json:"items"`
			NextCursor *string           `json:"nextCursor"`
		}
		if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
			t.Fatalf("GET %s: %v in %s", query, err, rec.Body)
		}
		return list.Items, list.NextCursor, rec.Body.String()
	}

	items, next, body := get("?limit=1")
	if len(items) != 1 || next == nil || *next == "" || !strings.Contains(body, `"nextCursor":"`) {
		t.Fatalf("GET ?limit=1 = %d items, next %v in %s; want one item and a cursor", len(items), next, body)
	}
	items, next, body = get("?limit=1&cursor=" + url.QueryEscape(*next))
	if len(items) != 1 || next != nil || !strings.Contains(body, `"nextCursor":null`) {
		t.Errorf("the last page = %d items, next %v in %s; want one item and a null nextCursor", len(items), next, body)
	}
}

// TestGetTransactionsRefusesABadQuery checks that a query the API cannot read is a bad_request that names the parameter.
func TestGetTransactionsRefusesABadQuery(t *testing.T) {
	t.Parallel()
	s, _ := testServer(t)
	for _, c := range []struct{ query, field string }{
		{"?cursor=x", "cursor"},
		{"?limit=0", "limit"},
		{"?limit=201", "limit"},
		{"?type=Deposit", "type"},
		{"?from=2026-02-30", "from"},
		{"?to=yesterday", "to"},
		{"?accountId=x", "accountId"},
		{"?brokerageId=x", "brokerageId"},
		{"?portfolioId=x", "portfolioId"},
		{"?instrumentId=x", "instrumentId"},
	} {
		t.Run(c.query, func(t *testing.T) {
			t.Parallel()
			rec := httptest.NewRecorder()
			r := asUser(httptest.NewRequest(http.MethodGet, "/api/v1/transactions"+c.query, nil), adam())
			var e *apiError
			if err := s.getTransactions(rec, r); !errors.As(err, &e) {
				t.Fatalf("getTransactions %s = %v, want an API error", c.query, err)
			}
			if e.status != http.StatusBadRequest || e.detail.Code != "bad_request" || e.detail.Fields[c.field] == "" {
				t.Errorf("getTransactions %s = %d %+v, want 400 bad_request on %s", c.query, e.status, e.detail, c.field)
			}
		})
	}
}

// TestGetCashRoundsAtTheEdge checks that the cash answer is rounded to the currency's minor unit here, not in the
// ledger: EUR and USD 0.125 are answered as 0.13.
func TestGetCashRoundsAtTheEdge(t *testing.T) {
	t.Parallel()
	s, d := testServer(t)
	l := ledger.New(d)
	for _, req := range []api.TransactionCreate{
		aDeposit(dbtest.AdamMain, "2026-01-02", "0.125", "EUR"),
		aDeposit(dbtest.AdamDollars, "2026-01-02", "0.125", "USD"),
	} {
		if _, err := l.Create(context.Background(), dbtest.Adam, january31, "", req); err != nil {
			t.Fatal(err)
		}
	}
	rec := httptest.NewRecorder()
	r := asUser(httptest.NewRequest(http.MethodGet, "/api/v1/cash", nil), adam())
	if err := s.getCash(rec, r); err != nil {
		t.Fatal(err)
	}
	var list api.List[api.Cash]
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	want := map[uuid.UUID]string{dbtest.AdamMain: "0.13", dbtest.AdamDollars: "0.13"}
	if len(list.Items) != len(want) {
		t.Fatalf("cash = %+v, want two accounts", list.Items)
	}
	for _, item := range list.Items {
		if got := item.Amount.Amount.String(); got != want[item.AccountID] {
			t.Errorf("cash of %s = %s, want %s", item.AccountID, got, want[item.AccountID])
		}
	}
}

// TestGetCashOutsideEveryPortfolio checks that portfolioId=none answers the cash outside every portfolio on /cash and
// is refused as not an id on /holdings, as on every other route with a scope.
func TestGetCashOutsideEveryPortfolio(t *testing.T) {
	t.Parallel()
	s, d := testServer(t)
	l := ledger.New(d)
	for _, req := range []api.TransactionCreate{
		{Type: ledger.Deposit, AccountID: dbtest.AdamMain.String(), PortfolioID: new(dbtest.AdamGrowth.String()),
			Date: january31, Amount: &api.Money{Amount: decimal.RequireFromString("100"), Currency: "EUR"}},
		{Type: ledger.Deposit, AccountID: dbtest.AdamMain.String(),
			Date: january31, Amount: &api.Money{Amount: decimal.RequireFromString("50"), Currency: "EUR"}},
	} {
		if _, err := l.Create(context.Background(), dbtest.Adam, january31, "", req); err != nil {
			t.Fatal(err)
		}
	}
	for _, query := range []string{"?portfolioId=none", "?portfolioId=none&accountId=" + dbtest.AdamMain.String()} {
		rec := httptest.NewRecorder()
		r := asUser(httptest.NewRequest(http.MethodGet, "/api/v1/cash"+query, nil), adam())
		if err := s.getCash(rec, r); err != nil {
			t.Fatalf("getCash %s = %v", query, err)
		}
		var list api.List[api.Cash]
		if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
			t.Fatal(err)
		}
		if len(list.Items) != 1 || list.Items[0].AccountID != dbtest.AdamMain ||
			list.Items[0].Amount.Amount.String() != "50" || list.Items[0].Amount.Currency != "EUR" {
			t.Errorf("getCash %s = %+v, want 50 EUR in Main and not the portfolio's 100", query, list.Items)
		}
	}
	rec := httptest.NewRecorder()
	r := asUser(httptest.NewRequest(http.MethodGet, "/api/v1/holdings?portfolioId=none", nil), adam())
	var e *apiError
	if err := s.getHoldings(rec, r); !errors.As(err, &e) {
		t.Fatalf("getHoldings portfolioId=none = %v, want an API error", err)
	}
	if e.status != http.StatusBadRequest || e.detail.Code != "bad_request" ||
		!strings.Contains(e.detail.Message, "is not an id.") || e.detail.Fields["portfolioId"] == "" {
		t.Errorf("getHoldings portfolioId=none = %d %+v, want 400 bad_request on portfolioId as not an id", e.status, e.detail)
	}
}

// TestPostTransactionRefusesBeforeTheStore checks what only the handler shows: a body the decoder refuses, a key too
// long, and a user with no time zone are 400 or 422 answers, and the ledger is not called.
func TestPostTransactionRefusesBeforeTheStore(t *testing.T) {
	t.Parallel()
	tests := []struct {
		name    string
		user    user
		header  http.Header
		body    string
		status  int
		code    string
		field   string
		message string
	}{
		{
			name: "a user with no time zone", user: user{ID: dbtest.Adam},
			body: `{"type":"deposit","accountId":"` + dbtest.AdamMain.String() + `","portfolioId":null,"date":"2026-01-02",` +
				`"instrumentId":null,"quantity":null,"price":null,"fees":null,"amount":{"amount":"10","currency":"EUR"},` +
				`"settlement":null}`,
			status: http.StatusUnprocessableEntity, code: "validation_failed", field: "date", message: "time zone",
		},
		{
			name: "an idempotency key too long", user: adam(), header: http.Header{"Idempotency-Key": {strings.Repeat("k", 256)}},
			body:   `{"type":"deposit","accountId":"` + dbtest.AdamMain.String() + `","portfolioId":null,"date":"2026-01-02","instrumentId":null,"quantity":null,"price":null,"fees":null,"amount":{"amount":"10","currency":"EUR"},"settlement":null}`,
			status: http.StatusBadRequest, code: "bad_request",
		},
		{
			name: "a body missing a field the decoder needs", user: adam(), body: `{"type":"deposit"}`,
			status: http.StatusBadRequest, code: "bad_request",
		},
		{
			name: "an unknown key", user: adam(), body: `{"type":"deposit","unknown":1}`,
			status: http.StatusBadRequest, code: "bad_request",
		},
		{
			name: "an amount of nine decimals", user: adam(),
			body:   `{"type":"deposit","accountId":"` + dbtest.AdamMain.String() + `","portfolioId":null,"date":"2026-01-02","instrumentId":null,"quantity":null,"price":null,"fees":null,"amount":{"amount":"0.123456789","currency":"EUR"},"settlement":null}`,
			status: http.StatusBadRequest, code: "bad_request", field: "amount.amount",
		},
		{
			name: "an amount as a JSON number", user: adam(),
			body:   `{"type":"deposit","accountId":"` + dbtest.AdamMain.String() + `","portfolioId":null,"date":"2026-01-02","instrumentId":null,"quantity":null,"price":null,"fees":null,"amount":{"amount":0.1,"currency":"EUR"},"settlement":null}`,
			status: http.StatusBadRequest, code: "bad_request", field: "amount.amount",
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			s, d := testServer(t)
			e := postAsRaw(t, s, tt.user, tt.header, tt.body)
			if e == nil {
				t.Fatalf("postTransaction = nil, want %d %s", tt.status, tt.code)
			}
			if e.status != tt.status || e.detail.Code != tt.code {
				t.Errorf("postTransaction = %d %s, want %d %s", e.status, e.detail.Code, tt.status, tt.code)
			}
			if tt.field != "" && e.detail.Fields[tt.field] == "" {
				t.Errorf("postTransaction fields %v, want %s", e.detail.Fields, tt.field)
			}
			if tt.message != "" && !strings.Contains(e.detail.Message, tt.message) {
				t.Errorf("postTransaction message %q, want it to say %q", e.detail.Message, tt.message)
			}
			if count := dbtest.Strings(t, d, "SELECT count(*) FROM transactions")[0]; count != "0" {
				t.Errorf("%s rows, want 0: the refusal did not reach the ledger", count)
			}
		})
	}
}

// TestPostTransactionAnswersAShortfallAsData checks that a guard's refusal is the API's insufficient_cash answer, with
// the shortfall itself in the JSON.
func TestPostTransactionAnswersAShortfallAsData(t *testing.T) {
	t.Parallel()
	s, _ := testServer(t)
	e := postAs(t, s, adam(), nil, api.TransactionCreate{Type: ledger.Withdrawal, AccountID: dbtest.AdamMain.String(),
		Date: "2026-01-10", Amount: &api.Money{Amount: decimal.RequireFromString("10"), Currency: "EUR"}})
	if e == nil {
		t.Fatal("postTransaction = nil, want the cash guard's refusal")
	}
	if e.status != http.StatusUnprocessableEntity || e.detail.Code != "insufficient_cash" ||
		e.detail.Shortfall == nil || e.detail.Shortfall.AccountID != dbtest.AdamMain ||
		e.detail.Shortfall.Date != "2026-01-10" || e.detail.Shortfall.Amount == nil ||
		e.detail.Shortfall.Amount.Currency != "EUR" ||
		!e.detail.Shortfall.Amount.Amount.Equal(decimal.RequireFromString("10")) {
		t.Fatalf("postTransaction = %d %+v, want 422 insufficient_cash of EUR 10 on 2026-01-10", e.status, e.detail)
	}
	rec := httptest.NewRecorder()
	writeErr(rec, e)
	var answer api.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
		t.Fatalf("the answer %s: %v", rec.Body, err)
	}
	if answer.Error.Code != "insufficient_cash" || answer.Error.Shortfall == nil ||
		answer.Error.Shortfall.Amount == nil || answer.Error.Shortfall.Amount.String() != "EUR 10.00" {
		t.Errorf("the answer = %+v, want the shortfall as data", answer.Error)
	}
}

// TestDeletingAPlaceWithTransactionsNeedsThePassword checks the password an account or a portfolio with transactions
// needs, which only the handler shows.
func TestDeletingAPlaceWithTransactionsNeedsThePassword(t *testing.T) {
	t.Parallel()
	s, d := testServer(t)
	l := ledger.New(d)
	if _, err := l.Create(context.Background(), dbtest.Adam, january31, "",
		aDeposit(dbtest.AdamMain, "2026-01-02", "10", "EUR")); err != nil {
		t.Fatal(err)
	}
	if _, err := l.Create(context.Background(), dbtest.Adam, january31, "",
		api.TransactionCreate{Type: ledger.Deposit, AccountID: dbtest.AdamMain.String(), Date: "2026-01-02",
			PortfolioID: new(dbtest.AdamGrowth.String()),
			Amount:      &api.Money{Amount: decimal.RequireFromString("10"), Currency: "EUR"}}); err != nil {
		t.Fatal(err)
	}

	deleteAs := func(handler func(http.ResponseWriter, *http.Request) error, path string) *apiError {
		t.Helper()
		r := httptest.NewRequest(http.MethodDelete, path, nil)
		r.SetPathValue("id", path[strings.LastIndex(path, "/")+1:])
		r = asUser(r, adam())
		var e *apiError
		if err := handler(httptest.NewRecorder(), r); err != nil && !errors.As(err, &e) {
			t.Fatalf("%s = %v, want an API error", path, err)
		}
		return e
	}
	e := deleteAs(s.deleteAccount, "/api/v1/accounts/"+dbtest.AdamMain.String())
	if e == nil || e.status != http.StatusUnprocessableEntity || e.detail.Code != "validation_failed" ||
		e.detail.Fields["password"] == "" {
		t.Errorf("deleting an account with transactions = %+v, want 422 validation_failed on password", e)
	}
	e = deleteAs(s.deletePortfolio, "/api/v1/portfolios/"+dbtest.AdamGrowth.String())
	if e == nil || e.status != http.StatusUnprocessableEntity || e.detail.Code != "validation_failed" ||
		e.detail.Fields["password"] == "" || e.detail.Fields["transactions"] == "" {
		t.Errorf("deleting a portfolio with transactions = %+v, want 422 validation_failed on password and transactions", e)
	}
}
