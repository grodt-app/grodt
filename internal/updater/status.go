package updater

import (
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
)

// Store keeps a Status in Dir, in the file StatusName.
type Store struct {
	Dir string
}

// Load returns the stored Status, or the zero Status when no file is stored yet.
func (s Store) Load() (Status, error) {
	data, err := os.ReadFile(filepath.Join(s.Dir, StatusName))
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return Status{}, nil
		}
		return Status{}, err
	}
	var st Status
	if err := json.Unmarshal(data, &st); err != nil {
		return Status{}, err
	}
	return st, nil
}

// Save writes st to the stored file atomically: status.json.tmp first, then a rename over it.
func (s Store) Save(st Status) error {
	if s.Dir != "" {
		if err := os.MkdirAll(s.Dir, 0o755); err != nil {
			return err
		}
	}
	data, err := json.Marshal(st)
	if err != nil {
		return err
	}
	tmp := filepath.Join(s.Dir, StatusName+".tmp")
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, filepath.Join(s.Dir, StatusName))
}
