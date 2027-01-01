package backup

import (
	"context"
	"testing"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/format"
	"github.com/grodt-app/grodt/internal/jobs"
	"github.com/grodt-app/grodt/internal/plugins"
	"github.com/grodt-app/grodt/sdk"
)

// fakeDestination is a destination of a test: the files it lists, or why it cannot.
type fakeDestination struct {
	files []File
	err   error
}

func (f fakeDestination) Put(context.Context, string, string) error { return nil }
func (f fakeDestination) List(context.Context) ([]File, error)      { return f.files, f.err }
func (f fakeDestination) Get(context.Context, string, string) error { return nil }
func (f fakeDestination) Delete(context.Context, string) error      { return nil }

// backupScheduler is a scheduler with the backup job declared in d, which lists the job's runs.
func backupScheduler(t *testing.T, d *db.DB) *jobs.Scheduler {
	t.Helper()
	done := func(context.Context, jobs.Call) (jobs.Result, error) { return jobs.Done("done"), nil }
	s := jobs.New(d, uuid.NewV7(), []jobs.Job{
		{ID: "backup", Key: "backup", Scope: jobs.System, Settable: true, Run: done},
	})
	if err := s.Declare(context.Background()); err != nil {
		t.Fatalf("declaring the jobs: %v", err)
	}
	return s
}

// readyLocal is the local folder the handler passes, holding files and ready to take a backup.
func readyLocal(files []File) []DestinationEntry {
	return []DestinationEntry{{ID: LocalID, Name: LocalName, On: true, Keep: DefaultKeep,
		Destination: fakeDestination{files: files}, State: func() (string, error) { return "ready", nil }}}
}

// storedLocations are the location rows the handler passes LoadScreen.
func storedLocations(t *testing.T, d *db.DB) []Location {
	t.Helper()
	locations, err := LoadLocations(context.Background(), d)
	if err != nil {
		t.Fatalf("loading the locations: %v", err)
	}
	return locations
}

func TestLoadScreenReadsTheSettings(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	if err := SaveSettings(ctx, d, Settings{Enabled: true, Hour: 2, Minute: 15, TimeZone: "Europe/Budapest"}); err != nil {
		t.Fatal(err)
	}
	in, err := LoadScreen(ctx, d, backupScheduler(t, d), nil, readyLocal(nil), storedLocations(t, d), nil, dbtest.Adam, "en-GB", new("Europe/Budapest"), now)
	if err != nil {
		t.Fatalf("LoadScreen: %v", err)
	}
	if want := (Settings{Enabled: true, Hour: 2, Minute: 15, TimeZone: "Europe/Budapest"}); in.Settings != want {
		t.Errorf("the settings = %+v, want %+v", in.Settings, want)
	}
	if in.Zone != "Europe/Budapest" {
		t.Errorf("the zone = %q, want Europe/Budapest", in.Zone)
	}
	if in.PassphraseSet || in.RestoredUnencrypted {
		t.Errorf("the passphrase is set %v and the restore unencrypted %v, want neither", in.PassphraseSet, in.RestoredUnencrypted)
	}
	if in.Locale != "en-GB" || in.TimeZone == nil || *in.TimeZone != "Europe/Budapest" || !in.Now.Equal(now) {
		t.Errorf("the screen's locale, time zone or now = %q, %v, %v, want en-GB, Europe/Budapest, %v",
			in.Locale, in.TimeZone, in.Now, now)
	}
}

func TestLoadScreenReadsThePassphrase(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	dbtest.Exec(t, d, `UPDATE backup_settings SET passphrase = 'ten words of the kit', restored_unencrypted = 1,
		passphrase_confirmed_at = '2026-11-27T09:00:00.000000Z'`)
	in, err := LoadScreen(ctx, d, backupScheduler(t, d), nil, readyLocal(nil), storedLocations(t, d), nil, dbtest.Adam, "en-GB", nil, time.Now())
	if err != nil {
		t.Fatalf("LoadScreen: %v", err)
	}
	if !in.PassphraseSet || !in.RestoredUnencrypted {
		t.Errorf("the passphrase is set %v and the restore unencrypted %v, want both", in.PassphraseSet, in.RestoredUnencrypted)
	}
	if in.PassphraseConfirmedAt == nil || !in.PassphraseConfirmedAt.Equal(time.Date(2026, 11, 27, 9, 0, 0, 0, time.UTC)) {
		t.Errorf("the passphrase was confirmed at %v, want 2026-11-27 09:00 UTC", in.PassphraseConfirmedAt)
	}

	t.Run("a passphrase confirmed before it was recorded", func(t *testing.T) {
		t.Parallel()
		d := dbtest.Seed(t)
		dbtest.Exec(t, d, `UPDATE backup_settings SET passphrase = 'ten words of the kit', passphrase_confirmed_at = NULL`)
		in, err := LoadScreen(ctx, d, backupScheduler(t, d), nil, readyLocal(nil), storedLocations(t, d), nil, dbtest.Adam, "en-GB", nil, time.Now())
		if err != nil {
			t.Fatalf("LoadScreen: %v", err)
		}
		if in.PassphraseConfirmedAt != nil {
			t.Errorf("the passphrase was confirmed at %v, want nil: it was confirmed before Grodt recorded it", in.PassphraseConfirmedAt)
		}
	})
}

