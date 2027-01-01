package jobs

import (
	"slices"
	"testing"

	"github.com/grodt-app/grodt/internal/dbtest"
)

// TestStatesAreTheSchemas says that States is the schema's list of run states, in any order: a state added to one must
// be added to the other.
func TestStatesAreTheSchemas(t *testing.T) {
	d := dbtest.Open(t)
	got, want := slices.Clone(States), dbtest.CheckList(t, d, "job_runs", "state")
	slices.Sort(got)
	slices.Sort(want)
	if !slices.Equal(got, want) {
		t.Errorf("the run states are %v, the schema's are %v", got, want)
	}
}
