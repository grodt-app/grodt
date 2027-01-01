package server

import (
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/ledger"
)

// postBatch posts body to the batch route as Adam, with header, and returns the recorder and the handler's API error.
func postBatch(t *testing.T, s *Server, header http.Header, body any) (*httptest.ResponseRecorder, *apiError) {
	t.Helper()
	encoded, err := json.Marshal(body)
	if err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, "/api/v1/transactions/batch", strings.NewReader(string(encoded)))
	r = asUser(r, adam())
	for key, values := range header {
		r.Header[key] = values
	}
	rec := httptest.NewRecorder()
	var e *apiError
	if err := s.postTransactionBatch(rec, r); err != nil {
		if !errors.As(err, &e) {
			t.Fatalf("postTransactionBatch = %v, want an API error", err)
		}
	}
	return rec, e
}

// TestTransactionBatchRouteAnswersItsItems checks the route's answers: 201 with one answer per item, a refused item's
// field prefixed by its index and field, and a shortfall as data with its item's field.
func TestTransactionBatchRouteAnswersItsItems(t *testing.T) {
	t.Parallel()
	t.Run("201 with two items", func(t *testing.T) {
		t.Parallel()
		s, _ := placeServer(t)
		dep := aDeposit(dbtest.AdamMain, "2026-01-10", "1000", "EUR")
		transfer := api.TransferCreate{
			From:   api.Place{AccountID: dbtest.AdamMain.String()},
			To:     api.Place{AccountID: dbtest.AdamDollars.String()},
			Date:   "2026-01-12",
			Amount: &api.Money{Amount: decimal.RequireFromString("30"), Currency: "EUR"},
		}
		body := api.TransactionBatch{Items: []api.BatchItem{
			{Transaction: &dep},
			{Transfer: &transfer},
		}}
		rec, e := postBatch(t, s, nil, body)
		if e != nil {
			t.Fatalf("postTransactionBatch = %d %+v, want 201", e.status, e.detail)
		}
		if rec.Code != http.StatusCreated {
			t.Fatalf("status = %d, want 201", rec.Code)
		}
		var answer api.TransactionBatchAnswer
		if err := json.Unmarshal(rec.Body.Bytes(), &answer); err != nil {
			t.Fatalf("the answer %s: %v", rec.Body, err)
		}
		if len(answer.Items) != 2 {
			t.Fatalf("answer has %d items, want 2", len(answer.Items))
		}
		if answer.Items[0].Transaction == nil || answer.Items[0].Transfer != nil {
			t.Errorf("answer item 0 = %+v, want a transaction only", answer.Items[0])
		}
		if answer.Items[1].Transfer == nil || answer.Items[1].Transaction != nil {
			t.Errorf("answer item 1 = %+v, want a transfer only", answer.Items[1])
		}
		if answer.Items[1].Transfer.Out.AccountID != dbtest.AdamMain ||
			answer.Items[1].Transfer.In.AccountID != dbtest.AdamDollars {
			t.Errorf("transfer = %+v, want Main to Dollars", answer.Items[1].Transfer)
		}
	})

	t.Run("a refused item", func(t *testing.T) {
		t.Parallel()
		s, d := placeServer(t)
		dep := aDeposit(dbtest.AdamMain, "2026-01-10", "1000", "EUR")
		zero := aDeposit(dbtest.AdamMain, "2026-01-10", "0", "EUR")
		body := api.TransactionBatch{Items: []api.BatchItem{
			{Transaction: &dep},
			{Transaction: &zero},
		}}
		_, e := postBatch(t, s, nil, body)
		if e == nil {
			t.Fatal("postTransactionBatch = nil, want 422 validation_failed")
		}
		if e.status != http.StatusUnprocessableEntity || e.detail.Code != "validation_failed" ||
			e.detail.Fields["items.1.transaction.amount.amount"] == "" {
			t.Errorf("postTransactionBatch = %d %+v, want 422 validation_failed on items.1.transaction.amount.amount",
				e.status, e.detail)
		}
		if rows := dbtest.Strings(t, d, "SELECT count(*) FROM transactions")[0]; rows != "0" {
			t.Errorf("%s rows, want 0: the refused batch wrote its first item", rows)
		}
	})

	t.Run("a shortfall", func(t *testing.T) {
		t.Parallel()
		s, _ := placeServer(t)
		req := api.TransactionCreate{Type: ledger.Withdrawal, AccountID: dbtest.AdamMain.String(),
			Date: "2026-01-10", Amount: &api.Money{Amount: decimal.RequireFromString("10"), Currency: "EUR"}}
		_, e := postBatch(t, s, nil, api.TransactionBatch{Items: []api.BatchItem{{Transaction: &req}}})
		if e == nil {
			t.Fatal("postTransactionBatch = nil, want 422 insufficient_cash")
		}
		if e.status != http.StatusUnprocessableEntity || e.detail.Code != "insufficient_cash" ||
			e.detail.Shortfall == nil || e.detail.Fields["items.0"] == "" || e.detail.Fields["items.0"] != e.detail.Message {
			t.Errorf("postTransactionBatch = %d %+v, want 422 insufficient_cash with the shortfall and field items.0",
				e.status, e.detail)
		}
	})
}
