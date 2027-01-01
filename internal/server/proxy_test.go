package server

import (
	"crypto/tls"
	"fmt"
	"net/http/httptest"
	"testing"
)

func TestParseTrustedProxies(t *testing.T) {
	for _, c := range []struct{ in, want string }{
		{"", "[]"},
		{"127.0.0.1", "[127.0.0.1/32]"},
		{"10.1.2.3/8, ::1 fd00::/8,192.168.68.0/24", "[10.0.0.0/8 ::1/128 fd00::/8 192.168.68.0/24]"},
		{"::ffff:127.0.0.1", "[127.0.0.1/32]"},
		{"fe80::1%eth0", "[fe80::1/128]"},
	} {
		got, err := ParseTrustedProxies(c.in)
		if err != nil || fmt.Sprint(got) != c.want {
			t.Errorf("ParseTrustedProxies(%q) = %v, %v; want %s", c.in, got, err, c.want)
		}
	}
	for _, bad := range []string{"localhost", "10.0.0.0/33", "10.0.0", "10.0.0.0/8;", "*"} {
		if got, err := ParseTrustedProxies("127.0.0.1, " + bad); err == nil {
			t.Errorf("ParseTrustedProxies accepted %q as %v", bad, got)
		}
	}
}

func TestTheClientAddressIsForwardedOnlyByATrustedProxy(t *testing.T) {
	proxies, err := ParseTrustedProxies("127.0.0.1, 10.0.0.0/8")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{trustedProxies: proxies}
	for _, c := range []struct {
		peer      string
		forwarded []string // X-Forwarded-For lines
		want      string
	}{
		{"203.0.113.1:5000", nil, "203.0.113.1"},
		{"203.0.113.1:5000", []string{"198.51.100.1"}, "203.0.113.1"}, // an untrusted peer
		{"127.0.0.1:5000", nil, "127.0.0.1"},
		{"127.0.0.1:5000", []string{"198.51.100.1"}, "198.51.100.1"},
		{"[::ffff:127.0.0.1]:5000", []string{" 198.51.100.1 "}, "198.51.100.1"},
		{"127.0.0.1:5000", []string{"2001:db8::1"}, "2001:db8::1"},
		// Entries left of the first untrusted one from the right are the client's own, and ignored.
		{"127.0.0.1:5000", []string{"192.0.2.66, 198.51.100.1"}, "198.51.100.1"},
		{"127.0.0.1:5000", []string{"192.0.2.66", "198.51.100.1, 10.0.0.5"}, "198.51.100.1"},
		// Only trusted proxies: the farthest.
		{"127.0.0.1:5000", []string{"10.0.0.7, 10.0.0.5"}, "10.0.0.7"},
		// Something no proxy writes: the nearest trusted hop.
		{"127.0.0.1:5000", []string{"198.51.100.1, unknown"}, "127.0.0.1"},
		{"127.0.0.1:5000", []string{"198.51.100.1, 10.0.0.5:80"}, "127.0.0.1"},
		{"127.0.0.1:5000", []string{""}, "127.0.0.1"},
	} {
		r := httptest.NewRequest("POST", "/", nil)
		r.RemoteAddr = c.peer
		r.Header["X-Forwarded-For"] = c.forwarded
		if got := s.clientAddr(r).String(); got != c.want {
			t.Errorf("from %s with X-Forwarded-For %q: %s, want %s", c.peer, c.forwarded, got, c.want)
		}
	}
}

func TestOnlyATrustedProxySaysARequestCameOverHTTPS(t *testing.T) {
	proxies, err := ParseTrustedProxies("127.0.0.1")
	if err != nil {
		t.Fatal(err)
	}
	s := &Server{trustedProxies: proxies}
	for _, c := range []struct {
		peer, proto string
		tls         bool
		want        bool
	}{
		{"127.0.0.1:5000", "", false, false},
		{"127.0.0.1:5000", "http", false, false},
		{"127.0.0.1:5000", "https", false, true},
		{"203.0.113.1:5000", "https", false, false},
		{"203.0.113.1:5000", "", true, true},
	} {
		r := httptest.NewRequest("POST", "/", nil)
		r.RemoteAddr = c.peer
		r.Header.Set("X-Forwarded-Proto", c.proto)
		if c.tls {
			r.TLS = &tls.ConnectionState{}
		}
		if got := s.overHTTPS(r); got != c.want {
			t.Errorf("from %s with X-Forwarded-Proto %q and TLS %v: %v, want %v", c.peer, c.proto, c.tls, got, c.want)
		}
	}
}
