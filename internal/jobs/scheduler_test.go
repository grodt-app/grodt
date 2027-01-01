package jobs

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"
	"uuid"

	"github.com/grodt-app/grodt/internal/api"
	"github.com/grodt-app/grodt/internal/dbtest"
)

// clock is a Now that a test sets and advances: no test waits for real time.
type clock struct{ now time.Time }

func (c *clock) Now() time.Time  { return c.now }
func (c *clock) set(t time.Time) { c.now = t }

// newScheduler returns a scheduler of the jobs on a fresh seeded database, deciding by now.
func newScheduler(t *testing.T, now *clock, all []Job) *Scheduler {
	t.Helper()
	s := New(dbtest.Seed(t), uuid.NewV7(), all)
	s.Now = now.Now
	if err := s.Declare(context.Background()); err != nil {
		t.Fatalf("declaring the jobs: %v", err)
	}
	return s
}

// runsOf returns the newest runs of the job id that u sees, and fails the test on an error.
func runsOf(t *testing.T, s *Scheduler, id string, u uuid.UUID) []api.JobRun {
	t.Helper()
	runs, err := s.Runs(context.Background(), id, u)
	if err != nil {
		t.Fatalf("the runs of %s: %v", id, err)
	}
	return runs
}

// oneRun returns the only run of the job id, and fails the test unless there is exactly one.
func oneRun(t *testing.T, s *Scheduler, id string) api.JobRun {
	t.Helper()
	runs := runsOf(t, s, id, dbtest.Adam)
	if len(runs) != 1 {
		t.Fatalf("the runs of %s = %+v, want one", id, runs)
	}
	return runs[0]
}

// TestAFailingRunIsRetriedThenFails follows a run that fails each call: the first four failures queue it again after
// 1 minute, then 5, 15 and 60, each up to 20 % later, and the fifth fails it.
func TestAFailingRunIsRetriedThenFails(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := &clock{now: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)}
	s := newScheduler(t, now, []Job{{ID: "test", Key: "test", Scope: System,
		Run: func(context.Context, Call) (Result, error) { return Result{}, errors.New("the provider is down") }}})
	started, created, err := s.Start(ctx, "test", dbtest.Adam, nil)
	if err != nil || !created {
		t.Fatalf("Start = %v, %v; want a new run", started, err)
	}
	for i, wait := range []time.Duration{time.Minute, 5 * time.Minute, 15 * time.Minute, time.Hour} {
		before := now.now
		called, err := s.callOne(ctx)
		if err != nil || !called {
			t.Fatalf("call %d: %v, %v", i+1, called, err)
		}
		got := oneRun(t, s, "test")
		if got.ID != started.ID || got.State != StateQueued || got.Attempt != i+1 || got.Calls != i+1 ||
			got.Error == nil || *got.Error != "the provider is down" {
			t.Fatalf("after failure %d: %+v, want it queued with the error", i+1, got)
		}
		if got.RunAt.Before(before.Add(wait)) || got.RunAt.After(before.Add(wait*6/5)) {
			t.Errorf("after failure %d it is retried at %s, %s from now; want %s to %s",
				i+1, got.RunAt, got.RunAt.Sub(before), wait, wait*6/5)
		}
		now.set(got.RunAt)
	}
	if called, err := s.callOne(ctx); err != nil || !called {
		t.Fatalf("the fifth call: %v, %v", called, err)
	}
	got := oneRun(t, s, "test")
	if got.State != StateFailed || got.Attempt != 5 || got.FinishedAt == nil || got.Error == nil || *got.Error != "the provider is down" {
		t.Errorf("after the fifth failure: %+v, want it failed", got)
	}
}

// TestARunTakesAtMost500Calls says that a run that always continues is failed once it has taken 500 calls, without
// calling it again.
func TestARunTakesAtMost500Calls(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := &clock{now: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)}
	s := newScheduler(t, now, []Job{{ID: "test", Key: "test", Scope: System,
		Run: func(context.Context, Call) (Result, error) { return Continue(nil, 0), nil }}})
	if _, _, err := s.Start(ctx, "test", dbtest.Adam, nil); err != nil {
		t.Fatal(err)
	}
	for i := range maxCalls {
		if called, err := s.callOne(ctx); err != nil || !called {
			t.Fatalf("call %d: %v, %v", i+1, called, err)
		}
	}
	if called, err := s.callOne(ctx); err != nil || !called {
		t.Fatalf("the 501st call: %v, %v", called, err)
	}
	got := oneRun(t, s, "test")
	if got.State != StateFailed || got.Calls != maxCalls || got.Error == nil ||
		*got.Error != "It did not finish within 500 calls." {
		t.Errorf("a run that never finishes = %+v, want it failed after %d calls", got, maxCalls)
	}
}

