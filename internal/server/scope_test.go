package server

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/grodt-app/grodt/internal/dbtest"
)

// A scope filter that names another user's account, brokerage or portfolio is not found on every route that reads one,
// as the holding routes answer it.
func TestScopeFiltersAnswerNotFoundForAnotherUsersId(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		about   string
		handler func(s *Server, w http.ResponseWriter, r *http.Request) error
		query   string
		field   string
	}{
		{"transactions by an account", func(s *Server, w http.ResponseWriter, r *http.Request) error {
			return s.getTransactions(w, r)
		}, "?accountId=" + dbtest.EveEveryday.String(), "accountId"},
		{"transactions by a brokerage", func(s *Server, w http.ResponseWriter, r *http.Request) error {
			return s.getTransactions(w, r)
		}, "?brokerageId=" + dbtest.EveRevolut.String(), "brokerageId"},
		{"transactions by a portfolio", func(s *Server, w http.ResponseWriter, r *http.Request) error {
			return s.getTransactions(w, r)
		}, "?portfolioId=" + dbtest.EveSavings.String(), "portfolioId"},
		{"transactions by an own account and another user's portfolio", func(s *Server, w http.ResponseWriter, r *http.Request) error {
			return s.getTransactions(w, r)
		}, "?accountId=" + dbtest.AdamMain.String() + "&portfolioId=" + dbtest.EveSavings.String(), "portfolioId"},
		{"cash by an account", func(s *Server, w http.ResponseWriter, r *http.Request) error {
			return s.getCash(w, r)
		}, "?accountId=" + dbtest.EveEveryday.String(), "accountId"},
		{"cash by a brokerage", func(s *Server, w http.ResponseWriter, r *http.Request) error {
			return s.getCash(w, r)
		}, "?brokerageId=" + dbtest.EveRevolut.String(), "brokerageId"},
		{"cash by a portfolio", func(s *Server, w http.ResponseWriter, r *http.Request) error {
			return s.getCash(w, r)
		}, "?portfolioId=" + dbtest.EveSavings.String(), "portfolioId"},
		{"cash by an own brokerage and another user's portfolio", func(s *Server, w http.ResponseWriter, r *http.Request) error {
			return s.getCash(w, r)
		}, "?brokerageId=" + dbtest.AdamErste.String() + "&portfolioId=" + dbtest.EveSavings.String(), "portfolioId"},
		{"holdings by an account", func(s *Server, w http.ResponseWriter, r *http.Request) error {
			return s.getHoldings(w, r)
		}, "?accountId=" + dbtest.EveEveryday.String(), "accountId"},
		{"holdings by a brokerage", func(s *Server, w http.ResponseWriter, r *http.Request) error {
			return s.getHoldings(w, r)
		}, "?brokerageId=" + dbtest.EveRevolut.String(), "brokerageId"},
		{"holdings by a portfolio", func(s *Server, w http.ResponseWriter, r *http.Request) error {
			return s.getHoldings(w, r)
		}, "?portfolioId=" + dbtest.EveSavings.String(), "portfolioId"},
	} {
		t.Run(c.about, func(t *testing.T) {
			t.Parallel()
			s, _ := testServer(t)
			r := asUser(httptest.NewRequest(http.MethodGet, "/api/v1/"+c.query, nil), adam())
			var e *apiError
			if err := c.handler(s, httptest.NewRecorder(), r); !errors.As(err, &e) {
				t.Fatalf("%s = %v, want an API error", c.about, err)
			}
			if e.status != http.StatusNotFound || e.detail.Code != "not_found" || e.detail.Fields[c.field] == "" {
				t.Errorf("%s = %d %+v, want 404 not_found on %s", c.about, e.status, e.detail, c.field)
			}
		})
	}
}
