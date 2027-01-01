// Package jobs is the core's job scheduler.
// Jobs and their runs are rows in the database. The one server enqueues the due slot of each scheduled job, claims due
// runs under a lease, and calls them in short pieces: a call answers done, continue or not ready, or fails and is
// retried with backoff.
package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math/rand/v2"
	"slices"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/db"
	"github.com/grodt-app/grodt/internal/jobs/q"
	"github.com/grodt-app/grodt/sdk/cron"
)

// Scope says whose a job's runs are.
type Scope string

const (
	System Scope = "system" // no owner's: one run at a time for the whole installation
	Owner  Scope = "owner"  // one owner's: each owner has their own runs
)

// Job is a job the core declares in code, or one a plugin declares in its manifest, with PluginID set and Run calling
// into the plugin's process.
type Job struct {
	ID       string // the core's: its key; a plugin's: "<plugin>.<key>"
	PluginID string // "" for the core's own
	Key      string
	Scope    Scope
	Schedule string        // a five-field cron expression; "" runs only when started
	TimeZone string        // the schedule's IANA time zone; "" is UTC
	Timeout  time.Duration // per call; 0 is 60 s
	// Settable says that the schedule is set while the server runs (SetSchedule), as the backup settings set the
	// backup job's, rather than by code: Schedule and TimeZone are then only its first, written when the job's row is
	// new, and the scheduler reads the schedule from the row.
	Settable bool
	Run      Handler
}

// Call is one call of a run: whose it is (nil for a system job), when the run was created, and the cursor the last
// call left (nil at first) and the arguments it was started with (nil for none), both JSON.
type Call struct {
	Run     uuid.UUID
	Owner   *uuid.UUID
	Created time.Time
	Cursor  json.RawMessage
	Args    json.RawMessage
}

// Handler does a short piece of a run's work and says what is left. An error fails the call, which is retried.
type Handler func(ctx context.Context, c Call) (Result, error)

// The run states, as stored: the schema's CHECK list (internal/db/migrations) and TestStatesAreTheSchemas keep them
// together.
const (
	StateQueued    = "queued"
	StateRunning   = "running"
	StateWaiting   = "waiting"
	StateSucceeded = "succeeded"
	StateFailed    = "failed"
)

// States are the run states, as stored.
var States = []string{StateQueued, StateRunning, StateWaiting, StateSucceeded, StateFailed}

// Result is what a call answers: Done, Continue or NotReady.
type Result struct {
	state   string // succeeded, queued or waiting
	summary string
	cursor  json.RawMessage
	at      time.Time // when to call again; zero for Done
	reason  string
	after   time.Duration
}

// Done finishes the run; summary is shown on the Data and jobs page.
func Done(summary string) Result { return Result{state: "succeeded", summary: summary} }

// State is the state of the run this result leaves: succeeded, queued or waiting.
func (r Result) State() string { return r.state }

// Summary is what a done result says the run did.
func (r Result) Summary() string { return r.summary }

// Reason is why a waiting result waits.
func (r Result) Reason() string { return r.reason }

// Continue says a piece is done and more remains: the run is called again after after, with cursor. No attempt is
// counted.
func Continue(cursor json.RawMessage, after time.Duration) Result {
	return Result{state: "queued", cursor: cursor, after: after}
}

// NotReady says the source has nothing yet or a limit is reached: the run waits until retryAt, but at least
// notReadyWait, shown with reason, and is called again with the same cursor. Not an error.
func NotReady(retryAt time.Time, reason string) Result {
	return Result{state: "waiting", at: retryAt, reason: reason}
}

const (
	maxFailures = 5   // the fifth failed call fails the run
	maxCalls    = 500 // calls per run
	workers     = 2   // runs called at a time
	leaseMargin = 30 * time.Second
	keepRuns    = 50 // finished runs kept per job and owner
)

// retryDelays are the waits after the first to fourth failed call.
var retryDelays = []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour}

// backoff is the wait after the failure-th failed call (1 to 4), lengthened by up to 20 % for jitter, from 0 to 1.
func backoff(failure int, jitter float64) time.Duration {
	d := retryDelays[failure-1]
	return d + time.Duration(float64(d)*0.2*jitter)
}

// dueSlot returns the slot of the schedule s in loc to enqueue at now: the latest at or before now, unless a run
// already covers it, that is a run of that slot or later or one started by hand at or after it (covered is the latest
// of those; zero for none). Only the latest slot is considered, so after downtime a job runs once, not once per
// missed slot.
func dueSlot(s *cron.Schedule, loc *time.Location, now, covered time.Time) (time.Time, bool) {
	slot := s.Prev(now.In(loc))
	if slot.IsZero() || !slot.After(covered) {
		return time.Time{}, false
	}
	return slot, true
}

