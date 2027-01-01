package backup

import (
	"context"
	"os"

	"github.com/grodt-app/grodt/internal/db"
)

// BeforeMigrating writes a backup of the database as it is, before a migration, to the local folder dir, and returns
// its name: the backup that makes updating safe, taken to the local folder only, whatever the destinations'
// settings. version is this Grodt's. The copy is made in the data folder, which is always writable, under a hidden name,
// and removed before the call ends.
func BeforeMigrating(ctx context.Context, d *db.DB, version, dir string) (string, error) {
	path, m, sealed, err := makeFile(ctx, d, version, nil) // the real clock: a migration is not scheduled
	if err != nil {
		return "", err
	}
	defer os.Remove(path)
	name := FileNameBefore(m.CreatedAt, version)
	if sealed {
		name += SealedSuffix
	}
	if err := (Local{Dir: dir}).Put(ctx, name, path); err != nil {
		return "", err
	}
	return name, nil
}
