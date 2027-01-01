package acceptance

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/internal/dbtest"
)

// A backup taken before migrating: any command that migrates an older database first backs it up to the
// local folder, and stops without migrating when that backup fails.

// beforeName is the name of a backup taken before migrating.
var beforeName = regexp.MustCompile(`^grodt-backup-\d{8}T\d{6}Z-before-.+\.db\.gz$`)

// allMigrations is every migration's file name, in the order they are applied.
func allMigrations(t *testing.T) []string {
	t.Helper()
	entries, err := os.ReadDir("../internal/db/migrations")
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name() // ReadDir sorts them, as the migrations are applied
	}
	return names
}

// olderMigration is the second-to-last migration, so that a database migrated up to it lacks only the last.
func olderMigration(t *testing.T) string {
	t.Helper()
	names := allMigrations(t)
	if len(names) < 2 {
		t.Fatalf("only %d migrations", len(names))
	}
	return names[len(names)-2]
}

// filesIn lists every file in dir.
func filesIn(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	names := make([]string, len(entries))
	for i, e := range entries {
		names[i] = e.Name()
	}
	return names
}

func TestAnOlderDatabaseIsBackedUpBeforeItIsMigrated(t *testing.T) {
	t.Parallel()
	dir := backupFolder(t)
	setEnv(t, "BACKUP_DIR", dir)
	dataDir := dbtest.New(t)
	older := olderMigration(t)

	setEnv(t, "GRODT_TEST_MIGRATE_UP_TO", older)
	if out, err := runGrodt(t, dataDir, "migrate"); err != nil {
		t.Fatalf("migrate up to %s: %v\n%s", older, err, out)
	}
	if files := filesIn(t, dir); len(files) != 0 {
		t.Fatalf("migrating up to %s backed up: %v", older, files)
	}

	setEnv(t, "GRODT_TEST_MIGRATE_UP_TO", "")
	if out, err := runGrodt(t, dataDir, "migrate"); err != nil {
		t.Fatalf("migrate: %v\n%s", err, out)
	}
	files := filesIn(t, dir)
	if len(files) != 1 || !beforeName.MatchString(files[0]) {
		t.Fatalf("after migrating, %s holds %v, want one backup taken before migrating", dir, files)
	}

	if out, err := runGrodt(t, dataDir, "migrate"); err != nil {
		t.Fatalf("migrate: %v\n%s", err, out)
	}
	if again := filesIn(t, dir); len(again) != 1 {
		t.Fatalf("an up-to-date database was backed up again: %v", again)
	}

	if out, err := runGrodt(t, dbtest.New(t), "restore", filepath.Join(dir, files[0])); err != nil {
		t.Fatalf("restore: %v\n%s", err, out)
	}
}

func TestAFreshDatabaseIsNotBackedUp(t *testing.T) {
	t.Parallel()
	dir := backupFolder(t)
	setEnv(t, "BACKUP_DIR", dir)

	if out, err := runGrodt(t, dbtest.New(t), "migrate"); err != nil {
		t.Fatalf("migrate: %v\n%s", err, out)
	}
	if files := filesIn(t, dir); len(files) != 0 {
		t.Fatalf("a fresh database was backed up before migrating: %v", files)
	}
}

func TestAFailedBackupBeforeMigratingStopsTheMigration(t *testing.T) {
	t.Parallel()
	inImage(t, "a missing backup folder is created by Docker")
	dataDir := dbtest.New(t)
	older := olderMigration(t)
	setEnv(t, "GRODT_TEST_MIGRATE_UP_TO", older)
	if out, err := runGrodt(t, dataDir, "migrate"); err != nil {
		t.Fatalf("migrate up to %s: %v\n%s", older, err, out)
	}

	setEnv(t, "GRODT_TEST_MIGRATE_UP_TO", "")
	setEnv(t, "BACKUP_DIR", filepath.Join(t.TempDir(), "missing"))
	if out, err := runGrodt(t, dataDir, "migrate"); err == nil || !strings.Contains(out, "backing up before migrating, so nothing was migrated") {
		t.Fatalf("migrate with a backup folder that cannot be made: %v\n%s, want a failure saying nothing was migrated", err, out)
	}

	dir := backupFolder(t)
	setEnv(t, "BACKUP_DIR", dir)
	if out, err := runGrodt(t, dataDir, "migrate"); err != nil {
		t.Fatalf("migrate: %v\n%s", err, out)
	}
	if files := filesIn(t, dir); len(files) != 1 || !beforeName.MatchString(files[0]) {
		t.Fatalf("after the failed backup, %s holds %v, want one backup taken before migrating", dir, files)
	}
}

func TestDataANewerGrodtMigratedIsRefused(t *testing.T) {
	t.Parallel()
	dataDir := dbtest.New(t)
	if out, err := runGrodt(t, dataDir, "migrate"); err != nil {
		t.Fatalf("migrate: %v\n%s", err, out)
	}

	addFutureMigration(t, dataDir, "9999_from_the_future.sql")
	want := "this data was migrated by a newer Grodt, whose newest migration is 9999_from_the_future.sql"
	for _, command := range []string{"migrate", "setup-code"} {
		if out, err := runGrodt(t, dataDir, command); err == nil || !strings.Contains(out, want) {
			t.Fatalf("%s on data a newer Grodt migrated: %v\n%s, want a failure saying %s", command, err, out, want)
		}
	}
}
