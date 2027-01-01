package backup

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestLocalPutRemovesOnlyOldTemporaryFiles(t *testing.T) {
	ctx := context.Background()
	l := Local{Dir: t.TempDir()}
	old := time.Now().Add(-25 * time.Hour)
	for _, name := range []string{".grodt-backup-old.tmp", ".grodt-probe-old", "notes.tmp"} {
		path := filepath.Join(l.Dir, name)
		if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(l.Dir, ".grodt-backup-new.tmp"), []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}

	src := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(src, []byte("not a backup"), 0o600); err != nil {
		t.Fatal(err)
	}
	name := FileName(time.Date(2026, 11, 25, 3, 30, 0, 0, time.UTC))
	if err := l.Put(ctx, name, src); err != nil {
		t.Fatalf("Put(%s) = %v, want no error", name, err)
	}

	for _, gone := range []string{".grodt-backup-old.tmp", ".grodt-probe-old"} {
		if _, err := os.Stat(filepath.Join(l.Dir, gone)); !os.IsNotExist(err) {
			t.Fatalf("%s is still there after Put: %v", gone, err)
		}
	}
	for _, kept := range []string{".grodt-backup-new.tmp", "notes.tmp"} {
		if _, err := os.Stat(filepath.Join(l.Dir, kept)); err != nil {
			t.Fatalf("%s is gone after Put: %v", kept, err)
		}
	}
}

func TestLocalPutRefusesANameThatIsNotAGrodtBackups(t *testing.T) {
	ctx := context.Background()
	src := filepath.Join(t.TempDir(), "notes.txt")
	if err := os.WriteFile(src, []byte("not a backup"), 0o600); err != nil {
		t.Fatal(err)
	}
	l := Local{Dir: t.TempDir()}

	err := l.Put(ctx, "notes.txt", src)
	if err == nil || !strings.Contains(err.Error(), "notes.txt is not a Grodt backup's name") {
		t.Fatalf("Put(notes.txt) = %v, want an error saying notes.txt is not a Grodt backup's name", err)
	}
	entries, err := os.ReadDir(l.Dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 0 {
		t.Fatalf("the folder holds %d entries after the refused Put, want none", len(entries))
	}

	name := FileName(time.Date(2026, 11, 25, 3, 30, 0, 0, time.UTC))
	if err := l.Put(ctx, name, src); err != nil {
		t.Fatalf("Put(%s) = %v, want no error", name, err)
	}
	got, err := os.ReadFile(filepath.Join(l.Dir, name))
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != "not a backup" {
		t.Fatalf("%s holds %q, want the source's bytes", name, got)
	}
}
