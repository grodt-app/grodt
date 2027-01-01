package server

import (
	"fmt"
	"net/http"
	"net/netip"
	"slices"
	"strings"
)

// ParseTrustedProxies reads TRUSTED_PROXIES: IP addresses and CIDR ranges, separated by commas or spaces.
func ParseTrustedProxies(s string) ([]netip.Prefix, error) {
	var proxies []netip.Prefix
	for _, f := range strings.Fields(strings.ReplaceAll(s, ",", " ")) {
		if p, err := netip.ParsePrefix(f); err == nil {
			proxies = append(proxies, p.Masked())
		} else if a, err := netip.ParseAddr(f); err == nil {
			a = plain(a)
			proxies = append(proxies, netip.PrefixFrom(a, a.BitLen()))
		} else {
			return nil, fmt.Errorf("%q is neither an IP address nor a CIDR range such as 10.0.0.0/8", f)
		}
	}
	return proxies, nil
}

// plain drops what would keep an address from matching a range: an IPv4 address in IPv6 form, and an IPv6 zone.
func plain(a netip.Addr) netip.Addr { return a.Unmap().WithZone("") }

// peer is the address at the other end of the request's connection.
func peer(r *http.Request) netip.Addr {
	ap, _ := netip.ParseAddrPort(r.RemoteAddr) // net/http always sets ip:port; a failure gives the invalid address
	return plain(ap.Addr())
}

func (s *Server) trusted(a netip.Addr) bool {
	return slices.ContainsFunc(s.trustedProxies, func(p netip.Prefix) bool { return p.Contains(a) })
}

// limitAddr is an address as a per-address rate limit counts it: an IPv6 address counts with its whole /64, because one
// client may use any address in it.
func limitAddr(a netip.Addr) string {
	a = plain(a)
	if a.Is4() {
		return a.String()
	}
	return netip.PrefixFrom(a, 64).Masked().String()
}

// clientAddr is the address a request came from: the connection's, or, when that is a trusted proxy, the one it
// forwarded the request for. Each proxy appends the address it got the request from to X-Forwarded-For, so the
// entries are read from the right, past trusted proxies, to the first that is not one. Entries left of it were
// written by the client, who could put anything there.
func (s *Server) clientAddr(r *http.Request) netip.Addr {
	addr := peer(r)
	if !s.trusted(addr) {
		return addr
	}
	entries := strings.Split(strings.Join(r.Header.Values("X-Forwarded-For"), ","), ",")
	for i := len(entries) - 1; i >= 0; i-- {
		a, err := netip.ParseAddr(strings.TrimSpace(entries[i]))
		if err != nil { // no entry, or one no proxy writes: the nearest trusted hop is all that is known
			break
		}
		addr = plain(a)
		if !s.trusted(addr) {
			break
		}
	}
	return addr
}

// overHTTPS says whether the client sent the request over HTTPS: to this server, or to a trusted proxy that says so.
func (s *Server) overHTTPS(r *http.Request) bool {
	return r.TLS != nil || s.trusted(peer(r)) && r.Header.Get("X-Forwarded-Proto") == "https"
}
