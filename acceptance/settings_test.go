package acceptance

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/apitest"
)

// Plugin settings and provider limits, through the probe's routes
// setting and take, which call the SDK's Settings().Get and Limit().Take.

// Obviously fake secrets, so that the tests can look for them where they must not be.
const (
	fakeKey      = "fake-key-for-tests-1"
	fakeKeyAgain = "fake-key-for-tests-2"
)

// readSetting calls the probe's route setting for key as c's user, and returns the value the plugin read and its pid.
func readSetting(t *testing.T, c *client, key string) (string, int) {
	t.Helper()
	out := apitest.Must[struct {
		Value string
		PID   int
	}](c, "POST", "/api/v1/plugins/probe/routes/setting", key, http.StatusOK)
	return out.Value, out.PID
}

// putSettings sends body to PUT /api/v1/plugins/probe/settings as c's user, and fails unless it answers 200.
func putSettings(t *testing.T, c *client, body any) api.PluginSettings {
	t.Helper()
	return apitest.Must[api.PluginSettings](c, "PUT", "/api/v1/plugins/probe/settings", body, http.StatusOK)
}

// raw returns the body of GET path as c's user.
func raw(t *testing.T, c *client, path string) string {
	t.Helper()
	b := apitest.Must[json.RawMessage](c, "GET", path, nil, http.StatusOK)
	return string(b)
}

func TestAUserSetsAPluginsSettingsAndASecretIsNeverReadBack(t *testing.T) {
	t.Parallel()
	setEnv(t, "LOG_LEVEL", "debug")
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	editManifest(t, installProbe(t, dir, "probe"), func(m map[string]any) {
		m["settings"] = map[string]any{
			"apiKey": map[string]any{"label": "API key", "secret": true, "required": true},
			"region": map[string]any{"label": "Region"},
		}
	})
	srv, adam := start(t)
	createUser(t, srv.DataDir, "Eve", "eve-password-for-tests")
	eve := apitest.NewClient(t, srv.URL)
	if status, _ := apitest.Login(eve, "Eve", "eve-password-for-tests"); status != http.StatusCreated {
		t.Fatalf("login as Eve = %d", status)
	}

	// A required setting unset: it needs setup, and is called all the same.
	if p := enable(t, adam, "probe"); p.Status != "needs_setup" {
		t.Fatalf("enabling probe without its API key answered %+v, want needs_setup", p)
	}
	if v, _ := readSetting(t, adam, "apiKey"); v != "" {
		t.Errorf("the plugin read the unset API key as %q, want \"\"", v)
	}
	want := api.PluginSettings{
		Settings: []api.PluginSetting{
			{Key: "apiKey", Label: "API key", Secret: true, Required: true},
			{Key: "region", Label: "Region"},
		},
		Providers: []api.PluginProvider{},
	}
	got := apitest.Must[api.PluginSettings](adam, "GET", "/api/v1/plugins/probe/settings", nil, http.StatusOK)
	apitest.Equal(t, "GET settings", got, want)

	// Set: the answer says that the secret is set, not what it is; the plain setting shows its value.
	got = putSettings(t, adam, map[string]any{"settings": map[string]string{"apiKey": fakeKey, "region": "eu"}})
	want.Settings[0].Set, want.Settings[1].Set, want.Settings[1].Value = true, true, new("eu")
	apitest.Equal(t, "PUT settings", got, want)
	if p := pluginStatus(t, adam, "probe"); p.Status != "running" {
		t.Errorf("probe with its API key set is %+v, want running", p)
	}
	v, pid := readSetting(t, adam, "apiKey")
	apitest.Equal(t, "the API key the plugin read", v, fakeKey)
	// Per installation: every user's call reads the same value.
	enable(t, eve, "probe")
	v, _ = readSetting(t, eve, "apiKey")
	apitest.Equal(t, "the API key the plugin read in Eve's call", v, fakeKey)

	// Replace: the running plugin reads the new value at once; what the body leaves out is kept.
	got = putSettings(t, adam, map[string]any{"settings": map[string]string{"apiKey": fakeKeyAgain}})
	apitest.Equal(t, "replacing the API key", got, want)
	if v, after := readSetting(t, adam, "apiKey"); v != fakeKeyAgain || after != pid {
		t.Errorf("after replacing it the plugin read the API key as %q in process %d, want the new one in the same %d", v, after, pid)
	}
	v, _ = readSetting(t, adam, "region")
	apitest.Equal(t, "the region the body left out", v, "eu")

	// Never read back: not in any answer, nor in the server's log.
	for _, path := range []string{"/api/v1/plugins/probe/settings", "/api/v1/plugins"} {
		if b := raw(t, adam, path); strings.Contains(b, "fake-key-for-tests") {
			t.Errorf("GET %s shows the secret: %s", path, b)
		}
	}
	status, _, e := apitest.Call[api.ErrorDetail](adam, "PUT", "/api/v1/plugins/probe/settings", map[string]any{"settings": map[string]string{"apiKey": fakeKey, "nope": "x"}})
	if status != http.StatusUnprocessableEntity || e.Fields["settings.nope"] == "" || strings.Contains(e.Message+e.Fields["settings.nope"], "fake-key") {
		t.Errorf("a setting the manifest does not declare = %d %+v, want 422 on settings.nope", status, e)
	}
	if v, _ := readSetting(t, adam, "apiKey"); v != fakeKeyAgain {
		t.Errorf("a refused update changed the API key to %q", v)
	}
	plugErr := apitest.Must[apitest.ErrorBody](adam, "POST", "/api/v1/plugins/probe/routes/setting", "undeclared", http.StatusBadGateway)
	if !strings.Contains(plugErr.Error.Message, `the manifest declares no setting "undeclared"`) {
		t.Errorf("reading a setting the manifest does not declare = %+v, want 502 saying so", plugErr)
	}

	// The empty string unsets: it needs setup again.
	got = putSettings(t, adam, map[string]any{"settings": map[string]string{"apiKey": ""}})
	if s := got.Settings[0]; s.Set || s.Value != nil {
		t.Errorf("the API key after setting it to \"\" = %+v, want unset", s)
	}
	if p := pluginStatus(t, eve, "probe"); p.Status != "needs_setup" {
		t.Errorf("probe without its API key again is %+v, want needs_setup", p)
	}
	v, _ = readSetting(t, adam, "apiKey")
	apitest.Equal(t, "the API key the plugin read once unset", v, "")
	if out := srv.output(); strings.Contains(out, "fake-key-for-tests") {
		t.Errorf("the server's log holds the secret:\n%s", out)
	}
}

