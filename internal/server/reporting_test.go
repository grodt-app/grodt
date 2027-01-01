package server

import (
	"context"
	"errors"
	"net/http"
	"testing"
	"uuid"

	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/ledger"
)

// scopeCurrency is the reporting currency of a scope: its account's, its portfolio's, or the user's home
// currency; and its errors, for a scope row that is not the owner's and for no home currency.
func TestScopeCurrency(t *testing.T) {
	t.Parallel()
	d := dbtest.Seed(t)
	home := func(s string) *string { return &s }
	for _, c := range []struct {
		name   string
		owner  uuid.UUID
		home   *string
		scope  ledger.Scope
		want   string
		code   string
		field  string
		status int
	}{
		{name: "an account's own currency", owner: dbtest.Adam, home: home("EUR"),
			scope: ledger.Scope{AccountID: &dbtest.AdamMain}, want: "EUR"},
		{name: "another account's own currency", owner: dbtest.Adam, home: home("EUR"),
			scope: ledger.Scope{AccountID: &dbtest.AdamDollars}, want: "USD"},
		{name: "a portfolio's own currency", owner: dbtest.Adam, home: nil,
			scope: ledger.Scope{PortfolioID: &dbtest.AdamGrowth}, want: "EUR"},
		{name: "the home currency without a scope", owner: dbtest.Adam, home: home("CHF"), want: "CHF"},
		{name: "no home currency without a scope", owner: dbtest.Adam, home: nil,
			code: "validation_failed", status: http.StatusUnprocessableEntity, field: "currency"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got, err := scopeCurrency(context.Background(), d, c.owner, c.home, c.scope)
			if c.code == "" {
				if err != nil {
					t.Fatalf("scopeCurrency = %v, want %s", err, c.want)
				}
				if got != c.want {
					t.Fatalf("scopeCurrency = %s, want %s", got, c.want)
				}
				return
			}
			var e *apiError
			if !errors.As(err, &e) {
				t.Fatalf("scopeCurrency = %v, want an %s error", err, c.code)
			}
			if e.status != c.status || e.detail.Code != c.code {
				t.Errorf("scopeCurrency = %d %s, want %d %s", e.status, e.detail.Code, c.status, c.code)
			}
			if _, ok := e.detail.Fields[c.field]; !ok {
				t.Errorf("scopeCurrency fields = %v, want a message on %s", e.detail.Fields, c.field)
			}
		})
	}
}
