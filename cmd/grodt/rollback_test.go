package main

import (
	"testing"
	"time"
)

func TestPickBackup(t *testing.T) {
	since := time.Date(2026, 12, 13, 10, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name    string
		names   []string
		version string
		want    string
		wantOK  bool
	}{
		{
			name:    "matching db.gz at since",
			names:   []string{"grodt-backup-20261213T100000Z-before-v0.18.1.db.gz"},
			version: "v0.18.1",
			want:    "grodt-backup-20261213T100000Z-before-v0.18.1.db.gz",
			wantOK:  true,
		},
		{
			name:    "matching sealed db.gz.age",
			names:   []string{"grodt-backup-20261213T120000Z-before-v0.18.1.db.gz.age"},
			version: "v0.18.1",
			want:    "grodt-backup-20261213T120000Z-before-v0.18.1.db.gz.age",
			wantOK:  true,
		},
		{
			name: "newer one wins",
			names: []string{
				"grodt-backup-20261213T110000Z-before-v0.18.1.db.gz",
				"grodt-backup-20261213T130000Z-before-v0.18.1.db.gz.age",
				"grodt-backup-20261213T120000Z-before-v0.18.1.db.gz",
			},
			version: "v0.18.1",
			want:    "grodt-backup-20261213T130000Z-before-v0.18.1.db.gz.age",
			wantOK:  true,
		},
		{
			name:    "one before since is ignored",
			names:   []string{"grodt-backup-20261213T090000Z-before-v0.18.1.db.gz"},
			version: "v0.18.1",
			wantOK:  false,
		},
		{
			name:    "another version is ignored",
			names:   []string{"grodt-backup-20261213T120000Z-before-v0.17.0.db.gz"},
			version: "v0.18.1",
			wantOK:  false,
		},
		{
			name: "unrelated names are ignored",
			names: []string{
				"notes.txt",
				"grodt-backup-20261213T120000Z-manual.db.gz",
				"grodt-backup-20261213T120000Z.db.gz",
				"grodt-backup-x-before-v0.18.1.db.gz",
			},
			version: "v0.18.1",
			wantOK:  false,
		},
		{
			name:    "none",
			names:   nil,
			version: "v0.18.1",
			wantOK:  false,
		},
	} {
		t.Run(c.name, func(t *testing.T) {
			got, ok := pickBackup(c.names, c.version, since)
			if ok != c.wantOK || got != c.want {
				t.Errorf("pickBackup(%v, %q, %v) = %q, %v; want %q, %v", c.names, c.version, since, got, ok, c.want, c.wantOK)
			}
		})
	}
}
