-- The fixed statements of internal/jobs: make sqlc writes the package q from them and the migrations.

-- name: JobSchedule :one
SELECT schedule, time_zone, schedule_since FROM jobs WHERE id = sqlc.arg(id);

-- name: DeleteUndeclaredJobs :exec
DELETE FROM jobs WHERE plugin_id IS NULL AND id NOT IN (sqlc.slice(ids));

-- name: DeleteUndeclaredPluginJobs :exec
DELETE FROM jobs WHERE plugin_id IN (sqlc.slice(plugins)) AND id NOT IN (sqlc.slice(ids));

-- name: ResetRunningRuns :execrows
UPDATE job_runs SET lease_until = sqlc.arg(lease_until) WHERE state = 'running';

-- name: CoveredSlot :one
SELECT max(coalesce(slot, created_at)) FROM job_runs
WHERE job_id = sqlc.arg(job_id) AND owner_id IS sqlc.narg(owner_id)
	AND (slot IS NOT NULL OR args IS NULL);

-- name: SupersedeWaitingRuns :exec
UPDATE job_runs SET state = 'failed', error = 'Superseded: the next scheduled run started before this one was ready.',
	finished_at = sqlc.arg(finished_at)
WHERE job_id = sqlc.arg(job_id) AND owner_id IS sqlc.narg(owner_id)
	AND state = 'waiting' AND coalesce(slot, created_at) < sqlc.arg(slot);

-- name: InsertScheduledRun :exec
INSERT INTO job_runs (id, job_id, owner_id, slot, state, run_at, created_at)
VALUES (sqlc.arg(id), sqlc.arg(job_id), sqlc.narg(owner_id), sqlc.narg(slot), 'queued', sqlc.arg(run_at), sqlc.arg(run_at))
ON CONFLICT DO NOTHING;

-- name: ClaimRun :one
-- The time comes first: sqlc numbers a slice's elements as placeholders, so a numbered reference after the slice
-- (such as ?2) would name one of the ids, not the time.
SELECT id, job_id, owner_id, state, attempt, calls, created_at, cursor, args FROM job_runs
WHERE (state IN ('queued', 'waiting') AND run_at <= sqlc.arg(now) OR state = 'running' AND lease_until < sqlc.arg(now))
	AND job_id IN (sqlc.slice(ids))
ORDER BY CASE WHEN state = 'running' THEN lease_until ELSE run_at END LIMIT 1;

-- name: MarkRunRunning :exec
UPDATE job_runs SET state = 'running', lease_until = sqlc.arg(lease_until), instance = sqlc.arg(instance), calls = calls + 1,
	started_at = coalesce(started_at, sqlc.arg(started_at)) WHERE id = sqlc.arg(id);

-- name: FailRunTooManyCalls :exec
UPDATE job_runs SET state = 'failed', error = sqlc.arg(error), finished_at = sqlc.arg(finished_at) WHERE id = sqlc.arg(id);

-- name: LockRun :one
SELECT attempt, rerun FROM job_runs WHERE id = sqlc.arg(id) AND state = 'running' AND instance = sqlc.arg(instance);

-- name: QueueRunNotCalled :exec
UPDATE job_runs SET state = 'queued', run_at = sqlc.arg(run_at), calls = calls - 1, lease_until = NULL,
	instance = NULL, rerun = NULL WHERE id = sqlc.arg(id);

-- name: StoreRunResult :exec
UPDATE job_runs SET state = sqlc.arg(state), run_at = sqlc.arg(run_at), cursor = coalesce(sqlc.narg(cursor), cursor),
	summary = sqlc.narg(summary), reason = sqlc.narg(reason), error = NULL, lease_until = NULL, instance = NULL,
	finished_at = sqlc.narg(finished_at), rerun = NULL WHERE id = sqlc.arg(id);

