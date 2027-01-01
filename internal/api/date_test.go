package api

import "testing"

func TestIsDate(t *testing.T) {
	for _, c := range []struct {
		date string
		want bool
	}{
		{"2026-11-20", true},
		{"2028-02-29", true},
		{"2026-02-29", false},
		{"2026-1-02", false},
		{"2026-11-20T00:00:00Z", false},
		{"", false},
		{"0000-01-01", true},
	} {
		if got := IsDate(c.date); got != c.want {
			t.Errorf("IsDate(%q) = %v, want %v", c.date, got, c.want)
		}
	}
}
