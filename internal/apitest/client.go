// Package apitest is the HTTP client the tests share, and an in-process Grodt server for the tests that need no
// binary.
package apitest

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/cookiejar"
	"reflect"
	"strconv"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
)

// pollInterval is how often Eventually and Never ask their check.
const pollInterval = 50 * time.Millisecond

// ErrorBody is the answer of a status that is not the route's own: one error detail, the only error type of the
// tests.
type ErrorBody struct {
	Error api.ErrorDetail `json:"error"`
}

// Client is a JSON HTTP client for one server. It keeps cookies and sends an Origin header matching the server, as a
// browser would.
type Client struct {
	T      testing.TB
	Base   string
	HTTP   *http.Client
	Extra  http.Header // added to every request, e.g. X-Forwarded-For
	Header http.Header // of the last response
}

// NewClient returns a client of the server at base.
func NewClient(t testing.TB, base string) *Client {
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	return &Client{T: t, Base: base, HTTP: &http.Client{Jar: jar}}
}

// Send sends body (if not nil) as JSON to path, with a JSON content type on every write, and returns the answer's
// status, bytes and headers. Unlike Do, it does not fail the test, so that a test can call it from a goroutine of its
// own or read raw bytes.
func (c *Client) Send(method, path string, body any) (status int, raw []byte, header http.Header, err error) {
	var reqBody io.Reader
	if body != nil {
		b, err := json.Marshal(body)
		if err != nil {
			return 0, nil, nil, err
		}
		reqBody = bytes.NewReader(b)
	}
	req, err := http.NewRequest(method, c.Base+path, reqBody)
	if err != nil {
		return 0, nil, nil, err
	}
	for k, v := range c.Extra {
		req.Header[k] = v
	}
	req.Header.Set("Origin", c.Base)
	if body != nil || method != http.MethodGet {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, nil, nil, fmt.Errorf("%s %s: %w", method, path, err)
	}
	defer resp.Body.Close()
	if raw, err = io.ReadAll(resp.Body); err != nil {
		return 0, nil, nil, fmt.Errorf("%s %s: reading the %d answer: %w", method, path, resp.StatusCode, err)
	}
	return resp.StatusCode, raw, resp.Header, nil
}

// Do sends body (if not nil) as JSON to path, with a JSON content type on every write, decodes a response body into
// out (if not nil), and returns the status code. Transport and decoding errors fail the test.
func (c *Client) Do(method, path string, body, out any) int {
	c.T.Helper()
	status, raw, header, err := c.Send(method, path, body)
	if err != nil {
		c.T.Fatalf("%v", err)
	}
	c.Header = header
	if out != nil {
		if err := json.Unmarshal(raw, out); err != nil {
			c.T.Fatalf("%s %s: decoding the %d response: %v", method, path, status, err)
		}
	}
	return status
}

// Call sends method to path with body and reads the answer as T: the body on a 2xx, the error on any other status.
func Call[T any](c *Client, method, path string, body any) (status int, out T, detail api.ErrorDetail) {
	status, raw, _, err := c.Send(method, path, body)
	if err != nil {
		c.T.Fatalf("%v", err)
	}
	if status < 200 || status >= 300 {
		var e ErrorBody
		if err := json.Unmarshal(raw, &e); err != nil {
			c.T.Fatalf("%s %s: reading the %d answer %q: %v", method, path, status, raw, err)
		}
		return status, out, e.Error
	}
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &out); err != nil {
			c.T.Fatalf("%s %s: decoding the %d answer: %v", method, path, status, err)
		}
	}
	return status, out, detail
}

// Must sends method to path with body, fails the test unless the answer is status, and returns the answer read as T.
// It keeps the answer's headers in c.Header, as Do does.
func Must[T any](c *Client, method, path string, body any, status int) T {
	c.T.Helper()
	got, raw, header, err := c.Send(method, path, body)
	if err != nil {
		c.T.Fatalf("%v", err)
	}
	c.Header = header
	if got != status {
		c.T.Fatalf("%s %s %v = %d %s, want %d", method, path, body, got, raw, status)
	}
	var out T
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &out); err != nil {
			c.T.Fatalf("%s %s: decoding the %d answer: %v", method, path, got, err)
		}
	}
	return out
}

// Want is Must for an answer whose body the test ignores (a 204, a 200 it does not read). It keeps the answer's
// headers in c.Header, as Do does.
func (c *Client) Want(method, path string, body any, status int) {
	c.T.Helper()
	got, raw, header, err := c.Send(method, path, body)
	if err != nil {
		c.T.Fatalf("%v", err)
	}
	c.Header = header
	if got != status {
		c.T.Fatalf("%s %s %v = %d %s, want %d", method, path, body, got, raw, status)
	}
}

// WantError checks that method path with body answers status with code, and, when field is not "", a message for that
// field, and, when one is given, the exact message.
func (c *Client) WantError(t testing.TB, method, path string, body any, status int, code, field string, message ...string) {
	t.Helper()
	var e ErrorBody
	got := c.Do(method, path, body, &e)
	ok := got == status && e.Error.Code == code && (field == "" || e.Error.Fields[field] != "")
	if len(message) > 0 && e.Error.Message != message[0] {
		ok = false
	}
	if !ok {
		want := fmt.Sprintf("%d %s", status, code)
		if field != "" {
			want += " on field " + strconv.Quote(field)
		}
		if len(message) > 0 {
			want += " with message " + strconv.Quote(message[0])
		}
		t.Errorf("%s %s %v = %d %+v, want %s", method, path, body, got, e, want)
	}
}

// WantInvalid is WantError for a 422 validation_failed whose message field is field, and, when one is given, whose
// field message is exactly message.
func (c *Client) WantInvalid(t testing.TB, method, path string, body any, field string, message ...string) {
	t.Helper()
	var e ErrorBody
	got := c.Do(method, path, body, &e)
	ok := got == http.StatusUnprocessableEntity && e.Error.Code == "validation_failed" && e.Error.Fields[field] != ""
	if len(message) > 0 && e.Error.Fields[field] != message[0] {
		ok = false
	}
	if !ok {
		want := `422 validation_failed on field "` + field + `"`
		if len(message) > 0 {
			want += " with message " + strconv.Quote(message[0])
		}
		t.Errorf("%s %s %v = %d %+v, want %s", method, path, body, got, e, want)
	}
}

// Equal fails the test, without stopping it, when got is not want.
func Equal[V any](t testing.TB, what string, got, want V) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Errorf("%s = %+v, want %+v", what, got, want)
	}
}

// Eventually asks check every 50 ms until it says ok, and fails the test when within has passed without it. what
// names what is expected, and seen says what the last check saw, so that a failure says both.
func Eventually(t testing.TB, within time.Duration, what string, check func() (ok bool, seen string)) {
	t.Helper()
	var seen string
	for deadline := time.Now().Add(within); ; time.Sleep(pollInterval) {
		var ok bool
		if ok, seen = check(); ok {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s: not within %s; last seen: %s", what, within, seen)
		}
	}
}

// Never asks check every 50 ms for during, and fails the test when it says yes: what names what must not happen.
func Never(t testing.TB, during time.Duration, what string, check func() bool) {
	t.Helper()
	for deadline := time.Now().Add(during); time.Now().Before(deadline); time.Sleep(pollInterval) {
		if check() {
			t.Fatalf("%s: it happened", what)
		}
	}
}
