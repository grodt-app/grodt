package installs

import "testing"

func TestParseTag(t *testing.T) {
	accept := []struct{ tag, version string }{
		{"v1.2.3", "1.2.3"},
		{"1.2.3", "1.2.3"},
		{"v1.0.0-rc.1", "1.0.0-rc.1"},
		{"v1.2.3-0", "1.2.3-0"},
		{"v1.2.3-01a", "1.2.3-01a"},
	}
	for _, c := range accept {
		version, ok := ParseTag(c.tag)
		if !ok || version != c.version {
			t.Errorf("ParseTag(%q) = %q, %t; want %q, true", c.tag, version, ok, c.version)
		}
	}

	for _, tag := range []string{"v1.2", "1.2.3+build", "01.2.3", "v1.2.3-", "v1.2.3-01", "v1.2.3-rc.01", "latest"} {
		if version, ok := ParseTag(tag); ok {
			t.Errorf("ParseTag(%q) = %q, true; want false", tag, version)
		}
	}
}

func TestNewer(t *testing.T) {
	tests := []struct {
		a, b string
		want bool
	}{
		{"1.2.10", "1.2.9", true},
		{"1.0.0", "1.0.0-rc.2", true},
		{"1.0.0-rc.10", "1.0.0-rc.2", true},
		{"1.0.0", "1.0.0", false},
		{"0.9.0", "1.0.0", false},
	}
	for _, c := range tests {
		if got := Newer(c.a, c.b); got != c.want {
			t.Errorf("Newer(%q, %q) = %t; want %t", c.a, c.b, got, c.want)
		}
	}
}

func TestPrerelease(t *testing.T) {
	for _, version := range []string{"1.0.0-rc.1", "0.1.0-alpha"} {
		if !Prerelease(version) {
			t.Errorf("Prerelease(%q) = false; want true", version)
		}
	}
	for _, version := range []string{"1.0.0", "0.1.0"} {
		if Prerelease(version) {
			t.Errorf("Prerelease(%q) = true; want false", version)
		}
	}
}