// TestANotReadyWaitsAtLeastTheFloor says that a call that answers NotReady with a past time waits notReadyWait, and
// one that answers a later time waits that long.
func TestANotReadyWaitsAtLeastTheFloor(t *testing.T) {
	t.Parallel()
	for _, c := range []struct {
		name string
		at   time.Duration
	}{
		{"a past time", -time.Hour},
		{"a later time", time.Hour},
	} {
		t.Run(c.name, func(t *testing.T) {
			t.Parallel()
			ctx := context.Background()
			now := &clock{now: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)}
			at := now.now.Add(c.at)
			s := newScheduler(t, now, []Job{{ID: "test", Key: "test", Scope: System,
				Run: func(context.Context, Call) (Result, error) { return NotReady(at, "nothing published yet"), nil }}})
			if _, _, err := s.Start(ctx, "test", dbtest.Adam, nil); err != nil {
				t.Fatal(err)
			}
			if called, err := s.callOne(ctx); err != nil || !called {
				t.Fatalf("the call: %v, %v", called, err)
			}
			got := oneRun(t, s, "test")
			want := at
			if want.Before(now.now.Add(notReadyWait)) {
				want = now.now.Add(notReadyWait)
			}
			if got.State != StateWaiting || !got.RunAt.Equal(want) || got.Reason == nil || *got.Reason != "nothing published yet" {
				t.Errorf("a NotReady(%s) = %+v, want it waiting until %s", c.at, got, want)
			}
		})
	}
}

// TestAWaitingRunIsSupersededByTheNextSlot says that the next slot's run fails a run still waiting for an older one,
// and starts afresh.
func TestAWaitingRunIsSupersededByTheNextSlot(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := &clock{now: time.Date(2026, 11, 20, 10, 0, 30, 0, time.UTC)}
	s := newScheduler(t, now, []Job{{ID: "test-scheduled", Key: "test-scheduled", Scope: System, Schedule: "* * * * *",
		Run: func(context.Context, Call) (Result, error) {
			return NotReady(now.now.Add(-time.Hour), "the source is late"), nil
		}}})
	if err := s.enqueue(ctx, now.now); err != nil {
		t.Fatal(err)
	}
	if called, err := s.callOne(ctx); err != nil || !called {
		t.Fatalf("the first run: %v, %v", called, err)
	}
	first := oneRun(t, s, "test-scheduled")
	if first.State != StateWaiting {
		t.Fatalf("the first run = %+v, want it waiting", first)
	}
	now.set(time.Date(2026, 11, 20, 10, 1, 30, 0, time.UTC))
	if err := s.enqueue(ctx, now.now); err != nil {
		t.Fatal(err)
	}
	runs := runsOf(t, s, "test-scheduled", dbtest.Adam)
	if len(runs) != 2 {
		t.Fatalf("the runs = %+v, want the waiting one and the next slot's", runs)
	}
	next, old := runs[0], runs[1]
	if old.ID != first.ID || old.State != StateFailed || old.Error == nil || !strings.HasPrefix(*old.Error, "Superseded") {
		t.Errorf("the run of the older slot = %+v, want it failed as superseded", old)
	}
	if next.State != StateQueued || next.Slot == nil || !next.Slot.Equal(time.Date(2026, 11, 20, 10, 1, 0, 0, time.UTC)) {
		t.Errorf("the next slot's run = %+v, want the slot 10:01", next)
	}
}

// TestOneRunPerPluginAtATime says that a plugin with a run being called here has no run of it to claim, and that it
// has one again once the call is over.
func TestOneRunPerPluginAtATime(t *testing.T) {
	t.Parallel()
	s := New(dbtest.Seed(t), uuid.NewV7(), nil)
	s.Running = func(string) bool { return true }
	all := map[string]job{"probe.tick": {Job: Job{ID: "probe.tick", PluginID: "probe", Key: "tick", Scope: System}}}
	if !s.take("probe") {
		t.Fatal("the first run of a plugin was not taken")
	}
	if s.take("probe") {
		t.Error("a second run of the same plugin was taken")
	}
	if ids := s.claimable(all); len(ids) != 0 {
		t.Errorf("with a run of probe being called, claimable = %v, want none", ids)
	}
	s.release("probe")
	if !s.take("probe") {
		t.Fatal("the run of the plugin was not taken again after its call ended")
	}
	s.release("probe")
	if ids := s.claimable(all); len(ids) != 1 || ids[0] != "probe.tick" {
		t.Errorf("after its call, claimable = %v, want probe.tick", ids)
	}
}

