package installs

import (
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/grodt-app/grodt/sdk"
)

// TestSkipRound is the sync's "skip this round?" decision: a failure of the row as it is now waits for its retry time (a
// zero one, for the row to change), and an unpack waits for the scanner until it has settled.
func TestSkipRound(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	rowUpdated := now.Add(-time.Hour)
	const settle = 30 * time.Second
	var (
		waiting = Failure{UpdatedAt: rowUpdated, RetryAt: now.Add(4 * time.Minute)}
		due     = Failure{UpdatedAt: rowUpdated, RetryAt: now}
		never   = Failure{UpdatedAt: rowUpdated}
		changed = Failure{UpdatedAt: rowUpdated.Add(-time.Second), RetryAt: now.Add(4 * time.Minute)}
	)
	for _, c := range []struct {
		name     string
		failure  Failure
		failed   bool
		unpacked time.Time
		want     bool
	}{
		{"nothing recorded", Failure{}, false, time.Time{}, false},
		{"a failure of this row, before its retry time", waiting, true, time.Time{}, true},
		{"a failure of this row, at its retry time", due, true, time.Time{}, false},
		{"a failure of this row after its retry time", Failure{UpdatedAt: rowUpdated, RetryAt: now.Add(-time.Second)}, true, time.Time{}, false},
		{"a failure of this row that never retries", never, true, time.Time{}, true},
		{"a failure of a row changed since", changed, true, time.Time{}, false},
		{"an unpack that just happened", Failure{}, false, now.Add(-time.Second), true},
		{"an unpack exactly settled", Failure{}, false, now.Add(-settle), false},
		{"an unpack long settled", Failure{}, false, now.Add(-time.Hour), false},
		{"a failure of this row and an unpack long settled", waiting, true, now.Add(-time.Hour), true},
		{"a failure of a row changed since and an unpack that just happened", changed, true, now.Add(-time.Second), true},
	} {
		if got := skipRound(c.failure, c.failed, rowUpdated, c.unpacked, now, settle); got != c.want {
			t.Errorf("%s: skipRound = %v, want %v", c.name, got, c.want)
		}
	}
}

// TestAddedAsks is what an update's preview says the next version asks for beyond the installed one: only the new
// asks over a manifest this Grodt reads, and everything over one it cannot, such as an apiVersion 1 plugin's, which
// must not fail the update that fixes it.
func TestAddedAsks(t *testing.T) {
	t.Parallel()
	next := &sdk.Manifest{Settings: map[string]sdk.Setting{"apiKey": {}, "region": {}}}
	const installed = `{"apiVersion":%d,"id":"example","name":"E","version":"1.0.0","description":"D",
"settings":{"apiKey":{"label":"API key"}}}`
	for _, c := range []struct {
		name      string
		installed string
		want      []string
	}{
		{"a manifest of this plugin API", fmt.Sprintf(installed, sdk.APIVersion), []string{"region"}},
		{"a manifest of an older plugin API", fmt.Sprintf(installed, sdk.APIVersion-1), []string{"apiKey", "region"}},
		{"no manifest", "", []string{"apiKey", "region"}},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			got := addedAsks("example", []byte(c.installed), next)
			if got == nil || !slices.Equal(got.Settings, c.want) {
				t.Fatalf("got %+v, want settings %v", got, c.want)
			}
		})
	}
}
