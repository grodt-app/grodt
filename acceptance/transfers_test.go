package acceptance

import (
	"net/http"
	"reflect"
	"testing"

	"github.com/grodt-app/grodt/internal/apitest"
)

func TestATransferNamingAnotherUsersPlaceCreatesNothing(t *testing.T) {
	t.Parallel()
	srv, c := start(t)
	today := apitest.SetTimeZone(t, c, "Europe/Budapest")
	b := apitest.AddBrokerage(t, c, "Bank")
	a := apitest.AddAccount(t, c, b, "A", "EUR")
	mine := apitest.AddPortfolio(t, c, "Mine", "EUR")
	apitest.PostTransaction(t, c, apitest.Entry("deposit", a, nil, today, "100", "EUR", ""))

	// Another user's account or portfolio, on either side, answers as a bad account does on POST /transactions.
	eve := user(t, srv, "Eve")
	apitest.SetTimeZone(t, eve, "Europe/Budapest")
	ea := apitest.AddAccount(t, eve, apitest.AddBrokerage(t, eve, "Eve's bank"), "Eve's", "EUR")
	apitest.PostTransaction(t, eve, apitest.Entry("deposit", ea, nil, today, "100", "EUR", ""))
	for _, x := range []struct {
		side, field string
		bad         map[string]any
	}{
		{"to", "accountId", apitest.Place(a, nil)},
		{"from", "accountId", apitest.Place(a, nil)},
		{"to", "portfolioId", apitest.Place(ea, &mine)},
		{"from", "portfolioId", apitest.Place(ea, &mine)},
		{"to", "accountId", map[string]any{"accountId": "not-an-id", "portfolioId": nil}},
	} {
		body := apitest.TransferBody(apitest.Place(ea, nil), apitest.Place(ea, nil), today, "1", "EUR")
		body[x.side] = x.bad
		single := apitest.With(apitest.Entry("withdrawal", ea, nil, today, "1", "EUR", ""), x.bad)
		var want, got apitest.ErrorBody
		wantStatus := eve.Do("POST", "/api/v1/transactions", single, &want)
		if status := eve.Do("POST", "/api/v1/transfers", body, &got); status != wantStatus || status != http.StatusNotFound ||
			!reflect.DeepEqual(got, want) || got.Error.Fields[x.field] == "" {
			t.Errorf("Eve: POST /transfers %v = %d %+v, want 404 as POST /transactions: %+v", body, status, got, want)
		}
	}
	if got := apitest.Transactions(t, eve, "/api/v1/transactions"); len(got) != 1 {
		t.Errorf("Eve has %d transactions, want her deposit", len(got))
	}
	if got := apitest.Transactions(t, c, "/api/v1/transactions"); len(got) != 1 {
		t.Errorf("Adam has %d transactions, want his deposit", len(got))
	}
}
