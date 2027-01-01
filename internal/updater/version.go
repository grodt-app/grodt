package updater

import (
	"strconv"
	"strings"
)

// ParseVersion parses s as a version X.Y.Z, with an optional leading "v" and an optional suffix beginning with "-",
// as a development build's git describe carries (for example "v0.17.0-3-gd6785bb", whose leading X.Y.Z is taken).
// It reports false for anything else, such as "dev", "" or "latest".
func ParseVersion(s string) (v [3]int, ok bool) {
	s = strings.TrimPrefix(s, "v")
	rest := s
	for i := 0; i < 3; i++ {
		var part string
		if i < 2 {
			dot := strings.IndexByte(rest, '.')
			if dot < 0 {
				return [3]int{}, false
			}
			part, rest = rest[:dot], rest[dot+1:]
		} else {
			// The third number runs to the end, or to a suffix beginning with "-".
			end := len(rest)
			for j, c := range rest {
				if c == '.' || c == '-' {
					end = j
					break
				}
			}
			// A "." after the third number is not a version; a "-" begins a suffix such as "-3-gd6785bb".
			if end < len(rest) && rest[end] == '.' {
				return [3]int{}, false
			}
			if end < len(rest) && end == len(rest)-1 {
				return [3]int{}, false
			}
			part = rest[:end]
		}
		if part == "" {
			return [3]int{}, false
		}
		for _, c := range part {
			if c < '0' || c > '9' {
				return [3]int{}, false
			}
		}
		n, err := strconv.Atoi(part)
		if err != nil {
			return [3]int{}, false
		}
		v[i] = n
	}
	return v, true
}

// Stable reports whether tag is exactly a stable release version: X.Y.Z, with no "v" and no pre-release suffix.
func Stable(tag string) bool {
	v, ok := ParseVersion(tag)
	if !ok {
		return false
	}
	if strings.HasPrefix(tag, "v") {
		return false
	}
	// ParseVersion allows a "-…" suffix; a stable tag has none.
	if strings.Contains(tag, "-") {
		return false
	}
	_ = v
	parts := strings.Split(tag, ".")
	if len(parts) != 3 {
		return false
	}
	for _, p := range parts {
		if p == "" {
			return false
		}
		for _, c := range p {
			if c < '0' || c > '9' {
				return false
			}
		}
	}
	return true
}

// Newer reports whether a is a newer version than b, compared numerically component by component.
func Newer(a, b [3]int) bool {
	for i := 0; i < 3; i++ {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}
