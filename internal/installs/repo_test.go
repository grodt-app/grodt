package installs

import (
	"strings"
	"testing"
)

func TestParseRepo(t *testing.T) {
	accept := []struct {
		in, owner, name string
	}{
		{"grodt-app/plugin-mak", "grodt-app", "plugin-mak"},
		{"https://github.com/grodt-app/plugin-mak", "grodt-app", "plugin-mak"},
		{"https://github.com/grodt-app/plugin-mak.git", "grodt-app", "plugin-mak"},
		{"https://www.github.com/a/b/", "a", "b"},
		{" a/b ", "a", "b"},
	}
	for _, c := range accept {
		owner, name, err := ParseRepo(c.in)
		if err != nil || owner != c.owner || name != c.name {
			t.Errorf("ParseRepo(%q) = %q, %q, %v; want %q, %q", c.in, owner, name, err, c.owner, c.name)
		}
	}

	refuse := []string{
		"",
		"a",
		"a/b/c",
		"https://gitlab.com/a/b",
		"http://github.com/a/b",
		"-a/b",
		"a/..",
		"a/b c",
		strings.Repeat("a", 40) + "/b",
	}
	for _, in := range refuse {
		_, _, err := ParseRepo(in)
		if err == nil {
			t.Errorf("ParseRepo(%q) succeeded; want an error", in)
			continue
		}
		if err.Error() != repoHelp {
			t.Errorf("ParseRepo(%q) = %v; want %q", in, err, repoHelp)
		}
	}
}
