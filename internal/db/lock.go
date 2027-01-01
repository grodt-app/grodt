package db

import (
	"errors"
	"os"
	"path/filepath"
	"syscall"
)

// ErrLocked is returned when another Grodt already holds the data folder's lock.
var ErrLocked = errors.New("another Grodt is already running on this data")

// LockDir takes the lock of dir, creating dir/grodt.lock (mode 0600) if it is missing, so that only one Grodt runs on
// the folder. release drops it.
func LockDir(dir string) (release func(), err error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	f, err := os.OpenFile(filepath.Join(dir, "grodt.lock"), os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) || errors.Is(err, syscall.EAGAIN) {
			return nil, ErrLocked
		}
		return nil, err
	}
	return func() {
		_ = syscall.Flock(int(f.Fd()), syscall.LOCK_UN)
		f.Close()
	}, nil
}
