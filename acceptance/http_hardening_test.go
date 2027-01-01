package acceptance

import (
	"encoding/json"
	"net/http"
	"testing"

	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// Every response, of the API and of the web app, carries nosniff and refuses to be framed.
func TestResponsesCarryNosniffAndRefuseFraming(t *testing.T) {
	t.Parallel()
	c := apitest.NewClient(t, startServer(t, dbtest.New(t)).URL)
	want := map[string]string{
		"X-Content-Type-Options":  "nosniff",
		"X-Frame-Options":         "DENY",
		"Content-Security-Policy": "default-src 'self'; img-src 'self' data:; font-src 'self' data:; object-src 'none'; base-uri 'none'; form-action 'self'; frame-ancestors 'none'",
	}
	for _, path := range []string{"/api/v1/health", "/"} {
		c.Want("GET", path, nil, http.StatusOK)
		for header, value := range want {
			apitest.Equal(t, "GET "+path+": "+header, c.Header.Get(header), value)
		}
	}
}

// A request for a name this server does not answer to is refused, against DNS rebinding; a name it knows is answered.
func TestARequestForAnUnknownNameIsRefused(t *testing.T) {
	t.Parallel()
	srv := startServer(t, dbtest.New(t))
	request := func(host string) (*http.Response, apitest.ErrorBody) {
		t.Helper()
		req, err := http.NewRequest(http.MethodGet, srv.URL+"/api/v1/health", nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = host
		resp, err := http.DefaultClient.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer resp.Body.Close()
		var e apitest.ErrorBody
		if resp.StatusCode != http.StatusOK && json.NewDecoder(resp.Body).Decode(&e) != nil {
			t.Fatalf("GET /api/v1/health with Host %s answered %d with no error body", host, resp.StatusCode)
		}
		return resp, e
	}

	resp, e := request("evil.example")
	want := "This server does not answer to the name evil.example: add its address to ORIGINS, such as https://evil.example."
	if resp.StatusCode != http.StatusMisdirectedRequest || e.Error.Code != "unknown_host" || e.Error.Message != want {
		t.Errorf("GET /api/v1/health with Host evil.example = %d %+v, want 421 unknown_host %q", resp.StatusCode, e, want)
	}

	if resp, _ := request("localhost"); resp.StatusCode != http.StatusOK {
		t.Errorf("GET /api/v1/health with Host localhost = %d, want 200", resp.StatusCode)
	}
}
