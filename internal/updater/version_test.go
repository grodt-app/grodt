package updater

import "testing"

func TestParseVersion(t *testing.T) {
	for _, c := range []struct {
		in   string
		want [3]int
		ok   bool
	}{
		{"0.18.0", [3]int{0, 18, 0}, true},
		{"v0.18.0", [3]int{0, 18, 0}, true},
		{"v0.17.0-3-gd6785bb", [3]int{0, 17, 0}, true},
		{"0.10.0", [3]int{0, 10, 0}, true},
		{"dev", [3]int{}, false},
		{"", [3]int{}, false},
		{"0.18", [3]int{}, false},
		{"latest", [3]int{}, false},
		{"sha-abc1234", [3]int{}, false},
		{"v0.18", [3]int{}, false},
		{"0.18.0.1", [3]int{}, false},
		{"0.18.x", [3]int{}, false},
	} {
		got, ok := ParseVersion(c.in)
		if ok != c.ok || (ok && got != c.want) {
			t.Errorf("ParseVersion(%q) = %v, %v; want %v, %v", c.in, got, ok, c.want, c.ok)
		}
	}
}

func TestStable(t *testing.T) {
	for _, c := range []struct {
		in   string
		want bool
	}{
		{"0.18.0", true},
		{"0.10.0", true},
		{"v0.18.0", false},
		{"0.18", false},
		{"0.18.1-rc.1", false},
		{"latest", false},
		{"0.18.0-3-gabc", false},
	} {
		if got := Stable(c.in); got != c.want {
			t.Errorf("Stable(%q) = %v; want %v", c.in, got, c.want)
		}
	}
}

func TestNewer(t *testing.T) {
	for _, c := range []struct {
		a, b [3]int
		want bool
	}{
		{[3]int{0, 10, 0}, [3]int{0, 9, 0}, true},
		{[3]int{1, 0, 0}, [3]int{0, 99, 99}, true},
		{[3]int{0, 9, 0}, [3]int{0, 10, 0}, false},
		{[3]int{0, 18, 0}, [3]int{0, 18, 0}, false},
		{[3]int{0, 18, 1}, [3]int{0, 18, 0}, true},
	} {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%v, %v) = %v; want %v", c.a, c.b, got, c.want)
		}
	}
}
