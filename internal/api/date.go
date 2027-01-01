package api

import "time"

// IsDate says whether s is a calendar date as YYYY-MM-DD: one time reads as a day, and writes back as itself.
func IsDate(s string) bool {
	d, err := time.Parse(time.DateOnly, s)
	return err == nil && d.Format(time.DateOnly) == s
}
