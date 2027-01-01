package installs

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/installs/q"
	"github.com/grodt-app/grodt/internal/jobs"
)

// newRepoServer answers GitHub's repository and releases for owner/repo, with the repository number id a test sets
// and one newer release v1.1.0.
func newRepoServer(t *testing.T, id int64) *httptest.Server {
	t.Helper()
	return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/repos/owner/repo":
			fmt.Fprintf(w, `{"id":%d}`, id)
		case "/repos/owner/repo/releases":
			io.WriteString(w, `[{"tag_name":"v1.1.0","name":"1.1.0","body":"","draft":false,"prerelease":false,"published_at":"2026-01-02T15:04:05Z","assets":[]}]`)
		default:
			t.Errorf("unexpected request %s", r.URL.Path)
			http.NotFound(w, r)
		}
	}))
}

// repoManager returns a Manager of a fresh database and the fake server.
func repoManager(t *testing.T, srv *httptest.Server) *Manager {
	t.Helper()
	return NewManager(Config{DB: dbtest.Seed(t), Client: NewClient(srv.URL, "test")})
}

// insertInstallWithRepoID writes an install row of the plugin id, from owner/repo, with the repository number.
func insertInstallWithRepoID(t *testing.T, m *Manager, id string, repoID *int64) {
	t.Helper()
	if err := q.New().InsertInstall(context.Background(), m.db, q.InsertInstallParams{
		PluginID: id, Repo: "owner/repo", Tag: "v1.0.0", Version: "1.0.0",
		ArchiveSha256: "sha-1", Revision: "rev-1", RepoID: repoID}); err != nil {
		t.Fatalf("InsertInstall: %v", err)
	}
}

// errField returns the request field of err, which must be an *Error.
func errField(t *testing.T, err error) string {
	t.Helper()
	var e *Error
	if !errors.As(err, &e) {
		t.Fatalf("error %v is not an *Error", err)
	}
	return e.Field
}

// storedRepoID returns the repository number of the plugin id's install row.
func storedRepoID(t *testing.T, m *Manager, id string) *int64 {
	t.Helper()
	rows, err := q.New().InstallRows(context.Background(), m.db)
	if err != nil {
		t.Fatal(err)
	}
	for _, row := range rows {
		if row.PluginID == id {
			return row.RepoID
		}
	}
	t.Fatalf("no install row for %s", id)
	return nil
}

const anotherRepoMessage = "owner/repo on GitHub is no longer the repository this plugin was installed from. " +
	"To go on, remove the plugin and install it again from a repository you trust."

// TestCheckUpdatesStoresTheRepoID: an install from before the column learns its repository number at its next check,
// and the check still offers the newer release.
func TestCheckUpdatesStoresTheRepoID(t *testing.T) {
	t.Parallel()
	srv := newRepoServer(t, 4242)
	defer srv.Close()
	m := repoManager(t, srv)
	insertInstall(t, m.db, nil)
	if _, err := m.CheckUpdates(context.Background(), jobs.Call{}); err != nil {
		t.Fatalf("CheckUpdates: %v", err)
	}
	if got := storedRepoID(t, m, testPlugin); got == nil || *got != 4242 {
		t.Errorf("the stored repo_id = %v, want 4242", got)
	}
	row, ok := rowOf(t, m)
	if !ok || row.LatestTag == nil || *row.LatestTag != "v1.1.0" || row.CheckError != nil {
		t.Errorf("the row after the check = %+v, want v1.1.0 offered and no error", row)
	}
}

// TestUpdateReleasesAcceptsTheSameRepoID: a repository with the number the row stored lists its newer releases.
func TestUpdateReleasesAcceptsTheSameRepoID(t *testing.T) {
	t.Parallel()
	srv := newRepoServer(t, 4242)
	defer srv.Close()
	m := repoManager(t, srv)
	insertInstallWithRepoID(t, m, testPlugin, new(int64(4242)))
	got, err := m.UpdateReleases(context.Background(), testPlugin)
	if err != nil {
		t.Fatalf("UpdateReleases: %v", err)
	}
	if len(got.Releases) != 1 || got.Releases[0].Tag != "v1.1.0" {
		t.Errorf("the newer releases = %+v, want v1.1.0 only", got.Releases)
	}
}