func TestLoadScreenReadsTheJob(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	scheduler := backupScheduler(t, d)
	if _, err := scheduler.SetSchedule(ctx, d, "backup", "15 2 * * *", "Europe/Budapest"); err != nil {
		t.Fatal(err)
	}
	in, err := LoadScreen(ctx, d, scheduler, nil, readyLocal(nil), storedLocations(t, d), nil, dbtest.Adam, "en-GB", nil, time.Now())
	if err != nil {
		t.Fatalf("LoadScreen: %v", err)
	}
	if in.Job == nil || in.Job.ID != "backup" || in.Job.NextRunAt == nil {
		t.Errorf("the job = %+v, want the backup job with its next run", in.Job)
	}
}

func TestLoadScreenReadsTheLastRunWithoutAWindow(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	first := time.Date(2026, 11, 1, 3, 30, 0, 0, time.UTC)
	scheduler := backupScheduler(t, d)
	run := uuid.MustParse("00000000-0000-7000-8000-0000000000aa")
	dbtest.Exec(t, d, `INSERT INTO job_runs (id, job_id, state, run_at, created_at) VALUES ($1, 'backup', 'succeeded', $2, $2)`,
		run.String(), first)
	dbtest.Exec(t, d, `INSERT INTO backup_results (run_id, destination, file, size, at) VALUES ($1, 'local', 'grodt-backup-20260101T000000Z.db.gz', 10, $2)`,
		run.String(), first)
	for i := 1; i <= 21; i++ { // no result: the last backup is still the run that stored a file
		at := first.Add(time.Duration(i) * time.Minute)
		dbtest.Exec(t, d, `INSERT INTO job_runs (id, job_id, state, run_at, created_at) VALUES ($1, 'backup', 'succeeded', $2, $2)`,
			uuid.NewV7().String(), at)
	}
	in, err := LoadScreen(ctx, d, scheduler, nil, readyLocal(nil), storedLocations(t, d), nil, dbtest.Adam, "en-GB", nil, now)
	if err != nil {
		t.Fatalf("LoadScreen: %v", err)
	}
	last := Screen(in).Last
	if want := format.For("en-GB").RelativeDateTime(first, time.UTC, now); last == nil || last.Time != want || last.Stored != 1 {
		t.Errorf("the last backup = %+v, want the run that stored a file at %v", last, first)
	}
	if in.Names[LocalID] != LocalName {
		t.Errorf("the names = %v, want the local folder's", in.Names)
	}
}

func TestLoadScreenReadsTheLastResults(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	run := uuid.NewV7()
	dbtest.Exec(t, d, `INSERT INTO backup_results (run_id, destination, file, size, at) VALUES ($1, 'local', 'stored', 1, $2)`,
		run.String(), now.Add(-time.Hour))
	dbtest.Exec(t, d, `INSERT INTO backup_results (run_id, destination, file, size, error, at) VALUES ($1, 'vault.folder', 'failed', 1, 'the disk went away', $2)`,
		run.String(), now)
	in, err := LoadScreen(ctx, d, backupScheduler(t, d), nil, readyLocal(nil), storedLocations(t, d), nil, dbtest.Adam, "en-GB", nil, now)
	if err != nil {
		t.Fatalf("LoadScreen: %v", err)
	}
	if len(in.Results) != 2 {
		t.Fatalf("the results = %+v, want the run's two", in.Results)
	}
	last := Screen(in).Last
	if last == nil || last.Stored != 1 || len(last.Failed) != 1 || last.Failed[0].Location != "vault.folder" ||
		last.Failed[0].Text != "the disk went away" {
		t.Errorf("the last backup = %+v, want the local folder's success and the vault's failure", last)
	}
}

func TestLoadScreenListsTheLocationsFiles(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	file := File{Name: "grodt-backup-20260101T000000Z.db.gz", Size: 10, Time: time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)}
	in, err := LoadScreen(ctx, d, backupScheduler(t, d), nil, readyLocal([]File{file}), storedLocations(t, d), nil, dbtest.Adam, "en-GB", nil, time.Now())
	if err != nil {
		t.Fatalf("LoadScreen: %v", err)
	}
	row := in.Locations[0]
	if len(row.Files) != 1 || row.Files[0] != file {
		t.Errorf("the destination's files = %+v, want %+v", row.Files, file)
	}
	if row.State != "ready" || !row.On || row.Keep != DefaultKeep || row.StateReason != nil {
		t.Errorf("the destination = %+v, want the local folder ready, on, keeping %d", row, DefaultKeep)
	}
}

func TestLoadScreenListsAnUnavailableLocation(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	dbtest.Exec(t, d, `INSERT INTO backup_locations (id, destination, name, enabled, keep) VALUES ('vault.folder', 'vault.folder', NULL, 1, 3)`)
	found := []plugins.Found{{Folder: "vault", Manifest: &sdk.Manifest{ID: "vault",
		BackupDestinations: map[string]sdk.BackupDestinationInfo{"folder": {Name: "Probe folder"}}}}}
	in, err := LoadScreen(ctx, d, backupScheduler(t, d), found, readyLocal(nil), storedLocations(t, d), nil, dbtest.Adam, "en-GB", nil, time.Now())
	if err != nil {
		t.Fatalf("LoadScreen: %v", err)
	}
	if len(in.Locations) != 2 {
		t.Fatalf("the locations = %+v, want the local folder and the unavailable one", in.Locations)
	}
	row := in.Locations[1]
	if row.ID != "vault.folder" || row.Name != "Probe folder" || row.PluginID == nil || *row.PluginID != "vault" ||
		row.State != "unavailable" || !row.On || row.Keep != 3 || row.StateReason == nil || *row.StateReason != unavailableReason {
		t.Errorf("the unavailable destination = %+v, want vault.folder named Probe folder, unavailable, on, keeping 3", row)
	}
}
