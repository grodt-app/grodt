package installs

import (
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/plugins"
	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/manifest"
)

// skipRound says whether a sync round leaves an install alone this round: a failure recorded for the row as it is now
// waits for its retry time (a zero RetryAt waits for the row to change instead), and an unpack waits for the scanner to
// list the folder, which takes settle.
func skipRound(failure Failure, failed bool, rowUpdated, unpacked, now time.Time, settle time.Duration) bool {
	if failed && failure.UpdatedAt.Equal(rowUpdated) && (failure.RetryAt.IsZero() || failure.RetryAt.After(now)) {
		return true
	}
	return !unpacked.IsZero() && now.Sub(unpacked) < settle
}

// addedAsks is what the update's manifest next asks for beyond the installed manifest installed (its bytes), or nil
// when nothing. An installed manifest this Grodt cannot read, one for an older plugin API say, confirmed nothing this
// Grodt knows, so everything next asks for is added, and the update that fixes it is not refused.
func addedAsks(id string, installed []byte, next *sdk.Manifest) *api.PluginAsks {
	var confirmed api.PluginAsks
	if mf, err := manifest.Read(id, installed); err == nil {
		confirmed = plugins.Asks(mf)
	}
	return plugins.Added(plugins.Asks(next), confirmed)
}