// takeFrom calls the probe's route take for provider as c's user.
func takeFrom(t *testing.T, c *client, provider string) (ok bool, retryAt time.Time) {
	t.Helper()
	out := apitest.Must[struct {
		OK      bool
		RetryAt time.Time
	}](c, "POST", "/api/v1/plugins/probe/routes/take", provider, http.StatusOK)
	return out.OK, out.RetryAt
}

func TestAProviderLimitIsSharedByEveryCallAndSurvivesARestartAndAUserChangesIt(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	setEnv(t, "PLUGINS_DIR", dir)
	editManifest(t, installProbe(t, dir, "probe"), func(m map[string]any) {
		m["providers"] = map[string]any{"example-api": map[string]any{"perDay": 2}}
	})
	one, adam := start(t)
	enable(t, adam, "probe")

	// Two requests a day: one before the restart, one after it, which still counts the first; the third waits for the
	// next UTC day.
	if ok, _ := takeFrom(t, adam, "example-api"); !ok {
		t.Fatal("the first take was refused")
	}
	one.stop()
	two := startServer(t, one.DataDir)
	adam = newClientAs(t, two, "Adam", apitest.Password)
	waitForPlugin(t, adam, "probe", 5*time.Second, func(p api.Plugin) bool { return p.Status == "running" })
	if ok, _ := takeFrom(t, adam, "example-api"); !ok {
		t.Fatal("the second take, after the restart, was refused")
	}
	tomorrow := time.Now().UTC().Truncate(24 * time.Hour).Add(24 * time.Hour)
	if ok, at := takeFrom(t, adam, "example-api"); ok || !at.Equal(tomorrow) {
		t.Errorf("the third take = %v, retry at %v; want refused until %v", ok, at, tomorrow)
	}

	// A user raises the limit: one more, and a refused take did not count.
	got := putSettings(t, adam, map[string]any{"limits": map[string]any{"example-api": map[string]any{"perDay": 3}}})
	want := []api.PluginProvider{{Name: "example-api", Default: api.ProviderLimits{PerDay: new(2)}, Override: &api.ProviderLimits{PerDay: new(3)}}}
	apitest.Equal(t, "setting the limit", got.Providers, want)
	if ok, _ := takeFrom(t, adam, "example-api"); !ok {
		t.Error("a take within the raised limit was refused")
	}
	if ok, _ := takeFrom(t, adam, "example-api"); ok {
		t.Error("a take over the raised limit was allowed")
	}

	// Each number is overridden on its own: one a minute leaves the day at the manifest's 2, already reached.
	got = putSettings(t, adam, map[string]any{"limits": map[string]any{"example-api": map[string]any{"perMinute": 1}}})
	if o := got.Providers[0].Override; o == nil || o.PerMinute == nil || *o.PerMinute != 1 || o.PerDay != nil {
		t.Errorf("overriding only the minute answered %+v, want 1 a minute and the day left to the manifest", o)
	}
	if ok, at := takeFrom(t, adam, "example-api"); ok || !at.Equal(tomorrow) {
		t.Errorf("a take with only the minute overridden = %v, retry at %v; want refused by the manifest's 2 a day until %v", ok, at, tomorrow)
	}

	// One a minute with room in the day: refused until the next minute.
	if s := time.Now().Second(); s >= 57 { // both takes in the same minute
		time.Sleep(time.Duration(61-s) * time.Second)
	}
	putSettings(t, adam, map[string]any{"limits": map[string]any{"example-api": map[string]any{"perMinute": 1, "perDay": 10}}})
	if ok, _ := takeFrom(t, adam, "example-api"); !ok {
		t.Error("the first take of the minute was refused")
	}
	next := time.Now().UTC().Truncate(time.Minute).Add(time.Minute)
	if ok, at := takeFrom(t, adam, "example-api"); ok || !at.Equal(next) {
		t.Errorf("the second take of the minute = %v, retry at %v; want refused until %v", ok, at, next)
	}
	// The minute's override cleared: back to the manifest's, which has no limit a minute.
	putSettings(t, adam, map[string]any{"limits": map[string]any{"example-api": map[string]any{"perDay": 10}}})
	if ok, _ := takeFrom(t, adam, "example-api"); !ok {
		t.Error("a take with the minute's override cleared was refused")
	}

	// Removing the override: back to the manifest's 2 a day.
	got = putSettings(t, adam, map[string]any{"limits": map[string]any{"example-api": nil}})
	apitest.Equal(t, "removing the override", got.Providers[0].Override, nil)
	if ok, at := takeFrom(t, adam, "example-api"); ok || !at.Equal(tomorrow) {
		t.Errorf("a take after removing the override = %v, retry at %v; want refused until %v", ok, at, tomorrow)
	}
	// A limit below 1 is refused.
	adam.WantInvalid(t, "PUT", "/api/v1/plugins/probe/settings",
		map[string]any{"limits": map[string]any{"example-api": map[string]any{"perMinute": 0}}}, "limits.example-api.perMinute")
	status, _, e := apitest.Call[api.ErrorDetail](adam, "POST", "/api/v1/plugins/probe/routes/take", "undeclared")
	if status != http.StatusBadGateway || !strings.Contains(e.Message, `the manifest declares no provider "undeclared"`) {
		t.Errorf("taking from a provider the manifest does not declare = %d %+v, want 502 saying so", status, e)
	}
}
