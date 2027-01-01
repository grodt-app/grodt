package backup

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"time"
)

var testNamePattern = regexp.MustCompile(`^grodt-backup-test-[0-9a-f]{16}$`)

// IsTestName says whether name is that of a destination's test file, which Test puts and deletes: never a backup, so
// never listed as one or pruned.
func IsTestName(name string) bool { return testNamePattern.MatchString(name) }

// TestTimeout is how long a destination's test may take in all.
const TestTimeout = 30 * time.Second

// Test steps, in order; the one that failed is TestError's.
const (
	StepPut     = "put"
	StepList    = "list"
	StepGet     = "get"
	StepCompare = "compare"
	StepDelete  = "delete"
)

// TestError is the step of a destination's test that failed, with the destination's error.
type TestError struct {
	Step string
	Err  error
}

func (e *TestError) Error() string { return e.Step + ": " + e.Err.Error() }

// Test checks that the destination stores, lists, gives back and deletes a file: it puts 1 KiB of random
// bytes as grodt-backup-test-<16 hex>, lists it, gets it back, compares it and deletes it, within TestTimeout. It holds
// no data, so a destination that is off is tested too. Its files are made in TMPDIR, as a backup's are.
func Test(ctx context.Context, d Destination) error {
	ctx, cancel := context.WithTimeout(ctx, TestTimeout)
	defer cancel()
	dir, err := os.MkdirTemp("", "grodt-backup-test-*")
	if err != nil {
		return err
	}
	defer os.RemoveAll(dir)
	content := make([]byte, 1024)
	rand.Read(content)
	suffix := make([]byte, 8)
	rand.Read(suffix)
	name := "grodt-backup-test-" + hex.EncodeToString(suffix)
	sent, back := filepath.Join(dir, "sent"), filepath.Join(dir, "back")
	if err := os.WriteFile(sent, content, 0o600); err != nil {
		return err
	}
	fail := func(step string, err error) error {
		if ctx.Err() != nil {
			err = fmt.Errorf("it did not answer within %s", TestTimeout)
		}
		return &TestError{Step: step, Err: err}
	}
	if err := d.Put(ctx, name, sent); err != nil {
		return fail(StepPut, err)
	}
	files, err := d.List(ctx)
	if err == nil && !slices.ContainsFunc(files, func(f File) bool { return f.Name == name }) {
		err = fmt.Errorf("the file %s it took is not in its list", name)
	}
	if err != nil {
		d.Delete(ctx, name)
		return fail(StepList, err)
	}
	if err := d.Get(ctx, name, back); err != nil {
		d.Delete(ctx, name)
		return fail(StepGet, err)
	}
	if got, err := os.ReadFile(back); err != nil || !bytes.Equal(got, content) {
		if err == nil {
			err = errors.New("the file it gave back differs from the one it took")
		}
		d.Delete(ctx, name)
		return fail(StepCompare, err)
	}
	if err := d.Delete(ctx, name); err != nil {
		return fail(StepDelete, err)
	}
	return nil
}