// ErrNotFound is the answer for a job that does not exist or that the caller may not see.
var ErrNotFound = errors.New("no such job")

// ErrNotCalled, wrapped in a handler's error, says that the handler could not reach the job's code, as when its
// plugin is not running here: the core's state, not the job's failure. The run is queued again for notCalledWait,
// with no attempt and no call counted.
var ErrNotCalled = errors.New("the job's code could not be reached")

const notCalledWait = 5 * time.Second

// notReadyWait is the shortest wait of a NotReady, so that a handler that answers a past time is not called in a loop.
const notReadyWait = 10 * time.Second

// Scheduler enqueues, claims and calls the runs of its jobs. Tick is how often it enqueues due slots and Poll how often
// a worker with nothing to do looks for a due run; both may be shortened before Run, as tests do. A scheduler with
// plugin jobs (SetPluginJobs) needs Running and Owners, set before Run.
type Scheduler struct {
	Tick, Poll time.Duration
	// Now is the clock the scheduler decides by; nil means time.Now. Tests fix it and advance it.
	Now func() time.Time
	// Running says whether the plugin runs on this server: only then are its jobs' runs claimed here, and otherwise
	// they stay queued.
	Running func(plugin string) bool
	// Owners says whether anyone has the plugin enabled, and for whom its owner jobs run: they are enqueued for, and
	// shown to, those owners only, and its system jobs shown to everyone while it is enabled.
	Owners   func(ctx context.Context, plugin string) (enabled bool, owners []uuid.UUID, err error)
	db       *db.DB
	instance uuid.UUID
	all      atomic.Pointer[map[string]job] // the core's jobs and the plugin jobs of SetPluginJobs, by id
	coreIDs  []string
	declared string // the plugin jobs SetPluginJobs wrote last
	mu       sync.Mutex
	busy     map[string]bool // plugins with a run being called here: one at a time per plugin
	wake     chan struct{}
}

// job is a Job with its schedule parsed; sched is nil without one.
type job struct {
	Job
	sched *cron.Schedule
	loc   *time.Location
}

// compile fills in j's defaults and parses its schedule.
func compile(j Job) (job, error) {
	if j.Timeout == 0 {
		j.Timeout = 60 * time.Second
	}
	if j.TimeZone == "" {
		j.TimeZone = "UTC"
	}
	loc, err := time.LoadLocation(j.TimeZone)
	if err != nil {
		return job{}, fmt.Errorf("job %s: %w", j.ID, err)
	}
	var sched *cron.Schedule
	if j.Schedule != "" {
		if sched, err = cron.Parse(j.Schedule); err != nil {
			return job{}, fmt.Errorf("job %s: schedule: %w", j.ID, err)
		}
	}
	return job{j, sched, loc}, nil
}

// New returns the scheduler of the core's jobs for the server with the id instance. A job's definition is code, so a
// wrong one panics.
func New(d *db.DB, instance uuid.UUID, jobs []Job) *Scheduler {
	s := &Scheduler{Tick: 30 * time.Second, Poll: 5 * time.Second, db: d, instance: instance, busy: map[string]bool{},
		wake: make(chan struct{}, workers)}
	all := map[string]job{}
	for _, j := range jobs {
		c, err := compile(j)
		if err != nil {
			panic(err)
		}
		all[j.ID] = c
		s.coreIDs = append(s.coreIDs, j.ID)
	}
	s.all.Store(&all)
	return s
}

// now is the time the scheduler decides by: Now, or the real clock without it.
func (s *Scheduler) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// upsert writes the definition of j into the jobs table. sqlc leaves a parameter of the ON CONFLICT DO UPDATE part as
// written, so the statement is hand-built.
func upsert(ctx context.Context, tx *db.Tx, j job) error {
	var pluginID, schedule *string
	if j.PluginID != "" {
		pluginID = &j.PluginID
	}
	if j.Schedule != "" {
		schedule = &j.Schedule
	}
	// A settable job's schedule in the row is what SetSchedule set last, which code does not know.
	_, err := tx.Exec(ctx, `
		INSERT INTO jobs (id, plugin_id, key, scope, schedule, time_zone, timeout_seconds) VALUES ($1, $2, $3, $4, $5, $6, $7)
		ON CONFLICT (id) DO UPDATE SET plugin_id = EXCLUDED.plugin_id, key = EXCLUDED.key, scope = EXCLUDED.scope,
			schedule = CASE WHEN $8 THEN jobs.schedule ELSE EXCLUDED.schedule END,
			time_zone = CASE WHEN $8 THEN jobs.time_zone ELSE EXCLUDED.time_zone END,
			timeout_seconds = EXCLUDED.timeout_seconds`,
		j.ID, pluginID, j.Key, j.Scope, schedule, j.TimeZone, int(j.Timeout.Seconds()), j.Settable)
	return err
}

