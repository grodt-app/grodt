package server

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/auth"
	"github.com/grodt-app/grodt/internal/backup"
	"github.com/grodt-app/grodt/internal/batch"
	"github.com/grodt-app/grodt/internal/fx"
	"github.com/grodt-app/grodt/internal/jobs"
	"github.com/grodt-app/grodt/internal/limits"
	"github.com/grodt-app/grodt/internal/plugins"
	"github.com/grodt-app/grodt/internal/prices"
	"github.com/grodt-app/grodt/sdk"
	"github.com/grodt-app/grodt/sdk/wire"
)

// coreJobs are the core's own jobs. With testJobs, a folder,
// the jobs of testJob are declared too, and the scheduler enqueues and polls every second.
func (s *Server) coreJobs(testJobs string) []jobs.Job {
	all := []jobs.Job{
		{ID: "housekeeping", Key: "housekeeping", Scope: jobs.System, Schedule: "15 3 * * *", Run: s.housekeeping},
		{ID: "batch-keys", Key: "batch-keys", Scope: jobs.System, Schedule: "45 3 * * *", Run: s.batchKeys},
		{ID: "plugin-updates", Key: "plugin-updates", Scope: jobs.System, Schedule: "30 4 * * *", Timeout: 5 * time.Minute,
			Run: s.installs.CheckUpdates},
		{ID: "fx", Key: "fx", Scope: jobs.System, Schedule: fx.Schedule, TimeZone: fx.TimeZone, Run: s.fx.Run},
		{ID: "prices", Key: "prices", Scope: jobs.System, Schedule: prices.Schedule, TimeZone: prices.TimeZone, Run: s.prices.Run},
		// Its schedule is the backup settings' (syncBackupSchedule); backup.Schedule is only its first.
		{ID: "backup", Key: "backup", Scope: jobs.System, Schedule: backup.Schedule, Timeout: backup.Timeout, Settable: true,
			Run: s.backup.Run},
	}
	if testJobs != "" {
		for _, j := range []jobs.Job{
			{ID: "test", Key: "test", Scope: jobs.System},
			{ID: "test-owner", Key: "test-owner", Scope: jobs.Owner},
			{ID: "test-scheduled", Key: "test-scheduled", Scope: jobs.System, Schedule: "* * * * *"},
		} {
			j.Timeout, j.Run = 5*time.Second, testJob(filepath.Join(testJobs, j.ID))
			all = append(all, j)
		}
	}
	return all
}

// housekeeping removes expired sessions, old limit counters and the runs beyond the kept ones.
func (s *Server) housekeeping(ctx context.Context, _ jobs.Call) (jobs.Result, error) {
	now := s.now()
	sessions, err := auth.DeleteExpiredSessions(ctx, s.db, now.Add(-auth.SessionLifetime))
	if err != nil {
		return jobs.Result{}, err
	}
	// Every window that started before today (UTC) has ended, the day windows of provider limits included.
	if err := limits.DeleteOldLimitCounters(ctx, s.db, now.Truncate(24*time.Hour)); err != nil {
		return jobs.Result{}, err
	}
	runs, err := s.jobs.Prune(ctx)
	if err != nil {
		return jobs.Result{}, err
	}
	return jobs.Done(jobs.HousekeepingSummary(sessions, runs)), nil
}

// batchKeys removes the keys of plugins' batch operations that have not been sent for batch.KeepDays days, at most
// batch.PruneBatch in a call, and continues at once while a call removed that many; its cursor counts those removed.
func (s *Server) batchKeys(ctx context.Context, c jobs.Call) (jobs.Result, error) {
	var removed int64
	if c.Cursor != nil {
		if err := json.Unmarshal(c.Cursor, &removed); err != nil {
			return jobs.Result{}, err
		}
	}
	n, err := batch.Prune(ctx, s.db, s.now())
	if err != nil {
		return jobs.Result{}, err
	}
	if removed += n; n == batch.PruneBatch {
		return jobs.Continue(json.RawMessage(strconv.FormatInt(removed, 10)), 0), nil
	}
	return jobs.Done(fmt.Sprintf("Old batch keys removed: %d.", removed)), nil
}

