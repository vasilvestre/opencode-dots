# 0072. The team keeps its facts in tower

- Status: proposed
- Date: 2026-12-09
- Supersedes: none
- Superseded by: none

## Context

A team turn reads its channel, `rules.md`, the item and the checkout, and loses everything else
when it ends. So each turn rederives what the previous one settled: the same defect is found twice,
a rule written as a `RULE:` line lives in a message nobody re-reads, and a decision the person made
survives only as long as somebody keeps it in mind.

The channel is the trace of the work, and it stays that way. It is not memory: reading forty
messages to recover one fact costs a model call and gains nothing a store cannot give.

The machine runs tower, a daemon that keeps a file index and a durable memory for one workspace.
Its memory API is exposed over MCP only (`tower_memory_remember`, `search`, `get`, `timeline`,
`update`, `forget`) and has no namespace: records are stored in one place and split by
`record_type`, `source_agent` and `tags`.

## Decision

A role reads tower before it judges and writes to it after, through three tools listed in
`allowed_tools` of `workflows/team-turn.yaml` and allowed in `permissions` of
`agent/agents/dots-worker.md`.

One store, two views. Facts about a member carry `provenance.source_agent` set to that role; facts
for the whole team carry the tag `team` plus the channel. Nothing enforces the separation: any role
can read or forget any record, and the filter is a convention a turn follows.

`record_type` reuses the four kinds the team already speaks in: `review_rule` for a rule,
`decision` for a choice, `bugfix` for a defect proved and closed, `observation` otherwise.

The store belongs to the checkout: `systemd/dots-awf.service` and `systemd/dots-opencode.service`
pin `TOWER_WORKSPACE` to it, and `.env` sets `DOTS_OPENCODE_STANDALONE=1` so each run starts the
process that spawns the memory server. The shared opencode server keeps the workspace of the shell
it started from, usually `$HOME`, where tower fails to prepare and the memory tools stay dormant.

`rules.md` keeps its meaning: a rule a person ratified with `bin/team remember`. Memory holds what
no file says.

## Consequences

A turn can recall a rule, a defect or a decision it never read in its channel, which is the gap that
made the team repeat itself.

The memory is invisible to the person: the Team page reads the channel, and tower has no CLI, so
only an agent or an MCP client can read a record. A fact nobody wrote into a message leaves no
trace a human can see.

The separation between a member's facts and the team's is a convention. A role that searches
without a filter sees everything, and one that calls `tower_memory_forget` can delete another's
record. Tower's delete is logical: backups may keep the bytes.

Memory is per workspace. A checkout moved to another path starts with an empty store unless
`TOWER_WORKSPACE` follows it.

## Alternatives

Keep everything in `rules.md` and extend it. Rejected: it is a ratified list, not a scratchpad, and
a rule the team is still testing would look like a rule a person agreed to.

One tower workspace per role. Rejected: it isolates, but each daemon indexes its own folder, the
team shares nothing, and it needs an absolute path in a tracked file.

A pack member for a sixth seat that owns memory. Rejected: no workflow reaches prompts from a pack
yet, and the memory tools need no seat of their own.
