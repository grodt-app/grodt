package plugins

import (
	"context"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/sdk"
)

// settingsManifest is the manifest of the settings tests' plugin p: apiKey and region are installation settings, apiKey
// a secret and required one, and mine and token are the ones each user sets for themselves, token a secret.
func settingsManifest() *sdk.Manifest {
	return &sdk.Manifest{
		ID: "p", Name: "P", Version: "1.0.0", APIVersion: 2,
		Settings: map[string]sdk.Setting{
			"apiKey": {Label: "API key", Secret: new(true), Required: new(true)},
			"region": {Label: "Region"},
			"mine":   {Label: "Mine", PerUser: new(true)},
			"token":  {Label: "Token", Secret: new(true), PerUser: new(true)},
		},
		Providers: map[string]sdk.Provider{"x": {PerMinute: new(5)}},
	}
}

func TestCheckSettings(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a", maxSettingLength+1)
	atMost := "Must be at most 4096 bytes."
	for _, c := range []struct {
		name string
		req  api.PluginSettingsUpdate
		want map[string]string
	}{
		{"nothing sent", api.PluginSettingsUpdate{}, map[string]string{}},
		{"a setting and a limit the manifest declares", api.PluginSettingsUpdate{
			Settings: map[string]string{"region": "eu"}, Limits: map[string]*api.ProviderLimits{"x": {PerDay: new(3)}}},
			map[string]string{}},
		{"a setting the manifest does not declare", api.PluginSettingsUpdate{
			Settings: map[string]string{"nope": "x"}},
			map[string]string{"settings.nope": "This plugin has no such setting."}},
		{"a per-user setting at the installation route", api.PluginSettingsUpdate{
			Settings: map[string]string{"mine": "x"}},
			map[string]string{"settings.mine": "Each user sets this setting for themselves."}},
		{"a value over the length", api.PluginSettingsUpdate{
			Settings: map[string]string{"region": long}},
			map[string]string{"settings.region": atMost}},
		{"a value with a NUL character", api.PluginSettingsUpdate{
			Settings: map[string]string{"region": "a\x00b"}},
			map[string]string{"settings.region": "Must not contain a NUL character."}},
		{"a provider the manifest does not declare", api.PluginSettingsUpdate{
			Limits: map[string]*api.ProviderLimits{"nope": {PerDay: new(3)}}},
			map[string]string{"limits.nope": "This plugin has no such provider."}},
		{"no limit at all is the manifest's own", api.PluginSettingsUpdate{
			Limits: map[string]*api.ProviderLimits{"x": nil}},
			map[string]string{}},
		{"a limit under one", api.PluginSettingsUpdate{
			Limits: map[string]*api.ProviderLimits{"x": {PerMinute: new(0)}}},
			map[string]string{"limits.x.perMinute": "Must be at least 1, or null for the plugin's own limit."}},
		{"a day limit under one", api.PluginSettingsUpdate{
			Limits: map[string]*api.ProviderLimits{"x": {PerDay: new(0)}}},
			map[string]string{"limits.x.perDay": "Must be at least 1, or null for the plugin's own limit."}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := CheckSettings(settingsManifest(), c.req); !maps.Equal(got, c.want) {
				t.Errorf("CheckSettings = %v, want %v", got, c.want)
			}
		})
	}
}

func TestCheckUserSettings(t *testing.T) {
	t.Parallel()
	long := strings.Repeat("a", maxSettingLength+1)
	for _, c := range []struct {
		name string
		req  api.PluginSettingsUpdate
		want map[string]string
	}{
		{"nothing sent", api.PluginSettingsUpdate{}, map[string]string{}},
		{"a setting each user sets for themselves", api.PluginSettingsUpdate{
			Settings: map[string]string{"mine": "x"}}, map[string]string{}},
		{"a secret each user sets for themselves", api.PluginSettingsUpdate{
			Settings: map[string]string{"token": "s3cret"}}, map[string]string{}},
		{"limits are set for the installation", api.PluginSettingsUpdate{
			Limits: map[string]*api.ProviderLimits{"x": {PerDay: new(3)}}},
			map[string]string{"limits": "Limits are set for the whole installation."}},
		{"an installation-wide setting", api.PluginSettingsUpdate{
			Settings: map[string]string{"region": "eu"}},
			map[string]string{"settings.region": "This plugin has no such setting."}},
		{"a setting the manifest does not declare", api.PluginSettingsUpdate{
			Settings: map[string]string{"nope": "x"}},
			map[string]string{"settings.nope": "This plugin has no such setting."}},
		{"a value over the length", api.PluginSettingsUpdate{
			Settings: map[string]string{"mine": long}},
			map[string]string{"settings.mine": "Must be at most 4096 bytes."}},
		{"a value with a NUL character", api.PluginSettingsUpdate{
			Settings: map[string]string{"mine": "a\x00b"}},
			map[string]string{"settings.mine": "Must not contain a NUL character."}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := CheckUserSettings(settingsManifest(), c.req); !maps.Equal(got, c.want) {
				t.Errorf("CheckUserSettings = %v, want %v", got, c.want)
			}
		})
	}
}