// testJob is the handler of a test job (GRODT_TEST_JOBS, for the acceptance tests): each call does what the first line
// of the file says, read at each call. "done <summary>" finishes; "continue <n>" continues until its n-th call, then
// finishes; "notready <reason>" waits an hour; "error <message>" fails; "hang" waits until the call times out. Without
// the file it finishes.
func testJob(file string) jobs.Handler {
	return func(ctx context.Context, c jobs.Call) (jobs.Result, error) {
		b, err := os.ReadFile(file)
		if err != nil && !errors.Is(err, os.ErrNotExist) {
			return jobs.Result{}, err
		}
		line, _, _ := strings.Cut(string(b), "\n")
		verb, rest, _ := strings.Cut(strings.TrimSpace(line), " ")
		switch verb {
		case "", "done":
			return jobs.Done(rest), nil
		case "continue":
			n, _ := strconv.Atoi(rest)
			piece, _ := strconv.Atoi(string(c.Cursor)) // 0 at first
			if piece+1 >= n {
				return jobs.Done(fmt.Sprintf("%d pieces", piece+1)), nil
			}
			return jobs.Continue([]byte(strconv.Itoa(piece+1)), 0), nil
		case "notready":
			// The real clock, not the server's: a test job waits an hour of wall time.
			return jobs.NotReady(time.Now().Add(time.Hour), rest), nil
		case "error":
			return jobs.Result{}, errors.New(rest)
		case "hang":
			<-ctx.Done()
			return jobs.Result{}, ctx.Err()
		}
		return jobs.Result{}, fmt.Errorf("the test job does not know %q", verb)
	}
}

// pluginJobs returns the jobs the manifest m of the plugin id declares, each called in the plugin's process.
func (s *Server) pluginJobs(id string, m *sdk.Manifest) []jobs.Job {
	all := []jobs.Job{}
	for key, d := range m.Jobs {
		j := jobs.Job{ID: id + "." + key, PluginID: id, Key: key, Scope: jobs.Scope(d.Scope),
			Run: s.pluginJob(id, key, jobs.Scope(d.Scope))}
		if d.Schedule != nil {
			j.Schedule = *d.Schedule
		}
		if d.TimeZone != nil {
			j.TimeZone = *d.TimeZone
		}
		if d.Timeout != nil {
			j.Timeout, _ = time.ParseDuration(*d.Timeout) // checked when the manifest was read
		}
		all = append(all, j)
	}
	return all
}

// needsSetupReason is why a job of a plugin that needs setup waits, for an hour at a time.
const needsSetupReason = "The plugin needs setup: its required settings are set on the Plugins page."

// pluginJob returns the handler of the job key of the plugin id, of scope, which calls the plugin's handler jobs/<key>
// with the run's cursor and arguments: a system job's run, which has no owner, as a system job's call, which may write
// the plugin's shared storage. It answers for the plugin when the plugin needs setup, and stops the
// run when the plugin is no longer enabled for its owner, or for anyone.
func (s *Server) pluginJob(id, key string, scope jobs.Scope) jobs.Handler {
	return func(ctx context.Context, c jobs.Call) (jobs.Result, error) {
		snap := s.snapshot()
		enabled, owners, err := s.plugins.Owners(ctx, snap, id)
		if err != nil {
			return jobs.Result{}, err
		}
		if !enabled || c.Owner != nil && !slices.Contains(owners, *c.Owner) {
			return jobs.Done("Stopped: the plugin is no longer enabled."), nil
		}
		if snap.NeedsSetup(id) {
			return jobs.NotReady(s.now().Add(time.Hour), needsSetupReason), nil
		}
		body, err := json.Marshal(wire.JobRequest{Cursor: c.Cursor, Args: c.Args})
		if err != nil {
			return jobs.Result{}, err
		}
		var out []byte
		if scope == jobs.System && c.Owner == nil {
			out, err = s.host.CallSystemJob(ctx, id, key, body)
		} else {
			out, err = s.host.Call(ctx, id, c.Owner, "jobs/"+key, body)
		}
		if errors.Is(err, plugins.ErrNoHandler) {
			return jobs.Result{}, fmt.Errorf("the plugin has no handler for the job %s", key)
		} else if errors.Is(err, plugins.ErrNotRunning) { // gone before the call reached it: not the job's failure
			return jobs.Result{}, fmt.Errorf("%w: %w", jobs.ErrNotCalled, err)
		} else if err != nil {
			return jobs.Result{}, err
		}
		var res wire.JobResult
		if err := json.Unmarshal(out, &res); err != nil {
			return jobs.Result{}, fmt.Errorf("the plugin answered something that is not a job's result: %w", err)
		}
		switch res.Result {
		case "done":
			return jobs.Done(res.Summary), nil
		case "continue":
			return jobs.Continue(res.Cursor, res.After), nil
		case "notready":
			return jobs.NotReady(res.RetryAt, res.Reason), nil
		}
		return jobs.Result{}, errors.New("the plugin answered no result: return sdk.Done, sdk.Continue or sdk.NotReady")
	}
}

