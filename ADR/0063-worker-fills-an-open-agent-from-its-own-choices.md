# 0063. A worker fills an open agent from its owner's own choices

- Status: accepted
- Date: 2026-12-03
- Supersedes: none
- Superseded by: none

Relates to [0048](0048-workers-pull-jobs-from-a-queue.md) and [0061](0061-runs-on-one-switch.md). It narrows one
sentence of `docs/workers.md`: "the worker fills in the first agent it runs".

## Context

A repository sent to the workers has `provider: any`: the server does not choose the agent, the worker that takes
the job does ([0061](0061-runs-on-one-switch.md)). Today the worker takes the first agent of its own list, and
that list is `DOTS_AGENTS` or, when unset, what it finds on `PATH` with opencode first.

The owner who is both the server's operator and one of its workers set `defaults.provider: claude` in their own
`repos.yaml` (the "Default agent" selector of the Repositories page). A review of a repository on `workers` still
ran on opencode: the worker never reads that file, so the choice the person made in the interface does not reach
the machine that runs the job. The same person had to say it a second time, in `worker.env`, in another syntax.

Three things constrain the fix. A server must not have to know what a machine prefers, and a machine must not
tell the server ([0045](0045-dots-do-not-talk-to-each-other.md)): the choice stays local. A colleague's machine
has no `repos.yaml` at all and must behave as before. And a job that names an agent (`provider: claude`) is an
instruction of the server's owner, never overridden by a worker's taste.

## Decision

A job that leaves the agent open (`provider: any`) is filled by the worker in this order, stopping at the first
agent this machine runs (the `-agents` list, else `PATH`):

1. the `provider` the machine's own `repos.yaml` resolves for that repository, when it is `claude` or `opencode`
   (the repository's block, its profiles, then `defaults.provider`);
2. `defaults.provider` of that file, when the repository is not listed there or resolves to `any`
   (a repository the owner only serves, for the server);
3. the first agent of the machine's list, as today.

The file is the one beside the worker's binary (`<checkout>/repos.yaml`, found the way `bin/where` already is),
or `-repos-file` / `DOTS_REPOS_FILE`; an empty value turns the lookup off. A file that is absent or does not parse
is not an error: the worker falls through to the next rule and says so in its log.

A preference for an agent this machine does not run is skipped, not obeyed. A job that names its agent
is never touched. The worker logs which agent it chose and which rule chose it, so a surprise can be explained
from the log.

`DOTS_AGENTS` keeps its two meanings: which CLIs the machine runs (it is sent to the server so the queue offers
the right jobs) and the last-resort order of rule 3. The page does not change.

## Consequences

Easier: the "Default agent" selector now governs jobs that arrive from the server too, with no second setting. A
colleague's worker without a `repos.yaml` is unchanged. Nothing travels to the server, so [0045](0045-dots-do-not-talk-to-each-other.md)
holds.

Harder: the worker depends on the parser of `internal/repos` and on a file path. A `repos.yaml` that fails to
parse makes the worker fall back silently except for one log line. The owner's local preference can differ from a
colleague's on the same repository, which is the point of `any`.

Not covered: the model preset of an agent step still comes from `model-presets.yaml`, and a repository's
`trust` level ([0032](0032-trust-levels-per-repository.md)) is judged where the repository's configuration lives,
on the server. A worker preference never widens what a job may use, since it only picks among agents the machine
already runs.

## Alternatives

**Set `DOTS_AGENTS=claude,opencode` in `worker.env`.** Works today and is what unblocked the owner, but it is a
second place to say the same thing, and it drifts the day the selector changes.

**Ask the local dashboard (`/api/repos/config`).** It would reuse its resolution, but the worker would then depend
on a second process being up at the moment a job arrives, and a down dashboard silently gives the old behaviour.

**Make the server decide.** It would have to know each worker's agents and preferences, which is the exchange
between dots that 0045 refuses.