func TestSetSettings(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	m := settingsManifest()
	req := api.PluginSettingsUpdate{Settings: map[string]string{"apiKey": "s3cret", "region": "eu"},
		Limits: map[string]*api.ProviderLimits{"x": {PerDay: new(3)}}}
	if err := SetSettings(ctx, d, "p", m, req); err != nil {
		t.Fatal(err)
	}
	if got := settings(t, d, "plugin_settings", "p"); !maps.Equal(got, map[string]string{"apiKey": "s3cret:1", "region": "eu:0"}) {
		t.Errorf("the rows = %v, want the apiKey marked secret and the region not", got)
	}
	limits, err := ProviderLimits(ctx, d, "p")
	if err != nil {
		t.Fatal(err)
	}
	if got := limits["x"]; got.PerDay == nil || *got.PerDay != 3 || got.PerMinute != nil {
		t.Errorf("the limits = %v, want 3 a day", limits)
	}
}

func TestSetOwnSettings(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	m := settingsManifest()
	req := api.PluginSettingsUpdate{Settings: map[string]string{"mine": "a", "token": "s3cret"}}
	if err := SetOwnSettings(ctx, d, "p", dbtest.Adam, m, req); err != nil {
		t.Fatal(err)
	}
	if got := settings(t, d, "plugin_user_settings", "p"); !maps.Equal(got, map[string]string{"mine": "a:0", "token": "s3cret:1"}) {
		t.Errorf("the rows = %v, want the token marked secret and mine not", got)
	}
}

func TestInstallationSettings(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	m := settingsManifest()
	got, err := InstallationSettings(ctx, d, "p", m)
	if err != nil {
		t.Fatal(err)
	}
	want := api.PluginSettings{
		Settings: []api.PluginSetting{
			{Key: "apiKey", Label: "API key", Secret: true, Required: true},
			{Key: "region", Label: "Region"},
		},
		Providers: []api.PluginProvider{{Name: "x", Default: api.ProviderLimits{PerMinute: new(5)}}},
	}
	if !slices.EqualFunc(got.Settings, want.Settings, sameSetting) || !slices.EqualFunc(got.Providers, want.Providers, sameProvider) {
		t.Errorf("InstallationSettings = %+v, want %+v", got, want)
	}

	// A secret is never read back; a plain setting shows its value; a per-user setting is not the installation's.
	if err := SetSettings(ctx, d, "p", m, api.PluginSettingsUpdate{
		Settings: map[string]string{"apiKey": "s3cret", "region": "eu"},
		Limits:   map[string]*api.ProviderLimits{"x": {PerDay: new(3)}}}); err != nil {
		t.Fatal(err)
	}
	got, err = InstallationSettings(ctx, d, "p", m)
	if err != nil {
		t.Fatal(err)
	}
	apiKey, region := got.Settings[0], got.Settings[1]
	if !apiKey.Set || apiKey.Value != nil {
		t.Errorf("apiKey = %+v, want it set and its value not read back", apiKey)
	}
	if !region.Set || region.Value == nil || *region.Value != "eu" {
		t.Errorf("region = %+v, want eu", region)
	}
	if len(got.Settings) != 2 {
		t.Errorf("InstallationSettings lists %d settings, want the two of the installation: not the per-user one", len(got.Settings))
	}
	if o := got.Providers[0].Override; o == nil || o.PerDay == nil || *o.PerDay != 3 {
		t.Errorf("the provider's override = %v, want 3 a day", o)
	}
}

