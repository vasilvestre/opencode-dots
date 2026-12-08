# 0069. A second team studies the first

- Status: proposed
- Date: 2026-12-08
- Supersedes: none
- Superseded by: none

## Context

ADR 0068 gave a dot a team of roles that talk in one channel and dispatch workflows. Those
roles explain the repository. They also explain themselves: every audit of the team so far
came from a person reading its log and naming the defect. The team's own messages name
symptoms ("the agenda only reads GitHub") and mix them with causes, and nothing separate them
from guesses.

A team that only produces text cannot be checked. A team that changes the repository while
judging it cannot be trusted to judge itself.

## Decision

A dot has a second team, the research team, on a second roster (`research.yaml`, copy
`research.example.yaml`). It reads the first team's log and writes theories about it.

- Three roles: `observer` files a theory, `tester` tries to falsify it, `judge` rules.
  `bin/research tick` picks the role from the state of the theory, not from a model.
- A theory is a claim plus the check that would prove it false. The store is
  `STATE_DIR/research/theories.jsonl`, append-only: a verdict is a new line for the same id,
  with an evidence line that names a file of the observation bundle.
- The observation is files, never a live command: `bin/research bundle` writes the first
  team's messages, its ledger, its rules, its proposals, the theories so far and the last 30
  commits. A turn runs nothing else.
- One channel per theory (`theory-<id>`), because mixing two theories in one log is the
  problem ADR 0068 already solved for subjects. The dashboard lists those channels with no
  change.
- The research team has no `act:` list and no `repos:`. It cannot start a workflow, so it
  cannot change what it studies. `bin/research due` bounds it by `hours`, `cadence` and
  `theory_cap`, its own budget.
- It reads the first roster through the same commands (`TEAM_ROSTER`), so `say`, `due`, the
  channel store and the lock have one implementation.

## Consequences

The first team still decides. A `validated` theory is a claim with evidence, not a change:
a person or a first-team role turns it into an issue or a commit, which keeps the authority
where ADR 0068 put it.

A theory the judge marks `invalidated` stays in the store. Reading a refuted explanation is
what stops the next turn from proposing it again.

The cost is one agent pass per turn, paced at 30 minutes for at most 20 theories a day.

ADR 0045 says dots do not talk to each other; this is two rosters inside one dot.
