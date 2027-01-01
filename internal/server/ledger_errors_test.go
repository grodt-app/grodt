package server

import (
	"errors"
	"net/http"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/ledger"
)

// TestLedgerError checks the API's answer to each refusal of package ledger, a function of values: its status and its
// code, and that a refusal the API does not answer, and any other error, are left as they are.
func TestLedgerError(t *testing.T) {
	t.Parallel()
	quantity := decimal.RequireFromString("2")
	cash := &ledger.Shortfall{
		Shortfall: api.Shortfall{Date: "2026-01-01",
			Amount: &api.Money{Amount: decimal.RequireFromString("10"), Currency: "EUR"}},
		Account: "Main", Brokerage: "Bank",
	}
	units := &ledger.Shortfall{
		Shortfall: api.Shortfall{Date: "2026-01-01", Quantity: &quantity},
		Account:   "Main", Brokerage: "Bank", Instrument: "AAPL (Apple)",
	}
	tests := []struct {
		name   string
		err    error
		status int
		code   string
	}{
		{"invalid", ledger.Invalid{"date": "The date is after today."}, http.StatusUnprocessableEntity, "validation_failed"},
		{"insufficient cash", cash, http.StatusUnprocessableEntity, "insufficient_cash"},
		{"insufficient quantity", units, http.StatusUnprocessableEntity, "insufficient_quantity"},
		{"not found", ledger.ErrNotFound, http.StatusNotFound, "not_found"},
		{"no such account", ledger.ErrNoSuchAccount, http.StatusNotFound, "not_found"},
		{"no such portfolio", ledger.ErrNoSuchPortfolio, http.StatusNotFound, "not_found"},
		{"no such instrument", ledger.ErrNoSuchInstrument, http.StatusNotFound, "not_found"},
		{"key taken", ledger.ErrKeyTaken, http.StatusConflict, "conflict"},
		{"split that day", ledger.ErrSplitThatDay, http.StatusConflict, "conflict"},
		{"split needed", ledger.ErrSplitNeeded, http.StatusConflict, "conflict"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()
			var answer *apiError
			if err := ledgerError(tt.err); !errors.As(err, &answer) {
				t.Fatalf("ledgerError = %v, want a status and a code", err)
			}
			if answer.status != tt.status || answer.detail.Code != tt.code {
				t.Errorf("ledgerError = %d %s, want %d %s", answer.status, answer.detail.Code, tt.status, tt.code)
			}
		})
	}

	// The refusals the API does not answer, and other errors, are left as they are.
	for _, err := range []error{nil, ledger.ErrOtherSource, ledger.ErrUserModified, errors.New("the database is down")} {
		if got := ledgerError(err); got != err {
			t.Errorf("ledgerError(%v) = %v, want it left as it is", err, got)
		}
	}
}
