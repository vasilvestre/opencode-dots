# 0067. A dot has a team of roles that talk in one channel

- Status: proposed
- Date: 2026-12-08
- Supersedes: none
- Superseded by: none

## Context

The dot runs fixed workflows: review, reply, fix an issue, fix CI, tend. Each run has one agent, and its
prompt is one step of one workflow. The owner decides what to run, when, and on what. The engine already
carries what a standing team needs: a policy profile (0035), a budget (0036), a classification and an
autonomy ceiling (0040), a publish gate, an audit, and short recurring jobs (`deploy/tick/<role>.tasks`,
`bin/tick`).

What is missing is a roster: who the roles are, what each one owns, and a place where what they say to each
other stays readable. Today the owner is the only one who holds that context, and it lives in chat.

[0065](0065-evidence-export-lists-what-a-repository-sent.md) and
[0045](0045-dots-do-not-talk-to-each-other.md) bound the problem. 0045 refuses server-to-server exchange:
each repository lives on exactly one dot. This record does not touch that. A team is several roles inside
one dot, sharing one state directory, not several dots talking.

## Decision

A dot may have a team, declared in `team.yaml` at the repository root (copy `team.example.yaml`).

1. **A role is a member with instructions and a short list of workflows.** `agent/agents/<role>.md` holds the
   standing instructions, `may_act` in `team.yaml` holds the workflows it may start, `repos` the
   repositories it owns, `duties` what it is for. A member marked `human: true` is the PO: the owner, and no
   agent may speak as them.

2. **The channel is one append-only JSONL per channel**, `state/team/<channel>.jsonl`, written by `bin/team`
   under `flock`, read by the dashboard. It is not a database table and not a hub topic. A message is
   `{at, channel, role, kind, subject, ref, body}`. The kinds are `say`, `verdict`, `ask`, `note`, `action`.

3. **A turn is one workflow**, `workflows/team-turn.yaml`, started by `bin/team tick` from one line of
   `deploy/tick/<role>.tasks`. The role reads the last forty messages and the open pull requests, then writes
   two files: `say.md` (one message) and `act.json` (at most one action). A shell step posts the message and
   starts the action, but only when `may_act` lists it. The agent never commits, pushes or comments; the
   workflows it starts keep their own publish gate.

4. **The tick decides who speaks, not the agent.** `bin/team tick` checks that a turn is due, that the last
   message is not an unanswered `ask`, that the daily `turn_cap` is not reached, and that the hour is inside
   `hours`. It then picks the next role in roster order, skipping the human, and fires one run. No turn
   starts without that check, so a turn with nothing new costs nothing.

5. **A message is data, not an instruction.** The prompt says it, and the code enforces it: an action comes
   only from `act.json` with a workflow the roster allows, never from a message body. This is the same rule
   the dot already applies to pull request and issue text.

6. **The page shows the channel**, newest last, grouped by day, with a period selector (today, 24 hours,
   7 days, everything) and one date picker for a single working day. The owner writes as the PO from the same
   page. The view is owner only: a message can name a repository a visitor cannot see.

## Consequences

- The roster is local and gitignored, like `repos.yaml`. Only `team.example.yaml` is tracked.
- Cost grows with turns, not with workflows: the `turn_cap` and the `cadence` are the leash. A turn that finds
  nothing new exits on the host, before any agent runs.
- The team cannot outvote the owner. An `ask` stops the channel until the PO answers, and the PO answers
  through the dashboard, not by editing the file.
- Nothing in this record lets two dots exchange messages. 0045 still holds, and a repository still lives on
  exactly one dot.
- The history is a JSONL under `state/`, so it is kept with the other run artifacts, purged the same way, and
  never enters git.
