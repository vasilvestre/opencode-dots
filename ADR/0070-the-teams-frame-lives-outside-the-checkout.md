# 0070. The team's frame lives outside the checkout

- Status: proposed
- Date: 2026-12-09
- Supersedes: none
- Superseded by: none

## Context

ADR 0068 gave the dot a team whose roster and prompts decide what every turn reads, what it may
write, which model it calls and when it delegates. Those files currently sit in the checkout:
`team.yaml` at the root, `prompts/team-turn.md`, `workflows/team-turn.yaml`.

Two consequences follow. A change to the team dirties the repository, and `record` refuses a run
whose checkout changed, so no turn may touch the files that define it: every improvement comes
from a person editing the checkout by hand. And the same files are the team's working material,
so the team cannot see them as an object it could reason about.

ADR 0055 already names the intended answer, a private workflow pack, and `docs/pack.md` records
why it is not available yet: `awf serve` fails at the first `call_workflow` inside a pack
(awf-project/cli#464). Waiting for it leaves the roster human-only in the meantime.

## Decision

We keep the team's roster and prompt in a frame: a directory outside the checkout, by default
`~/.config/dots/frame`, named by `DOTS_FRAME`. When `team.yaml` exists there, `bin/team`, the
turn and the dashboard read it instead of the checkout's; a `prompts/team-turn.md` there replaces
the pack's prompt for every turn. The frame is its own git repository, so a change to the team has
a diff and a history. Workflows do not move: `awf serve` reads one workflows directory, and a pack
is what lifts that limit.

## Consequences

A machine now tunes its team without touching the code, and `bin/team roster-path` says which
roster is in force, so the answer is never guessed. A role still cannot write there: the frame is
not in the checkout, and the tree check stays.

The roster is no longer in the same place on every machine, so a copied `team.yaml` at the root
stays as the fallback and the two can disagree. The frame also starts a second source of prompts,
which can drift from the pack's until someone compares them.

The frame has the shape of a pack: `prompts/` and, later, `workflows/` under one folder. When
#464 closes, shipping a tuned team to several machines is a `manifest.yaml` and a `DOTS_PACK`
line, not a rewrite.

## Alternatives

Editing a branch of the checkout works today and needs no code, but it leaves the team's private
half inside a public repository and keeps the tree dirty, so a turn can never touch it.

Waiting for the pack is the target state and not a step: nothing can be tuned per machine until
it lands.

A `team.local.yaml` layered over a tracked roster was rejected: the frame carries prompts too, and
the fixes for issues 121 to 133 already added three local state files under `state/team`, which is
the wrong place for a policy.
