package plugins

import (
	"context"
	"maps"
	"slices"
	"strconv"
	"strings"
	"testing"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// settings returns the rows of the table table of the plugin id, by key: its value and whether the row is marked secret.
func settings(t *testing.T, d *db.DB, table, pluginID string) map[string]string {
	t.Helper()
	rows := dbtest.Strings(t, d, "SELECT key || '=' || value || ':' || secret FROM "+table+
		" WHERE plugin_id = $1 ORDER BY key", pluginID)
	values := map[string]string{}
	for _, row := range rows {
		key, rest, _ := strings.Cut(row, "=")
		values[key] = rest
	}
	return values
}

func TestEnablementStore(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, c := range []struct {
		about string
		call  func(t *testing.T, d *db.DB)
	}{
		{"enable for a user", func(t *testing.T, d *db.DB) {
			asks := api.PluginAsks{Jobs: []string{"quotes"}, Settings: []string{"apiKey"}}
			if err := Enable(ctx, d, "p", &dbtest.Adam, asks); err != nil {
				t.Fatal(err)
			}
			all, err := Enablements(ctx, d)
			if err != nil {
				t.Fatal(err)
			}
			if len(all) != 1 || all[0].Plugin != "p" || all[0].Owner == nil || *all[0].Owner != dbtest.Adam ||
				!slices.Equal(all[0].Confirmed.Jobs, asks.Jobs) || !slices.Equal(all[0].Confirmed.Settings, asks.Settings) {
				t.Errorf("Enablements = %+v, want p for Adam confirming %+v", all, asks)
			}
		}},
		{"enable for the whole installation", func(t *testing.T, d *db.DB) {
			if err := Enable(ctx, d, "p", nil, api.PluginAsks{}); err != nil {
				t.Fatal(err)
			}
			all, err := Enablements(ctx, d)
			if err != nil {
				t.Fatal(err)
			}
			if len(all) != 1 || all[0].Plugin != "p" || all[0].Owner != nil {
				t.Errorf("Enablements = %+v, want one for p and the whole installation", all)
			}
		}},
		{"enabling again confirms what the manifest asks for now", func(t *testing.T, d *db.DB) {
			if err := Enable(ctx, d, "p", &dbtest.Adam, api.PluginAsks{Jobs: []string{"quotes"}}); err != nil {
				t.Fatal(err)
			}
			if err := Enable(ctx, d, "p", &dbtest.Adam, api.PluginAsks{Jobs: []string{"quotes", "sync"}}); err != nil {
				t.Fatal(err)
			}
			all, err := Enablements(ctx, d)
			if err != nil {
				t.Fatal(err)
			}
			if len(all) != 1 || !slices.Equal(all[0].Confirmed.Jobs, []string{"quotes", "sync"}) {
				t.Errorf("Enablements = %+v, want one row confirming both jobs", all)
			}
		}},
		{"disable for a user", func(t *testing.T, d *db.DB) {
			if err := Enable(ctx, d, "p", &dbtest.Adam, api.PluginAsks{}); err != nil {
				t.Fatal(err)
			}
			if err := Enable(ctx, d, "p", &dbtest.Eve, api.PluginAsks{}); err != nil {
				t.Fatal(err)
			}
			if err := Disable(ctx, d, "p", &dbtest.Adam); err != nil {
				t.Fatal(err)
			}
			all, err := Enablements(ctx, d)
			if err != nil {
				t.Fatal(err)
			}
			if len(all) != 1 || all[0].Owner == nil || *all[0].Owner != dbtest.Eve {
				t.Errorf("Enablements = %+v, want Eve's row alone", all)
			}
		}},
		{"disable for the whole installation", func(t *testing.T, d *db.DB) {
			if err := Enable(ctx, d, "p", nil, api.PluginAsks{}); err != nil {
				t.Fatal(err)
			}
			if err := Enable(ctx, d, "p", &dbtest.Adam, api.PluginAsks{}); err != nil {
				t.Fatal(err)
			}
			if err := Disable(ctx, d, "p", nil); err != nil {
				t.Fatal(err)
			}
			all, err := Enablements(ctx, d)
			if err != nil {
				t.Fatal(err)
			}
			if len(all) != 1 || all[0].Owner == nil || *all[0].Owner != dbtest.Adam {
				t.Errorf("Enablements = %+v, want Adam's row alone", all)
			}
		}},
	} {
		t.Run(c.about, func(t *testing.T) {
			t.Parallel()
			c.call(t, dbtest.Seed(t))
		})
	}
}

func TestDeleteEnablements(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	for _, e := range []struct {
		id    string
		owner *uuid.UUID
	}{
		{"p", &dbtest.Adam},
		{"p", &dbtest.Eve},
		{"p", nil},
		{"q", &dbtest.Adam},
	} {
		if err := Enable(ctx, d, e.id, e.owner, api.PluginAsks{}); err != nil {
			t.Fatal(err)
		}
	}
	if err := DeleteEnablements(ctx, d, "p"); err != nil {
		t.Fatal(err)
	}
	all, err := Enablements(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	if len(all) != 1 || all[0].Plugin != "q" || all[0].Owner == nil || *all[0].Owner != dbtest.Adam {
		t.Errorf("Enablements = %+v, want q's row alone", all)
	}
}

func TestSettingsStore(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, c := range []struct {
		about string
		call  func(t *testing.T, d *db.DB)
	}{
		{"a setting is not set until it has a value", func(t *testing.T, d *db.DB) {
			set, err := SettingKeys(ctx, d)
			if err != nil {
				t.Fatal(err)
			}
			if len(set) != 0 {
				t.Errorf("SettingKeys of a plugin with no settings = %v, want none", set)
			}
			if _, err := Setting(ctx, d, "p", "apiKey"); err == nil {
				t.Error("Setting of an unset key = nil error, want db.ErrNoRows")
			}
		}},
		{"set and read", func(t *testing.T, d *db.DB) {
			if err := SetSetting(ctx, d, "p", "apiKey", "secret", 1); err != nil {
				t.Fatal(err)
			}
			values, err := Settings(ctx, d, "p")
			if err != nil {
				t.Fatal(err)
			}
			if !maps.Equal(values, map[string]string{"apiKey": "secret"}) {
				t.Errorf("Settings = %v, want apiKey", values)
			}
			if v, err := Setting(ctx, d, "p", "apiKey"); err != nil || v != "secret" {
				t.Errorf("Setting = %q, %v; want secret", v, err)
			}
			set, err := SettingKeys(ctx, d)
			if err != nil {
				t.Fatal(err)
			}
			if !slices.Equal(set["p"], []string{"apiKey"}) {
				t.Errorf("SettingKeys = %v, want p's apiKey", set)
			}
			if got := settings(t, d, "plugin_settings", "p"); !maps.Equal(got, map[string]string{"apiKey": "secret:1"}) {
				t.Errorf("the rows = %v, want apiKey marked secret", got)
			}
		}},
		{"replacing keeps one row", func(t *testing.T, d *db.DB) {
			if err := SetSetting(ctx, d, "p", "apiKey", "first", 1); err != nil {
				t.Fatal(err)
			}
			if err := SetSetting(ctx, d, "p", "apiKey", "second", 0); err != nil {
				t.Fatal(err)
			}
			if got := settings(t, d, "plugin_settings", "p"); !maps.Equal(got, map[string]string{"apiKey": "second:0"}) {
				t.Errorf("the rows = %v, want one apiKey with the new value and flag", got)
			}
		}},
		{"the empty value unsets", func(t *testing.T, d *db.DB) {
			if err := SetSetting(ctx, d, "p", "apiKey", "secret", 1); err != nil {
				t.Fatal(err)
			}
			if err := SetSetting(ctx, d, "p", "apiKey", "", 1); err != nil {
				t.Fatal(err)
			}
			if got := settings(t, d, "plugin_settings", "p"); len(got) != 0 {
				t.Errorf("the rows after setting the empty value = %v, want none", got)
			}
		}},
		{"a user's setting is their own", func(t *testing.T, d *db.DB) {
			if err := SetUserSetting(ctx, d, "p", dbtest.Adam, "region", "eu", 0); err != nil {
				t.Fatal(err)
			}
			values, err := UserSettings(ctx, d, "p", dbtest.Adam)
			if err != nil {
				t.Fatal(err)
			}
			if !maps.Equal(values, map[string]string{"region": "eu"}) {
				t.Errorf("Adam's UserSettings = %v, want region", values)
			}
			if values, err := UserSettings(ctx, d, "p", dbtest.Eve); err != nil || len(values) != 0 {
				t.Errorf("Eve's UserSettings = %v, %v; want none", values, err)
			}
			if v, err := UserSetting(ctx, d, "p", dbtest.Adam, "region"); err != nil || v != "eu" {
				t.Errorf("UserSetting = %q, %v; want eu", v, err)
			}
			if _, err := UserSetting(ctx, d, "p", dbtest.Eve, "region"); err == nil {
				t.Error("UserSetting of the other user = nil error, want db.ErrNoRows")
			}
		}},
		{"a user's empty value unsets", func(t *testing.T, d *db.DB) {
			if err := SetUserSetting(ctx, d, "p", dbtest.Adam, "region", "eu", 0); err != nil {
				t.Fatal(err)
			}
			if err := SetUserSetting(ctx, d, "p", dbtest.Adam, "region", "", 0); err != nil {
				t.Fatal(err)
			}
			if values, err := UserSettings(ctx, d, "p", dbtest.Adam); err != nil || len(values) != 0 {
				t.Errorf("UserSettings after the empty value = %v, %v; want none", values, err)
			}
		}},
		{"provider limits", func(t *testing.T, d *db.DB) {
			if _, err := ProviderLimit(ctx, d, "p", "x"); err == nil {
				t.Error("ProviderLimit of a provider with no row = nil error, want db.ErrNoRows")
			}
			if err := SetProviderLimit(ctx, d, "p", "x", &api.ProviderLimits{PerMinute: new(5)}); err != nil {
				t.Fatal(err)
			}
			limits, err := ProviderLimits(ctx, d, "p")
			if err != nil {
				t.Fatal(err)
			}
			if got := limits["x"]; got.PerMinute == nil || *got.PerMinute != 5 || got.PerDay != nil {
				t.Errorf("ProviderLimits = %v, want 5 a minute and the day left alone", limits)
			}
			if got, err := ProviderLimit(ctx, d, "p", "x"); err != nil || got.PerMinute == nil || *got.PerMinute != 5 {
				t.Errorf("ProviderLimit = %v, %v; want 5 a minute", got, err)
			}
		}},
		{"a provider limit with neither number is removed", func(t *testing.T, d *db.DB) {
			if err := SetProviderLimit(ctx, d, "p", "x", &api.ProviderLimits{PerMinute: new(5)}); err != nil {
				t.Fatal(err)
			}
			if err := SetProviderLimit(ctx, d, "p", "x", &api.ProviderLimits{}); err != nil {
				t.Fatal(err)
			}
			if limits, err := ProviderLimits(ctx, d, "p"); err != nil || len(limits) != 0 {
				t.Errorf("ProviderLimits after removing = %v, %v; want none", limits, err)
			}
		}},
	} {
		t.Run(c.about, func(t *testing.T) {
			t.Parallel()
			c.call(t, dbtest.Seed(t))
		})
	}
}

func TestFlagSecrets(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	for _, c := range []struct {
		about string
		call  func(t *testing.T, d *db.DB)
	}{
		{"a plugin's settings", func(t *testing.T, d *db.DB) {
			if err := SetSetting(ctx, d, "p", "apiKey", "secret", 0); err != nil {
				t.Fatal(err)
			}
			if err := SetSetting(ctx, d, "p", "region", "eu", 0); err != nil {
				t.Fatal(err)
			}
			if err := SetSetting(ctx, d, "q", "apiKey", "other", 0); err != nil {
				t.Fatal(err)
			}
			if err := FlagSecrets(ctx, d, "p", []string{"apiKey"}, false); err != nil {
				t.Fatal(err)
			}
			if got := settings(t, d, "plugin_settings", "p"); !maps.Equal(got, map[string]string{"apiKey": "secret:1", "region": "eu:0"}) {
				t.Errorf("p's rows = %v, want apiKey marked and region left", got)
			}
			if got := settings(t, d, "plugin_settings", "q"); !maps.Equal(got, map[string]string{"apiKey": "other:0"}) {
				t.Errorf("q's rows = %v, want its apiKey untouched", got)
			}
		}},
		{"a user's settings", func(t *testing.T, d *db.DB) {
			if err := SetUserSetting(ctx, d, "p", dbtest.Adam, "apiKey", "secret", 0); err != nil {
				t.Fatal(err)
			}
			if err := SetUserSetting(ctx, d, "p", dbtest.Adam, "region", "eu", 0); err != nil {
				t.Fatal(err)
			}
			if err := FlagSecrets(ctx, d, "p", []string{"apiKey"}, true); err != nil {
				t.Fatal(err)
			}
			if got := settings(t, d, "plugin_user_settings", "p"); !maps.Equal(got, map[string]string{"apiKey": "secret:1", "region": "eu:0"}) {
				t.Errorf("the rows = %v, want apiKey marked and region left", got)
			}
		}},
		{"many keys", func(t *testing.T, d *db.DB) {
			keys := make([]string, 33000)
			for i := range keys {
				keys[i] = "k" + strconv.Itoa(i)
			}
			last := keys[len(keys)-1]
			if err := SetSetting(ctx, d, "p", last, "secret", 0); err != nil {
				t.Fatal(err)
			}
			if err := FlagSecrets(ctx, d, "p", keys, false); err != nil {
				t.Fatal(err)
			}
			if got := settings(t, d, "plugin_settings", "p"); !maps.Equal(got, map[string]string{last: "secret:1"}) {
				t.Errorf("the rows = %v, want %s marked", got, last)
			}
		}},
	} {
		t.Run(c.about, func(t *testing.T) {
			t.Parallel()
			c.call(t, dbtest.Seed(t))
		})
	}
}
