package apitest

import (
	"net/http"
	"net/url"
	"strconv"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
)

// Login sends a login of username with password and returns the status and the answer.
func Login(c *Client, username, password string) (int, ErrorBody) {
	c.T.Helper()
	var e ErrorBody
	status := c.Do("POST", "/api/v1/session", api.LoginRequest{Username: username, Password: password}, &e)
	return status, e
}

// InOneWindow waits for a new one-minute window when little of the current one is left: the limits count per window of
// the clock, and a test that must stay in one window first calls this. At most 16 seconds, never a whole minute.
func InOneWindow(t testing.TB) {
	t.Helper()
	if s := time.Now().Second(); s >= 45 {
		time.Sleep(time.Duration(61-s) * time.Second)
	}
}

// CheckRateLimited checks that the last answer to c was 429 rate_limited with a Retry-After within the minute.
func CheckRateLimited(t testing.TB, c *Client, what string, status int, e ErrorBody) {
	t.Helper()
	retryAfter, err := strconv.Atoi(c.Header.Get("Retry-After"))
	if status != http.StatusTooManyRequests || e.Error.Code != "rate_limited" || err != nil || retryAfter < 1 || retryAfter > 60 {
		t.Errorf("%s = %d %+v with Retry-After %q, want 429 rate_limited with 1 to 60 seconds", what, status, e, c.Header.Get("Retry-After"))
	}
}

// SessionToken is the value of the session cookie c holds.
func SessionToken(t testing.TB, c *Client) string {
	t.Helper()
	u, _ := url.Parse(c.Base)
	for _, k := range c.HTTP.Jar.Cookies(u) {
		if k.Name == "grodt_session" {
			return k.Value
		}
	}
	t.Fatal("the client holds no session cookie")
	return ""
}

// PostDownload sends body to POST /api/v1/backup/download, and returns the status, headers and bytes, so that a test
// reads a file rather than JSON.
func PostDownload(t testing.TB, c *Client, body any) (int, http.Header, []byte) {
	t.Helper()
	status, raw, header, err := c.Send("POST", "/api/v1/backup/download", body)
	if err != nil {
		t.Fatal(err)
	}
	return status, header, raw
}
