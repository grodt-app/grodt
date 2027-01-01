package installs

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

// releasesJSON is GitHub's answer to a repository's releases: four versions out of order, a draft and a tag that is
// not a version.
const releasesJSON = `[
 {"tag_name":"v0.10.0","name":"0.10.0","body":"Tenth minor","draft":false,"prerelease":false,"published_at":"2026-01-02T15:04:05Z","assets":[{"id":10,"name":"plugin.tar.gz","size":1234}]},
 {"tag_name":"v0.9.0","name":"0.9.0","body":"","draft":false,"prerelease":false,"published_at":"2026-01-01T00:00:00Z","assets":[]},
 {"tag_name":"v1.0.0-rc.1","name":"1.0.0 RC 1","body":"First candidate","draft":false,"prerelease":false,"published_at":"2026-01-03T00:00:00Z","assets":[]},
 {"tag_name":"v0.2.0","name":"0.2.0","body":"","draft":false,"prerelease":false,"published_at":"2025-12-01T00:00:00Z","assets":[]},
 {"tag_name":"v9.9.9","name":"draft","body":"","draft":true,"prerelease":false,"published_at":"2026-01-04T00:00:00Z","assets":[]},
 {"tag_name":"nightly","name":"nightly","body":"","draft":false,"prerelease":false,"published_at":"2026-01-05T00:00:00Z","assets":[]}
]`

// errMessage returns the user-facing message of err, which must be an *Error.
func errMessage(t *testing.T, err error) string {
	t.Helper()
	if err == nil {
		t.Fatal("want an error, got nil")
	}
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("error %v is not an *Error", err)
	}
	return e.Message
}

// newReleasesServer answers a repository's releases with releasesJSON, checking GitHub's headers and the token's
// header, which is wantAuth.
func newReleasesServer(t *testing.T, wantAuth string) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/grodt-app/plugin-mak/releases" {
			t.Errorf("request path %q; want /repos/grodt-app/plugin-mak/releases", r.URL.Path)
		}
		if got := r.URL.Query().Get("per_page"); got != "100" {
			t.Errorf("per_page = %q; want 100", got)
		}
		if got := r.Header.Get("Accept"); got != "application/vnd.github+json" {
			t.Errorf("Accept = %q; want application/vnd.github+json", got)
		}
		if got := r.Header.Get("X-GitHub-Api-Version"); got != "2022-11-28" {
			t.Errorf("X-GitHub-Api-Version = %q; want 2022-11-28", got)
		}
		if got := r.Header.Get("User-Agent"); got != "grodt/test" {
			t.Errorf("User-Agent = %q; want grodt/test", got)
		}
		if got := r.Header.Get("Authorization"); got != wantAuth {
			t.Errorf("Authorization = %q; want %q", got, wantAuth)
		}
		io.WriteString(w, releasesJSON)
	}))
}

func TestReleases(t *testing.T) {
	for _, c := range []struct {
		name  string
		token string
	}{
		{"with a token", "t0k"},
		{"without a token", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			wantAuth := ""
			if c.token != "" {
				wantAuth = "Bearer " + c.token
			}
			srv := newReleasesServer(t, wantAuth)
			defer srv.Close()

			client := NewClient(srv.URL, "test")
			got, err := client.Releases(context.Background(), "grodt-app", "plugin-mak", c.token)
			if err != nil {
				t.Fatalf("Releases: %v", err)
			}
			versions := make([]string, len(got))
			for i, r := range got {
				versions[i] = r.Version
			}
			want := []string{"1.0.0-rc.1", "0.10.0", "0.9.0", "0.2.0"}
			if len(versions) != len(want) {
				t.Fatalf("versions = %q; want %q", versions, want)
			}
			for i := range want {
				if versions[i] != want[i] {
					t.Fatalf("versions = %q; want %q", versions, want)
				}
			}
			if !got[0].Prerelease {
				t.Error("1.0.0-rc.1 is not a prerelease")
			}
			if r := got[1]; r.Tag != "v0.10.0" || r.Name != "0.10.0" || r.Notes != "Tenth minor" {
				t.Errorf("release = %+v; want tag v0.10.0, name 0.10.0, notes \"Tenth minor\"", r)
			}
			if r := got[1]; !r.PublishedAt.Equal(time.Date(2026, 1, 2, 15, 4, 5, 0, time.UTC)) {
				t.Errorf("PublishedAt = %v; want 2026-01-02T15:04:05Z", r.PublishedAt)
			}
			if a := got[1].Assets; len(a) != 1 || a[0] != (Asset{ID: 10, Name: "plugin.tar.gz", Size: 1234}) {
				t.Errorf("assets = %+v; want the archive", a)
			}
		})
	}
}

