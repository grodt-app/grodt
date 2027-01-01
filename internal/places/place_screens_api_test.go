package places_test

import (
	"net/http"
	"testing"

	"github.com/grodt-app/grodt/internal/apitest"
)

// The screen endpoints of one place: Account, Portfolio, Brokerage and Holding; what they show is built by
// internal/screens from the values a handler loaded, and unit-tested there.

// A screen of an id that names none of the user's places of its kind answers not_found, as does a holding the scope has
// no row of.
func TestThePlaceScreensAnswerNotFoundForNoPlaceOfTheUser(t *testing.T) {
	t.Parallel()
	_, c := apitest.Start(t)
	apitest.SetTimeZone(t, c, "Europe/Budapest")
	erste := apitest.AddBrokerage(t, c, "Erste")
	main, other := apitest.AddAccount(t, c, erste, "Main", "EUR"), apitest.AddAccount(t, c, erste, "Other", "EUR")
	long := apitest.AddPortfolio(t, c, "Long", "EUR")
	xyz := apitest.AddEquity(t, c, "XYZ", "XETR", "EUR", "XYZ Corp")
	apitest.PostTransaction(t, c, apitest.Trade("buy", main, nil, "2026-11-03", xyz, "1", "10", "external"))
	for _, path := range []string{"/screens/account/" + long.ID.String(), "/screens/portfolio/" + main.ID.String(),
		"/screens/brokerage/" + main.ID.String(), "/screens/account/1", "/screens/holding/" + main.ID.String(),
		"/screens/holding/" + xyz + "?accountId=" + other.ID.String()} {
		c.WantError(t, "GET", "/api/v1"+path, nil, http.StatusNotFound, "not_found", "")
	}
	c.WantError(t, "GET", "/api/v1/screens/holding/"+xyz+"?accountId=1", nil, http.StatusBadRequest, "bad_request", "accountId")
}
