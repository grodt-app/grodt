package sdk

import (
	"strings"
	"testing"
)

// A batch bigger than the core's gRPC limit is refused here, with a clear message, before it is sent.
func TestCommitRefusesABatchOverMaxBatchBytes(t *testing.T) {
	doc := map[string]string{"text": strings.Repeat("x", 250_000)}
	var b Batch
	for range 20 {
		b.PutDocument("notes", "note", doc)
	}
	_, err := (&Call{}).Commit(&b)
	if err == nil || !strings.Contains(err.Error(), "more than the 4000000 a batch may be") {
		t.Fatalf("got %v, want the refusal of a batch over MaxBatchBytes", err)
	}
}
