package acceptance

import "testing"

// A plugin's ledger reads are for an owner: a system job's call is for no owner, so
// it has no ledger, and each read the probe serves both as a route and to a job's call fails its run saying so (see
// testdata/probe). The owner's figures, rows paid in and withdrawn and held instruments are proved in their own tests,
// and the owner's positions in plugin_positions_test.go.
func TestASystemJobReadsTheLedgerOfNoOwner(t *testing.T) {
	t.Parallel()
	folder := probeWithJobs(t, map[string]any{"refresh": map[string]any{"scope": "system"}})
	_, c := startWithProbe(t)
	enable(t, c, "probe")
	for _, read := range []struct{ op, body string }{
		{"account-figures", `{}`},
		{"paid-in-and-withdrawn", `{}`},
		{"held", `{}`},
		{"positions", `"2026-11-05"`},
	} {
		refusedCall(t, c, folder, "probe.refresh", "call "+read.op+" "+read.body, "not for an owner, so it has no ledger")
	}
}
