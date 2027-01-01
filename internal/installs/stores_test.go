package installs

import (
	"context"
	"reflect"
	"slices"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/installs/q"
)

// The stores of internal/installs on dbtest.Seed: one test per write of the install row, then the reads the code makes
// of them.

const testPlugin = "test.plugin"

// at is a fixed time for a written column.
var at = time.Date(2026, 11, 20, 12, 0, 0, 0, time.UTC)

// insertInstall writes the row of testPlugin, with token as its repository token.
func insertInstall(t *testing.T, d *db.DB, token *string) {
	t.Helper()
	if err := q.New().InsertInstall(context.Background(), d, q.InsertInstallParams{
		PluginID: testPlugin, Repo: "owner/repo", Tag: "v1.0.0", Version: "1.0.0", Token: token,
		ArchiveSha256: "sha-1", Revision: "rev-1"}); err != nil {
		t.Fatalf("InsertInstall: %v", err)
	}
}

// manager is a Manager of the database alone, as the reads the API makes need it.
func manager(d *db.DB) *Manager { return NewManager(Config{DB: d}) }

// rowOf returns the install of testPlugin as the API reads it, and whether it is there.
func rowOf(t *testing.T, m *Manager) (Row, bool) {
	t.Helper()
	rows, err := m.Rows(context.Background())
	if err != nil {
		t.Fatalf("Rows: %v", err)
	}
	for _, row := range rows {
		if row.PluginID == testPlugin {
			return row, true
		}
	}
	return Row{}, false
}

