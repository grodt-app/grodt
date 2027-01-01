package backup

import (
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/format"
	"github.com/grodt-app/grodt/internal/jobs"
)

func TestScreenBackups(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	f := format.For("en-GB")
	loc := time.UTC
	automatic := FileName(now.Add(-2 * time.Hour))
	manual := FileNameManual(now.Add(-time.Hour))
	before := FileNameBefore(now.Add(-3*time.Hour), "v0.3.0")
	sealed := FileName(now.Add(-4*time.Hour)) + SealedSuffix
	locations := []ScreenLocation{
		{ID: LocalID, Files: []File{{Name: automatic, Size: 1000}, {Name: manual, Size: 2000}}},
		{ID: "vault.folder", Files: []File{{Name: automatic, Size: 999}, {Name: before, Size: 500}, {Name: sealed, Size: 100}}},
		{ID: "broken.folder", FilesError: errors.New("the bucket is down")},
	}
	merged := mergeBackups(locations)
	items := screenBackups(merged, f, loc, now)

	if len(items) != 4 {
		t.Fatalf("the items = %+v, want the four backups", items)
	}
	if got, want := []string{items[0].Name, items[1].Name, items[2].Name, items[3].Name},
		[]string{manual, automatic, before, sealed}; !slices.Equal(got, want) {
		t.Errorf("the items are %v, want %v first: newest first", got, want)
	}
	if items[0].Kind != "manual" || items[0].Version != nil {
		t.Errorf("the manual item = %+v, want kind manual and no version", items[0])
	}
	if items[2].Kind != "automatic" || items[2].Version == nil || *items[2].Version != "v0.3.0" {
		t.Errorf("the before-update item = %+v, want automatic, before v0.3.0", items[2])
	}
	if got, want := items[1].Locations, []string{LocalID, "vault.folder"}; !slices.Equal(got, want) {
		t.Errorf("the automatic item's locations = %v, want %v", got, want)
	}
	if want := f.Bytes(1000); items[1].Size != want {
		t.Errorf("the automatic item's size = %q, want %q from the first location", items[1].Size, want)
	}
	if !items[3].Sealed || items[0].Sealed {
		t.Errorf("sealed: %v for the sealed backup, %v for the plain one, want true and false", items[3].Sealed, items[0].Sealed)
	}
	if want := f.RelativeDateTime(now.Add(-time.Hour), loc, now); items[0].Time != want {
		t.Errorf("the newest item's time = %q, want %q", items[0].Time, want)
	}
	for _, item := range items {
		if slices.Contains(item.Locations, "broken.folder") {
			t.Errorf("the item %q is held by the location whose listing failed", item.Name)
		}
	}

	kinds := screenKinds(merged, f, loc, now)
	if len(kinds) != 2 || kinds[0].Kind != "automatic" || kinds[1].Kind != "manual" {
		t.Fatalf("the kinds = %+v, want automatic then manual", kinds)
	}
	if kinds[0].Count != 3 || kinds[0].Size != f.Bytes(1600) {
		t.Errorf("the automatic kind = %+v, want 3 backups of 1.6 kB", kinds[0])
	}
	if kinds[1].Count != 1 || kinds[1].Size != f.Bytes(2000) {
		t.Errorf("the manual kind = %+v, want 1 backup of 2.0 kB", kinds[1])
	}
	if want := f.RelativeDateTime(now.Add(-2*time.Hour), loc, now); kinds[0].Newest != want {
		t.Errorf("the automatic kind's newest = %q, want %q", kinds[0].Newest, want)
	}
}

func TestScreenLast(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	f := format.For("en-GB")
	loc := time.UTC
	created := now.Add(-time.Hour)
	in := ScreenInput{Now: now, Names: map[string]string{LocalID: LocalName, "vault.folder": "Vault folder"},
		Results: []ScreenResult{
			{Destination: LocalID, CreatedAt: created},
			{Destination: "vault.folder", Error: new("the bucket is down"), CreatedAt: created},
		}}
	last := screenLast(in, f, loc)
	if last == nil {
		t.Fatal("the last backup is nil, want the run")
	}
	if want := f.RelativeDateTime(created, loc, now); last.Time != want {
		t.Errorf("the last backup's time = %q, want %q", last.Time, want)
	}
	if last.Stored != 1 {
		t.Errorf("the last backup stored in %d locations, want 1", last.Stored)
	}
	if len(last.Failed) != 1 || last.Failed[0].Location != "vault.folder" || last.Failed[0].Name != "Vault folder" ||
		last.Failed[0].Text != "the bucket is down" {
		t.Errorf("the last backup's failures = %+v, want the vault's", last.Failed)
	}
	// A restored database's results have no job_runs row: their newest time says when the run was.
	restored := ScreenInput{Now: now, Results: []ScreenResult{{Destination: LocalID, CreatedAt: created}}}
	if got := screenLast(restored, f, loc); got == nil || got.Time != f.RelativeDateTime(created, loc, now) {
		t.Errorf("the restored last backup = %+v, want its result's time", got)
	}
	if screenLast(ScreenInput{Now: now, Locale: "en-GB"}, f, loc) != nil {
		t.Error("the last backup is not nil when the job never ran")
	}
}

func TestScreenNext(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 12, 2, 12, 0, 0, 0, time.UTC)
	next := time.Date(2026, 12, 3, 3, 30, 0, 0, time.UTC)
	f := format.For("en-GB")
	loc := time.UTC
	if got := screenNext(ScreenInput{Settings: Settings{Enabled: true}, Job: &api.Job{NextRunAt: &next}, Now: now}, f, loc); got == nil || *got != "Tomorrow, 03:30" {
		t.Errorf("the next backup = %v, want Tomorrow, 03:30", got)
	}
	if got := screenNext(ScreenInput{Settings: Settings{Enabled: false}, Job: &api.Job{NextRunAt: &next}, Now: now}, f, loc); got != nil {
		t.Errorf("the next backup = %v with automatic backups off, want nil", got)
	}
}