// SetSchedule sets the schedule of the settable job id (see Job.Settable): schedule, a five-field cron expression, or
// "" for none, in the IANA time zone timeZone. The scheduler reads it at its next tick. A changed schedule
// counts from now: a slot of it before now is not run, so that saving a schedule does not start a run. It says
// whether the schedule changed. The statement is hand-built: its executor is the interface the caller gives it, which
// the generated code of sqlc's ExecContext does not fit.
func (s *Scheduler) SetSchedule(ctx context.Context, q interface {
	Exec(context.Context, string, ...any) (db.CommandTag, error)
}, id, schedule, timeZone string) (bool, error) {
	j, ok := (*s.all.Load())[id]
	if !ok || !j.Settable {
		return false, fmt.Errorf("job %s: its schedule is not settable", id)
	}
	j.Schedule, j.TimeZone = schedule, timeZone
	if _, err := compile(j.Job); err != nil {
		return false, err
	}
	var sched *string
	if schedule != "" {
		sched = &schedule
	}
	tag, err := q.Exec(ctx, `UPDATE jobs SET schedule = $2, time_zone = $3, schedule_since = $4
		WHERE id = $1 AND (schedule IS NOT $2 OR time_zone <> $3)`, id, sched, timeZone, s.now())
	return tag.RowsAffected() == 1, err
}

// fromRow returns the settable job j with the schedule and time zone of its row, and when that schedule was set (zero
// for never); found is false when the row is gone.
func (s *Scheduler) fromRow(ctx context.Context, j job) (_ job, since time.Time, found bool, err error) {
	row, err := q.New().JobSchedule(ctx, s.db, j.ID)
	if errors.Is(err, db.ErrNoRows) {
		return j, since, false, nil
	} else if err != nil {
		return j, since, false, err
	}
	j.TimeZone = row.TimeZone
	j.Schedule = deref(row.Schedule)
	c, err := compile(j.Job)
	return c, deref(row.ScheduleSince).Time, true, err
}

// Declare writes the core's jobs into the jobs table, and removes the core's jobs no longer declared, with their runs.
// Call it before serving, so that every job is listed and can be started. It never removes a plugin's job.
func (s *Scheduler) Declare(ctx context.Context) error {
	all := *s.all.Load()
	return db.BeginFunc(ctx, s.db, func(tx *db.Tx) error {
		// A first id of "" (never a job id) keeps an empty list from becoming NOT IN (NULL), which deletes nothing.
		if err := q.New().DeleteUndeclaredJobs(ctx, tx, append([]string{""}, s.coreIDs...)); err != nil {
			return err
		}
		for _, id := range s.coreIDs {
			if err := upsert(ctx, tx, all[id]); err != nil {
				return err
			}
		}
		return nil
	})
}

// SetPluginJobs makes the jobs of the plugins in byPlugin, each with all the jobs its manifest declares, the plugin
// jobs of this server, which it enqueues and may claim. When they changed, it writes them into the jobs table, and
// removes the jobs those plugins no longer declare, with their runs; the jobs of other plugins are left alone.
func (s *Scheduler) SetPluginJobs(ctx context.Context, byPlugin map[string][]Job) error {
	all, plugins := map[string]job{}, []string{}
	for id, j := range *s.all.Load() {
		if j.PluginID == "" {
			all[id] = j
		}
	}
	var ids, defs []string
	for plugin, jobs := range byPlugin {
		plugins = append(plugins, plugin)
		for _, j := range jobs {
			c, err := compile(j)
			if err != nil {
				return err
			}
			all[j.ID] = c
			ids = append(ids, j.ID)
			defs = append(defs, fmt.Sprint(j.ID, j.Scope, j.Schedule, c.TimeZone, c.Timeout))
		}
	}
	sort.Strings(plugins)
	sort.Strings(defs)
	declared := fmt.Sprint(plugins, defs)
	if declared != s.declared {
		if err := db.BeginFunc(ctx, s.db, func(tx *db.Tx) error {
			pluginIDs := make([]*string, len(plugins))
			for i := range plugins {
				pluginIDs[i] = &plugins[i]
			}
			// A first id of "" (never a job id) keeps an empty list from becoming NOT IN (NULL), which deletes nothing.
			if err := q.New().DeleteUndeclaredPluginJobs(ctx, tx, q.DeleteUndeclaredPluginJobsParams{
				Plugins: pluginIDs, Ids: append([]string{""}, ids...),
			}); err != nil {
				return err
			}
			for _, id := range ids {
				if err := upsert(ctx, tx, all[id]); err != nil {
					return err
				}
			}
			return nil
		}); err != nil {
			return err
		}
		s.declared = declared
	}
	s.all.Store(&all)
	return nil
}

