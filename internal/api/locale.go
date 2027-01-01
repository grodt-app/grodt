package api

import "slices"

// Locale is a "Number and date format" a user can choose: a BCP 47 tag and its name in Settings.
type Locale struct {
	Tag, Name string
}

// Locales are the supported number and date formats, in the order a picker shows them; internal/format has each one's
// separators, patterns and month names. DefaultLocale is the one of a user who has not chosen, and of a request with
// no user whose Accept-Language names none of them. `make types` writes this table into the web app's TypeScript too.
var Locales = []Locale{
	{"en-GB", "English (UK)"},
	{"en-US", "English (US)"},
	{"fr-FR", "French"},
	{"de-DE", "German"},
	{"hu-HU", "Hungarian"},
}

const DefaultLocale = "en-GB"

// ValidLocale says whether tag is the tag of one of Locales, exactly as written there.
func ValidLocale(tag string) bool {
	return slices.ContainsFunc(Locales, func(l Locale) bool { return l.Tag == tag })
}
