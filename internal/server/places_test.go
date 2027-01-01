package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/fx"
	"github.com/grodt-app/grodt/internal/ledger"
	"github.com/grodt-app/grodt/internal/places"
)

// placeServer is the whole server on the fixtures, with the fixed clock: the places' handlers and screens need the
// reader, the jobs and the plugin host that only New builds.
func placeServer(t *testing.T) (*Server, *db.DB) {
	t.Helper()
	d := dbtest.Seed(t)
	s, err := New(Config{Version: "0.0.0-test", DB: d, FX: &fx.Job{DB: d}, Now: func() time.Time { return fixedNow }})
	if err != nil {
		t.Fatalf("starting the server: %v", err)
	}
	if err := s.jobs.Declare(context.Background()); err != nil { // as serving does, so that every job is listed
		t.Fatalf("declaring the jobs: %v", err)
	}
	return s, d
}

// callAs calls handler as the user u, for a request of method to path with body, and returns its recorder.
func callAs(t *testing.T, s *Server, u user, handler func(http.ResponseWriter, *http.Request) error,
	method, path, id string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var encoded string
	if body != nil {
		data, err := json.Marshal(body)
		if err != nil {
			t.Fatal(err)
		}
		encoded = string(data)
	}
	r := httptest.NewRequest(method, path, strings.NewReader(encoded))
	r.SetPathValue("id", id)
	r = asUser(r, u)
	rec := httptest.NewRecorder()
	if err := handler(rec, r); err != nil {
		t.Fatalf("%s %s = %v", method, path, err)
	}
	return rec
}

