package jobs

import "testing"

func TestHousekeepingSummary(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		sessions, runs int64
		want           string
	}{
		{1, 2, "Expired sessions removed: 1. Old runs removed: 2."},
		{0, 0, "Expired sessions removed: 0. Old runs removed: 0."},
	} {
		if got := HousekeepingSummary(c.sessions, c.runs); got != c.want {
			t.Errorf("HousekeepingSummary(%d, %d) = %q, want %q", c.sessions, c.runs, got, c.want)
		}
	}
}
