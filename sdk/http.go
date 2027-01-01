package sdk

import (
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/netip"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"
)

// redirectRefused is the error of a redirect HTTPClient does not follow.
const redirectRefused = "sdk: a redirect to another host was refused"

// HTTPClient returns a client for the plugin's requests to outside services: it has a timeout, follows a redirect only
// within the same scheme and host, and refuses an address in the server's own network unless the manifest asks for it
// with `privateNetwork`, so that a base URL a user typed cannot make the server call a service inside it. Use it for
// every request to an address a user can set, passing the call's context to it. It is one client for the whole process,
// safe for concurrent use, so that connections are reused.
func HTTPClient() *http.Client { return httpClient() }

var httpClient = sync.OnceValue(func() *http.Client {
	return newHTTPClient(os.Getenv("GRODT_PRIVATE_NETWORK") == "1")
})

// newHTTPClient returns a client as HTTPClient does, refusing an address in the server's own network unless allowPrivate.
func newHTTPClient(allowPrivate bool) *http.Client {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	dialer := &net.Dialer{
		Timeout: 10 * time.Second,
		// The address here is the one dialled, after name resolution, so a name that resolves to a private address is
		// refused too.
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return err
			}
			ip, err := netip.ParseAddr(host)
			if err != nil {
				return err
			}
			if !allowPrivate && privateAddr(ip) {
				return fmt.Errorf("sdk: %s is a private address; this plugin is not allowed private networks", ip)
			}
			return nil
		},
	}
	transport.DialContext = dialer.DialContext
	return &http.Client{
		Timeout:   30 * time.Second,
		Transport: transport,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= 5 {
				return errors.New(redirectRefused + ": too many redirects")
			}
			prev := via[len(via)-1].URL
			if req.URL.Scheme != prev.Scheme || !strings.EqualFold(req.URL.Host, prev.Host) {
				return errors.New(redirectRefused)
			}
			return nil
		},
	}
}

// privateAddr says whether a is an address in the server's own network: loopback, private, link-local, unspecified or
// multicast, or in one of the shared ranges a home router hands out. An IPv4-mapped IPv6 address is judged as its IPv4.
func privateAddr(a netip.Addr) bool {
	a = a.Unmap()
	if !a.IsValid() {
		return false
	}
	if a.IsLoopback() || a.IsPrivate() || a.IsLinkLocalUnicast() || a.IsLinkLocalMulticast() ||
		a.IsUnspecified() || a.IsMulticast() {
		return true
	}
	return netip.MustParsePrefix("100.64.0.0/10").Contains(a)
}