func TestOwnSettings(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	m := settingsManifest()
	got, err := OwnSettings(ctx, d, "p", dbtest.Adam, m)
	if err != nil {
		t.Fatal(err)
	}
	want := api.PluginSettings{Settings: []api.PluginSetting{
		{Key: "mine", Label: "Mine"},
		{Key: "token", Label: "Token", Secret: true},
	}, Providers: []api.PluginProvider{}}
	if !slices.EqualFunc(got.Settings, want.Settings, sameSetting) || !slices.EqualFunc(got.Providers, want.Providers, sameProvider) {
		t.Errorf("OwnSettings = %+v, want %+v", got, want)
	}
	if err := SetOwnSettings(ctx, d, "p", dbtest.Adam, m, api.PluginSettingsUpdate{
		Settings: map[string]string{"mine": "a", "token": "s3cret"}}); err != nil {
		t.Fatal(err)
	}
	if got, err = OwnSettings(ctx, d, "p", dbtest.Adam, m); err != nil {
		t.Fatal(err)
	}
	if s := got.Settings[0]; !s.Set || s.Value == nil || *s.Value != "a" {
		t.Errorf("Adam's setting = %+v, want a", s)
	}
	// A secret each user sets is never read back either.
	if s := got.Settings[1]; !s.Set || !s.Secret || s.Value != nil {
		t.Errorf("Adam's secret setting = %+v, want it set, secret and its value not read back", s)
	}
	if got, err = OwnSettings(ctx, d, "p", dbtest.Eve, m); err != nil {
		t.Fatal(err)
	}
	for _, s := range got.Settings {
		if s.Set || s.Value != nil {
			t.Errorf("Eve's setting %s = %+v, want it unset", s.Key, s)
		}
	}
}

func TestDeletePlugin(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	m := settingsManifest()
	for _, id := range []string{"p", "q"} {
		if err := SetSetting(ctx, d, id, "region", "eu", 0); err != nil {
			t.Fatal(err)
		}
		if err := SetUserSetting(ctx, d, id, dbtest.Adam, "mine", "a", 0); err != nil {
			t.Fatal(err)
		}
		if err := SetProviderLimit(ctx, d, id, "x", &api.ProviderLimits{PerDay: new(3)}); err != nil {
			t.Fatal(err)
		}
		if err := Enable(ctx, d, id, &dbtest.Adam, Asks(m)); err != nil {
			t.Fatal(err)
		}
	}
	n, err := DeletePlugin(ctx, d, "p")
	if err != nil || n != 4 {
		t.Fatalf("DeletePlugin = %d, %v; want the 4 rows of p", n, err)
	}
	for _, table := range []string{"plugin_settings", "plugin_user_settings", "plugin_provider_limits", "plugin_enablements"} {
		if got := dbtest.Strings(t, d, "SELECT plugin_id FROM "+table+" ORDER BY plugin_id"); !slices.Equal(got, []string{"q"}) {
			t.Errorf("%s holds %v, want q alone", table, got)
		}
	}
}

// sameSetting says whether two settings are the same, including the value they point at.
func sameSetting(a, b api.PluginSetting) bool {
	if a.Key != b.Key || a.Label != b.Label || a.Secret != b.Secret || a.Required != b.Required || a.Set != b.Set {
		return false
	}
	if a.Value == nil || b.Value == nil {
		return a.Value == nil && b.Value == nil
	}
	return *a.Value == *b.Value
}

// sameProvider says whether two providers are the same, including the limits they point at.
func sameProvider(a, b api.PluginProvider) bool {
	if a.Name != b.Name || !sameLimits(a.Default, b.Default) {
		return false
	}
	if a.Override == nil || b.Override == nil {
		return a.Override == nil && b.Override == nil
	}
	return sameLimits(*a.Override, *b.Override)
}

// sameLimits says whether two limits are the same, including the numbers they point at.
func sameLimits(a, b api.ProviderLimits) bool {
	same := func(x, y *int) bool {
		if x == nil || y == nil {
			return x == nil && y == nil
		}
		return *x == *y
	}
	return same(a.PerMinute, b.PerMinute) && same(a.PerDay, b.PerDay)
}
