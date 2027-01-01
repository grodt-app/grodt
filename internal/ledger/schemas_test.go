package ledger

import (
	"slices"
	"testing"

	"github.com/grodt-app/grodt/internal/dbtest"
)

// TestTypesAndSettlementsAreTheSchemas says that the transaction types and settlement values of the ledger are the
// schema's CHECK lists, in any order: a value added to one must be added to the other.
func TestTypesAndSettlementsAreTheSchemas(t *testing.T) {
	d := dbtest.Open(t)
	for _, c := range []struct {
		column string
		values []string
	}{
		{"type", Types},
		{"settlement", Settlements},
	} {
		got, want := slices.Clone(c.values), dbtest.CheckList(t, d, "transactions", c.column)
		slices.Sort(got)
		slices.Sort(want)
		if !slices.Equal(got, want) {
			t.Errorf("the %s values are %v, the schema's are %v", c.column, got, want)
		}
	}
}
