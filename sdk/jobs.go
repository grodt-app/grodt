package sdk

import (
	"encoding/json"
	"time"

	"github.com/grodt-app/grodt/sdk/wire"
)

// JobHandler does a short piece of a run of a job and says what is left.
// cursor is what the run's last Continue left, null at first, and kept across failed calls; args are what the run was
// started with by Enqueue, null for none. The call times out after the job's timeout in the manifest. An error, a
// timeout or a crash fails the call, which the core retries with backoff, with the same cursor.
type JobHandler func(c *Call, cursor, args json.RawMessage) (JobResult, error)

// JobResult is what a call of a job answers: Done, Continue or NotReady.
type JobResult struct {
	result  string
	summary string
	cursor  any
	after   time.Duration
	retryAt time.Time
	reason  string
}

// Done finishes the run; summary is shown on the Data and jobs page.
func Done(summary string) JobResult { return JobResult{result: "done", summary: summary} }

// Continue says a piece is done and more remains: the run is called again after after, with cursor as JSON.
func Continue(cursor any, after time.Duration) JobResult {
	return JobResult{result: "continue", cursor: cursor, after: after}
}

// NotReady says the source has nothing yet or a limit is reached: the run waits until retryAt, shown with reason, and
// is called again with the same cursor. Not an error.
func NotReady(retryAt time.Time, reason string) JobResult {
	return JobResult{result: "notready", retryAt: retryAt, reason: reason}
}

// Job registers h as the handler of the job key, which the manifest must declare under jobs. The core calls it on the
// job's schedule, on "Run now" and after Enqueue.
func (p *Plugin) Job(key string, h JobHandler) {
	p.handlers["jobs/"+key] = handle(func(c *Call, req wire.JobRequest) (any, error) {
		r, err := h(c, req.Cursor, req.Args)
		if err != nil {
			return nil, err
		}
		out := wire.JobResult{Result: r.result, Summary: r.summary, After: r.after, RetryAt: r.retryAt, Reason: r.reason}
		if r.result == "continue" {
			if out.Cursor, err = json.Marshal(r.cursor); err != nil {
				return nil, err
			}
		}
		return out, nil
	})
}

// Jobs are the plugin's jobs, for Enqueue.
type Jobs struct{ c *Call }

// Jobs returns the plugin's jobs.
func (c *Call) Jobs() Jobs { return Jobs{c} }

// Enqueue queues a run of the plugin's own job key, with args as JSON, which the run's calls get: for this call's
// owner when it is an owner job, and for nobody when it is a system job. While the job has an active run, it queues
// nothing and returns that run, whose arguments stay as they were. run is the run's id, created whether it is new.
func (j Jobs) Enqueue(key string, args any) (run string, created bool, err error) {
	b, err := json.Marshal(args)
	if err != nil {
		return "", false, err
	}
	var e wire.Enqueued
	err = j.c.callCore("enqueue", wire.EnqueueRequest{Job: key, Args: b}, &e)
	return e.Run, e.Created, err
}