// TestInsertInstallWritesTheRow: the row is read back with what it was written with, and by the reads the API makes.
func TestInsertInstallWritesTheRow(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	insertInstall(t, d, nil)
	m := manager(d)
	if row, ok := rowOf(t, m); !ok || !reflect.DeepEqual(row, Row{PluginID: testPlugin, Repo: "owner/repo", Tag: "v1.0.0",
		Version: "1.0.0", TokenSet: false}) {
		t.Errorf("the row = %+v, want the install without a token", row)
	}
	revisions, err := m.Revisions(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if want := map[string]string{testPlugin: "rev-1"}; !reflect.DeepEqual(revisions, want) {
		t.Errorf("the revisions = %v, want %v", revisions, want)
	}
	sources, err := m.Sources(ctx)
	if err != nil {
		t.Fatal(err)
	}
	want := api.PluginSource{Kind: "github", Repo: new("owner/repo"), Tag: new("v1.0.0")}
	if got := sources[testPlugin]; !reflect.DeepEqual(got, want) {
		t.Errorf("the source = %+v, want %+v", got, want)
	}
}

// TestAnInstallStartsDisabled: recording an install deletes every enabling of its plugin id in the same transaction,
// leaves its settings and other plugins' enablings alone, and a failed record leaves its enablings in place.
func TestAnInstallStartsDisabled(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	dbtest.Exec(t, d, "INSERT INTO plugin_enablements (plugin_id, owner_id) VALUES ($1, $2)", testPlugin, dbtest.Adam)
	dbtest.Exec(t, d, "INSERT INTO plugin_enablements (plugin_id, owner_id) VALUES ($1, NULL)", testPlugin)
	dbtest.Exec(t, d, "INSERT INTO plugin_enablements (plugin_id, owner_id) VALUES ('other.plugin', $1)", dbtest.Adam)
	dbtest.Exec(t, d, "INSERT INTO plugin_settings (plugin_id, key, value) VALUES ($1, 'apiKey', 'secret')", testPlugin)
	m := manager(d)
	in := q.InsertInstallParams{
		PluginID: testPlugin, Repo: "owner/repo", Tag: "v1.0.0", Version: "1.0.0",
		ArchiveSha256: "sha-1", Revision: "rev-1",
	}
	if err := m.record(ctx, in); err != nil {
		t.Fatalf("record: %v", err)
	}
	if _, ok := rowOf(t, m); !ok {
		t.Error("the install row is not there after record")
	}
	if got := dbtest.Strings(t, d, "SELECT plugin_id FROM plugin_enablements ORDER BY plugin_id"); !slices.Equal(got, []string{"other.plugin"}) {
		t.Errorf("the enablements = %v, want other.plugin's alone", got)
	}
	if got := dbtest.Strings(t, d, "SELECT value FROM plugin_settings WHERE plugin_id = $1 AND key = 'apiKey'", testPlugin); !slices.Equal(got, []string{"secret"}) {
		t.Errorf("the settings = %v, want the setting kept", got)
	}
	dbtest.Exec(t, d, "INSERT INTO plugin_enablements (plugin_id, owner_id) VALUES ($1, $2)", testPlugin, dbtest.Adam)
	if err := m.record(ctx, in); err == nil {
		t.Error("record of the same id twice = nil error, want an error")
	}
	if got := dbtest.Strings(t, d, "SELECT plugin_id FROM plugin_enablements WHERE plugin_id = $1", testPlugin); !slices.Equal(got, []string{testPlugin}) {
		t.Errorf("the enablements of %s after a failed record = %v, want the one written before it", testPlugin, got)
	}
}

// TestUpdateInstallWritesTheNewVersion: the row takes the new tag, version, file and revision, and what the daily check
// found only when the update keeps it.
func TestUpdateInstallWritesTheNewVersion(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	insertInstall(t, d, nil)
	if err := q.New().RecordInstallUpdate(ctx, d, q.RecordInstallUpdateParams{LatestTag: new("v1.2.0"),
		LatestVersion: new("1.2.0"), CheckedAt: &db.Time{Time: at}, PluginID: testPlugin}); err != nil {
		t.Fatal(err)
	}
	update := func(latestTag *string) {
		t.Helper()
		var latestVersion *string
		if latestTag != nil {
			latestVersion = new("1.2.0")
		}
		if err := q.New().UpdateInstall(ctx, d, q.UpdateInstallParams{Tag: "v1.1.0", Version: "1.1.0",
			ArchiveSha256: "sha-2", Revision: "rev-2", LatestTag: latestTag, LatestVersion: latestVersion,
			UpdatedAt: db.Time{Time: at}, PluginID: testPlugin}); err != nil {
			t.Fatalf("UpdateInstall: %v", err)
		}
	}
	update(new("v1.2.0"))
	row, _ := rowOf(t, manager(d))
	if row.Tag != "v1.1.0" || row.Version != "1.1.0" || row.LatestTag == nil || *row.LatestTag != "v1.2.0" {
		t.Errorf("the updated row = %+v, want v1.1.0 installed and v1.2.0 offered", row)
	}
	update(nil) // the newest release is no longer newer than the installed version
	row, _ = rowOf(t, manager(d))
	if row.LatestTag != nil || row.LatestVersion != nil {
		t.Errorf("the row = %+v, want no newer version offered", row)
	}
}

// TestSetInstallTokenSetsAndClears: a token is stored, and an empty one removes it.
func TestSetInstallTokenSetsAndClears(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	insertInstall(t, d, nil)
	set := func(token *string) {
		t.Helper()
		if err := q.New().SetInstallToken(ctx, d, q.SetInstallTokenParams{Token: token,
			UpdatedAt: db.Time{Time: at}, PluginID: testPlugin}); err != nil {
			t.Fatalf("SetInstallToken: %v", err)
		}
	}
	set(new("ghp_token"))
	rows, err := q.New().InstallRows(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) != 1 || rows[0].Token != "ghp_token" {
		t.Errorf("the stored token = %+v, want ghp_token", rows)
	}
	set(nil)
	if row, _ := rowOf(t, manager(d)); row.TokenSet {
		t.Error("the row still has a token after one was set to none")
	}
}

// TestRecordInstallUpdateStoresTheNewest: the daily check stores the newest newer release and clears an earlier failure.
func TestRecordInstallUpdateStoresTheNewest(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	insertInstall(t, d, nil)
	if err := q.New().RecordInstallCheckError(ctx, d, q.RecordInstallCheckErrorParams{
		CheckError: new("Couldn't check for updates: not found"), CheckedAt: &db.Time{Time: at}, PluginID: testPlugin}); err != nil {
		t.Fatal(err)
	}
	if row, _ := rowOf(t, manager(d)); row.CheckError == nil || *row.CheckError != "Couldn't check for updates: not found" {
		t.Errorf("the row after a failed check = %+v, want its error", row)
	}
	if err := q.New().RecordInstallUpdate(ctx, d, q.RecordInstallUpdateParams{LatestTag: new("v1.2.0"),
		LatestVersion: new("1.2.0"), CheckedAt: &db.Time{Time: at}, PluginID: testPlugin}); err != nil {
		t.Fatal(err)
	}
	row, _ := rowOf(t, manager(d))
	if row.LatestTag == nil || *row.LatestTag != "v1.2.0" || row.LatestVersion == nil || *row.LatestVersion != "1.2.0" || row.CheckError != nil {
		t.Errorf("the row after a check = %+v, want v1.2.0 offered and no error", row)
	}
}

// TestRecordInstallRepoIDWritesOnce: a row starts without a repository number, and the first record stores it; a
// second record leaves it alone.
func TestRecordInstallRepoIDWritesOnce(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	insertInstall(t, d, nil)
	repoID := func() *int64 {
		t.Helper()
		rows, err := q.New().InstallRows(ctx, d)
		if err != nil {
			t.Fatal(err)
		}
		if len(rows) != 1 {
			t.Fatalf("InstallRows returned %d rows, want 1", len(rows))
		}
		return rows[0].RepoID
	}
	if got := repoID(); got != nil {
		t.Errorf("the new row's repo_id = %v, want none", *got)
	}
	if err := q.New().RecordInstallRepoID(ctx, d, q.RecordInstallRepoIDParams{RepoID: new(int64(7)), PluginID: testPlugin}); err != nil {
		t.Fatal(err)
	}
	if got := repoID(); got == nil || *got != 7 {
		t.Errorf("the repo_id after the first record = %v, want 7", got)
	}
	if err := q.New().RecordInstallRepoID(ctx, d, q.RecordInstallRepoIDParams{RepoID: new(int64(8)), PluginID: testPlugin}); err != nil {
		t.Fatal(err)
	}
	if got := repoID(); got == nil || *got != 7 {
		t.Errorf("the repo_id after the second record = %v, want 7", got)
	}
}

// TestDeleteInstallRemovesTheRow: removing the install removes its row, and a second removal removes none.
func TestDeleteInstallRemovesTheRow(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	insertInstall(t, d, nil)
	for _, want := range []int64{1, 0} {
		n, err := q.New().DeleteInstall(ctx, d, testPlugin)
		if err != nil || n != want {
			t.Errorf("DeleteInstall = %d, %v; want %d", n, err, want)
		}
	}
	if row, ok := rowOf(t, manager(d)); ok {
		t.Errorf("the row after its removal = %+v, want none", row)
	}
}

// TestInstallDataCountsWhatARemovalWouldDelete: the documents, their owners, the shared ones, the settings and the
// enablements of the plugin.
func TestInstallDataCountsWhatARemovalWouldDelete(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	insertInstall(t, d, nil)
	dbtest.Exec(t, d, "INSERT INTO plugin_collections (id, plugin_id, name, layout) VALUES ('c1', $1, 'Notes', '[]')", testPlugin)
	for _, c := range []struct {
		key   string
		owner any
	}{
		{"one", dbtest.Adam},
		{"two", dbtest.Adam},
		{"shared", nil},
	} {
		dbtest.Exec(t, d, "INSERT INTO plugin_documents (collection_id, owner_id, key, body) VALUES ('c1', $1, $2, '{}')", c.owner, c.key)
	}
	dbtest.Exec(t, d, "INSERT INTO plugin_settings (plugin_id, key, value) VALUES ($1, 'apiKey', 'secret')", testPlugin)
	dbtest.Exec(t, d, "INSERT INTO plugin_user_settings (plugin_id, owner_id, key, value) VALUES ($1, $2, 'theme', 'dark')",
		testPlugin, dbtest.Adam)
	dbtest.Exec(t, d, "INSERT INTO plugin_enablements (plugin_id, owner_id) VALUES ($1, $2)", testPlugin, dbtest.Adam)
	data, err := manager(d).Data(ctx, testPlugin)
	if err != nil {
		t.Fatalf("Data: %v", err)
	}
	want := api.PluginData{Documents: 2, Owners: 1, SharedDocuments: 1, Settings: 2, Enablings: 1}
	if !reflect.DeepEqual(data, want) {
		t.Errorf("Data = %+v, want %+v", data, want)
	}
}