// Run enqueues due slots every Tick and calls due runs, workers at a time, until ctx ends.
func (s *Scheduler) Run(ctx context.Context) {
	// A run left running by a server that stopped counts as a failed call: its lease is set to now, so the first
	// claim sees it expired.
	n, err := q.New().ResetRunningRuns(ctx, s.db, &db.Time{Time: s.now()})
	if err != nil {
		slog.Warn("jobs: counting the runs left running by a stopped server as failed calls failed", "err", err)
	} else if n != 0 {
		slog.Info("jobs: runs left running by a stopped server count as failed calls", "runs", n)
	}
	for range workers {
		go s.work(ctx)
	}
	for {
		if err := s.enqueue(ctx, s.now()); err != nil && ctx.Err() == nil {
			slog.Warn("jobs: enqueueing due runs failed", "err", err)
		}
		select {
		case <-ctx.Done():
			return
		case <-time.After(s.Tick):
		}
	}
}

// enqueue inserts a run for the due slot of each scheduled job and owner; one that fails is logged, and the others
// go on. A run still waiting for an older slot is superseded: it fails, and the new slot starts without its cursor.
// The unique indexes make an insert of a slot that already has a run a no-op, and an insert while a run is active
// one too.
func (s *Scheduler) enqueue(ctx context.Context, now time.Time) error {
	for _, j := range *s.all.Load() {
		var since time.Time // a settable job's slots count from when its schedule was set
		if j.Settable {
			id := j.ID
			var found bool
			var err error
			if j, since, found, err = s.fromRow(ctx, j); err != nil || !found {
				if err != nil {
					slog.Warn("jobs: reading a job's schedule failed", "job", id, "err", err)
				}
				continue
			}
		}
		if j.sched == nil {
			continue
		}
		owners := []*uuid.UUID{nil}
		if j.Scope == Owner {
			var ids []uuid.UUID
			var err error
			if j.PluginID != "" { // those who enabled the plugin
				_, ids, err = s.Owners(ctx, j.PluginID)
			} else { // the core's owner jobs are every user's
				// sqlc writes the database argument of a statement that returns one column as db, so the type of this
				// statement's ids, db.UUID, would not compile: it is hand-built.
				rows, _ := s.db.Query(ctx, "SELECT id FROM users")
				ids, err = db.CollectRows(rows, db.RowTo[uuid.UUID])
			}
			if err != nil {
				slog.Warn("jobs: enqueueing a job's due runs failed", "job", j.ID, "err", err)
				continue
			}
			owners = owners[:0]
			for _, id := range ids {
				owners = append(owners, &id)
			}
		}
		for _, owner := range owners {
			if err := s.enqueueSlot(ctx, j, owner, now, since); err != nil && ctx.Err() == nil {
				slog.Warn("jobs: enqueueing a job's due run failed", "job", j.ID, "err", err)
			}
		}
	}
	return ctx.Err()
}

func (s *Scheduler) enqueueSlot(ctx context.Context, j job, owner *uuid.UUID, now, since time.Time) error {
	return db.BeginFunc(ctx, s.db, func(tx *db.Tx) error {
		// A run with arguments, such as the prices job's for new equities only, does the work of no slot.
		v, err := q.New().CoveredSlot(ctx, tx, q.CoveredSlotParams{JobID: j.ID, OwnerID: owner})
		if err != nil {
			return err
		}
		var covered db.Time
		// sqlc types max(...) as any: nil without a run, the time's text otherwise.
		if v != nil {
			if err := covered.Scan(v); err != nil {
				return err
			}
		}
		slot, ok := dueSlot(j.sched, j.loc, now, later(covered.Time, since))
		if !ok {
			return nil
		}
		if err := q.New().SupersedeWaitingRuns(ctx, tx, q.SupersedeWaitingRunsParams{
			JobID: j.ID, OwnerID: owner, Slot: &db.Time{Time: slot}, FinishedAt: &db.Time{Time: now},
		}); err != nil {
			return err
		}
		return q.New().InsertScheduledRun(ctx, tx, q.InsertScheduledRunParams{
			ID: uuid.NewV7(), JobID: j.ID, OwnerID: owner, Slot: &db.Time{Time: slot}, RunAt: db.Time{Time: now},
		})
	})
}

func deref[T any](p *T) (v T) {
	if p != nil {
		v = *p
	}
	return v
}

// work calls due runs one after another until ctx ends, and waits for one when there is none.
func (s *Scheduler) work(ctx context.Context) {
	for ctx.Err() == nil {
		called, err := s.callOne(ctx)
		if err != nil && ctx.Err() == nil {
			slog.Warn("jobs: calling a run failed", "err", err)
		}
		if called && err == nil {
			continue
		}
		select {
		case <-ctx.Done():
		case <-s.wake:
		case <-time.After(s.Poll):
		}
	}
}

