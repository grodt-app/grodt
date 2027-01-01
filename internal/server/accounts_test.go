package server

import (
	"errors"
	"net/http"
	"net/http/httptest"
	"testing"
)

// getAccounts refuses a brokerageId that is not an id before it reads the database.
func TestGetAccountsRefusesABrokerageIDThatIsNotAnID(t *testing.T) {
	t.Parallel()
	r := httptest.NewRequest(http.MethodGet, "/api/v1/accounts?brokerageId=x", nil)
	err := (&Server{}).getAccounts(httptest.NewRecorder(), r)
	var e *apiError
	if !errors.As(err, &e) {
		t.Fatalf("getAccounts = %v, want an API error", err)
	}
	if e.status != http.StatusBadRequest || e.detail.Code != "bad_request" || e.detail.Fields["brokerageId"] == "" {
		t.Errorf("getAccounts = %d %+v, want 400 bad_request on brokerageId", e.status, e.detail)
	}
}
