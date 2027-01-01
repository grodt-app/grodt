package jobs

import (
	"context"
	"testing"
	"uuid"

	"github.com/grodt-app/grodt/internal/dbtest"
)

// A plugin that declares no jobs keeps none of its old ones: sqlc's empty slice would be NOT IN (NULL), which deletes
// nothing.
func TestSetPluginJobsDeletesTheJobsOfAPluginThatDeclaresNone(t *testing.T) {
	ctx := context.Background()
	d := dbtest.Open(t)
	if _, err := d.Exec(ctx, `INSERT INTO jobs (id, plugin_id, key, scope, schedule, time_zone, timeout_seconds)
		VALUES ('probe.tick', 'probe', 'tick', 'system', NULL, 'UTC', 60)`); err != nil {
		t.Fatalf("inserting the job: %v", err)
	}
	s := New(d, uuid.New(), nil)
	if err := s.SetPluginJobs(ctx, map[string][]Job{"probe": {}}); err != nil {
		t.Fatalf("SetPluginJobs: %v", err)
	}
	var held int
	if err := d.QueryRow(ctx, "SELECT count(*) FROM jobs WHERE plugin_id = 'probe'").Scan(&held); err != nil {
		t.Fatal(err)
	}
	if held != 0 {
		t.Fatalf("SetPluginJobs left %d jobs of the plugin, want none", held)
	}
}
