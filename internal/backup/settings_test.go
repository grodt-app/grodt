package backup

import "testing"

// Cron and Describe count the weekday modulo seven, so that 7 is Sunday as 0 is.
func TestCronAndDescribeCountWeekdaySevenAsSunday(t *testing.T) {
	settings := func(enabled, weekly bool, weekday int) Settings {
		return Settings{Enabled: enabled, Weekly: weekly, Weekday: weekday, Hour: 3, Minute: 30, TimeZone: "UTC"}
	}
	for _, c := range []struct {
		name     string
		a, b     Settings
		wantSame bool
	}{
		{"weekly 7 is Sunday", settings(true, true, 7), settings(true, true, 0), true},
		{"weekly 3 is not Sunday", settings(true, true, 3), settings(true, true, 0), false},
		{"daily ignores the weekday", settings(true, false, 3), settings(true, false, 0), true},
	} {
		t.Run(c.name, func(t *testing.T) {
			same := c.a.Cron() == c.b.Cron() && c.a.Describe("UTC") == c.b.Describe("UTC")
			if same != c.wantSame {
				t.Errorf("%q / %q and %q / %q: same = %v, want %v",
					c.a.Cron(), c.a.Describe("UTC"), c.b.Cron(), c.b.Describe("UTC"), same, c.wantSame)
			}
		})
	}
	if got := settings(false, false, 0).Cron(); got != "" {
		t.Errorf("off has the cron %q, want none", got)
	}
}
