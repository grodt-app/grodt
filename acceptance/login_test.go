package acceptance

import (
	"net/http"
	"net/url"
	"reflect"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// setUp creates the first user, Adam, with the newest code srv printed, and logs c in as them.
func setUp(t *testing.T, srv *server, c *client) {
	t.Helper()
	req := api.SetupRequest{SetupCode: srv.setupCode(), Username: "Adam", Password: apitest.Password}
	c.Want("POST", "/api/v1/setup", req, http.StatusCreated)
}

// withSession returns a new client for srv that holds the session token.
func withSession(t *testing.T, srv *server, token string) *client {
	c := apitest.NewClient(t, srv.URL)
	u, _ := url.Parse(srv.URL)
	c.HTTP.Jar.SetCookies(u, []*http.Cookie{{Name: "grodt_session", Value: token}})
	return c
}

// sessionCookie returns the session cookie the last response of c set, and fails the test if it set none.
func sessionCookie(t *testing.T, c *client) *http.Cookie {
	t.Helper()
	for _, line := range c.Header.Values("Set-Cookie") {
		if k, err := http.ParseSetCookie(line); err == nil && k.Name == "grodt_session" {
			return k
		}
	}
	t.Fatalf("no session cookie was set; Set-Cookie: %q", c.Header.Values("Set-Cookie"))
	return nil
}

// checkSessionCookie checks the attributes of a session cookie set by a server reached over plain HTTP.
func checkSessionCookie(t *testing.T, c *client) {
	t.Helper()
	k := sessionCookie(t, c)
	if k.Value == "" || !k.HttpOnly || k.SameSite != http.SameSiteLaxMode || k.Path != "/" || k.MaxAge != 30*24*60*60 || k.Secure {
		t.Errorf("session cookie %q: want a value, HttpOnly, SameSite=Lax, Path=/, Max-Age=30 days, and not Secure over HTTP", k.String())
	}
}

func TestSetupCreatesTheFirstUserAsAUserWithTheNewestCode(t *testing.T) {
	t.Parallel()
	first := startServer(t, dbtest.New(t))
	firstCode := first.setupCode()
	if !regexp.MustCompile(`^[2-9A-HJ-NP-Z]{4}-[2-9A-HJ-NP-Z]{4}-[2-9A-HJ-NP-Z]{4}$`).MatchString(firstCode) {
		t.Fatalf("setup code %q is not three groups of four symbols without 0, 1, I or O; output:\n%s", firstCode, first.output())
	}
	c := apitest.NewClient(t, first.URL)
	status := apitest.Must[api.SetupStatus](c, "GET", "/api/v1/setup", nil, http.StatusOK)
	apitest.Equal(t, "GET /api/v1/setup on a fresh install: needed", status.Needed, true)

	// A second start prints a new code, and only that one works.
	first.stop()
	second := startServer(t, first.DataDir)
	newest := second.setupCode()
	if newest == "" || newest == firstCode {
		t.Fatalf("the second start printed %q after %q", newest, firstCode)
	}
	c = apitest.NewClient(t, second.URL)
	c.WantInvalid(t, "POST", "/api/v1/setup", api.SetupRequest{SetupCode: firstCode, Username: "Adam", Password: apitest.Password}, "setupCode")

	// Typed in lower case, without dashes.
	typed := strings.ToLower(strings.ReplaceAll(newest, "-", ""))
	me := apitest.Must[map[string]any](c, "POST", "/api/v1/setup", api.SetupRequest{SetupCode: typed, Username: "Adam", Password: apitest.Password}, http.StatusCreated)
	want := map[string]any{"username": "Adam", "homeCurrency": nil, "timeZone": nil, "locale": "en-GB", "backupNotice": false}
	apitest.Equal(t, "setup answered", me, want)
	checkSessionCookie(t, c)
	apitest.Equal(t, "GET /api/v1/me after setup", apitest.Must[map[string]any](c, "GET", "/api/v1/me", nil, http.StatusOK), want)

	status = apitest.Must[api.SetupStatus](c, "GET", "/api/v1/setup", nil, http.StatusOK)
	apitest.Equal(t, "GET /api/v1/setup after setup: needed", status.Needed, false)
	again := api.SetupRequest{SetupCode: newest, Username: "Eve", Password: apitest.Password}
	apitest.NewClient(t, second.URL).WantError(t, "POST", "/api/v1/setup", again, http.StatusConflict, "conflict", "")
	second.stop()
	if third := startServer(t, first.DataDir); strings.Contains(third.output(), "Setup code") {
		t.Errorf("a start after setup printed a setup code:\n%s", third.output())
	}
}

func TestSetupRefusesAnInvalidUsernameOrPassword(t *testing.T) {
	t.Parallel()
	apitest.InOneWindow(t)
	srv := startServer(t, dbtest.New(t))
	c := apitest.NewClient(t, srv.URL)
	for i, tc := range []struct {
		code, username, password string
		fields                   []string
	}{
		{srv.setupCode(), "", apitest.Password, []string{"username"}},
		{srv.setupCode(), strings.Repeat("a", 33), apitest.Password, []string{"username"}},
		{srv.setupCode(), "Adam Borbas", apitest.Password, []string{"username"}},
		{srv.setupCode(), "ádám", apitest.Password, []string{"username"}},
		{srv.setupCode(), "Adam", "seven c", []string{"password"}},
		{srv.setupCode(), "Adam", strings.Repeat("x", 129), []string{"password"}},
		{"WRNG-CODE-2222", "a b", "short", []string{"password", "setupCode", "username"}},
	} {
		if i == 5 { // setup allows 5 requests a minute
			passAMinute(t, srv)
		}
		req := api.SetupRequest{SetupCode: tc.code, Username: tc.username, Password: tc.password}
		for _, field := range tc.fields {
			c.WantInvalid(t, "POST", "/api/v1/setup", req, field)
		}
	}
	// The longest username and password are allowed.
	long := api.SetupRequest{SetupCode: srv.setupCode(), Username: strings.Repeat("a", 32), Password: strings.Repeat("x", 128)}
	c.Want("POST", "/api/v1/setup", long, http.StatusCreated)
}

func TestLoginIgnoresCapitalsAndLogoutEndsTheSessionOnTheServer(t *testing.T) {
	t.Parallel()
	srv := startServer(t, dbtest.New(t))
	first := apitest.NewClient(t, srv.URL)
	setUp(t, srv, first)

	c := apitest.NewClient(t, srv.URL)
	c.WantError(t, "GET", "/api/v1/me", nil, http.StatusUnauthorized, "unauthenticated", "")
	c.WantInvalid(t, "POST", "/api/v1/session", api.LoginRequest{Username: "", Password: apitest.Password}, "username")

	me := apitest.Must[api.Me](c, "POST", "/api/v1/session", api.LoginRequest{Username: "aDAM", Password: apitest.Password}, http.StatusCreated)
	apitest.Equal(t, "login as aDAM: username", me.Username, "Adam")
	checkSessionCookie(t, c)
	token := apitest.SessionToken(t, c)

	c.Want("DELETE", "/api/v1/session", nil, http.StatusNoContent)
	if k := sessionCookie(t, c); k.MaxAge >= 0 {
		t.Errorf("logout did not remove the cookie: %q", k.String())
	}
	c.Want("GET", "/api/v1/me", nil, http.StatusUnauthorized)
	// The cookie's old value is refused too: the session ended on the server, not only in the browser.
	withSession(t, srv, token).Want("GET", "/api/v1/me", nil, http.StatusUnauthorized)
	withSession(t, srv, token).Want("DELETE", "/api/v1/session", nil, http.StatusUnauthorized)
	// Other sessions of the user go on.
	first.Want("GET", "/api/v1/me", nil, http.StatusOK)
}

// measures time: it compares how long a wrong username and a wrong password take
func TestAWrongUsernameAndAWrongPasswordAnswerTheSameInTheSameTime(t *testing.T) {
	srv := startServer(t, dbtest.New(t))
	setUp(t, srv, apitest.NewClient(t, srv.URL))
	c := apitest.NewClient(t, srv.URL)

	login := func(username, password string) (apitest.ErrorBody, time.Duration) {
		start := time.Now()
		e := apitest.Must[apitest.ErrorBody](c, "POST", "/api/v1/session", api.LoginRequest{Username: username, Password: password}, http.StatusUnauthorized)
		return e, time.Since(start)
	}
	var wrongUser, wrongPassword []time.Duration
	for range 3 {
		e1, d1 := login("Nobody", apitest.Password)
		e2, d2 := login("Adam", "wrong-password-for-tests")
		if !reflect.DeepEqual(e1, e2) || e1.Error.Code != "unauthenticated" {
			t.Fatalf("a wrong username answered %+v, a wrong password %+v; want the same unauthenticated", e1, e2)
		}
		wrongUser, wrongPassword = append(wrongUser, d1), append(wrongPassword, d2)
	}
	slices.Sort(wrongUser)
	slices.Sort(wrongPassword)
	if u, p := wrongUser[1], wrongPassword[1]; u < p/2 || u > p*2 {
		t.Errorf("a wrong username took %v and a wrong password %v (medians); want about the same", u, p)
	}
}

func TestASessionSurvivesARestart(t *testing.T) {
	t.Parallel()
	a := startServer(t, dbtest.New(t))
	setUp(t, a, apitest.NewClient(t, a.URL)) // a printed the newest code
	onA := apitest.NewClient(t, a.URL)
	onA.Want("POST", "/api/v1/session", api.LoginRequest{Username: "adam", Password: apitest.Password}, http.StatusCreated)
	token := apitest.SessionToken(t, onA)

	a.stop()
	b := startServer(t, a.DataDir)
	onB := withSession(t, b, token)
	onB.Want("GET", "/api/v1/me", nil, http.StatusOK)
	onB.Want("DELETE", "/api/v1/session", nil, http.StatusNoContent)
	withSession(t, b, token).Want("GET", "/api/v1/me", nil, http.StatusUnauthorized)
}

// The test cannot wait 30 days, so it moves a session's times back with SQL before each request.
func TestASessionEnds30DaysAfterItsLastUseNotAfterLogin(t *testing.T) {
	t.Parallel()
	srv := startServer(t, dbtest.New(t))
	c := apitest.NewClient(t, srv.URL)
	setUp(t, srv, c)
	token := apitest.SessionToken(t, c)

	// Logged in 60 days ago and last used 29 days ago: still a session, and this use renews it.
	created, used := time.Now().AddDate(0, 0, -60), time.Now().AddDate(0, 0, -29)
	dbtest.UpdateSession(t, openData(t, srv.DataDir), token, &created, &used)
	c.Want("GET", "/api/v1/me", nil, http.StatusOK)
	checkSessionCookie(t, c)
	if renewed := sessionLastUsed(t, srv.DataDir, token); !renewed.After(time.Now().Add(-time.Minute)) {
		t.Errorf("the session's last use was not written: %v", renewed)
	}
	// Used again within the hour: nothing to write, and the cookie is left as it is.
	c.Want("GET", "/api/v1/me", nil, http.StatusOK)
	apitest.Equal(t, "GET /api/v1/me right after: Set-Cookie", len(c.Header.Values("Set-Cookie")), 0)

	used = time.Now().AddDate(0, 0, -31)
	dbtest.UpdateSession(t, openData(t, srv.DataDir), token, nil, &used)
	c.WantError(t, "GET", "/api/v1/me", nil, http.StatusUnauthorized, "unauthenticated", "")
	// Housekeeping removes it (jobs_test.go).
}
