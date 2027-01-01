package plugins

import (
	"fmt"
	"regexp"
	"strings"

	"golang.org/x/mod/semver"

	"github.com/grodt-app/grodt/sdk"
)

// describeSuffix is how a git describe names a commit after a tag: -<commits>-g<hex>, and -dirty after it for a
// working tree that is not the commit's.
var describeSuffix = regexp.MustCompile(`-\d+-g[0-9a-f]+(-dirty)?$`)

// MinVersionError returns why a plugin whose manifest m asks for a newer Grodt than version cannot run on it, or nil
// when it can. A version that is not a semantic version, such as "dev" or a git describe with no tag behind it, and one
// git describe makes from a commit after a tag, such as v0.5.0-3-gabc123, is a development build: newer than any plugin
// asks for. A pre-release tag such as v0.5.0-rc.1 is compared as the version it is.
func MinVersionError(m *sdk.Manifest, version string) error {
	if m.MinGrodtVersion == nil {
		return nil
	}
	core := semver.Canonical("v" + strings.TrimPrefix(version, "v"))
	if core == "" || describeSuffix.MatchString(version) {
		return nil
	}
	if semver.Compare(core, "v"+*m.MinGrodtVersion) < 0 {
		//lint:ignore ST1005 the user reads this as a whole sentence
		return fmt.Errorf("This plugin needs Grodt %s or later; this is %s.", *m.MinGrodtVersion, version)
	}
	return nil
}