// claimed is a run taken by this server.
type claimed struct {
	id             uuid.UUID
	job            job
	owner          *uuid.UUID
	state          string
	attempt, calls int
	created        time.Time
	cursor, args   json.RawMessage
}

// claimable returns, of all, the ids of the core's jobs, and of the plugin jobs whose plugin runs here and has no run
// being called here.
func (s *Scheduler) claimable(all map[string]job) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	ids := []string{}
	for id, j := range all {
		if j.PluginID == "" || !s.busy[j.PluginID] && s.Running(j.PluginID) {
			ids = append(ids, id)
		}
	}
	return ids
}

// take marks the plugin as having a run called here, unless it has one already.
func (s *Scheduler) take(plugin string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.busy[plugin] {
		return false
	}
	s.busy[plugin] = true
	return true
}

func (s *Scheduler) release(plugin string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.busy, plugin)
}

// callOne claims the oldest due run of a job this server may call, calls it once and stores the result. A run whose
// lease passed, because the server calling it stopped, counts as a failed call instead. It says whether there was a
// run.
func (s *Scheduler) callOne(ctx context.Context) (bool, error) {
	now := s.now()
	all := *s.all.Load()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return false, err
	}
	defer tx.Rollback(ctx)
	var r claimed
	row, err := q.New().ClaimRun(ctx, tx, q.ClaimRunParams{Ids: s.claimable(all), Now: db.Time{Time: now}})
	if errors.Is(err, db.ErrNoRows) {
		return false, nil
	} else if err != nil {
		return false, err
	}
	r.id, r.owner, r.state, r.created = row.ID, row.OwnerID, row.State, row.CreatedAt.Time
	r.cursor, r.args = jsonText(row.Cursor), jsonText(row.Args)
	r.attempt, r.calls = int(row.Attempt), int(row.Calls)
	r.job = all[row.JobID]
	switch {
	case r.state == StateRunning:
		if err := s.failed(ctx, tx, r, now, "The server calling it stopped before it answered."); err != nil {
			return false, err
		}
		return true, tx.Commit(ctx)
	case r.calls >= maxCalls:
		why := fmt.Sprintf("It did not finish within %d calls.", maxCalls)
		if err := q.New().FailRunTooManyCalls(ctx, tx, q.FailRunTooManyCallsParams{
			Error: &why, FinishedAt: &db.Time{Time: now}, ID: r.id,
		}); err != nil {
			return false, err
		}
		return true, tx.Commit(ctx)
	}
	if p := r.job.PluginID; p != "" {
		if !s.take(p) { // the other worker took a run of the same plugin meanwhile; this one stays as it was
			return false, nil
		}
		defer s.release(p)
	}
	if err := q.New().MarkRunRunning(ctx, tx, q.MarkRunRunningParams{
		LeaseUntil: &db.Time{Time: now.Add(r.job.Timeout + leaseMargin)}, Instance: &s.instance,
		StartedAt: &db.Time{Time: now}, ID: r.id,
	}); err != nil {
		return false, err
	}
	if err := tx.Commit(ctx); err != nil {
		return false, err
	}

	res, err := s.call(ctx, r)
	return true, s.store(ctx, r, res, err)
}

// call calls the run's handler within the job's timeout. A panic is a failed call.
func (s *Scheduler) call(ctx context.Context, r claimed) (res Result, err error) {
	ctx, cancel := context.WithTimeout(ctx, r.job.Timeout)
	defer cancel()
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("it panicked: %v", p)
		}
	}()
	res, err = r.job.Run(ctx, Call{Run: r.id, Owner: r.owner, Created: r.created, Cursor: r.cursor, Args: r.args})
	// By the clock too: what the handler waited on (gRPC's own timer, say) may see the deadline before ctx says so.
	if deadline, _ := ctx.Deadline(); err != nil && (errors.Is(ctx.Err(), context.DeadlineExceeded) || !s.now().Before(deadline)) {
		err = fmt.Errorf("it did not answer within %s", r.job.Timeout)
	}
	return res, err
}

