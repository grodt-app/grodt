package ledger

import (
	"errors"
	"fmt"
	"maps"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
)

// TestRefusalOfEveryLedgerError checks the code, the message and the fields of every ledger error that the API's answer
// and a batch's refusal are built from.
func TestRefusalOfEveryLedgerError(t *testing.T) {
	qty := decimal.RequireFromString("2")
	cash := &Shortfall{
		Shortfall: api.Shortfall{Date: "2026-01-01",
			Amount: &api.Money{Amount: decimal.RequireFromString("10"), Currency: "EUR"}},
		Account: "Main", Brokerage: "Bank",
	}
	units := &Shortfall{
		Shortfall: api.Shortfall{Date: "2026-01-01", Quantity: &qty},
		Account:   "Main", Brokerage: "Bank", Instrument: "AAPL (Apple)",
	}
	invalid := Invalid{"date": "The date is after today."}

	tests := []struct {
		name    string
		err     error
		code    string
		message string
		fields  map[string]string
	}{
		{name: "not found", err: ErrNotFound, code: "not_found", message: "There is nothing at this address."},
		{name: "not found, wrapped", err: fmt.Errorf("get: %w", ErrNotFound), code: "not_found",
			message: "There is nothing at this address."},
		{name: "invalid", err: invalid, code: "invalid", message: "Some fields are not valid.", fields: invalid},
		{name: "insufficient cash", err: cash, code: "insufficient_cash", message: cash.Error()},
		{name: "insufficient quantity", err: units, code: "insufficient_quantity", message: units.Error()},
		{name: "no such account", err: ErrNoSuchAccount, code: "no_such_account", message: "There is no such account.",
			fields: map[string]string{"accountId": "There is no such account."}},
		{name: "no such portfolio", err: ErrNoSuchPortfolio, code: "no_such_portfolio",
			message: "There is no such portfolio.", fields: map[string]string{"portfolioId": "There is no such portfolio."}},
		{name: "no such instrument", err: ErrNoSuchInstrument, code: "no_such_instrument",
			message: "There is no such instrument.", fields: map[string]string{"instrumentId": "There is no such instrument."}},
		{name: "key taken", err: ErrKeyTaken, code: "key_taken",
			message: "This Idempotency-Key was used for another request."},
		{name: "other source", err: ErrOtherSource, code: "other_source",
			message: "The transaction was not written by this plugin, which changes only its own."},
		{name: "user modified", err: ErrUserModified, code: "user_modified",
			message: "The owner edited the transaction, so the plugin leaves it as it is."},
		{name: "split that day", err: ErrSplitThatDay, code: "split_that_day",
			message: "There is already a split on this day."},
		{name: "split needed", err: ErrSplitNeeded, code: "split_needed",
			message: "Transactions recorded after this split depend on it, so it stays as it is."},
		{name: "an item's invalid", err: &ItemError{Index: 2, Path: "transaction",
			Err: Invalid{"amount.amount": "Must be greater than zero."}},
			code: "invalid", message: "Some fields are not valid.",
			fields: map[string]string{"items.2.transaction.amount.amount": "Must be greater than zero."}},
		{name: "an item's not found", err: &ItemError{Index: 1, Path: "transfer", Err: ErrNotFound},
			code: "not_found", message: "There is nothing at this address.",
			fields: map[string]string{"items.1": "There is nothing at this address."}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			r, ok := RefusalOf(tt.err)
			if !ok {
				t.Fatalf("no refusal for %v", tt.err)
			}
			if r.Code != tt.code {
				t.Errorf("code %q, want %q", r.Code, tt.code)
			}
			if r.Message != tt.message {
				t.Errorf("message %q, want %q", r.Message, tt.message)
			}
			if !maps.Equal(r.Fields, tt.fields) {
				t.Errorf("fields %v, want %v", r.Fields, tt.fields)
			}
		})
	}

	for _, err := range []error{nil, errors.New("the database is down")} {
		if r, ok := RefusalOf(err); ok {
			t.Errorf("%v gave the refusal %+v, want none", err, r)
		}
	}
}