// TestPlaceRoutesAnswerTheirChanges makes one happy call per place route through its handler on the fixtures, and
// checks the answer's fields.
func TestPlaceRoutesAnswerTheirChanges(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name   string
		method string
		path   string
		setup  func(t *testing.T, s *Server) string
		body   func() any
		status int
		check  func(t *testing.T, body []byte)
	}{
		{
			name: "PATCH an account", method: http.MethodPatch, path: "/api/v1/accounts/",
			setup: func(t *testing.T, s *Server) string { return dbtest.AdamMain.String() },
			body:  func() any { return api.AccountUpdate{Name: new("Main account")} }, status: http.StatusOK,
			check: func(t *testing.T, body []byte) {
				var a api.Account
				if err := json.Unmarshal(body, &a); err != nil {
					t.Fatal(err)
				}
				if a.ID != dbtest.AdamMain || a.Name != "Main account" || a.Currency != "EUR" || a.BrokerageID != dbtest.AdamErste {
					t.Errorf("the account = %+v, want Main renamed in Erste and still in EUR", a)
				}
			},
		},
		{
			name: "PATCH a brokerage", method: http.MethodPatch, path: "/api/v1/brokerages/",
			setup: func(t *testing.T, s *Server) string { return dbtest.AdamErste.String() },
			body:  func() any { return api.BrokerageUpdate{Name: new("Erste Bank")} }, status: http.StatusOK,
			check: func(t *testing.T, body []byte) {
				var b api.Brokerage
				if err := json.Unmarshal(body, &b); err != nil {
					t.Fatal(err)
				}
				if b.ID != dbtest.AdamErste || b.Name != "Erste Bank" || b.AccountCount != 2 {
					t.Errorf("the brokerage = %+v, want Erste renamed with its two accounts", b)
				}
			},
		},
		{
			name: "DELETE a brokerage", method: http.MethodDelete, path: "/api/v1/brokerages/",
			setup: func(t *testing.T, s *Server) string {
				b, err := places.CreateBrokerage(context.Background(), s.db, dbtest.Adam, "Empty")
				if err != nil {
					t.Fatal(err)
				}
				return b.ID.String()
			},
			status: http.StatusNoContent,
		},
		{
			name: "PATCH a portfolio", method: http.MethodPatch, path: "/api/v1/portfolios/",
			setup: func(t *testing.T, s *Server) string { return dbtest.AdamGrowth.String() },
			body:  func() any { return map[string]any{"name": "Core"} }, status: http.StatusOK,
			check: func(t *testing.T, body []byte) {
				var p api.Portfolio
				if err := json.Unmarshal(body, &p); err != nil {
					t.Fatal(err)
				}
				if p.ID != dbtest.AdamGrowth || p.Name != "Core" || p.Currency != "EUR" {
					t.Errorf("the portfolio = %+v, want Growth renamed and still in EUR", p)
				}
			},
		},
		{
			name: "PUT the portfolios' order", method: http.MethodPut, path: "/api/v1/portfolios/order",
			setup: func(t *testing.T, s *Server) string { return "" },
			body: func() any {
				return api.PortfolioOrder{IDs: []string{dbtest.AdamIncome.String(), dbtest.AdamGrowth.String()}}
			}, status: http.StatusOK,
			check: func(t *testing.T, body []byte) {
				var list api.List[api.Portfolio]
				if err := json.Unmarshal(body, &list); err != nil {
					t.Fatal(err)
				}
				if len(list.Items) != 2 || list.Items[0].ID != dbtest.AdamIncome || list.Items[1].ID != dbtest.AdamGrowth {
					t.Errorf("the order = %+v, want Income then Growth", list.Items)
				}
			},
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			s, d := placeServer(t)
			id := ""
			if c.setup != nil {
				id = c.setup(t, s)
			}
			var body any
			if c.body != nil {
				body = c.body()
			}
			handler := map[string]func(http.ResponseWriter, *http.Request) error{
				"PATCH /api/v1/accounts/":      s.patchAccount,
				"PATCH /api/v1/brokerages/":    s.patchBrokerage,
				"DELETE /api/v1/brokerages/":   s.deleteBrokerage,
				"PATCH /api/v1/portfolios/":    s.patchPortfolio,
				"PUT /api/v1/portfolios/order": s.putPortfolioOrder,
			}[c.method+" "+c.path]
			rec := callAs(t, s, adamIn("EUR"), handler, c.method, c.path, id, body)
			if rec.Code != c.status {
				t.Fatalf("%s %s = %d %s, want %d", c.method, c.path, rec.Code, rec.Body, c.status)
			}
			if c.check != nil {
				c.check(t, rec.Body.Bytes())
			}
			if c.name == "DELETE a brokerage" && len(dbtest.Strings(t, d, "SELECT name FROM brokerages WHERE name = 'Empty'")) != 0 {
				t.Error("the empty brokerage is still stored after its delete")
			}
		})
	}
}

// adamIn is the fixture user Adam with home currency home and a time zone to say his today.
func adamIn(home string) user {
	return user{ID: dbtest.Adam, Username: "Adam", HomeCurrency: new(home), TimeZone: new("Europe/Budapest"), Locale: "en-GB"}
}

// aDepositIn stores a deposit of amount currency in account, under portfolio when not nil, on date.
func aDepositIn(t *testing.T, s *Server, account, portfolio string, date, amount, currency string) {
	t.Helper()
	req := api.TransactionCreate{Type: ledger.Deposit, AccountID: account, Date: date,
		Amount: &api.Money{Amount: decimal.RequireFromString(amount), Currency: currency}}
	if portfolio != "" {
		req.PortfolioID = &portfolio
	}
	if _, err := s.ledger.Create(context.Background(), dbtest.Adam, january31, "", req); err != nil {
		t.Fatalf("storing the deposit of %s %s: %v", amount, currency, err)
	}
}

