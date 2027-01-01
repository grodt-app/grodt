package auth_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/auth"
)

func TestCheckMe(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		in   api.MeUpdate
		want map[string]string // the fields with an error
	}{
		{"nothing sent", api.MeUpdate{}, nil},
		{"all valid",
			api.MeUpdate{Username: new("adam.b"), HomeCurrency: new("HUF"), TimeZone: new("Europe/Budapest"), Locale: new("hu-HU")},
			nil},
		{"a username outside the pattern", api.MeUpdate{Username: new("ádám")},
			map[string]string{"username": auth.UsernameRule}},
		{"a currency the ECB stopped publishing", api.MeUpdate{HomeCurrency: new("BGN")},
			map[string]string{"homeCurrency": "Choose a currency of the list."}},
		{"a time zone that does not load", api.MeUpdate{TimeZone: new("Europe/Nowhere")},
			map[string]string{"timeZone": "Use an IANA time zone name, such as Europe/Budapest."}},
		{"a locale that is not a supported format", api.MeUpdate{Locale: new("en-gb")},
			map[string]string{"locale": "Choose a number and date format from the list, such as en-GB."}},
		{"all four invalid",
			api.MeUpdate{Username: new("Adam Borbas"), HomeCurrency: new("XYZ"), TimeZone: new("Local"), Locale: new("ja-JP")},
			map[string]string{
				"username":     auth.UsernameRule,
				"homeCurrency": "Choose a currency of the list.",
				"timeZone":     "Use an IANA time zone name, such as Europe/Budapest.",
				"locale":       "Choose a number and date format from the list, such as en-GB.",
			}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			if got := auth.CheckMe(c.in); !maps.Equal(got, c.want) {
				t.Errorf("CheckMe(%+v) = %v, want %v", c.in, got, c.want)
			}
		})
	}
}

func TestCheckLogin(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		username, password string
		want               []string // the fields with an error
	}{
		{"Adam", "password-for-tests", nil},
		{"", "password-for-tests", []string{"username"}},
		{"Adam", "", []string{"password"}},
		{"", "", []string{"password", "username"}},
	} {
		got := auth.CheckLogin(c.username, c.password)
		if fields := slices.Sorted(maps.Keys(got)); !slices.Equal(fields, c.want) {
			t.Errorf("CheckLogin(%q, %q) has errors for %v, want %v", c.username, c.password, fields, c.want)
		}
	}
}

func TestValidTimeZone(t *testing.T) {
	t.Parallel()
	for name, want := range map[string]bool{
		"Europe/Budapest": true, "America/Argentina/Buenos_Aires": true, "UTC": true,
		"": false, "Local": false, "Europe/Nowhere": false, "europe/budapest": false, "../etc/passwd": false, "+01:00": false,
	} {
		if got := auth.ValidTimeZone(name); got != want {
			t.Errorf("ValidTimeZone(%q) = %v, want %v", name, got, want)
		}
	}
}
