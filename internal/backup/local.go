package backup

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

// File is a backup a destination holds.
type File struct {
	Name string
	Size int64
	Time time.Time
}

// Destination stores backups: the local folder, or a plugin's (sdk.BackupDestination). Put stores the
// file at path under name; List lists the files it holds, of which the core reads only Grodt's names (IsName and
// IsTestName); Get writes the file name back to path; Delete removes one.
type Destination interface {
	Put(ctx context.Context, name, path string) error
	List(ctx context.Context) ([]File, error)
	Get(ctx context.Context, name, path string) error
	Delete(ctx context.Context, name string) error
}

// checkName says why name cannot be held by a destination, if it cannot: it is not a Grodt backup's name or a test
// file's.
func checkName(name string) error {
	if !IsName(name) && !IsTestName(name) {
		return fmt.Errorf("%s is not a Grodt backup's name", name)
	}
	return nil
}

// Local is the local folder, the built-in destination: the folder Dir on this server (BACKUP_DIR). Now is the clock
// Put sweeps its old temporary files by; nil means time.Now.
type Local struct {
	Dir string
	Now func() time.Time
}

// now is the time the folder is written at.
func (l Local) now() time.Time {
	if l.Now != nil {
		return l.Now()
	}
	return time.Now()
}

// LocalID and LocalName are the local folder's destination id and name.
const (
	LocalID   = "local"
	LocalName = "Local folder"
)

// Check says why the folder cannot take a backup, if it cannot: it is missing, or a file cannot be created in it.
// Its state is then not writable.
func (l Local) Check() error {
	info, err := os.Stat(l.Dir)
	if errors.Is(err, fs.ErrNotExist) || err == nil && !info.IsDir() {
		return fmt.Errorf("the folder %s does not exist", l.Dir)
	} else if err != nil {
		return err
	}
	f, err := os.CreateTemp(l.Dir, ".grodt-probe-*")
	if err != nil {
		var pe *fs.PathError
		if errors.As(err, &pe) {
			err = pe.Err // the path is said already
		}
		return fmt.Errorf("the folder %s is not writable: %w", l.Dir, err)
	}
	f.Close()
	return os.Remove(f.Name())
}

// Put copies the file at path into the folder under a temporary name, readable by this user only, and renames it to
// name, so that the folder never holds half a backup under a backup's name. It refuses a name that is not a Grodt
// backup's or a test file's, as Get and Delete do. It first removes its own temporary files older than a day, which a
// stopped run left.
func (l Local) Put(_ context.Context, name, path string) error {
	if err := checkName(name); err != nil {
		return err
	}
	if err := l.Check(); err != nil {
		return err
	}
	sweep(l.Dir, l.now())
	in, err := os.Open(path)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.CreateTemp(l.Dir, ".grodt-backup-*.tmp") // mode 0600
	if err != nil {
		return err
	}
	defer os.Remove(out.Name()) // fails once renamed
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return fmt.Errorf("writing in %s: %w", l.Dir, err)
	}
	if err := out.Sync(); err != nil {
		out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(out.Name(), filepath.Join(l.Dir, name))
}

// List lists the Grodt backups and test files in the folder, by name; any other file is not looked at.
func (l Local) List(context.Context) ([]File, error) {
	entries, err := os.ReadDir(l.Dir)
	if err != nil {
		return nil, err
	}
	files := []File{}
	for _, e := range entries {
		if !e.Type().IsRegular() || !IsName(e.Name()) && !IsTestName(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue // removed meanwhile
		}
		files = append(files, File{Name: e.Name(), Size: info.Size(), Time: info.ModTime()})
	}
	slices.SortFunc(files, func(a, b File) int { return strings.Compare(a.Name, b.Name) })
	return files, nil
}

// Get copies the backup or test file name from the folder to path.
func (l Local) Get(_ context.Context, name, path string) error {
	if err := checkName(name); err != nil {
		return err
	}
	in, err := os.Open(filepath.Join(l.Dir, name))
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// Delete removes the backup or test file name from the folder.
func (l Local) Delete(_ context.Context, name string) error {
	if err := checkName(name); err != nil {
		return err
	}
	return os.Remove(filepath.Join(l.Dir, name))
}

// sweepPattern is the name of a hidden temporary file Put or Check makes in the folder.
var sweepPattern = regexp.MustCompile(`^\.grodt-(backup-.+\.tmp|probe-.+)$`)

// sweep removes from dir the hidden temporary files Put and Check leave behind when a run stops, older than a day.
// A folder may be shared, so only old files go, and every error is ignored.
func sweep(dir string, now time.Time) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, e := range entries {
		if !e.Type().IsRegular() || !sweepPattern.MatchString(e.Name()) {
			continue
		}
		info, err := e.Info()
		if err != nil || now.Sub(info.ModTime()) <= 24*time.Hour {
			continue
		}
		os.Remove(filepath.Join(dir, e.Name()))
	}
}
