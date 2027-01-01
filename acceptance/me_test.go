package acceptance

import (
	"net/http"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// The first user starts with the number and date format their browser's Accept-Language asks for, the closest
// supported one; a user made on the command line starts with en-GB. internal/format has every header's case.
func TestTheFirstUsersLocaleComesFromAcceptLanguage(t *testing.T) {
	t.Parallel()
	srv := startServer(t, dbtest.New(t))
	c := apitest.NewClient(t, srv.URL)
	c.Extra = http.Header{"Accept-Language": {"de-AT"}}
	req := api.SetupRequest{SetupCode: srv.setupCode(), Username: "Adam", Password: apitest.Password}
	me := apitest.Must[api.Me](c, "POST", "/api/v1/setup", req, http.StatusCreated)
	apitest.Equal(t, "POST /setup with Accept-Language de-AT: locale", me.Locale, "de-DE")
	createUser(t, srv.DataDir, "Eve", apitest.Password)
	eve := apitest.NewClient(t, srv.URL)
	eve.Extra = http.Header{"Accept-Language": {"hu-HU"}}
	me = apitest.Must[api.Me](eve, "POST", "/api/v1/session", api.LoginRequest{Username: "Eve", Password: apitest.Password}, http.StatusCreated)
	apitest.Equal(t, "login as Eve, made by create-user: locale", me.Locale, "en-GB")
}
