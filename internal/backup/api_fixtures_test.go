package backup_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/grodt-app/grodt/internal/apitest"
)

// start starts a Grodt in-process on a new database and its own backup folder, with its jobs running, waits for the
// first backup, applies configure in order, and returns the server, a client logged in as Adam, and the folder.
func start(t *testing.T, configure ...func(*apitest.Config)) (*apitest.Server, *apitest.Client, string) {
	t.Helper()
	dir := t.TempDir()
	opts := append([]func(*apitest.Config){func(cfg *apitest.Config) {
		cfg.BackupDir = dir
		cfg.TestJobs = t.TempDir()
	}}, configure...)
	s, c := apitest.Start(t, opts...)
	s.StartJobs(t)
	apitest.WaitIdle(t, c, "backup")
	return s, c, dir
}

// backupFiles lists the Grodt backups in dir, oldest first.
func backupFiles(t *testing.T, dir string) []string {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, e := range entries {
		if apitest.BackupName.MatchString(e.Name()) {
			names = append(names, e.Name())
		}
	}
	return names
}

// mustBackUp runs a backup that must succeed into dir, in a second of its own, and returns the path of the file it
// added.
func mustBackUp(t *testing.T, c *apitest.Client, dir string) string {
	t.Helper()
	apitest.NextSecond()
	before := backupFiles(t, dir)
	if run := apitest.RunBackup(t, c); run.State != "succeeded" || !strings.HasPrefix(apitest.Text(run.Summary), "Stored in 1 of 1 destinations, ") {
		t.Fatalf("the backup run = %+v (summary %q, error %q), want stored in the local folder", run, apitest.Text(run.Summary), apitest.Text(run.Error))
	}
	for _, name := range backupFiles(t, dir) {
		if !slices.Contains(before, name) {
			return filepath.Join(dir, name)
		}
	}
	t.Fatalf("the backup run added no file to %s: %v", dir, backupFiles(t, dir))
	return ""
}
