package installs

import (
	"regexp"
	"strings"

	"golang.org/x/mod/semver"
)

// tagPattern is what a release's tag may be: a semantic version, its major, minor and patch without leading zeros,
// optionally preceded by v and followed by a prerelease part.
var tagPattern = regexp.MustCompile(`^v?(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)\.(0|[1-9][0-9]*)(-[0-9A-Za-z-]+(\.[0-9A-Za-z-]+)*)?$`)

// ParseTag returns the version a release's tag names, without its leading v, and whether the tag is one. For example
// v1.2.3-rc.1 gives 1.2.3-rc.1.
func ParseTag(tag string) (version string, ok bool) {
	if !tagPattern.MatchString(tag) {
		return "", false
	}
	version = strings.TrimPrefix(tag, "v")
	if !semver.IsValid("v" + version) {
		return "", false
	}
	return version, true
}

// Newer says whether version a is newer than version b, by their semantic versions.
func Newer(a, b string) bool {
	return semver.Compare("v"+a, "v"+b) > 0
}

// Prerelease says whether version has a prerelease part, such as 1.0.0-rc.1.
func Prerelease(version string) bool {
	return strings.Contains(version, "-")
}
