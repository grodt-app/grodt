package backup

import (
	"context"
	"slices"
	"testing"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/dbtest"
)

func TestSyncScheduleWritesTheSettings(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name     string
		settings Settings
		cron     string
		zone     string
	}{
		{"the settings' own time zone", Settings{Enabled: true, Hour: 2, Minute: 15, TimeZone: "America/New_York"},
			"15 2 * * *", "America/New_York"},
		{"the first user's time zone while the settings have none",
			Settings{Enabled: true, Weekly: true, Weekday: 3, Hour: 5}, "0 5 * * 3", "Europe/Budapest"},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			d := dbtest.Seed(t)
			scheduler := backupScheduler(t, d)
			if err := SaveSettings(ctx, d, c.settings); err != nil {
				t.Fatal(err)
			}
			if err := SyncSchedule(ctx, d, scheduler); err != nil {
				t.Fatalf("SyncSchedule: %v", err)
			}
			list, err := scheduler.List(ctx, dbtest.Adam)
			if err != nil {
				t.Fatal(err)
			}
			i := slices.IndexFunc(list, func(j api.Job) bool { return j.ID == "backup" })
			if i < 0 {
				t.Fatalf("the backup job is not listed: %+v", list)
			}
			if j := list[i]; j.Schedule == nil || *j.Schedule != c.cron || j.TimeZone != c.zone {
				t.Errorf("the backup job's schedule = %v in %q, want %q in %q", j.Schedule, j.TimeZone, c.cron, c.zone)
			}
		})
	}
}
