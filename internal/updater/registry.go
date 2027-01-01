package updater

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"time"
)

// maxAnswer is the most of a registry's answer that is read: a tags list or a token.
const maxAnswer = 10 << 20

// Registry reads the newest stable release tag of an image repository from its registry, the Docker Registry HTTP
// API V2 way. BaseURL names the registry's base URL, as a test's does; "" means https://<host of the image>.
// ConfigFile is the Docker config file whose credentials for the host, when it has an auth entry, are sent as Basic
// auth to obtain a pull token. HTTP may be replaced; nil means a client with a 30 s timeout.
type Registry struct {
	BaseURL    string
	ConfigFile string
	HTTP       *http.Client
}

// httpClient returns r.HTTP or a client with a 30 s timeout, as a copy whose CheckRedirect keeps every redirect on the
// scheme and host (with its port) of the first request and refuses more than 10 redirects.
func (r Registry) httpClient() *http.Client {
	c := &http.Client{Timeout: 30 * time.Second}
	if r.HTTP != nil {
		cp := *r.HTTP
		c = &cp
	}
	c.CheckRedirect = func(req *http.Request, via []*http.Request) error {
		if len(via) > 10 {
			return errors.New("stopped after 10 redirects")
		}
		first := via[0].URL
		if req.URL.Scheme != first.Scheme || req.URL.Host != first.Host {
			return errors.New("the registry redirected to another address")
		}
		return nil
	}
	return c
}

// Credentials returns the user and password the Docker config file holds for host, when it holds an auth entry for
// it. A missing file, a missing host or an entry without auth (a credsStore or credHelpers setup) means anonymous:
// ok is false.
func (r Registry) Credentials(host string) (user, password string, ok bool) {
	if r.ConfigFile == "" {
		return "", "", false
	}
	data, err := os.ReadFile(r.ConfigFile)
	if err != nil {
		return "", "", false
	}
	var cfg struct {
		Auths map[string]struct {
			Auth string `json:"auth"`
		} `json:"auths"`
	}
	if err := json.Unmarshal(data, &cfg); err != nil {
		return "", "", false
	}
	entry, ok := cfg.Auths[host]
	if !ok || entry.Auth == "" {
		return "", "", false
	}
	decoded, err := base64.StdEncoding.DecodeString(entry.Auth)
	if err != nil {
		return "", "", false
	}
	u, p, found := strings.Cut(string(decoded), ":")
	if !found {
		return "", "", false
	}
	return u, p, true
}

// NewestStable returns the highest stable tag of image, a repository without a tag such as
// "ghcr.io/grodt-app/grodt", or "" when the registry lists none.
func (r Registry) NewestStable(ctx context.Context, image string) (string, error) {
	host, repo, _ := strings.Cut(image, "/")
	base := r.BaseURL
	if base == "" {
		base = "https://" + host
	}
	base = strings.TrimSuffix(base, "/")

	token, err := r.token(ctx, base, host, repo)
	if err != nil {
		return "", err
	}

	baseURL, err := url.Parse(base)
	if err != nil {
		return "", err
	}
	next := base + "/v2/" + repo + "/tags/list?n=1000"
	best := ""
	var bestV [3]int
	pages := 0
	for next != "" {
		pages++
		if pages > 50 {
			return "", errors.New("the registry lists more than 50 pages of tags")
		}
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, next, nil)
		if err != nil {
			return "", err
		}
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		resp, err := r.httpClient().Do(req)
		if err != nil {
			return "", err
		}
		if resp.StatusCode != http.StatusOK {
			resp.Body.Close()
			return "", fmt.Errorf("the registry answered %d", resp.StatusCode)
		}
		var list struct {
			Tags []string `json:"tags"`
		}
		err = json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&list)
		link := resp.Header.Get("Link")
		resp.Body.Close()
		if err != nil {
			return "", err
		}
		for _, tag := range list.Tags {
			if !Stable(tag) {
				continue
			}
			v, ok := ParseVersion(tag)
			if !ok {
				continue
			}
			if best == "" || Newer(v, bestV) {
				best, bestV = tag, v
			}
		}
		next = ""
		if target := nextLink(link); target != "" {
			ref, err := url.Parse(target)
			if err != nil {
				return "", err
			}
			resolved := baseURL.ResolveReference(ref)
			if resolved.Scheme == baseURL.Scheme && resolved.Host == baseURL.Host {
				next = resolved.String()
			}
		}
	}
	return best, nil
}

// token returns a pull token for repo from the registry at base, with Basic auth when the Docker config file has
// credentials for host. A 404 means the registry needs no token: it returns "".
func (r Registry) token(ctx context.Context, base, host, repo string) (string, error) {
	u, err := url.Parse(base + "/token")
	if err != nil {
		return "", err
	}
	q := u.Query()
	q.Set("scope", "repository:"+repo+":pull")
	q.Set("service", host)
	u.RawQuery = q.Encode()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u.String(), nil)
	if err != nil {
		return "", err
	}
	if user, password, ok := r.Credentials(host); ok {
		req.SetBasicAuth(user, password)
	}
	resp, err := r.httpClient().Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode == http.StatusNotFound {
		return "", nil
	}
	if resp.StatusCode == http.StatusUnauthorized {
		return "", errors.New("the registry refused the Docker login: run docker login ghcr.io on the server")
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("the registry answered %d", resp.StatusCode)
	}
	var answer struct {
		Token       string `json:"token"`
		AccessToken string `json:"access_token"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, maxAnswer)).Decode(&answer); err != nil {
		return "", err
	}
	if answer.Token != "" {
		return answer.Token, nil
	}
	return answer.AccessToken, nil
}

var nextLinkRe = regexp.MustCompile(`<([^>]+)>;\s*rel="?next"?`)

// nextLink returns the target of a Link header's rel="next" entry, or "" when there is none.
func nextLink(header string) string {
	m := nextLinkRe.FindStringSubmatch(header)
	if m == nil {
		return ""
	}
	return m[1]
}
