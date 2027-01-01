package backup

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
)

// leftoverPattern is the name of a hidden copy a backup or a restore makes in the data folder.
var leftoverPattern = regexp.MustCompile(`^\.grodt-(backup|restore)-[0-9a-f]+\.db(-journal|-wal|-shm)?$`)

// RemoveLeftovers removes from the data folder dir the hidden copies a backup or a restore makes there and a stopped
// run left behind, and returns their names. Call it only while holding the folder's lock.
func RemoveLeftovers(dir string) (removed []string, err error) {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	} else if err != nil {
		return nil, err
	}
	var errs []error
	for _, e := range entries {
		if !e.Type().IsRegular() || !leftoverPattern.MatchString(e.Name()) {
			continue
		}
		if err := os.Remove(filepath.Join(dir, e.Name())); err != nil {
			errs = append(errs, err)
			continue
		}
		removed = append(removed, e.Name())
	}
	return removed, errors.Join(errs...)
}
