package acceptance

import (
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// Per-user plugin settings: a manifest setting marked perUser is each user's own, set through
// PUT /plugins/{id}/my-settings and read by the plugin in that user's call; the installation settings neither show
// nor take it. A backup without a passphrase holds no secret setting of any user.

// getMySettings returns GET /api/v1/plugins/probe/my-settings as c's user.
func getMySettings(t *testing.T, c *client) api.PluginSettings {
	t.Helper()
	return apitest.Must[api.PluginSettings](c, "GET", "/api/v1/plugins/probe/my-settings", nil, http.StatusOK)
}

// putMySettings sends body to PUT /api/v1/plugins/probe/my-settings as c's user, and fails unless it answers 200.
func putMySettings(t *testing.T, c *client, body any) api.PluginSettings {
	t.Helper()
	return apitest.Must[api.PluginSettings](c, "PUT", "/api/v1/plugins/probe/my-settings", body, http.StatusOK)
}

func TestEachUserSetsTheirOwnPluginSettingAndASecretIsNeverReadBack(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	editManifest(t, installProbe(t, dir, "probe"), func(m map[string]any) {
		m["settings"] = map[string]any{
			"token":  map[string]any{"label": "Token", "secret": true, "perUser": true},
			"region": map[string]any{"label": "Region", "perUser": true},
		}
	})
	srv, adam := start(t)
	createUser(t, srv.DataDir, "Eve", "eve-password-for-tests")
	eve := newClientAs(t, srv, "Eve", "eve-password-for-tests")
	if p := enable(t, adam, "probe"); p.Status != "running" {
		t.Fatalf("enabling probe for Adam = %+v, want running", p)
	}
	if p := enable(t, eve, "probe"); p.Status != "running" {
		t.Fatalf("enabling probe for Eve = %+v, want running", p)
	}

	// Unset: each per-user setting is listed, and marked unset.
	want := api.PluginSettings{
		Settings: []api.PluginSetting{
			{Key: "region", Label: "Region"},
			{Key: "token", Label: "Token", Secret: true},
		},
		Providers: []api.PluginProvider{},
	}
	apitest.Equal(t, "Adam's GET my-settings", getMySettings(t, adam), want)

	// Adam's own: the plain setting shows its value, the secret only that it is set.
	want.Settings[0].Set, want.Settings[0].Value = true, new("eu")
	want.Settings[1].Set = true
	apitest.Equal(t, "Adam's PUT my-settings", putMySettings(t, adam, map[string]any{"settings": map[string]string{"region": "eu", "token": fakeKey}}), want)
	// Eve's own, with the secret left unset.
	eveWant := api.PluginSettings{
		Settings: []api.PluginSetting{
			{Key: "region", Label: "Region", Set: true, Value: new("us")},
			{Key: "token", Label: "Token", Secret: true},
		},
		Providers: []api.PluginProvider{},
	}
	apitest.Equal(t, "Eve's PUT my-settings", putMySettings(t, eve, map[string]any{"settings": map[string]string{"region": "us"}}), eveWant)
	// Each GET shows only their own, so Eve's write changed nothing of Adam's.
	apitest.Equal(t, "Adam's GET my-settings after Eve's write", getMySettings(t, adam), want)
	apitest.Equal(t, "Eve's GET my-settings", getMySettings(t, eve), eveWant)

	// The plugin reads the calling user's value: Adam's secret, and "" for Eve's unset one.
	for _, tc := range []struct {
		c        *client
		key, val string
	}{
		{adam, "region", "eu"}, {adam, "token", fakeKey}, {eve, "region", "us"}, {eve, "token", ""},
	} {
		v, _ := readSetting(t, tc.c, tc.key)
		apitest.Equal(t, "the plugin's value of "+tc.key, v, tc.val)
	}

	// The installation settings neither show nor take the per-user ones.
	settings := apitest.Must[api.PluginSettings](adam, "GET", "/api/v1/plugins/probe/settings", nil, http.StatusOK)
	wantSettings := api.PluginSettings{Settings: []api.PluginSetting{}, Providers: []api.PluginProvider{}}
	apitest.Equal(t, "GET settings as a user", settings, wantSettings)
	adam.WantInvalid(t, "PUT", "/api/v1/plugins/probe/settings", map[string]any{"settings": map[string]string{"token": "x"}},
		"settings.token", "Each user sets this setting for themselves.")
	// Limits stay set for the installation.
	eve.WantInvalid(t, "PUT", "/api/v1/plugins/probe/my-settings", map[string]any{"limits": map[string]any{"example-api": nil}},
		"limits", "Limits are set for the whole installation.")

	// The secret is in no answer.
	for _, c := range []*client{adam, eve} {
		if b := raw(t, c, "/api/v1/plugins/probe/my-settings"); strings.Contains(b, "fake-key-for-tests") {
			t.Errorf("GET my-settings shows a secret: %s", b)
		}
	}
}

// A backup without a passphrase holds no secret: no user's secret setting, nor the
// GitHub token of a plugin install, is in one, and the settings that are not secrets are as they were. A secret saved
// with the flag 0, as before migration 0004, is found too.
func TestABackupWithoutAPassphraseHoldsNoSecretSetting(t *testing.T) {
	t.Parallel()
	folder := withBackupDir(t)
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	editManifest(t, installProbe(t, dir, "probe"), func(m map[string]any) {
		m["settings"] = map[string]any{
			"apiKey": map[string]any{"label": "API key", "secret": true, "required": true},
			"region": map[string]any{"label": "Region"},
			"token":  map[string]any{"label": "Token", "secret": true, "perUser": true},
		}
	})
	// A plugin installed from a private repository, whose GitHub token is a secret as a setting is.
	const gitHubToken = "t0k-secret-for-tests"
	g := fakeGitHub(t)
	g.release("grodt-app/plugin-secret", "v1.0.0", false,
		asset{"probe-secret-v1.0.0.tar.gz", probeArchiveAs(t, "secret", "1.0.0")})
	g.private("grodt-app/plugin-secret", gitHubToken)
	srv, adam := start(t)
	createUser(t, srv.DataDir, "Eve", "eve-password-for-tests")
	eve := newClientAs(t, srv, "Eve", "eve-password-for-tests")
	enable(t, adam, "probe")
	enable(t, eve, "probe")
	putSettings(t, adam, map[string]any{"settings": map[string]string{"apiKey": fakeKey, "region": "eu"}})
	putMySettings(t, eve, map[string]any{"settings": map[string]string{"token": fakeKeyAgain}})
	p := apitest.Must[api.PluginPreview](adam, "POST", "/api/v1/plugin-installs/preview",
		api.PluginPreviewRequest{Repo: "grodt-app/plugin-secret", Tag: "v1.0.0", Token: gitHubToken}, http.StatusOK)
	apitest.Must[api.PluginInstall](adam, "POST", "/api/v1/plugin-installs", api.PluginInstallRequest{Repo: "grodt-app/plugin-secret", Tag: "v1.0.0",
		Token: gitHubToken, SHA256: p.SHA256, Password: apitest.Password}, http.StatusCreated)
	conn := openData(t, srv.DataDir)
	var sourceToken *string
	if err := conn.QueryRow(context.Background(),
		"SELECT token FROM plugin_installs WHERE plugin_id = 'secret'").Scan(&sourceToken); err != nil {
		t.Fatal(err)
	}
	if sourceToken == nil || *sourceToken != gitHubToken {
		t.Fatalf("the source install's token is %v, want the one given: the backup must have one to leave out", sourceToken)
	}

	// The settings were saved before the column that marks a secret existed, so the flag is 0: the server marks it at
	// its next scan, after this start.
	srv.stop()
	for _, table := range []string{"plugin_settings", "plugin_user_settings"} {
		if _, err := conn.Exec(context.Background(), "UPDATE "+table+" SET secret = 0"); err != nil {
			t.Fatal(err)
		}
	}
	srv = startServer(t, srv.DataDir)
	adam = newClientAs(t, srv, "Adam", apitest.Password)
	eve = newClientAs(t, srv, "Eve", "eve-password-for-tests")
	waitForPlugin(t, adam, "probe", 10*time.Second, func(p api.Plugin) bool { return p.Status == "running" })

	file := mustBackUp(t, adam, folder)
	// The database still holds both: only the copy the backup is made from leaves them out.
	v, _ := readSetting(t, adam, "apiKey")
	apitest.Equal(t, "the user's secret after the backup", v, fakeKey)
	v, _ = readSetting(t, eve, "token")
	apitest.Equal(t, "the user's secret after the backup", v, fakeKeyAgain)
	// The server flags a plugin's secrets once per manifest revision, so a sync that changes nothing runs no statement:
	// set back to 0 by hand, the flags stay 0 for two ticks while the manifest does not change.
	for _, table := range []string{"plugin_settings", "plugin_user_settings"} {
		if _, err := conn.Exec(context.Background(), "UPDATE "+table+" SET secret = 0"); err != nil {
			t.Fatal(err)
		}
	}
	apitest.Never(t, 2500*time.Millisecond, "the sync flag a secret again though its manifest did not change", func() bool {
		for _, table := range []string{"plugin_settings", "plugin_user_settings"} {
			var marked int
			if err := conn.QueryRow(context.Background(),
				"SELECT count(*) FROM "+table+" WHERE secret = 1").Scan(&marked); err != nil {
				t.Fatal(err)
			}
			if marked > 0 {
				return true
			}
		}
		return false
	})

	empty := dbtest.New(t)
	if out, errOut, err := restore(t, empty, "", file); err != nil {
		t.Fatalf("grodt restore = %v\n%s%s", err, out, errOut)
	}
	restored := openData(t, empty)
	var restoredToken *string
	if err := restored.QueryRow(context.Background(),
		"SELECT token FROM plugin_installs WHERE plugin_id = 'secret'").Scan(&restoredToken); err != nil {
		t.Fatal(err)
	}
	if restoredToken != nil {
		t.Errorf("the restored private install's token = %q, want none: the backup had no passphrase", *restoredToken)
	}
	again := startServer(t, empty)
	adamAgain := newClientAs(t, again, "Adam", apitest.Password)
	eveAgain := newClientAs(t, again, "Eve", "eve-password-for-tests")

	// The user's plain setting is as it was, and the secret is gone: the plugin needs setup again.
	got := apitest.Must[api.PluginSettings](adamAgain, "GET", "/api/v1/plugins/probe/settings", nil, http.StatusOK)
	want := []api.PluginSetting{
		{Key: "apiKey", Label: "API key", Secret: true, Required: true},
		{Key: "region", Label: "Region", Set: true, Value: new("eu")},
	}
	apitest.Equal(t, "the user's settings after the restore", got.Settings, want)
	waitForPlugin(t, adamAgain, "probe", 5*time.Second, func(p api.Plugin) bool { return p.Status == "needs_setup" })

	// So is the user's: their per-user secret is unset, and the plugin reads "" in their call.
	wantMine := []api.PluginSetting{{Key: "token", Label: "Token", Secret: true}}
	apitest.Equal(t, "Eve's settings after the restore", getMySettings(t, eveAgain).Settings, wantMine)
	v, _ = readSetting(t, adamAgain, "apiKey")
	apitest.Equal(t, "the user's secret the plugin read after the restore", v, "")
	v, _ = readSetting(t, eveAgain, "token")
	apitest.Equal(t, "Eve's secret the plugin read after the restore", v, "")
}
