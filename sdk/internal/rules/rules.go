// Package rules holds what a plugin's names and labels must match: the manifest and the ui package refuse the same
// names, and say so with the same words.
package rules

import (
	"fmt"
	"regexp"
	"unicode/utf8"

	"github.com/grodt-app/grodt/sdk"
)

var (
	// Names that may appear in addresses: plugin ids, jobs, providers, kinds, views and actions.
	Name = regexp.MustCompile(`^[a-z][a-z0-9-]{0,47}$`)
	// Keys, such as setting keys, parameter keys and field names.
	Key = regexp.MustCompile(`^[a-z][a-zA-Z0-9]{0,47}$`)
)

// NameRule is what Name requires.
const NameRule = "must match ^[a-z][a-z0-9-]{0,47}$"

// Label returns what is wrong with s, a label, being longer than sdk.MaxLabel characters; nil otherwise.
func Label(s string) error {
	if n := utf8.RuneCountInString(s); n > sdk.MaxLabel {
		return fmt.Errorf("must be at most %d characters, not %d", sdk.MaxLabel, n)
	}
	return nil
}
