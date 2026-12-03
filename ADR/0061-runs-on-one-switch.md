# 0061. One switch decides where a repository's tasks run

- Status: accepted
- Date: 2026-12-03
- Supersedes: none
- Superseded by: none

## Context

Sending a repository's jobs to the workers ([0048](0048-job-queue-and-workers.md)) took four settings that had to agree:
`settings.executors`, `executor` on the repository, `provider: any` (which the table only offered once an executor existed),
and a worker token that named the repository, plus a `--seed` of the new watcher file. A person connected to a server
who has the repository and the rights expects one choice.

## Decision

We add the key `runs_on` to a repository: `server` (the default, this machine's awf) or `workers` (the job queue of this
server's dashboard). `workers` sets `executor: queue` and `provider: any` unless the repository chose them, and adds
`settings.executors.queue` (the loopback queue) when it is missing. The Repositories table shows it as a select next to
the agent. Back to `server` removes a `provider: any` that would have no worker to choose.

## Consequences

One click moves a repository between the server and the workers. The server's own worker (`DOTS_WORKER=1` in `user.sh`)
is a machine setting, not a per-repository one: a repository on `workers` is taken by any worker whose token names it,
including that one. A `both` value is not offered, because the queue already lets the server's worker compete with the
others. Still by hand: the first `--seed` of a new queue watcher file, and a worker token that names the repository.