// enqueueMethod answers the SDK call "enqueue" of the plugin c.Plugin in a call for c.Owner: it queues a run of one of
// the plugin's own jobs with arguments, or answers the active one.
func (s *Server) enqueueMethod(ctx context.Context, c plugins.Caller, req wire.EnqueueRequest) (any, error) {
	run, created, err := s.jobs.Enqueue(ctx, c.Plugin, req.Job, c.Owner, req.Args)
	if errors.Is(err, jobs.ErrNotFound) {
		return nil, fmt.Errorf("the manifest declares no job %q", req.Job)
	} else if err != nil {
		return nil, err
	}
	return wire.Enqueued{Run: run.ID.String(), Created: created}, nil
}

// StartJobs writes the core's jobs into the database, and the backup job's schedule from the backup settings, then runs the scheduler until ctx ends.
func (s *Server) StartJobs(ctx context.Context) error {
	if err := s.jobs.Declare(ctx); err != nil {
		return err
	}
	if err := s.syncBackupSchedule(ctx, s.db); err != nil {
		return err
	}
	go s.jobs.Run(ctx)
	return nil
}

// queueFX queues the fx job when a write leaves a currency in use without rates, or the earliest ledger date without
// one: the backfill of FX. The write has succeeded, so a failure here is
// only logged; the job's next scheduled run fetches the same.
func (s *Server) queueFX(ctx context.Context) {
	due, err := s.fx.BackfillDue(ctx)
	if err == nil && due {
		err = s.jobs.EnqueueCore(ctx, "fx", nil)
	}
	if err != nil {
		slog.Warn("fx: queueing a backfill failed", "err", err)
	}
}

// getDataStatus answers how fresh the stored market data is: the latest date with an exchange rate, and per kind of
// the user's instruments the oldest last quote date of those they hold and those that need a symbol; whether any of
// it is stale, and how many of the jobs they see failed.
func (s *Server) getDataStatus(w http.ResponseWriter, r *http.Request) error {
	status, err := s.dataStatus(r.Context(), currentUser(r))
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, status)
	return nil
}

// dataStatus is the answer of GET /data-status for u.
func (s *Server) dataStatus(ctx context.Context, u user) (api.DataStatus, error) {
	latest, err := fx.Latest(ctx, s.db)
	if err != nil {
		return api.DataStatus{}, err
	}
	fresh, err := prices.Status(ctx, s.db, u.ID)
	if err != nil {
		return api.DataStatus{}, err
	}
	instruments, err := s.ledger.Instruments(ctx, u.ID)
	if err != nil {
		return api.DataStatus{}, err
	}
	jobList, err := s.jobs.List(ctx, u.ID)
	if err != nil {
		return api.DataStatus{}, err
	}
	// The one clock, which GRODT_TEST_NOW fixes in tests.
	return prices.DataStatus(latest, fresh, instruments, jobList, u.TimeZone, s.now()), nil
}

// getJobs lists the jobs the user may see, with their runs.
func (s *Server) getJobs(w http.ResponseWriter, r *http.Request) error {
	u := currentUser(r)
	items, err := s.jobs.List(r.Context(), u.ID)
	if err != nil {
		return err
	}
	writeJSON(w, http.StatusOK, api.List[api.Job]{Items: items})
	return nil
}

// getJobRuns lists the user's newest runs of a job.
func (s *Server) getJobRuns(w http.ResponseWriter, r *http.Request) error {
	u := currentUser(r)
	runs, err := s.jobs.Runs(r.Context(), r.PathValue("id"), u.ID)
	switch {
	case errors.Is(err, jobs.ErrNotFound):
		return errNotFound
	case err != nil:
		return err
	default:
		writeJSON(w, http.StatusOK, api.List[api.JobRun]{Items: runs})
		return nil
	}
}

// postJobRun runs a job now: a system job, or an owner job for the user. It answers 201 with a new run, or
// 200 with the run already active.
func (s *Server) postJobRun(w http.ResponseWriter, r *http.Request) error {
	if err := decodeOptionalBody(w, r, &struct{}{}); err != nil {
		return err
	}
	u := currentUser(r)
	run, created, err := s.jobs.Start(r.Context(), r.PathValue("id"), u.ID, nil)
	return writeJobRun(w, run, created, err)
}

// writeJobRun answers a run started now: 201 with a new run, or 200 with the run already active.
func writeJobRun(w http.ResponseWriter, run api.JobRun, created bool, err error) error {
	switch {
	case errors.Is(err, jobs.ErrNotFound):
		return errNotFound
	case err != nil:
		return err
	case created:
		writeJSON(w, http.StatusCreated, run)
	default:
		writeJSON(w, http.StatusOK, run)
	}
	return nil
}
