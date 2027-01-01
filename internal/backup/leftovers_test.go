package backup

import (
	"os"
	"path/filepath"
	"slices"
	"testing"
)

func TestRemoveLeftoversRemovesOnlyHiddenCopies(t *testing.T) {
	dir := t.TempDir()
	copies := []string{
		".grodt-backup-0123456789abcdef.db",
		".grodt-backup-0123456789abcdef.db-journal",
		".grodt-restore-fedcba9876543210.db",
		".grodt-restore-fedcba9876543210.db-wal",
		".grodt-restore-fedcba9876543210.db-shm",
	}
	keepers := []string{
		"grodt.db",
		"grodt.db-wal",
		"grodt.lock",
		".grodt-backup-notes.txt",
		"grodt-backup-20261125T033000Z.db.gz",
	}
	for _, name := range append(slices.Clone(copies), keepers...) {
		if err := os.WriteFile(filepath.Join(dir, name), []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.Mkdir(filepath.Join(dir, ".grodt-backup-aaaa.db"), 0o700); err != nil {
		t.Fatal(err)
	}

	removed, err := RemoveLeftovers(dir)
	if err != nil {
		t.Fatalf("RemoveLeftovers: %v", err)
	}
	want := slices.Clone(copies)
	slices.Sort(want)
	if !slices.Equal(removed, want) {
		t.Fatalf("removed %v, want %v", removed, want)
	}
	for _, name := range append(slices.Clone(keepers), ".grodt-backup-aaaa.db") {
		if _, err := os.Stat(filepath.Join(dir, name)); err != nil {
			t.Fatalf("%s is gone: %v", name, err)
		}
	}
	for _, name := range copies {
		if _, err := os.Stat(filepath.Join(dir, name)); !os.IsNotExist(err) {
			t.Fatalf("%s still exists: %v", name, err)
		}
	}
}

func TestRemoveLeftoversOfAMissingFolder(t *testing.T) {
	removed, err := RemoveLeftovers(filepath.Join(t.TempDir(), "none"))
	if err != nil {
		t.Fatalf("RemoveLeftovers of a missing folder: %v", err)
	}
	if len(removed) != 0 {
		t.Fatalf("removed %v from a missing folder, want nothing", removed)
	}
}