// store stores the result of a call, if the run is still this server's: its lease may have passed meanwhile.
func (s *Scheduler) store(ctx context.Context, r claimed, res Result, callErr error) error {
	now := s.now()
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	// The transaction orders this against an EnqueueCore that marks the run for a rerun: it is seen here, or it finds
	// the run finished and queues a run itself.
	row, err := q.New().LockRun(ctx, tx, q.LockRunParams{ID: r.id, Instance: &s.instance})
	if errors.Is(err, db.ErrNoRows) {
		slog.Warn("jobs: a run's lease passed before its call answered; the answer is dropped", "job", r.job.ID, "run", r.id)
		return nil
	} else if err != nil {
		return err
	}
	r.attempt = int(row.Attempt)
	rerun := jsonText(row.Rerun)
	if errors.Is(callErr, ErrNotCalled) {
		slog.Info("jobs: a run was not called; it is queued again", "job", r.job.ID, "run", r.id, "err", callErr)
		err = q.New().QueueRunNotCalled(ctx, tx, q.QueueRunNotCalledParams{RunAt: db.Time{Time: now.Add(notCalledWait)}, ID: r.id})
	} else if callErr != nil {
		slog.Info("jobs: a call failed", "job", r.job.ID, "run", r.id, "err", callErr)
		err = s.failed(ctx, tx, r, now, callErr.Error())
	} else {
		var finished *db.Time
		runAt := res.at
		switch res.state {
		case StateSucceeded:
			finished, runAt = &db.Time{Time: now}, now
		case StateQueued:
			runAt = now.Add(res.after)
		case StateWaiting:
			runAt = later(res.at, now.Add(notReadyWait))
		}
		err = q.New().StoreRunResult(ctx, tx, q.StoreRunResultParams{
			State: res.state, RunAt: db.Time{Time: runAt}, Cursor: textJSON(res.cursor), Summary: nullText(res.summary),
			Reason: nullText(res.reason), FinishedAt: finished, ID: r.id,
		})
		if err == nil && res.state == StateSucceeded && rerun != nil {
			defer s.wakeUp()
			err = q.New().InsertRerun(ctx, tx, q.InsertRerunParams{
				ID: uuid.NewV7(), JobID: r.job.ID, OwnerID: r.owner, RunAt: db.Time{Time: now}, Args: textJSON(rerun),
			})
		}
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// failed counts a failed call of r: the run is retried after its backoff, or fails after the fifth.
func (s *Scheduler) failed(ctx context.Context, tx *db.Tx, r claimed, now time.Time, why string) error {
	attempt := r.attempt + 1
	state, runAt, finished := StateQueued, now, (*db.Time)(nil)
	if attempt >= maxFailures {
		state, finished = StateFailed, &db.Time{Time: now}
	} else {
		runAt = now.Add(backoff(attempt, rand.Float64()))
	}
	why = noNUL(why)
	return q.New().FailRun(ctx, tx, q.FailRunParams{
		State: state, Attempt: int64(attempt), RunAt: db.Time{Time: runAt}, Error: &why, FinishedAt: finished, ID: r.id,
	})
}

func later(a, b time.Time) time.Time {
	if b.After(a) {
		return b
	}
	return a
}

// noNUL drops the NUL bytes of s, which a plugin may send.
func noNUL(s string) string { return strings.ReplaceAll(s, "\x00", "") }

func nullText(s string) *string {
	if s = noNUL(s); s == "" {
		return nil
	}
	return &s
}

// jsonText is the JSON of the nullable column value s: nil for NULL.
func jsonText(s *string) json.RawMessage {
	if s == nil {
		return nil
	}
	return json.RawMessage(*s)
}

// textJSON is b as the value of a nullable column, nil for none. The generated code of sqlc reads and writes a JSON
// column as text: database/sql cannot scan NULL into a json.RawMessage, nor write one.
func textJSON(b json.RawMessage) *string {
	if len(b) == 0 {
		return nil
	}
	s := string(b)
	return &s
}

// sees says whether u sees a job of plugin ("" for the core's) with scope: a core job everyone; a plugin's system
// job while the plugin is enabled; an owner job every user, and a plugin's only those it runs for.
func (s *Scheduler) sees(ctx context.Context, plugin string, scope Scope, u uuid.UUID) (bool, error) {
	if plugin == "" {
		return true, nil
	}
	enabled, owners, err := s.Owners(ctx, plugin)
	if scope == System {
		return enabled, err
	}
	return slices.Contains(owners, u), err
}

// visible returns whose runs of the job id u sees: none for a system job, and u's own for an owner job. ErrNotFound
// for a job that does not exist or that u may not see.
func (s *Scheduler) visible(ctx context.Context, id string, u uuid.UUID) (*uuid.UUID, error) {
	row, err := q.New().VisibleJob(ctx, s.db, id)
	if errors.Is(err, db.ErrNoRows) {
		return nil, ErrNotFound
	} else if err != nil {
		return nil, err
	}
	scope := Scope(row.Scope)
	if ok, err := s.sees(ctx, deref(row.PluginID), scope, u); err != nil {
		return nil, err
	} else if !ok {
		return nil, ErrNotFound
	}
	if scope == System {
		return nil, nil
	}
	return &u, nil
}

// Start starts a run of the job id for u now ("Run now"), with args (JSON; nil for none), which the run's handler reads:
// it inserts a run, or returns the active one, which is made due now when it waits for a later time. created says which.
func (s *Scheduler) Start(ctx context.Context, id string, u uuid.UUID, args json.RawMessage) (run api.JobRun, created bool, err error) {
	owner, err := s.visible(ctx, id, u)
	if err != nil {
		return run, false, err
	}
	return s.insert(ctx, id, owner, args, true, false)
}

// Enqueue queues a run of the plugin's job key with args (JSON; nil for none), for owner when it is an owner job, or
// returns the active one as it is (Enqueue in the SDK). created says which. ErrNotFound for a job the plugin does not
// have.
func (s *Scheduler) Enqueue(ctx context.Context, plugin, key string, owner *uuid.UUID, args json.RawMessage) (run api.JobRun, created bool, err error) {
	id := plugin + "." + key
	scope, err := q.New().PluginJobScope(ctx, s.db, q.PluginJobScopeParams{ID: id, PluginID: &plugin})
	if errors.Is(err, db.ErrNoRows) {
		return run, false, ErrNotFound
	} else if err != nil {
		return run, false, err
	}
	if Scope(scope) == System {
		owner = nil
	} else if owner == nil {
		return run, false, fmt.Errorf("%s is an owner job, and this call is for no owner", key)
	}
	return s.insert(ctx, id, owner, args, false, false)
}

// insert inserts a run of the job id for owner with args, due now, or returns the active one, which due makes due now
// when it waits for a later time, and rerun marks for a rerun with args when it is being called.
func (s *Scheduler) insert(ctx context.Context, id string, owner *uuid.UUID, args json.RawMessage, due, rerun bool) (run api.JobRun, created bool, err error) {
	again := json.RawMessage("null")
	if len(args) > 0 {
		again = args
	}
	defer s.wakeUp()
	for range 3 { // the active run may finish between the insert and the read
		now := s.now()
		n, err := q.New().InsertRun(ctx, s.db, q.InsertRunParams{
			ID: uuid.NewV7(), JobID: id, OwnerID: owner, RunAt: db.Time{Time: now}, Args: textJSON(args),
		})
		if err != nil {
			return run, false, err
		}
		// A queued or waiting run's next call starts after this, so it sees what the caller wrote before; a running
		// call may have looked already. sqlc types a CASE WHEN parameter of a SET clause as the column's type, so this
		// statement is hand-built.
		rows, _ := s.db.Query(ctx, `UPDATE job_runs SET run_at = CASE WHEN $4 THEN min(run_at, $3) ELSE run_at END,
				rerun = CASE WHEN $5 AND state = 'running' THEN coalesce(rerun, $6) ELSE rerun END
			WHERE job_id = $1 AND owner_id IS $2 AND state IN ('queued', 'running', 'waiting')
			RETURNING `+runColumns, id, owner, now, due, rerun, again)
		runs, err := db.CollectRows(rows, scanRun)
		if err != nil {
			return run, false, err
		}
		if len(runs) == 1 {
			return runs[0], n == 1, nil
		}
	}
	return run, false, errors.New("the job's active run kept changing")
}

// EnqueueCore queues a run of the core's system job id now with args (JSON; nil for none), as code asks rather than a
// user, after the caller wrote the work it asks for. While the job has an active run, that run is left as it is,
// arguments and all, since a job that works out what is left at each call, as fx and prices do, finds the work in its
// next call; but a run being called now may have looked already, so it is marked, and once it succeeds a new run with
// args is queued at once (the first such request's args, if several came). Not for a plugin's Enqueue: a plugin job
// that enqueues itself would never end.
func (s *Scheduler) EnqueueCore(ctx context.Context, id string, args json.RawMessage) error {
	_, _, err := s.insert(ctx, id, nil, args, false, true)
	return err
}

// wakeUp tells an idle worker of this server to look for a due run now.
func (s *Scheduler) wakeUp() {
	select {
	case s.wake <- struct{}{}:
	default:
	}
}

const runColumns = "id, slot, state, run_at, attempt, calls, summary, reason, error, created_at, started_at, finished_at"

func scanRun(row db.CollectableRow) (r api.JobRun, err error) {
	err = row.Scan(&r.ID, &r.Slot, &r.State, &r.RunAt, &r.Attempt, &r.Calls, &r.Summary, &r.Reason, &r.Error, &r.CreatedAt,
		&r.StartedAt, &r.FinishedAt)
	return r, err
}

// apiRun is the run a row of ListRuns holds.
func apiRun(r q.ListRunsRow) api.JobRun {
	return api.JobRun{ID: r.ID, Slot: timeOf(r.Slot), State: r.State, RunAt: r.RunAt.Time, Attempt: int(r.Attempt),
		Calls: int(r.Calls), Summary: r.Summary, Reason: r.Reason, Error: r.Error, CreatedAt: r.CreatedAt.Time,
		StartedAt: timeOf(r.StartedAt), FinishedAt: timeOf(r.FinishedAt)}
}

// timeOf returns t's time, or nil for none.
func timeOf(t *db.Time) *time.Time {
	if t == nil {
		return nil
	}
	return &t.Time
}

// List returns the jobs u sees (see sees), each with u's active and newest finished run.
func (s *Scheduler) List(ctx context.Context, u uuid.UUID) ([]api.Job, error) {
	listed, err := q.New().ListJobs(ctx, s.db)
	if err != nil {
		return nil, err
	}
	all := []api.Job{}
	for _, j := range listed {
		if ok, err := s.sees(ctx, deref(j.PluginID), Scope(j.Scope), u); err != nil {
			return nil, err
		} else if ok {
			all = append(all, api.Job{ID: j.ID, PluginID: j.PluginID, Scope: j.Scope, Schedule: j.Schedule, TimeZone: j.TimeZone})
		}
	}
	now := s.now()
	for i, j := range all {
		var owner *uuid.UUID
		if j.Scope == string(Owner) {
			owner = &u
		}
		runs, err := q.New().ListRuns(ctx, s.db, q.ListRunsParams{JobID: j.ID, OwnerID: owner})
		if err != nil {
			return nil, err
		}
		for _, r := range runs {
			run := apiRun(r)
			if r.State == StateSucceeded || r.State == StateFailed {
				all[i].Last = &run
			} else {
				all[i].Active = &run
			}
		}
		if a := all[i].Active; a != nil && a.State != StateRunning {
			all[i].NextRunAt = &a.RunAt
		} else if j.Schedule != nil {
			// The schedule was checked when it was declared, and a time zone that loads once loads again.
			sched, _ := cron.Parse(*j.Schedule)
			loc, _ := time.LoadLocation(j.TimeZone)
			if sched != nil && loc != nil {
				all[i].NextRunAt = new(sched.Next(now.In(loc)))
			}
		}
	}
	return all, nil
}

// Runs returns u's newest runs of the job id, newest first: the kept ones, and any newer not yet removed.
func (s *Scheduler) Runs(ctx context.Context, id string, u uuid.UUID) ([]api.JobRun, error) {
	owner, err := s.visible(ctx, id, u)
	if err != nil {
		return nil, err
	}
	rows, err := q.New().RunsOfJob(ctx, s.db, q.RunsOfJobParams{JobID: id, OwnerID: owner, Limit: keepRuns})
	if err != nil {
		return nil, err
	}
	runs := make([]api.JobRun, len(rows))
	for i, r := range rows {
		runs[i] = apiRun(q.ListRunsRow(r))
	}
	return runs, nil
}

// Failed counts the jobs, per owner, whose newest run failed: the core's, and a plugin's while it is enabled for that
// owner, or for the whole installation.
func (s *Scheduler) Failed(ctx context.Context) (int, error) {
	n, err := q.New().FailedRunCount(ctx, s.db)
	return int(n), err
}

// DeletePlugin deletes every job of the plugin and its runs, in tx, and says how many rows it deleted.
func DeletePlugin(ctx context.Context, tx *db.Tx, pluginID string) (int64, error) {
	runs, err := q.New().DeletePluginRuns(ctx, tx, &pluginID)
	if err != nil {
		return 0, err
	}
	jobRows, err := q.New().DeletePluginJobs(ctx, tx, &pluginID)
	return runs + jobRows, err
}

// DropWaitingRuns deletes the runs of the plugin's jobs that are not being called, in d: the owner's, and every run once
// nobody has the plugin enabled.
func DropWaitingRuns(ctx context.Context, d db.Querier, plugin string, owner *uuid.UUID) error {
	return q.New().DropWaitingRuns(ctx, d, q.DropWaitingRunsParams{PluginID: &plugin, OwnerID: owner})
}

// Prune removes the finished runs beyond the newest 50 of each job and owner, and says how many it removed. sqlc does
// not resolve a derived table's alias inside a DELETE, so the statement is hand-built.
func (s *Scheduler) Prune(ctx context.Context) (int64, error) {
	tag, err := s.db.Exec(ctx, `DELETE FROM job_runs WHERE id IN (
		SELECT id FROM (SELECT id, state, row_number() OVER (PARTITION BY job_id, owner_id ORDER BY id DESC) AS n FROM job_runs) r
		WHERE n > $1 AND state IN ('succeeded', 'failed'))`, keepRuns)
	return tag.RowsAffected(), err
}