// placeScreen calls a place screen's handler as u for path and returns its answer.
func placeScreen[T any](t *testing.T, handler func(http.ResponseWriter, *http.Request) error, u user, path string) T {
	t.Helper()
	r := httptest.NewRequest(http.MethodGet, path, nil)
	r.SetPathValue("id", path[strings.LastIndex(path, "/")+1:])
	r = asUser(r, u)
	rec := httptest.NewRecorder()
	if err := handler(rec, r); err != nil {
		t.Fatalf("GET %s = %v", path, err)
	}
	var out T
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("GET %s: %v in %s", path, err, rec.Body)
	}
	return out
}

// TestPlaceScreensLoadAPlaceNotInTheHomeCurrency checks that each place screen's placeInput loads the place in its
// own currency rather than the user's, and shows one figure of it.
func TestPlaceScreensLoadAPlaceNotInTheHomeCurrency(t *testing.T) {
	t.Parallel()

	// The Dollars account is in USD while the user's home is EUR: its figures in dollars, not converted to the euro.
	t.Run("the account screen", func(t *testing.T) {
		t.Parallel()
		s, _ := placeServer(t)
		aDepositIn(t, s, dbtest.AdamDollars.String(), "", "2026-01-02", "100", "USD")
		out := placeScreen[api.AccountScreen](t, s.getAccountScreen, adamIn("EUR"),
			"/api/v1/screens/account/"+dbtest.AdamDollars.String())
		if out.Account.ID != dbtest.AdamDollars {
			t.Errorf("the account screen is %s, want the Dollars account", out.Account.ID)
		}
		if out.Hero.Value != "US$100.00" {
			t.Errorf("the account screen's value = %q, want US$100.00", out.Hero.Value)
		}
		if len(out.Cash) != 1 || out.Cash[0].Currency != "USD" {
			t.Errorf("the account screen's cash = %+v, want it in USD", out.Cash)
		}
	})

	// The Growth portfolio is in EUR while the user's home is USD: its figures in euros, not converted to the dollar.
	t.Run("the portfolio screen", func(t *testing.T) {
		t.Parallel()
		s, _ := placeServer(t)
		aDepositIn(t, s, dbtest.AdamMain.String(), dbtest.AdamGrowth.String(), "2026-01-02", "100", "EUR")
		out := placeScreen[api.PortfolioScreen](t, s.getPortfolioScreen, adamIn("USD"),
			"/api/v1/screens/portfolio/"+dbtest.AdamGrowth.String())
		if out.Portfolio.ID != dbtest.AdamGrowth || out.Portfolio.Currency != "EUR" {
			t.Errorf("the portfolio screen is %s in %s, want Growth in EUR", out.Portfolio.ID, out.Portfolio.Currency)
		}
		if out.Hero.Value != "€100.00" {
			t.Errorf("the portfolio screen's value = %q, want €100.00", out.Hero.Value)
		}
		if len(out.Cash) != 1 || out.Cash[0].Currency != "EUR" {
			t.Errorf("the portfolio screen's cash = %+v, want it in EUR", out.Cash)
		}
	})

	// Erste's Dollars account has its cash in dollars, which the screen shows in the home currency, the euro.
	t.Run("the brokerage screen", func(t *testing.T) {
		t.Parallel()
		s, _ := placeServer(t)
		aDepositIn(t, s, dbtest.AdamDollars.String(), "", "2026-01-02", "50", "USD")
		out := placeScreen[api.BrokerageScreen](t, s.getBrokerageScreen, adamIn("EUR"),
			"/api/v1/screens/brokerage/"+dbtest.AdamErste.String())
		if out.Brokerage.ID != dbtest.AdamErste {
			t.Fatalf("the brokerage screen is %s, want Erste", out.Brokerage.ID)
		}
		if len(out.Cash) != 1 || out.Cash[0].Currency != "USD" || out.Cash[0].Value != "US$50.00" {
			t.Errorf("the brokerage's cash = %+v, want 50 USD in dollars", out.Cash)
		}
		if out.Hero.Value != "€45.45" {
			t.Errorf("the brokerage screen's value = %q, want €45.45", out.Hero.Value)
		}
	})
}