// TestOwnerJobsAreScopedToTheirOwner says that a user lists and sees the runs of their own owner jobs only, and
// sees a system job's runs too.
func TestOwnerJobsAreScopedToTheirOwner(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := &clock{now: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)}
	s := newScheduler(t, now, []Job{
		{ID: "core", Key: "core", Scope: System},
		{ID: "mine", Key: "mine", Scope: Owner},
	})
	adams, _, err := s.Start(ctx, "mine", dbtest.Adam, nil)
	if err != nil {
		t.Fatal(err)
	}
	eves, _, err := s.Start(ctx, "mine", dbtest.Eve, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, _, err := s.Start(ctx, "core", dbtest.Adam, nil); err != nil {
		t.Fatal(err)
	}

	for _, c := range []struct {
		name string
		u    uuid.UUID
		want []string
	}{
		{"the first user sees the system job and their own owner job", dbtest.Adam, []string{"core", "mine"}},
		{"another user sees the system job and their own owner job", dbtest.Eve, []string{"core", "mine"}},
	} {
		got, err := s.List(ctx, c.u)
		if err != nil {
			t.Fatalf("%s: %v", c.name, err)
		}
		var ids []string
		for _, j := range got {
			ids = append(ids, j.ID)
		}
		if strings.Join(ids, " ") != strings.Join(c.want, " ") {
			t.Errorf("%s: List = %v, want %v", c.name, ids, c.want)
		}
	}

	if runs := runsOf(t, s, "mine", dbtest.Eve); len(runs) != 1 || runs[0].ID != eves.ID {
		t.Errorf("Eve's runs of the owner job = %+v, want only %s", runs, eves.ID)
	}
	if runs := runsOf(t, s, "mine", dbtest.Adam); len(runs) != 1 || runs[0].ID != adams.ID {
		t.Errorf("Adam's runs of the owner job = %+v, want only %s", runs, adams.ID)
	}
	if _, err := s.Runs(ctx, "core", dbtest.Eve); err != nil {
		t.Errorf("another user's runs of a system job = %v, want none", err)
	}
}

// TestPruneKeepsTheNewestRuns says that Prune removes the finished runs beyond the newest 50 of a job, and nothing
// else.
func TestPruneKeepsTheNewestRuns(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := &clock{now: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)}
	s := newScheduler(t, now, []Job{{ID: "test", Key: "test", Scope: System,
		Run: func(context.Context, Call) (Result, error) { return Done("done"), nil }}})
	for range keepRuns + 2 {
		if _, _, err := s.Start(ctx, "test", dbtest.Adam, nil); err != nil {
			t.Fatal(err)
		}
		if called, err := s.callOne(ctx); err != nil || !called {
			t.Fatalf("the call: %v, %v", called, err)
		}
	}
	removed, err := s.Prune(ctx)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	var kept int
	if err := s.db.QueryRow(ctx, "SELECT count(*) FROM job_runs WHERE job_id = 'test'").Scan(&kept); err != nil {
		t.Fatal(err)
	}
	if removed != 2 || kept != keepRuns {
		t.Errorf("Prune removed %d runs, leaving %d; want 2 removed, %d left", removed, kept, keepRuns)
	}
}

// TestACoreEnqueueDuringALastCallQueuesARerun says that a write while a run is being called marks that run, and that
// once its call succeeds another run is queued at once with the write's arguments: the work that a call may have
// looked for already is not lost.
func TestACoreEnqueueDuringALastCallQueuesARerun(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := &clock{now: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)}
	s := newScheduler(t, now, []Job{{ID: "test", Key: "test", Scope: System,
		Run: func(context.Context, Call) (Result, error) { return Done("done"), nil }}})
	args := json.RawMessage(`{"new":true}`)
	// A run of the job that this server is calling, whose call is the last.
	run := uuid.NewV7()
	if _, err := s.db.Exec(ctx, `INSERT INTO job_runs (id, job_id, state, run_at, calls, lease_until, instance, created_at)
		VALUES ($1, 'test', 'running', $2, 1, $3, $4, $2)`,
		run.String(), now.now, now.now.Add(time.Minute), s.instance.String()); err != nil {
		t.Fatalf("inserting the running run: %v", err)
	}
	if err := s.EnqueueCore(ctx, "test", args); err != nil {
		t.Fatalf("EnqueueCore: %v", err)
	}
	var rerun *string
	if err := s.db.QueryRow(ctx, "SELECT rerun FROM job_runs WHERE id = $1", run.String()).Scan(&rerun); err != nil {
		t.Fatal(err)
	}
	if rerun == nil || *rerun != string(args) {
		t.Fatalf("the running run's rerun = %v, want %s", rerun, args)
	}
	// Its call answers done: the rerun is queued with the arguments, at once.
	if err := s.store(ctx, claimed{id: run, job: (*s.all.Load())["test"], state: StateRunning, calls: 1, created: now.now},
		Done("done"), nil); err != nil {
		t.Fatalf("store: %v", err)
	}
	rows, err := s.db.Query(ctx, "SELECT state, args FROM job_runs WHERE job_id = 'test' ORDER BY id")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var state string
		var a *string
		if err := rows.Scan(&state, &a); err != nil {
			t.Fatal(err)
		}
		got = append(got, state+" "+deref(a))
	}
	if want := []string{"succeeded ", "queued " + string(args)}; !slices.Equal(got, want) {
		t.Errorf("the runs = %q, want %q", got, want)
	}
}