func TestRepoID(t *testing.T) {
	for _, c := range []struct {
		name  string
		token string
	}{
		{"with a token", "t0k"},
		{"without a token", ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			wantAuth := ""
			if c.token != "" {
				wantAuth = "Bearer " + c.token
			}
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if r.URL.Path != "/repos/grodt-app/plugin-mak" {
					t.Errorf("request path %q; want /repos/grodt-app/plugin-mak", r.URL.Path)
				}
				if got := r.Header.Get("Authorization"); got != wantAuth {
					t.Errorf("Authorization = %q; want %q", got, wantAuth)
				}
				io.WriteString(w, `{"id":42}`)
			}))
			defer srv.Close()

			client := NewClient(srv.URL, "test")
			got, err := client.RepoID(context.Background(), "grodt-app", "plugin-mak", c.token)
			if err != nil {
				t.Fatalf("RepoID: %v", err)
			}
			if got != 42 {
				t.Errorf("RepoID = %d; want 42", got)
			}
		})
	}

	tests := []struct {
		name   string
		status int
		body   string
		want   string
	}{
		{"no id", http.StatusOK, `{}`, "GitHub's answer could not be read."},
		{"zero id", http.StatusOK, `{"id":0}`, "GitHub's answer could not be read."},
		{"not found", http.StatusNotFound, `{"message":"Not Found"}`, "Not found, or the token cannot read it."},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(c.status)
				io.WriteString(w, c.body)
			}))
			defer srv.Close()

			client := NewClient(srv.URL, "test")
			_, err := client.RepoID(context.Background(), "o", "r", "")
			if got := errMessage(t, err); got != c.want {
				t.Errorf("message = %q; want %q", got, c.want)
			}
		})
	}
}

func TestReleasesErrors(t *testing.T) {
	tests := []struct {
		name   string
		status int
		header map[string]string
		want   string
	}{
		{"not found", http.StatusNotFound, nil, "Not found, or the token cannot read it."},
		{"unauthorized", http.StatusUnauthorized, nil, "GitHub refused the token."},
		{"rate limited", http.StatusForbidden, map[string]string{"X-RateLimit-Remaining": "0"}, "GitHub's rate limit is reached: try again later, or add a token."},
		{"server error", http.StatusInternalServerError, nil, "GitHub answered 500."},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				for k, v := range c.header {
					w.Header().Set(k, v)
				}
				w.WriteHeader(c.status)
			}))
			defer srv.Close()

			client := NewClient(srv.URL, "test")
			_, err := client.Releases(context.Background(), "o", "r", "")
			if got := errMessage(t, err); got != c.want {
				t.Errorf("message = %q; want %q", got, c.want)
			}
		})
	}
}

func TestReleasesBadJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		io.WriteString(w, `[{"tag_name":`)
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "test")
	_, err := c.Releases(context.Background(), "o", "r", "")
	if got := errMessage(t, err); got != "GitHub's answer could not be read." {
		t.Errorf("message = %q; want \"GitHub's answer could not be read.\"", got)
	}
}

func TestReleasesUnreachable(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {}))
	u := srv.URL
	srv.Close()

	c := NewClient(u, "test")
	_, err := c.Releases(context.Background(), "o", "r", "")
	if got := errMessage(t, err); got != "GitHub could not be reached." {
		t.Errorf("message = %q; want \"GitHub could not be reached.\"", got)
	}
	var e *Error
	if errors.As(err, &e) && e.Err == nil {
		t.Error("the underlying error is not kept for the log")
	}
}

