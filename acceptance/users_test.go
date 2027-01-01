package acceptance

import (
	"errors"
	"net/http"
	"os/exec"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/dbtest"
)

func TestCreateUserMakesAUserWhoStartsAtOnboardingStep2(t *testing.T) {
	t.Parallel()
	srv := startServer(t, dbtest.New(t))
	adam := apitest.NewClient(t, srv.URL)
	setUp(t, srv, adam)
	const evePassword = "eve-password-for-tests"
	createUser(t, srv.DataDir, "Eve", evePassword)

	eve := apitest.NewClient(t, srv.URL)
	me := apitest.Must[map[string]any](eve, "POST", "/api/v1/session", api.LoginRequest{Username: "eve", Password: evePassword}, http.StatusCreated)
	// No home currency or time zone yet: the web app shows onboarding step 2.
	want := map[string]any{"username": "Eve", "homeCurrency": nil, "timeZone": nil, "locale": "en-GB", "backupNotice": false}
	apitest.Equal(t, "login as Eve answered", me, want)
	status, _ := apitest.Login(apitest.NewClient(t, srv.URL), "Eve", apitest.Password)
	apitest.Equal(t, "login as Eve with Adam's password", status, http.StatusUnauthorized)
	adamMe := apitest.Must[api.Me](adam, "GET", "/api/v1/me", nil, http.StatusOK)
	apitest.Equal(t, "Adam after Eve was created: username", adamMe.Username, "Adam")
}

func TestCreateUserOnAFreshInstallMakesTheUserAndEndsTheSetupCode(t *testing.T) {
	t.Parallel()
	srv := startServer(t, dbtest.New(t))
	code := srv.setupCode()
	createUser(t, srv.DataDir, "Adam", apitest.Password)

	c := apitest.NewClient(t, srv.URL)
	c.WantError(t, "POST", "/api/v1/setup", api.SetupRequest{SetupCode: code, Username: "Eve", Password: apitest.Password}, http.StatusConflict, "conflict", "")
	me := apitest.Must[api.Me](c, "POST", "/api/v1/session", api.LoginRequest{Username: "Adam", Password: apitest.Password}, http.StatusCreated)
	apitest.Equal(t, "login as Adam: username", me.Username, "Adam")
}

func TestCreateUserWorksWithoutAServerOnAnEmptyDatabase(t *testing.T) {
	t.Parallel()
	database := dbtest.New(t) // not even migrated
	createUser(t, database, "Adam", apitest.Password)
	srv := startServer(t, database)
	apitest.Equal(t, "the setup code a server printed although a user exists", srv.setupCode(), "")
	me := apitest.Must[api.Me](apitest.NewClient(t, srv.URL), "POST", "/api/v1/session", api.LoginRequest{Username: "Adam", Password: apitest.Password}, http.StatusCreated)
	apitest.Equal(t, "login as Adam: username", me.Username, "Adam")
}

func TestUserCommandsRefuseWithOneLineAndChangeNothing(t *testing.T) {
	t.Parallel()
	database := dbtest.New(t)
	createUser(t, database, "Adam", apitest.Password)
	longPassword := "too-long-password-for-tests-" + strings.Repeat("x", 101) // 129 characters
	for _, tc := range []struct {
		command, username, input, want string
	}{
		{"create-user", "Eve Smith", "eve-password-for-tests\n", "the username is not valid"},
		{"create-user", "", "eve-password-for-tests\n", "the username is not valid"},
		{"create-user", "Eve", "seven c\n", "the password is not valid"},
		{"create-user", "Eve", longPassword + "\n", "the password is not valid"},
		{"create-user", "Eve", "", "the password is not valid"},
		{"create-user", "aDAM", "eve-password-for-tests\n", "another user is named aDAM already"},
		{"reset-password", "Nobody", "new-password-for-tests\n", "no user is named Nobody"},
		{"reset-password", "Adam", "seven c\n", "the password is not valid"},
		{"reset-password", "Ádám", "new-password-for-tests\n", "the username is not valid"},
	} {
		out, errOut, err := runGrodtWithInput(t, database, tc.input, tc.command, tc.username)
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 1 || out != "" ||
			strings.Count(errOut, "\n") != 1 || !strings.HasPrefix(errOut, "grodt "+tc.command+": "+tc.want) {
			t.Errorf("grodt %s %q with input %q = %v, stdout %q, stderr %q; want exit 1, no stdout, one line on stderr saying %q",
				tc.command, tc.username, tc.input, err, out, errOut, tc.want)
		}
		if p := strings.TrimSuffix(tc.input, "\n"); p != "" && strings.Contains(out+errOut, p) {
			t.Errorf("grodt %s printed the password: %q", tc.command, errOut)
		}
	}
	// Without a username, both print the usage.
	for _, command := range []string{"create-user", "reset-password"} {
		_, errOut, err := runGrodtWithInput(t, database, "", command)
		var exit *exec.ExitError
		if !errors.As(err, &exit) || exit.ExitCode() != 2 || !strings.HasPrefix(errOut, "usage: ") {
			t.Errorf("grodt %s without a username = %v %q, want exit 2 and the usage", command, err, errOut)
		}
	}

	// Adam's password is unchanged and no other user was made.
	srv := startServer(t, database)
	status, _ := apitest.Login(apitest.NewClient(t, srv.URL), "Adam", apitest.Password)
	apitest.Equal(t, "login as Adam after the refusals", status, http.StatusCreated)
	status, _ = apitest.Login(apitest.NewClient(t, srv.URL), "Eve", "eve-password-for-tests")
	apitest.Equal(t, "login as Eve after the refusals", status, http.StatusUnauthorized)
}

func TestResetPasswordEndsEverySessionOfThatUserOnly(t *testing.T) {
	t.Parallel()
	srv := startServer(t, dbtest.New(t))
	adam := apitest.NewClient(t, srv.URL)
	setUp(t, srv, adam)
	adamElsewhere := apitest.NewClient(t, srv.URL)
	status, _ := apitest.Login(adamElsewhere, "Adam", apitest.Password)
	apitest.Equal(t, "second login as Adam", status, http.StatusCreated)
	const evePassword = "eve-password-for-tests"
	createUser(t, srv.DataDir, "Eve", evePassword)
	eve := apitest.NewClient(t, srv.URL)
	status, _ = apitest.Login(eve, "Eve", evePassword)
	apitest.Equal(t, "login as Eve", status, http.StatusCreated)

	const newPassword = "new-password-for-tests"
	out, errOut, err := runGrodtWithInput(t, srv.DataDir, newPassword+"\n", "reset-password", "aDaM")
	if err != nil || errOut != "" {
		t.Fatalf("grodt reset-password aDaM: %v\nstdout: %s\nstderr: %s", err, out, errOut)
	}
	if strings.Contains(out, newPassword) {
		t.Errorf("grodt reset-password printed the password: %q", out)
	}
	for _, c := range []*client{adam, adamElsewhere} {
		c.Want("GET", "/api/v1/me", nil, http.StatusUnauthorized)
	}
	eve.Want("GET", "/api/v1/me", nil, http.StatusOK)
	status, _ = apitest.Login(apitest.NewClient(t, srv.URL), "Adam", apitest.Password)
	apitest.Equal(t, "login with the old password", status, http.StatusUnauthorized)
	status, _ = apitest.Login(apitest.NewClient(t, srv.URL), "Adam", newPassword)
	apitest.Equal(t, "login with the new password", status, http.StatusCreated)
}