func TestScreen(t *testing.T) {
	t.Parallel()
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	budapest, err := time.LoadLocation("Europe/Budapest")
	if err != nil {
		t.Fatal(err)
	}
	f := format.For("en-GB")

	t.Run("the settings and the confirmed passphrase", func(t *testing.T) {
		t.Parallel()
		for _, c := range []struct {
			name string
			at   time.Time
			want string
		}{
			{"confirmed during the day", time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC), "2026-11-27"},
			{"confirmed late, the next day in the user's zone", time.Date(2026, 11, 27, 23, 30, 0, 0, time.UTC), "2026-11-28"},
		} {
			t.Run(c.name, func(t *testing.T) {
				t.Parallel()
				in := ScreenInput{Locale: "en-GB", TimeZone: new("Europe/Budapest"), Now: now,
					PassphraseSet: true, PassphraseConfirmedAt: &c.at}
				got := Screen(in)
				if got.Settings.PassphraseConfirmedAt == nil || *got.Settings.PassphraseConfirmedAt != f.Date(c.want) {
					t.Errorf("the confirmed passphrase date = %v, want %q, the user's day", got.Settings.PassphraseConfirmedAt, f.Date(c.want))
				}
			})
		}
		empty := Screen(ScreenInput{Locale: "en-GB", Now: now})
		if empty.Settings.PassphraseConfirmedAt != nil {
			t.Errorf("the confirmed passphrase date = %v without one, want nil", empty.Settings.PassphraseConfirmedAt)
		}
		if empty.Last != nil || empty.Next != nil || len(empty.Kinds) != 0 || len(empty.Backups) != 0 || len(empty.Locations) != 0 {
			t.Errorf("an empty screen = %+v, want no last, next, kinds, backups or locations", empty)
		}
	})

	t.Run("the local folder's path", func(t *testing.T) {
		t.Parallel()
		in := ScreenInput{Locale: "en-GB", Now: now, LocalDir: "/srv/grodt/backups",
			Locations: []ScreenLocation{{ID: LocalID, Name: LocalName}, {ID: "vault.folder", Name: "Vault folder"}}}
		got := Screen(in)
		if got.Locations[0].Folder == nil || *got.Locations[0].Folder != "/srv/grodt/backups" {
			t.Errorf("the local folder's path = %v, want %q", got.Locations[0].Folder, "/srv/grodt/backups")
		}
		if got.Locations[1].Folder != nil {
			t.Errorf("a plugin location's path = %v, want nil", got.Locations[1].Folder)
		}
		none := Screen(ScreenInput{Locale: "en-GB", Now: now,
			Locations: []ScreenLocation{{ID: LocalID, Name: LocalName}}})
		if none.Locations[0].Folder != nil {
			t.Errorf("the local folder's path = %v without a dir, want nil", none.Locations[0].Folder)
		}
	})

	t.Run("weekly settings and the next backup", func(t *testing.T) {
		t.Parallel()
		next := time.Date(2026, 12, 2, 2, 15, 0, 0, time.UTC)
		in := ScreenInput{Settings: Settings{Enabled: true, Weekly: true, Weekday: 3, Hour: 2, Minute: 15,
			TimeZone: "Europe/Budapest"}, Zone: "Europe/Budapest", Locale: "en-GB",
			TimeZone: new("Europe/Budapest"), Now: now, Job: &api.Job{NextRunAt: &next}}
		got := Screen(in)
		if got.Settings.Frequency != "weekly" || got.Settings.Weekday == nil || *got.Settings.Weekday != 3 ||
			got.Settings.Time != "02:15" || got.Settings.TimeZone != "Europe/Budapest" {
			t.Errorf("the settings = %+v, want weekly on Wednesday at 02:15 in Europe/Budapest", got.Settings)
		}
		if want := "Every Wednesday at 02:15, Europe/Budapest. Next backup " + f.DateTime(next, budapest) + "."; got.Schedule != want {
			t.Errorf("the schedule = %q, want %q", got.Schedule, want)
		}
		if got.Next == nil || *got.Next != f.RelativeDateTime(next, budapest, now) {
			t.Errorf("the next backup = %v, want %q", got.Next, f.RelativeDateTime(next, budapest, now))
		}
	})

	for _, c := range []struct {
		name   string
		active *api.JobRun
		busy   bool
	}{
		{"a running run", &api.JobRun{State: jobs.StateRunning, RunAt: now.Add(time.Hour)}, true},
		{"a run due before now", &api.JobRun{State: jobs.StateQueued, RunAt: now.Add(-time.Minute)}, true},
		{"a run due now", &api.JobRun{State: jobs.StateQueued, RunAt: now}, true},
		{"a run due later", &api.JobRun{State: jobs.StateQueued, RunAt: now.Add(time.Minute)}, false},
		{"no run", nil, false},
	} {
		t.Run("busy with "+c.name, func(t *testing.T) {
			t.Parallel()
			in := ScreenInput{Settings: Settings{Enabled: true, Hour: 3, Minute: 30, TimeZone: "Europe/Budapest"}, Now: now}
			if c.active != nil {
				in.Job = &api.Job{Active: c.active}
			}
			if got := Screen(in).Busy; got != c.busy {
				t.Errorf("the screen with %s is busy %v, want %v", c.name, got, c.busy)
			}
		})
	}
}
