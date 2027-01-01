package acceptance

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/grodt-app/grodt/internal/dbtest"
)

func TestLeftoversOfAStoppedRunAreRemoved(t *testing.T) {
	t.Parallel()
	dir := dbtest.New(t)
	leftovers := []string{
		".grodt-backup-0123456789abcdef.db",
		".grodt-restore-fedcba9876543210.db",
	}
	for _, name := range leftovers {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o666); err != nil {
			t.Fatal(err)
		}
	}
	notes := filepath.Join(dir, "notes.txt")
	if err := os.WriteFile(notes, []byte("x"), 0o666); err != nil {
		t.Fatal(err)
	}

	startServer(t, dir)
	for _, name := range leftovers {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("%s is still there after starting the server: %v", name, err)
		}
	}
	if _, err := os.Stat(notes); err != nil {
		t.Fatalf("notes.txt is gone after starting the server: %v", err)
	}
}