-- name: InsertRerun :exec
INSERT INTO job_runs (id, job_id, owner_id, state, run_at, created_at, args)
VALUES (sqlc.arg(id), sqlc.arg(job_id), sqlc.narg(owner_id), 'queued', sqlc.arg(run_at), sqlc.arg(run_at), nullif(sqlc.narg(args), 'null'))
ON CONFLICT DO NOTHING;

-- name: FailRun :exec
UPDATE job_runs SET state = sqlc.arg(state), attempt = sqlc.arg(attempt), run_at = sqlc.arg(run_at), error = sqlc.arg(error),
	reason = NULL, lease_until = NULL, instance = NULL, finished_at = sqlc.narg(finished_at), rerun = NULL WHERE id = sqlc.arg(id);

-- name: VisibleJob :one
SELECT scope, plugin_id FROM jobs WHERE id = sqlc.arg(id);

-- name: PluginJobScope :one
SELECT scope FROM jobs WHERE id = sqlc.arg(id) AND plugin_id = sqlc.arg(plugin_id);

-- name: InsertRun :execrows
INSERT INTO job_runs (id, job_id, owner_id, state, run_at, created_at, args)
VALUES (sqlc.arg(id), sqlc.arg(job_id), sqlc.narg(owner_id), 'queued', sqlc.arg(run_at), sqlc.arg(run_at), sqlc.narg(args))
ON CONFLICT DO NOTHING;

-- name: ListJobs :many
SELECT id, plugin_id, scope, schedule, time_zone FROM jobs
ORDER BY plugin_id NULLS FIRST, id;

-- name: ListRuns :many
SELECT id, slot, state, run_at, attempt, calls, summary, reason, error, created_at, started_at, finished_at
FROM job_runs WHERE job_runs.job_id = sqlc.arg(job_id)
	AND job_runs.owner_id IS sqlc.narg(owner_id)
	AND state IN ('queued', 'running', 'waiting')
UNION ALL
SELECT * FROM (SELECT id, slot, state, run_at, attempt, calls, summary, reason, error, created_at, started_at, finished_at
	FROM job_runs WHERE job_id = sqlc.arg(job_id)
		AND owner_id IS sqlc.narg(owner_id)
		AND state IN ('succeeded', 'failed')
	ORDER BY id DESC LIMIT 1);

-- name: RunsOfJob :many
SELECT id, slot, state, run_at, attempt, calls, summary, reason, error, created_at, started_at, finished_at FROM job_runs
WHERE job_id = sqlc.arg(job_id) AND owner_id IS sqlc.narg(owner_id)
ORDER BY id DESC LIMIT sqlc.arg(limit);

-- name: FailedRunCount :one
SELECT count(*) FROM (SELECT job_id, owner_id, state FROM (
		SELECT job_id, owner_id, state, row_number() OVER (PARTITION BY job_id, owner_id ORDER BY id DESC) AS n
		FROM job_runs) ranked WHERE n = 1) newest JOIN jobs j ON j.id = newest.job_id
	WHERE newest.state = 'failed' AND (j.plugin_id IS NULL OR EXISTS (SELECT 1 FROM plugin_enablements e WHERE e.plugin_id = j.plugin_id
		AND (newest.owner_id IS NULL OR e.owner_id IS NULL OR e.owner_id = newest.owner_id)));

-- name: DeletePluginRuns :execrows
DELETE FROM job_runs WHERE job_id IN (SELECT id FROM jobs WHERE plugin_id = sqlc.arg(plugin_id));

-- name: DeletePluginJobs :execrows
DELETE FROM jobs WHERE plugin_id = sqlc.arg(plugin_id);

-- name: DropWaitingRuns :exec
DELETE FROM job_runs WHERE state IN ('queued', 'waiting')
	AND job_id IN (SELECT id FROM jobs WHERE plugin_id = sqlc.arg(plugin_id))
	AND (owner_id = sqlc.narg(owner_id) OR NOT EXISTS (
		SELECT 1 FROM plugin_enablements e JOIN jobs j ON j.plugin_id = e.plugin_id WHERE j.id = job_runs.job_id));

