package server

import (
	"context"
	"net/http/httptest"
	"net/netip"
	"testing"

	"github.com/grodt-app/grodt/internal/plugins"
)

// An SDK call made in a valuation cannot read account figures: the figures value the holdings again, which would call
// the valuation again.
func TestNotInValuationRefusesACallFromAValuation(t *testing.T) {
	ok := plugins.Method(func(context.Context, plugins.Caller, []byte) (any, error) { return "ok", nil })
	refused := notInValuation(ok)
	const msg = "ledger.accountFigures: not in a valuation, which the figures of an account would call again"
	for _, c := range []struct {
		name   string
		caller plugins.Caller
		want   string // "" for ok
	}{
		{"in a valuation", plugins.Caller{Handler: "kinds/bond/value"}, msg},
		{"in a route", plugins.Caller{Handler: "routes/x"}, ""},
		{"without a handler", plugins.Caller{}, ""},
	} {
		got, err := refused(context.Background(), c.caller, nil)
		if c.want != "" {
			if err == nil || err.Error() != c.want {
				t.Errorf("%s = %v, %v; want the error %q", c.name, got, err, c.want)
			}
			continue
		}
		if err != nil || got != "ok" {
			t.Errorf("%s = %v, %v; want ok and no error", c.name, got, err)
		}
	}
}

// A request's Host is a name this server answers to only when it is an IP address, has no dot, ends with .local or
// .localhost, is one of ORIGINS' hosts, or came through a trusted proxy.
func TestKnownHost(t *testing.T) {
	s := &Server{hosts: []string{"grodt.example.com"}, trustedProxies: []netip.Prefix{netip.MustParsePrefix("10.0.0.0/8")}}
	for _, c := range []struct {
		host string
		peer string // RemoteAddr; "" for httptest's own
		want bool
	}{
		{"127.0.0.1:8080", "", true},
		{"[::1]:8080", "", true},
		{"192.168.1.20", "", true},
		{"localhost:8080", "", true},
		{"grodt", "", true},
		{"pi.local", "", true},
		{"app.localhost", "", true},
		{"grodt.example.com", "", true},
		{"GRODT.example.com:443", "", true},
		{"evil.example", "", false},
		{"grodt.example.com.evil.example", "", false},
		{"evil.example", "10.1.2.3:5555", true},
	} {
		r := httptest.NewRequest("GET", "/", nil)
		r.Host = c.host
		if c.peer != "" {
			r.RemoteAddr = c.peer
		}
		if got := s.knownHost(r); got != c.want {
			t.Errorf("knownHost(%q from %q) = %t, want %t", c.host, r.RemoteAddr, got, c.want)
		}
	}
}

// An IPv4 address counts alone; an IPv6 address counts with its whole /64, which one client may rotate through.
func TestLimitAddr(t *testing.T) {
	for _, c := range []struct{ addr, want string }{
		{"203.0.113.7", "203.0.113.7"},
		{"2001:db8:1:2:3:4:5:6", "2001:db8:1:2::/64"},
		{"2001:db8:1:2:ffff::1", "2001:db8:1:2::/64"},
		{"::ffff:203.0.113.7", "203.0.113.7"},
	} {
		if got := limitAddr(plain(netip.MustParseAddr(c.addr))); got != c.want {
			t.Errorf("limitAddr(%s) = %q, want %q", c.addr, got, c.want)
		}
	}
}
