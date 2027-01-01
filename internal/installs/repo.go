// Package installs installs a plugin from a github.com release: it reads a repository's name, its releases
// from GitHub's REST API, downloads a release's archive, checks that the archive is one safe plugin folder, and unpacks
// it into the plugin cache. Its Manager owns plugin_installs and the plugin cache; the server only
// translates HTTP.
package installs

import (
	"regexp"
	"strings"
)

var (
	// ownerPattern is what a repository's owner may be on github.com.
	ownerPattern = regexp.MustCompile(`^[A-Za-z0-9](?:[A-Za-z0-9-]{0,38})$`)
	// namePattern is what a repository's name may be on github.com.
	namePattern = regexp.MustCompile(`^[A-Za-z0-9._-]{1,100}$`)
)

// Error is a failure whose Message the server shows to the user. Err is the underlying error, if there is one, for the
// log; the message is for the user. Field is the request field the server shows the message on, and Conflict says the
// failure clashes with what the server holds rather than that a field is not valid.
type Error struct {
	Message  string
	Err      error
	Field    string
	Conflict bool
}

func (e *Error) Error() string { return e.Message }

// Unwrap returns the underlying error, nil when the failure has none.
func (e *Error) Unwrap() error { return e.Err }

// repoHelp is what ParseRepo answers when s is not a repository's name or address.
const repoHelp = "Write it as owner/repo, or the repository's github.com address."

// ParseRepo reads the owner and name of a repository on github.com from s: owner/name, https://github.com/owner/name or
// https://www.github.com/owner/name, each optionally ending in / or .git.
func ParseRepo(s string) (owner, name string, err error) {
	s = strings.TrimSpace(s)
	for _, prefix := range []string{"https://github.com/", "https://www.github.com/"} {
		if strings.HasPrefix(s, prefix) {
			s = s[len(prefix):]
			break
		}
	}
	s = strings.TrimSuffix(strings.TrimSuffix(s, "/"), ".git")
	o, n, ok := strings.Cut(s, "/")
	if !ok || strings.Contains(n, "/") || !ownerPattern.MatchString(o) ||
		!namePattern.MatchString(n) || n == "." || n == ".." {
		return "", "", &Error{Message: repoHelp}
	}
	return o, n, nil
}
