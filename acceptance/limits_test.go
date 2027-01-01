package acceptance

import (
	"context"
	"fmt"
	"net/http"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// measures time: the limit is counted per real minute
func TestLoginRefusesAUsernameAfterFiveFailuresInAMinute(t *testing.T) {
	apitest.InOneWindow(t)
	setEnv(t, "TRUSTED_PROXIES", "10.0.0.0/8, 127.0.0.1")
	srv := startServer(t, dbtest.New(t))
	setUp(t, srv, apitest.NewClient(t, srv.URL))
	c := apitest.NewClient(t, srv.URL)
	c.Extra = http.Header{"X-Forwarded-For": {"203.0.113.7"}}

	// Capitals do not matter: these are five failures of one username from one address.
	for _, name := range []string{"adam", "ADAM", "Adam", "aDaM", "adaM"} {
		status, _ := apitest.Login(c, name, "wrong-password-for-tests")
		apitest.Equal(t, "a wrong password for "+name, status, http.StatusUnauthorized)
	}
	status, e := apitest.Login(c, "Adam", apitest.Password)
	apitest.CheckRateLimited(t, c, "the right password from the locked address", status, e)
	// Another address is not locked by it: five failures from one address cannot keep a user out from another.
	other := apitest.NewClient(t, srv.URL)
	other.Extra = http.Header{"X-Forwarded-For": {"203.0.113.8"}}
	status, _ = apitest.Login(other, "Adam", apitest.Password)
	apitest.Equal(t, "the right password from another address", status, http.StatusCreated)
	// Another username is not affected.
	status, _ = apitest.Login(c, "Eve", "wrong-password-for-tests")
	apitest.Equal(t, "a first failure of another username", status, http.StatusUnauthorized)
	// A username that does not exist is limited in the same way, so the limit does not tell which exist.
	for range 5 {
		apitest.Login(c, "Nobody", "wrong-password-for-tests")
	}
	status, e = apitest.Login(c, "nobody", "wrong-password-for-tests")
	apitest.CheckRateLimited(t, c, "a sixth failure of an unknown username", status, e)

	// In the next minute a successful login does not count as a failure: five more failures are still allowed.
	passAMinute(t, srv)
	status, _ = apitest.Login(c, "Adam", apitest.Password)
	apitest.Equal(t, "the right password a minute later", status, http.StatusCreated)
	for i := range 5 {
		status, _ = apitest.Login(c, "Adam", "wrong-password-for-tests")
		apitest.Equal(t, fmt.Sprintf("failure %d after a successful login", i+1), status, http.StatusUnauthorized)
	}
	status, e = apitest.Login(c, "Adam", "wrong-password-for-tests")
	apitest.CheckRateLimited(t, c, "a sixth failure after a successful login", status, e)
}

// measures time: the limit is counted per real minute
func TestLoginRefusesAUsernameAfterFiftyFailuresInAnHour(t *testing.T) {
	apitest.InOneWindow(t)
	setEnv(t, "TRUSTED_PROXIES", "10.0.0.0/8, 127.0.0.1")
	srv := startServer(t, dbtest.New(t))
	setUp(t, srv, apitest.NewClient(t, srv.URL))
	for i := range 10 {
		c := apitest.NewClient(t, srv.URL)
		c.Extra = http.Header{"X-Forwarded-For": {fmt.Sprintf("198.51.100.%d", i+1)}}
		for range 5 {
			status, _ := apitest.Login(c, "Adam", "wrong-password-for-tests")
			apitest.Equal(t, fmt.Sprintf("a wrong password from address %d", i+1), status, http.StatusUnauthorized)
		}
	}
	last := apitest.NewClient(t, srv.URL)
	last.Extra = http.Header{"X-Forwarded-For": {"198.51.100.11"}}
	status, e := apitest.Login(last, "Adam", apitest.Password)
	retryAfter, err := strconv.Atoi(last.Header.Get("Retry-After"))
	if status != http.StatusTooManyRequests || e.Error.Code != "rate_limited" || err != nil || retryAfter < 1 || retryAfter > 3600 {
		t.Errorf("the right password from an eleventh address after fifty failures = %d %+v with Retry-After %q, want 429 rate_limited within the hour",
			status, e, last.Header.Get("Retry-After"))
	}
}

// measures time: the limit is counted per real minute
func TestTheLimitCountSurvivesARestart(t *testing.T) {
	apitest.InOneWindow(t)
	a := startServer(t, dbtest.New(t))
	setUp(t, a, apitest.NewClient(t, a.URL))
	onA := apitest.NewClient(t, a.URL)
	for i := range 5 {
		status, _ := apitest.Login(onA, "adam", "wrong-password-for-tests")
		apitest.Equal(t, fmt.Sprintf("failure %d", i+1), status, http.StatusUnauthorized)
	}
	a.stop()
	b := startServer(t, a.DataDir)
	onB := apitest.NewClient(t, b.URL)
	status, e := apitest.Login(onB, "adam", apitest.Password)
	apitest.CheckRateLimited(t, onB, "the right password after five failures before the restart", status, e)
}

// measures time: the limit is counted per real minute
func TestSetupAllowsFiveRequestsAMinutePerAddress(t *testing.T) {
	apitest.InOneWindow(t)
	srv := startServer(t, dbtest.New(t))
	c := apitest.NewClient(t, srv.URL)
	for i := range 5 {
		req := api.SetupRequest{SetupCode: fmt.Sprintf("WRNG-CODE-222%d", i+2), Username: "Adam", Password: apitest.Password}
		c.Want("POST", "/api/v1/setup", req, http.StatusUnprocessableEntity)
	}
	right := api.SetupRequest{SetupCode: srv.setupCode(), Username: "Adam", Password: apitest.Password}
	var e apitest.ErrorBody
	status := c.Do("POST", "/api/v1/setup", right, &e)
	apitest.CheckRateLimited(t, c, "a sixth setup, with the right code", status, e)

	passAMinute(t, srv)
	c.Want("POST", "/api/v1/setup", right, http.StatusCreated)
}

// Without TRUSTED_PROXIES the address is the connection's, whatever the request says it forwarded.
// measures time: the limit is counted per real minute
func TestLoginAllowsTwentyRequestsAMinutePerAddressAndIgnoresAnUntrustedProxy(t *testing.T) {
	apitest.InOneWindow(t)
	srv := startServer(t, dbtest.New(t))
	setUp(t, srv, apitest.NewClient(t, srv.URL))
	c := apitest.NewClient(t, srv.URL)
	c.Extra = http.Header{"X-Forwarded-Proto": {"https"}}
	status, _ := apitest.Login(c, "Adam", apitest.Password)
	apitest.Equal(t, "login", status, http.StatusCreated)
	if k := sessionCookie(t, c); k.Secure {
		t.Errorf("a plain HTTP request that claims X-Forwarded-Proto: https got a Secure cookie")
	}
	// Requests without a password: refused before any hash, but counted.
	for i := range 19 {
		c.Extra = http.Header{"X-Forwarded-For": {fmt.Sprintf("198.51.100.%d", i)}}
		status, _ := apitest.Login(c, "Adam", "")
		apitest.Equal(t, fmt.Sprintf("request %d", i+2), status, http.StatusUnprocessableEntity)
	}
	status, e := apitest.Login(c, "Adam", apitest.Password)
	apitest.CheckRateLimited(t, c, "the 21st request from one address with another X-Forwarded-For", status, e)
}

// measures time: the limit is counted per real minute
func TestBehindATrustedProxyTheAddressAndHTTPSAreTheForwardedOnes(t *testing.T) {
	apitest.InOneWindow(t)
	setEnv(t, "TRUSTED_PROXIES", "10.0.0.0/8, 127.0.0.1")
	srv := startServer(t, dbtest.New(t))
	setUp(t, srv, apitest.NewClient(t, srv.URL))
	c := apitest.NewClient(t, srv.URL)
	c.Extra = http.Header{"X-Forwarded-For": {"203.0.113.7"}, "X-Forwarded-Proto": {"https"}}
	status, _ := apitest.Login(c, "Adam", apitest.Password)
	apitest.Equal(t, "login", status, http.StatusCreated)
	if k := sessionCookie(t, c); !k.Secure {
		t.Errorf("a request a trusted proxy got over HTTPS has a cookie that is not Secure: %q", k.String())
	}
	for i := range 19 {
		status, _ := apitest.Login(c, "Adam", "")
		apitest.Equal(t, fmt.Sprintf("request %d", i+2), status, http.StatusUnprocessableEntity)
	}
	status, e := apitest.Login(c, "Adam", "")
	apitest.CheckRateLimited(t, c, "the 21st request for 203.0.113.7", status, e)
}

// measures time: the limit is counted per real minute
func TestABadTrustedProxiesStopsTheServerAtStart(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, binary(t), "serve")
	cmd.Env = append(cmd.Environ(), "DATA_DIR="+dbtest.New(t), "TRUSTED_PROXIES=127.0.0.1, 10.0.0.0/33", "PORT=0")
	cmd.Env = append(cmd.Env, envFor(t)...)
	out, err := cmd.CombinedOutput()
	if ctx.Err() != nil || err == nil || !strings.Contains(string(out), "TRUSTED_PROXIES") || !strings.Contains(string(out), "10.0.0.0/33") {
		t.Errorf("grodt serve with TRUSTED_PROXIES=10.0.0.0/33 = %v; want it to stop at once, naming the variable and the value; output:\n%s", err, out)
	}
}
