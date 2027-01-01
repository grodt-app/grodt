package sdk

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
)

func TestPrivateAddr(t *testing.T) {
	for _, c := range []struct {
		addr string
		want bool
	}{
		{"127.0.0.1", true},
		{"10.1.2.3", true},
		{"172.16.0.1", true},
		{"192.168.1.1", true},
		{"169.254.1.1", true},
		{"100.64.0.1", true},
		{"::1", true},
		{"fd00::1", true},
		{"fe80::1", true},
		{"0.0.0.0", true},
		{"224.0.0.1", true},
		{"8.8.8.8", false},
		{"2606:4700::1", false},
		{"::ffff:10.0.0.1", true},
	} {
		if got := privateAddr(netip.MustParseAddr(c.addr)); got != c.want {
			t.Errorf("privateAddr(%s) = %v, want %v", c.addr, got, c.want)
		}
	}
}

// HTTPClient is one client for the whole process, so that connections are reused.
func TestHTTPClientIsOneClient(t *testing.T) {
	if first, second := HTTPClient(), HTTPClient(); first != second {
		t.Error("HTTPClient returned two clients")
	}
}

// The test server listens on 127.0.0.1, a private address.
func TestHTTPClientRefusesPrivateNetworks(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, "hello")
	}))
	defer srv.Close()

	_, err := newHTTPClient(false).Get(srv.URL)
	if err == nil {
		t.Fatal("HTTPClient reached a private address")
	} else if !strings.Contains(err.Error(), "is a private address") {
		t.Errorf("HTTPClient's error is not the private-address one: %v", err)
	}

	res, err := newHTTPClient(true).Get(srv.URL)
	if err != nil {
		t.Fatalf("HTTPClient with private networks allowed: %v", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		t.Errorf("HTTPClient got %s, want 200", res.Status)
	}
}

// The servers are on 127.0.0.1: only the redirect rule is tested.
func TestHTTPClientRedirects(t *testing.T) {
	client := newHTTPClient(true)

	same := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/" {
			http.Redirect(w, r, "/final", http.StatusFound)
			return
		}
		io.WriteString(w, "done")
	}))
	defer same.Close()
	res, err := client.Get(same.URL)
	if err != nil {
		t.Fatalf("HTTPClient refused a same-host redirect: %v", err)
	}
	body, err := io.ReadAll(res.Body)
	res.Body.Close()
	if err != nil {
		t.Fatal(err)
	}
	if string(body) != "done" {
		t.Errorf("HTTPClient followed the redirect to %q, want %q", body, "done")
	}

	// localhost is another host than the server's 127.0.0.1, though it is the same machine.
	var toLocalhost string
	other := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, toLocalhost, http.StatusFound)
	}))
	defer other.Close()
	u, err := url.Parse(other.URL)
	if err != nil {
		t.Fatal(err)
	}
	toLocalhost = "http://localhost:" + u.Port()
	_, err = client.Get(other.URL)
	if err == nil {
		t.Fatal("HTTPClient followed a redirect to another host")
	} else if !strings.Contains(err.Error(), redirectRefused) {
		t.Errorf("HTTPClient's error is not the redirect one: %v", err)
	}
}
