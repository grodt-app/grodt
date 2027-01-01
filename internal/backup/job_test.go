package backup_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/backup"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/dbtest"
	"github.com/grodt-app/grodt/internal/jobs"
)

// The defaults the migration writes: daily at 03:30, on, in the first user's time zone until a user saves one.
func TestTheBackupSettingsStartDailyAtHalfPastThreeInTheFirstUsersTimeZone(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)

	s, err := backup.LoadSettings(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	if want := (backup.Settings{Enabled: true, Hour: 3, Minute: 30}); s != want {
		t.Fatalf("the defaults = %+v, want %+v", s, want)
	}
	zone, err := s.Zone(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	if zone != "Europe/Budapest" {
		t.Errorf("the defaults' time zone = %q, want the first user's", zone)
	}
	if got, want := s.Cron(), "30 3 * * *"; got != want {
		t.Errorf("the defaults' cron = %q, want %q", got, want)
	}
	if got, want := s.Describe(zone), "Daily at 03:30, Europe/Budapest"; got != want {
		t.Errorf("the defaults described = %q, want %q", got, want)
	}

	// While no zone is saved, the first user's changing moves it too.
	dbtest.Exec(t, d, "UPDATE users SET time_zone = 'America/New_York' WHERE id = $1", dbtest.Adam)
	if zone, err = s.Zone(ctx, d); err != nil {
		t.Fatal(err)
	}
	if zone != "America/New_York" {
		t.Errorf("the defaults' time zone after the user changed = %q, want theirs", zone)
	}

	// Saved, the time zone is the settings' own: the user's no longer moves it.
	s.TimeZone = "Europe/Budapest"
	if err := backup.SaveSettings(ctx, d, s); err != nil {
		t.Fatal(err)
	}
	saved, err := backup.LoadSettings(ctx, d)
	if err != nil {
		t.Fatal(err)
	}
	dbtest.Exec(t, d, "UPDATE users SET time_zone = 'Asia/Tokyo' WHERE id = $1", dbtest.Adam)
	if zone, err = saved.Zone(ctx, d); err != nil {
		t.Fatal(err)
	}
	if zone != "Europe/Budapest" {
		t.Errorf("after the settings were saved their time zone = %q, want theirs", zone)
	}
}

// A destination keeps as many backups as its keep count says, and no file that is not a Grodt backup is touched.
func TestTheBackupJobKeepsTheNewestBackupsOfADestination(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	dir := t.TempDir()
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	var old []string
	for i := 3; i >= 1; i-- {
		name := backup.FileName(now.Add(-time.Duration(i) * time.Hour))
		old = append(old, name)
		if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	for _, name := range []string{"notes.txt", ".grodt-backup-x.tmp"} {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("mine"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	clock := func() time.Time { return now }
	job := &backup.Job{DB: d, Version: "test", Now: clock,
		Enabled: func(context.Context) ([]backup.EnabledDestination, error) {
			return []backup.EnabledDestination{{ID: backup.LocalID, Name: backup.LocalName, Keep: 2,
				Destination: backup.Local{Dir: dir, Now: clock}}}, nil
		}}
	if _, err := job.Run(ctx, jobs.Call{Run: uuid.NewV7(), Created: now}); err != nil {
		t.Fatalf("the backup run = %v, want no error", err)
	}

	names := folderNames(t, dir)
	newest := backup.FileName(now) // the run's own, after the oldest three
	for _, want := range []string{old[2], newest, "notes.txt", ".grodt-backup-x.tmp"} {
		if !slices.Contains(names, want) {
			t.Errorf("the folder holds %v, want %s kept", names, want)
		}
	}
	for _, gone := range old[:2] {
		if slices.Contains(names, gone) {
			t.Errorf("the folder holds %s, want it pruned: %v", gone, names)
		}
	}
}

// Turned off, the local folder takes no backup.
func TestTheBackupJobStoresNothingWithNoDestinationOn(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	dir := t.TempDir()
	now := time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC)
	name := backup.FileName(now)
	if err := os.WriteFile(filepath.Join(dir, name), []byte(name), 0o600); err != nil {
		t.Fatal(err)
	}
	job := &backup.Job{DB: d, Version: "test", Now: func() time.Time { return now },
		Enabled: func(context.Context) ([]backup.EnabledDestination, error) { return nil, nil }}
	got, err := job.Run(ctx, jobs.Call{Run: uuid.NewV7(), Created: now})
	if err != nil {
		t.Fatalf("the backup run = %v, want no error", err)
	}
	if want := jobs.Done("No destination is on."); !reflect.DeepEqual(got, want) {
		t.Errorf("the run with no destination on = %+v, want %+v", got, want)
	}
	if names := folderNames(t, dir); !slices.Equal(names, []string{name}) {
		t.Errorf("the folder holds %v, want only %s", names, name)
	}
}

// A manual backup is named as one: FileNameManual, sealed when the settings hold a passphrase.
func TestAManualBackupIsNamedManual(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	dir := t.TempDir()
	now := time.Date(2026, 12, 2, 9, 30, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	job := &backup.Job{DB: d, Version: "test", Now: clock,
		Enabled: func(context.Context) ([]backup.EnabledDestination, error) {
			return []backup.EnabledDestination{{ID: backup.LocalID, Name: backup.LocalName, Keep: 7,
				Destination: backup.Local{Dir: dir, Now: clock}}}, nil
		}}
	if _, err := job.Run(ctx, jobs.Call{Run: uuid.NewV7(), Created: now, Args: json.RawMessage(`{"manual":true}`)}); err != nil {
		t.Fatalf("the manual backup run = %v, want no error", err)
	}
	names := folderNames(t, dir)
	if len(names) != 1 || !strings.Contains(names[0], "-manual.db.gz") {
		t.Errorf("the folder holds %v, want only a manual backup", names)
	}
}

// Back up now stores in the destinations it names, and in no other that is on.
func TestBackUpNowStoresOnlyInTheChosenDestinations(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	seal(t, d)
	now := time.Date(2026, 12, 2, 9, 30, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	a, dirA := testDestination(t, "a", "A", clock)
	b, dirB := testDestination(t, "b", "B", clock)
	job := &backup.Job{DB: d, Version: "test", Now: clock,
		Enabled: func(context.Context) ([]backup.EnabledDestination, error) {
			return []backup.EnabledDestination{a, b}, nil
		}}
	if _, err := job.Run(ctx, jobs.Call{Run: uuid.NewV7(), Created: now,
		Args: json.RawMessage(`{"manual":true,"destinations":["b"]}`)}); err != nil {
		t.Fatalf("the backup run = %v, want no error", err)
	}
	if names := folderNames(t, dirB); len(names) != 1 || !strings.Contains(names[0], "-manual.db.gz") {
		t.Errorf("the chosen destination holds %v, want only a manual backup", names)
	}
	if names := folderNames(t, dirA); len(names) != 0 {
		t.Errorf("the destination left out holds %v, want nothing", names)
	}
}

// A run with no arguments is automatic and goes to every destination that is on.
func TestAnAutomaticBackupGoesToEveryDestinationThatIsOn(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	seal(t, d)
	now := time.Date(2026, 12, 2, 9, 30, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	a, dirA := testDestination(t, "a", "A", clock)
	b, dirB := testDestination(t, "b", "B", clock)
	job := &backup.Job{DB: d, Version: "test", Now: clock,
		Enabled: func(context.Context) ([]backup.EnabledDestination, error) {
			return []backup.EnabledDestination{a, b}, nil
		}}
	if _, err := job.Run(ctx, jobs.Call{Run: uuid.NewV7(), Created: now}); err != nil {
		t.Fatalf("the backup run = %v, want no error", err)
	}
	for _, dir := range []string{dirA, dirB} {
		if names := folderNames(t, dir); !slices.Equal(names, []string{backup.FileName(now) + backup.SealedSuffix}) {
			t.Errorf("the destination holds %v, want the plain backup", names)
		}
	}
}

// A run whose chosen destinations are all off stores nothing, as one with no destination on.
func TestBackUpNowWithOnlyDestinationsThatAreOffStoresNothing(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	d := dbtest.Seed(t)
	now := time.Date(2026, 12, 2, 9, 30, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	a, dirA := testDestination(t, "a", "A", clock)
	b, dirB := testDestination(t, "b", "B", clock)
	job := &backup.Job{DB: d, Version: "test", Now: clock,
		Enabled: func(context.Context) ([]backup.EnabledDestination, error) {
			return []backup.EnabledDestination{a, b}, nil
		}}
	got, err := job.Run(ctx, jobs.Call{Run: uuid.NewV7(), Created: now,
		Args: json.RawMessage(`{"manual":true,"destinations":["c"]}`)})
	if err != nil {
		t.Fatalf("the backup run = %v, want no error", err)
	}
	if want := jobs.Done("No destination is on."); !reflect.DeepEqual(got, want) {
		t.Errorf("the run = %+v, want %+v", got, want)
	}
	for _, dir := range []string{dirA, dirB} {
		if names := folderNames(t, dir); len(names) != 0 {
			t.Errorf("the destination holds %v, want nothing", names)
		}
	}
}

// testDestination is a destination that stores into a folder of its own, keeping 7.
func testDestination(t *testing.T, id, name string, clock func() time.Time) (backup.EnabledDestination, string) {
	t.Helper()
	dir := t.TempDir()
	return backup.EnabledDestination{ID: id, Name: name, Keep: 7,
		Destination: backup.Local{Dir: dir, Now: clock}}, dir
}

// seal gives the backup settings a passphrase, so that the job stores in a destination that is not the local folder:
// it refuses to send a backup that is not encrypted.
func seal(t *testing.T, q db.Querier) {
	t.Helper()
	dbtest.Exec(t, q, "UPDATE backup_settings SET passphrase = 'ten words of the kit'")
}

// folderNames lists the folder's entries, sorted.
func folderNames(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	slices.Sort(names)
	return names
}