// TestAnUpdateIsRefusedForAnotherRepoID: when the name leads to another repository, listing newer releases, previewing
// an update and updating are refused, and the daily check records the message and keeps the stored number.
func TestAnUpdateIsRefusedForAnotherRepoID(t *testing.T) {
	t.Parallel()
	srv := newRepoServer(t, 4242)
	defer srv.Close()
	m := repoManager(t, srv)
	insertInstallWithRepoID(t, m, testPlugin, new(int64(7)))
	ctx := context.Background()

	_, err := m.UpdateReleases(ctx, testPlugin)
	if got := errMessage(t, err); got != anotherRepoMessage {
		t.Errorf("UpdateReleases message = %q; want %q", got, anotherRepoMessage)
	}
	if got := errField(t, err); got != "repo" {
		t.Errorf("UpdateReleases field = %q; want repo", got)
	}
	_, err = m.UpdatePreview(ctx, testPlugin, api.PluginUpdateRequest{Tag: "v1.1.0"})
	if got := errMessage(t, err); got != anotherRepoMessage {
		t.Errorf("UpdatePreview message = %q; want %q", got, anotherRepoMessage)
	}
	if got := errField(t, err); got != "tag" {
		t.Errorf("UpdatePreview field = %q; want tag", got)
	}
	_, err = m.Update(ctx, testPlugin, api.PluginUpdateInstallRequest{Tag: "v1.1.0", SHA256: "sha"})
	if got := errMessage(t, err); got != anotherRepoMessage {
		t.Errorf("Update message = %q; want %q", got, anotherRepoMessage)
	}
	if got := errField(t, err); got != "tag" {
		t.Errorf("Update field = %q; want tag", got)
	}

	if _, err := m.CheckUpdates(ctx, jobs.Call{}); err != nil {
		t.Fatalf("CheckUpdates: %v", err)
	}
	row, _ := rowOf(t, m)
	if row.CheckError == nil || *row.CheckError != "Couldn't check for updates: "+anotherRepoMessage {
		t.Errorf("the row's check error = %v, want the refusal", row.CheckError)
	}
	if row.LatestTag != nil {
		t.Errorf("the row offers %q, want no newer release", *row.LatestTag)
	}
	if got := storedRepoID(t, m, testPlugin); got == nil || *got != 7 {
		t.Errorf("the stored repo_id = %v, want 7 unchanged", got)
	}
}

// TestCheckUpdatesGoesOnAfterARefusedRepoID: a refused install records its error and the check goes on with the next
// plugin, offering its newer release.
func TestCheckUpdatesGoesOnAfterARefusedRepoID(t *testing.T) {
	t.Parallel()
	srv := newRepoServer(t, 4242)
	defer srv.Close()
	m := repoManager(t, srv)
	insertInstallWithRepoID(t, m, "a.plugin", new(int64(7)))
	insertInstallWithRepoID(t, m, "b.plugin", new(int64(4242)))
	if _, err := m.CheckUpdates(context.Background(), jobs.Call{}); err != nil {
		t.Fatalf("CheckUpdates: %v", err)
	}
	rows, err := m.Rows(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	found := map[string]Row{}
	for _, row := range rows {
		found[row.PluginID] = row
	}
	if a := found["a.plugin"]; a.LatestTag != nil || a.CheckError == nil || *a.CheckError != "Couldn't check for updates: "+anotherRepoMessage {
		t.Errorf("a.plugin's row = %+v, want the refusal and no newer release", a)
	}
	if b := found["b.plugin"]; b.LatestTag == nil || *b.LatestTag != "v1.1.0" || b.LatestVersion == nil || *b.LatestVersion != "1.1.0" || b.CheckError != nil {
		t.Errorf("b.plugin's row = %+v, want v1.1.0 offered and no error", b)
	}
}
