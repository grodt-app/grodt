package db_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/grodt-app/grodt/internal/db"
)

// LockDir makes the data folder, so that a server or a migration on a folder that does not exist yet starts.
func TestLockDirMakesTheFolder(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "new", "folder")
	release, err := db.LockDir(dir)
	if err != nil {
		t.Fatalf("LockDir on a folder that does not exist: %v", err)
	}
	defer release()
	if _, err := os.Stat(dir); err != nil {
		t.Fatalf("LockDir left no folder: %v", err)
	}
}