// TestContinueKeepsTheCursor says that a continued call is called again with the cursor it left, its cursor kept and no
// attempt counted.
func TestContinueKeepsTheCursor(t *testing.T) {
	t.Parallel()
	ctx := context.Background()
	now := &clock{now: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)}
	var seen []string
	calls := 0
	s := newScheduler(t, now, []Job{{ID: "test", Key: "test", Scope: System,
		Run: func(_ context.Context, c Call) (Result, error) {
			seen = append(seen, string(c.Cursor))
			calls++
			if calls < 2 {
				return Continue(json.RawMessage(`{"n":1}`), 0), nil
			}
			return Done("done"), nil
		}}})
	if _, _, err := s.Start(ctx, "test", dbtest.Adam, nil); err != nil {
		t.Fatal(err)
	}
	if called, err := s.callOne(ctx); err != nil || !called {
		t.Fatalf("the first call: %v, %v", called, err)
	}
	after := oneRun(t, s, "test")
	if after.State != StateQueued || after.Calls != 1 || after.Attempt != 0 {
		t.Fatalf("after the first call: %+v, want it queued, one call, no attempt", after)
	}
	if called, err := s.callOne(ctx); err != nil || !called {
		t.Fatalf("the second call: %v, %v", called, err)
	}
	got := oneRun(t, s, "test")
	if got.State != StateSucceeded || got.Calls != 2 || got.Attempt != 0 {
		t.Errorf("after the second call: %+v, want it succeeded, two calls, no attempt", got)
	}
	if want := []string{"", `{"n":1}`}; !slices.Equal(seen, want) {
		t.Errorf("the calls saw the cursors %q, want %q", seen, want)
	}
}

// TestTwoRunsAreCalledAtATime says that an instance calls two runs at once and leaves a third queued until one of the
// two answers.
func TestTwoRunsAreCalledAtATime(t *testing.T) {
	t.Parallel()
	ctx, cancel := context.WithCancel(context.Background())
	now := &clock{now: time.Date(2026, 11, 20, 9, 0, 0, 0, time.UTC)}
	release := make(chan struct{})
	hang := func(context.Context, Call) (Result, error) {
		<-release
		return Done("done"), nil
	}
	s := newScheduler(t, now, []Job{
		{ID: "test", Key: "test", Scope: System, Run: hang},
		{ID: "mine", Key: "mine", Scope: Owner, Run: hang},
	})
	s.Tick, s.Poll = time.Hour, time.Millisecond
	for _, start := range []struct {
		id string
		u  uuid.UUID
	}{
		{"test", dbtest.Adam},
		{"mine", dbtest.Adam},
		{"mine", dbtest.Eve},
	} {
		if _, _, err := s.Start(ctx, start.id, start.u, nil); err != nil {
			t.Fatal(err)
		}
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		s.Run(ctx)
	}()
	defer func() {
		cancel()
		close(release)
		<-done
	}()
	deadline := time.Now().Add(5 * time.Second)
	for {
		running, queued := 0, 0
		for _, r := range append(append(runsOf(t, s, "test", dbtest.Adam), runsOf(t, s, "mine", dbtest.Adam)...),
			runsOf(t, s, "mine", dbtest.Eve)...) {
			switch r.State {
			case StateRunning:
				running++
			case StateQueued:
				queued++
			}
		}
		if running > workers {
			t.Fatalf("%d runs are called at once, want at most %d", running, workers)
		}
		if running == workers && queued == 1 {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d runs are called and %d queued, want %d and 1", running, queued, workers)
		}
		time.Sleep(time.Millisecond)
	}
}
