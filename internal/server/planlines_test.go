package server

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"uuid"

	"github.com/shopspring/decimal"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/places"
)

// callPlanLine calls a plan line handler as the user u, for a request of method to path with body, and returns its
// recorder with an error answer written as the server writes it.
func callPlanLine(t *testing.T, s *Server, u user, handler func(http.ResponseWriter, *http.Request) error,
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
		writeErr(rec, err)
	}
	return rec
}

// TestPlanLineRoutesAnswerTheirChanges walks a user's plan lines through every route: create one, list it, edit it,
// reorder them, delete one and refuse an unknown one and an invalid one.
func TestPlanLineRoutesAnswerTheirChanges(t *testing.T) {
	t.Parallel()
	s, _ := placeServer(t)
	u := adamIn("EUR")
	unknown := uuid.MustParse("00000000-0000-7000-8000-000000000099")

	// POST creates the line.
	createBody := api.PlanLineCreate{
		PortfolioID: new(dbtest.AdamGrowth.String()),
		Amount:      &api.Money{Amount: decimal.RequireFromString("144.50"), Currency: "EUR"},
		Period:      new("every3Months"),
	}
	rec := callPlanLine(t, s, u, s.postPlanLine, http.MethodPost, "/api/v1/plan-lines", "", createBody)
	if rec.Code != http.StatusCreated {
		t.Fatalf("POST /api/v1/plan-lines = %d %s, want 201", rec.Code, rec.Body)
	}
	var line api.PlanLine
	if err := json.Unmarshal(rec.Body.Bytes(), &line); err != nil {
		t.Fatal(err)
	}
	if line.ID == (uuid.UUID{}) || line.PortfolioID == nil ||
		*line.PortfolioID != dbtest.AdamGrowth ||
		!line.Amount.Amount.Equal(decimal.RequireFromString("144.50")) || line.Amount.Currency != "EUR" ||
		line.Period != "every3Months" {
		t.Errorf("the created plan line = %+v, want Growth, 144.50 EUR, every3Months", line)
	}

	// GET lists it.
	rec = callPlanLine(t, s, u, s.getPlanLines, http.MethodGet, "/api/v1/plan-lines", "", nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /api/v1/plan-lines = %d %s, want 200", rec.Code, rec.Body)
	}
	var list api.List[api.PlanLine]
	if err := json.Unmarshal(rec.Body.Bytes(), &list); err != nil {
		t.Fatal(err)
	}
	if len(list.Items) != 1 || list.Items[0].ID != line.ID || list.Items[0].Period != "every3Months" {
		t.Errorf("the plan line list = %+v, want only %s every3Months", list.Items, line.ID)
	}

	// PATCH changes the amount.
	rec = callPlanLine(t, s, u, s.patchPlanLine, http.MethodPatch, "/api/v1/plan-lines/", line.ID.String(),
		map[string]any{"amount": &api.Money{Amount: decimal.RequireFromString("200"), Currency: "USD"}})
	if rec.Code != http.StatusOK {
		t.Fatalf("PATCH /api/v1/plan-lines/%s = %d %s, want 200", line.ID, rec.Code, rec.Body)
	}
	var changed api.PlanLine
	if err := json.Unmarshal(rec.Body.Bytes(), &changed); err != nil {
		t.Fatal(err)
	}
	if changed.ID != line.ID || changed.PortfolioID == nil || *changed.PortfolioID != dbtest.AdamGrowth ||
		!changed.Amount.Amount.Equal(decimal.RequireFromString("200")) ||
		changed.Amount.Currency != "USD" || changed.Period != "every3Months" {
		t.Errorf("the changed plan line = %+v, want 200 USD every3Months and still in Growth", changed)
	}

	// PUT order answers them in their new order.
	second, err := places.CreatePlanLine(context.Background(), s.db, dbtest.Adam, api.PlanLineCreate{
		PortfolioID: new(dbtest.AdamIncome.String()),
		Amount:      &api.Money{Amount: decimal.RequireFromString("50"), Currency: "EUR"},
	})
	if err != nil {
		t.Fatal(err)
	}
	rec = callPlanLine(t, s, u, s.putPlanLineOrder, http.MethodPut, "/api/v1/plan-lines/order", "",
		api.PortfolioOrder{IDs: []string{second.ID.String(), line.ID.String()}})
	if rec.Code != http.StatusOK {
		t.Fatalf("PUT /api/v1/plan-lines/order = %d %s, want 200", rec.Code, rec.Body)
	}
	var ordered api.List[api.PlanLine]
	if err := json.Unmarshal(rec.Body.Bytes(), &ordered); err != nil {
		t.Fatal(err)
	}
	if len(ordered.Items) != 2 || ordered.Items[0].ID != second.ID || ordered.Items[1].ID != line.ID {
		t.Errorf("the reordered plan lines = %+v, want %s then %s", ordered.Items, second.ID, line.ID)
	}

	// DELETE deletes one.
	rec = callPlanLine(t, s, u, s.deletePlanLine, http.MethodDelete, "/api/v1/plan-lines/", line.ID.String(), nil)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("DELETE /api/v1/plan-lines/%s = %d %s, want 204", line.ID, rec.Code, rec.Body)
	}

	// PATCH and DELETE of an unknown id answer 404 not_found.
	rec = callPlanLine(t, s, u, s.patchPlanLine, http.MethodPatch, "/api/v1/plan-lines/", unknown.String(),
		map[string]any{"period": "weekly"})
	if rec.Code != http.StatusNotFound {
		t.Fatalf("PATCH an unknown plan line = %d %s, want 404", rec.Code, rec.Body)
	}
	var patchErr api.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &patchErr); err != nil {
		t.Fatal(err)
	}
	if patchErr.Error.Code != "not_found" {
		t.Errorf("PATCH an unknown plan line's code = %q, want not_found", patchErr.Error.Code)
	}
	rec = callPlanLine(t, s, u, s.deletePlanLine, http.MethodDelete, "/api/v1/plan-lines/", unknown.String(), nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("DELETE an unknown plan line = %d %s, want 404", rec.Code, rec.Body)
	}
	var deleteErr api.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &deleteErr); err != nil {
		t.Fatal(err)
	}
	if deleteErr.Error.Code != "not_found" {
		t.Errorf("DELETE an unknown plan line's code = %q, want not_found", deleteErr.Error.Code)
	}

	// POST with a zero amount answers 422 validation_failed on amount.amount.
	rec = callPlanLine(t, s, u, s.postPlanLine, http.MethodPost, "/api/v1/plan-lines", "",
		api.PlanLineCreate{
			Amount: &api.Money{Amount: decimal.Zero, Currency: "EUR"},
		})
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("POST a zero amount = %d %s, want 422", rec.Code, rec.Body)
	}
	var invalidErr api.ErrorResponse
	if err := json.Unmarshal(rec.Body.Bytes(), &invalidErr); err != nil {
		t.Fatal(err)
	}
	if invalidErr.Error.Code != "validation_failed" || invalidErr.Error.Fields["amount.amount"] == "" {
		t.Errorf("POST a zero amount answered %+v, want validation_failed on amount.amount", invalidErr.Error)
	}
}
