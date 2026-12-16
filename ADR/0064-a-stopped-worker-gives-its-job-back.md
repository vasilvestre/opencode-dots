# 0064. A stopped worker gives its job back instead of failing it

- Status: superseded by 0079
- Date: 2026-12-03
- Supersedes: none
- Superseded by: 0079

Relates to [0048](0048-workers-pull-jobs-from-a-queue.md). It changes one line of its worker protocol: how a worker
that is told to stop ends the job it holds.

## Context

The watcher records the key of an event (`owner/repo#N#pr-updated@<sha>`) when it puts the job in the queue, before
anyone knows whether the job will succeed. The key is never removed: an event whose job failed is not replayed on
its own, only by hand (`awf-gh -forget`, or by pushing a new commit).

A worker that receives SIGTERM (a restart for an update, a reboot) cancels its run and reports the job as `failed`
with the note "the worker was stopped". On 2026-12-03 three restarts in one session did exactly that to
reviews in progress: each ended `failed`, its key stayed recorded, and nothing retried them. Yet nothing was wrong
with the job. The queue already knows how to hand a job back: a claim is a lease, and a worker that vanishes
without a word loses the job to the others after two minutes. A worker that says goodbye politely is treated worse
than one that crashes.

## Decision

A worker that stops while it holds a job **releases** it: `POST /api/jobs/{id}/release`, held by the same worker
token as `claim` and `finish`. The job goes back to `pending`, without owner or lease, and the next claim (this worker
after its restart, or another) starts it again from the first step. The worker's local run is cancelled as before.

The queue counts the claims a job went through (`attempts`). A job released or whose lease expired
`MaxAttempts` times (3) is not handed out again: it ends `failed` with the note "gave up after 3 attempts", so a
job that itself kills its worker cannot loop forever.

`failed` keeps its meaning: the run ran and ended badly, or the worker could not start it (awf unreachable). Those
are not retried. A run may already have commented or pushed, and a second one would repeat it; a person replays
it, knowing why it failed. What the workflows do on a restarted run is safe: `review-pr` begins by checking that
the pull request is still open and its head is still the job's sha.

## Consequences

Easier: updating or rebooting a worker costs a restart of the job, not a lost review, and no key is edited by hand.
The server needs no new state: the key stays recorded and the job is the same job.

Harder: a restarted run redoes its steps and its model spend. A run that had already posted its review when the
worker stopped may post a second one; the `guard` step stops only a stale head, not a repeated one. A worker of an
older version keeps failing the job on stop until it is updated.

Not covered: a job that failed for real still holds its key and stays failed until someone replays it; showing that
in the dashboard, with a replay button, is a separate decision.

## Alternatives

**Remove the watcher's key when a job fails.** The key lives in `awf-gh`'s state file, which belongs to another
program: the dashboard would have to know its format and the mapping from a job's inputs to a key, and it would retry
real failures too.

**Let the worker finish its job before stopping.** A review takes minutes and a unit stop has a timeout; the job
would be killed anyway at the end of it.

**Re-enqueue a copy of a failed job.** It duplicates ids, costs and history, where a released job is the same record.
