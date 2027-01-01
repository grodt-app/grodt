package backup

import (
	"testing"
	"time"
)

func TestIsName(t *testing.T) {
	for _, c := range []struct {
		name string
		want bool
	}{
		{"grodt-backup-20261127T210000Z.db.gz", true},
		{"grodt-backup-20261127T210000Z.db.gz.age", true},
		{"grodt-backup-20261127T210000Z-before-v0.3.0.db.gz", true},
		{"grodt-backup-20261127T210000Z-before-v0.2.0-3-gabc1234-dirty.db.gz.age", true},
		{"grodt-backup-20261127T210000Z-before-.db.gz", false},
		{"grodt-backup-20261127T210000Z-before-a/b.db.gz", false},
		{"grodt-backup-20261127T210000Z-manual.db.gz", true},
		{"grodt-backup-20261127T210000Z-manual.db.gz.age", true},
		{"grodt-backup-20261127T210000Z-manual-x.db.gz", false},
		{"grodt-backup-x.db.gz", false},
	} {
		if got := IsName(c.name); got != c.want {
			t.Errorf("IsName(%q) = %v; want %v", c.name, got, c.want)
		}
	}
}

func TestFileNameBefore(t *testing.T) {
	at := time.Date(2026, 11, 27, 21, 0, 0, 0, time.UTC)
	if got, want := FileNameBefore(at, "v0.3.0"), "grodt-backup-20261127T210000Z-before-v0.3.0.db.gz"; got != want {
		t.Errorf("FileNameBefore = %q; want %q", got, want)
	}
}

func TestFileNameManual(t *testing.T) {
	at := time.Date(2026, 12, 2, 9, 30, 0, 0, time.UTC)
	if got, want := FileNameManual(at), "grodt-backup-20261202T093000Z-manual.db.gz"; got != want {
		t.Errorf("FileNameManual = %q; want %q", got, want)
	}
}

func TestKind(t *testing.T) {
	for _, c := range []struct {
		name string
		want string
	}{
		{"grodt-backup-20261202T093000Z.db.gz", "automatic"},
		{"grodt-backup-20261202T093000Z.db.gz.age", "automatic"},
		{"grodt-backup-20261202T093000Z-manual.db.gz", "manual"},
		{"grodt-backup-20261202T093000Z-manual.db.gz.age", "manual"},
		{"grodt-backup-20261127T210000Z-before-v0.3.0.db.gz", "automatic"},
		{"grodt-backup-test-abc", ""},
		{"notes.txt", ""},
	} {
		if got := Kind(c.name); got != c.want {
			t.Errorf("Kind(%q) = %q; want %q", c.name, got, c.want)
		}
	}
}

func TestNameVersion(t *testing.T) {
	at := time.Date(2026, 11, 27, 21, 0, 0, 0, time.UTC)
	for _, tc := range []struct {
		name string
		want *string
	}{
		{FileNameBefore(at, "v0.3.0"), new("v0.3.0")},
		{FileNameBefore(at, "v0.3.0") + SealedSuffix, new("v0.3.0")},
		{FileNameManual(at), nil},
		{FileName(at), nil},
		{"notes.txt", nil},
	} {
		got := NameVersion(tc.name)
		if (got == nil) != (tc.want == nil) || got != nil && *got != *tc.want {
			t.Errorf("NameVersion(%q) = %v, want %v", tc.name, got, tc.want)
		}
	}
}
