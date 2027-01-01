package jobs

import "fmt"

// HousekeepingSummary is the summary of a housekeeping run that removed expired sessions and old runs.
func HousekeepingSummary(sessions, runs int64) string {
	return fmt.Sprintf("Expired sessions removed: %d. Old runs removed: %d.", sessions, runs)
}
