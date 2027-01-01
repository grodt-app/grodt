package backup

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"slices"
	"strings"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	backupq "github.com/grodt-app/grodt/internal/backup/q"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/format"
	"github.com/grodt-app/grodt/internal/jobs"
)

// The backup job's place among the core's jobs: on a fresh install daily at 03:30, the first schedule the
// backup settings then replace (Cron), and a call may take an hour.
const (
	Schedule = "30 3 * * *"
	Timeout  = time.Hour
)

// EnabledDestination is a destination that is on, with its id and name, and how many Grodt backups it keeps.
type EnabledDestination struct {
	ID, Name string
	Keep     int
	Destination
}

// keepResults is how many of the newest runs' results backup_results keeps.
const keepResults = 50

// RunArgs is what Back up now asks of a run: Manual makes it a manual backup, named as one, and Destinations, when not
// empty, the destinations it stores in, by id. A run with no arguments (Args empty or null) is automatic and goes to
// every destination that is on.
type RunArgs struct {
	Manual       bool     `json:"manual"`
	Destinations []string `json:"destinations,omitempty"`
}

// Job is the core's backup job: each run makes one backup and stores it in each destination that is on, then prunes
// that destination to its keep count. A destination that fails does not stop the others, but fails the call, so that
// the scheduler retries it; a retry makes a new backup and stores it only in the destinations that have not taken one
// in this run, which backup_results records.
type Job struct {
	DB      *db.DB
	Version string           // this Grodt's, written into each backup
	Now     func() time.Time // the time a backup is made at; nil means time.Now
	// Enabled are the destinations that are on, with the keep counts of the backup settings: the local folder and
	// enabled plugins' destinations.
	Enabled func(ctx context.Context) ([]EnabledDestination, error)
}

// now is the time a backup is made at.
func (j *Job) now() time.Time {
	if j.Now != nil {
		return j.Now()
	}
	return time.Now()
}

// Run is the job's handler.
func (j *Job) Run(ctx context.Context, c jobs.Call) (jobs.Result, error) {
	var args RunArgs
	if len(c.Args) > 0 {
		if err := json.Unmarshal(c.Args, &args); err != nil {
			return jobs.Result{}, err
		}
	}
	enabled, err := j.Enabled(ctx)
	if err != nil {
		return jobs.Result{}, err
	}
	if len(args.Destinations) > 0 {
		chosen := make(map[string]bool, len(args.Destinations))
		for _, id := range args.Destinations {
			chosen[id] = true
		}
		enabled = slices.DeleteFunc(slices.Clone(enabled), func(t EnabledDestination) bool { return !chosen[t.ID] })
	}
	if len(enabled) == 0 {
		return jobs.Done("No destination is on."), nil
	}
	took, err := j.took(ctx, c.Run)
	if err != nil {
		return jobs.Result{}, err
	}
	pending := slices.DeleteFunc(slices.Clone(enabled), func(t EnabledDestination) bool { return took[t.ID] })
	if len(pending) == 0 {
		return jobs.Done(fmt.Sprintf("Stored in %d of %d destinations.", len(enabled), len(enabled))), nil
	}

	path, m, sealed, err := makeFile(ctx, j.DB, j.Version, j.now)
	if err != nil {
		return jobs.Result{}, fmt.Errorf("making the backup: %w", err)
	}
	defer os.Remove(path)
	info, err := os.Stat(path)
	if err != nil {
		return jobs.Result{}, err
	}
	name, size := FileName(m.CreatedAt), info.Size()
	if args.Manual {
		name = FileNameManual(m.CreatedAt)
	}
	if sealed {
		name += SealedSuffix
	}

	var failed []string
	for _, t := range pending {
		var putErr error
		if !sealed && t.ID != LocalID { // the settings never let one be on without a passphrase; this keeps it so
			putErr = errors.New("not sent, as it is not encrypted: set a passphrase first")
		} else {
			putErr = t.Put(ctx, name, path)
		}
		if err := j.record(ctx, c.Run, t.ID, name, size, putErr); err != nil {
			return jobs.Result{}, err
		}
		if putErr != nil {
			failed = append(failed, t.Name+": "+putErr.Error())
			continue
		}
		took[t.ID] = true
		if err := prune(ctx, t); err != nil { // the next run prunes again
			slog.Warn("backup: pruning a destination failed", "destination", t.ID, "err", err)
		}
	}
	if err := backupq.New().PruneResults(ctx, j.DB, keepResults); err != nil {
		return jobs.Result{}, err
	}
	if len(failed) > 0 {
		return jobs.Result{}, fmt.Errorf("not stored in %s", strings.Join(failed, "; "))
	}
	return jobs.Done(fmt.Sprintf("Stored in %d of %d destinations, %s.", len(took), len(enabled), format.For(api.DefaultLocale).Bytes(size))), nil
}

// took returns the destinations that took a backup in the run.
func (j *Job) took(ctx context.Context, run uuid.UUID) (map[string]bool, error) {
	ids, err := backupq.New().TookDestinations(ctx, j.DB, run)
	took := map[string]bool{}
	for _, id := range ids {
		took[id] = true
	}
	return took, err
}

// record records what the destination did with the run's file: stored it, or failed with putErr.
func (j *Job) record(ctx context.Context, run uuid.UUID, destination, file string, size int64, putErr error) error {
	var why *string
	if putErr != nil {
		why = new(strings.ReplaceAll(putErr.Error(), "\x00", ""))
	}
	return backupq.New().RecordResult(ctx, j.DB, backupq.RecordResultParams{
		RunID:       run,
		Destination: destination,
		File:        file,
		Size:        size,
		Error:       why,
	})
}

// prune deletes the destination's oldest Grodt backups beyond its keep count. Their names sort by time.
func prune(ctx context.Context, t EnabledDestination) error {
	files, err := t.List(ctx)
	if err != nil {
		return err
	}
	var names []string
	for _, f := range files {
		if IsName(f.Name) {
			names = append(names, f.Name)
		}
	}
	slices.Sort(names)
	for len(names) > t.Keep {
		if err := t.Delete(ctx, names[0]); err != nil {
			return err
		}
		names = names[1:]
	}
	return nil
}

// SyncSchedule writes the backup job's schedule and time zone from the backup settings, in q: at every start, as the
// default time zone, the first user's, may have changed meanwhile, whenever a user's time zone changes, and when a
// user saves the settings.
func SyncSchedule(ctx context.Context, q Querier, scheduler *jobs.Scheduler) error {
	settings, err := LoadSettings(ctx, q)
	if err != nil {
		return err
	}
	zone, err := settings.Zone(ctx, q)
	if err != nil {
		return err
	}
	_, err = scheduler.SetSchedule(ctx, q, "backup", settings.Cron(), zone)
	return err
}