func TestRelease(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/o/r/releases/tags/v1.2.3":
			io.WriteString(w, `{"tag_name":"v1.2.3","name":"1.2.3","body":"Notes","draft":false,"prerelease":false,"published_at":"2026-02-03T04:05:06Z","assets":[]}`)
		case "/repos/o/r/releases/tags/v2.0.0":
			io.WriteString(w, `{"tag_name":"v2.0.0","draft":true}`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "test")
	got, err := c.Release(context.Background(), "o", "r", "v1.2.3", "")
	if err != nil {
		t.Fatalf("Release: %v", err)
	}
	if got.Tag != "v1.2.3" || got.Version != "1.2.3" || got.Name != "1.2.3" || got.Notes != "Notes" {
		t.Errorf("release = %+v; want v1.2.3, 1.2.3, 1.2.3, Notes", got)
	}
	if !got.PublishedAt.Equal(time.Date(2026, 2, 3, 4, 5, 6, 0, time.UTC)) {
		t.Errorf("PublishedAt = %v; want 2026-02-03T04:05:06Z", got.PublishedAt)
	}

	for _, tag := range []string{"v2.0.0", "nightly"} {
		_, err := c.Release(context.Background(), "o", "r", tag, "")
		if got := errMessage(t, err); got != "Not found, or the token cannot read it." {
			t.Errorf("Release(%q) message = %q; want the not-found message", tag, got)
		}
	}
}

func TestDownload(t *testing.T) {
	const body = "a plugin archive"
	sum := sha256.Sum256([]byte(body))
	want := hex.EncodeToString(sum[:])

	blob := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if got := r.Header.Get("Authorization"); got != "" {
			t.Errorf("the signed URL got Authorization %q; want none", got)
		}
		io.WriteString(w, body)
	}))
	defer blob.Close()
	// The signed URL is on another host, under another name, as GitHub's is: Go drops the Authorization header only
	// when the host's name changes, not its port.
	blobURL := strings.Replace(blob.URL, "127.0.0.1", "localhost", 1)

	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/repos/o/r/releases/assets/7" {
			t.Errorf("request path %q; want /repos/o/r/releases/assets/7", r.URL.Path)
		}
		if got := r.Header.Get("Accept"); got != "application/octet-stream" {
			t.Errorf("Accept = %q; want application/octet-stream", got)
		}
		if got := r.Header.Get("Authorization"); got != "Bearer t0k" {
			t.Errorf("Authorization = %q; want Bearer t0k", got)
		}
		http.Redirect(w, r, blobURL+"/blob?sig=1", http.StatusFound)
	}))
	defer api.Close()

	c := NewClient(api.URL, "test")
	var dst bytes.Buffer
	got, err := c.Download(context.Background(), "o", "r", Asset{ID: 7, Name: "plugin.tar.gz"}, "t0k", &dst)
	if err != nil {
		t.Fatalf("Download: %v", err)
	}
	if got != want {
		t.Errorf("sha256 = %s; want %s", got, want)
	}
	if dst.String() != body {
		t.Errorf("downloaded %q; want %q", dst.String(), body)
	}
}

// zeros reads an endless run of zero bytes, so that a test can serve 256 MiB without allocating it.
type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

func TestDownloadTooLarge(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// The client stops reading at MaxArchive+1 bytes, so a failed write here is not a failure of the test.
		io.CopyN(w, zeros{}, MaxArchive+1)
	}))
	defer srv.Close()

	c := NewClient(srv.URL, "test")
	_, err := c.Download(context.Background(), "o", "r", Asset{ID: 1, Name: "plugin.tar.gz"}, "", io.Discard)
	if got := errMessage(t, err); got != "The archive is larger than 256 MB." {
		t.Errorf("message = %q; want \"The archive is larger than 256 MB.\"", got)
	}
}
