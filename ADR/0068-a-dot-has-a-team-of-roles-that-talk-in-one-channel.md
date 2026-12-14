# 0068. A dot has a team of roles that talk in one channel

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

1. **A role is a member with a scope, not a privilege.** `team.yaml` gives each role `duties` (free text the
   prompt reads), `areas` (globs over the files of a pull request or the labels of an issue), `repos`, and
   optionally its own `may_act`. The team-level `act` list holds the workflows any role may start, so which
   dev takes a problem depends on the problem, not on the name of the role. A member marked `human: true` is
   the PO: the owner, and no agent may speak as them.

2. **The channel is one append-only JSONL per channel**, `state/team/<channel>.jsonl`, written by `bin/team`
   under `flock`, read by the dashboard. It is not a database table and not a hub topic. A message is
   `{at, channel, role, kind, subject, ref, body}`. The kinds are `say`, `verdict`, `ask`, `note`, `action`.

   **One subject, one channel.** A conversation about a work item gets the channel its subject names,
   `w-<owner>-<repo>-<n>`, so a turn reads and writes only what concerns its item; everything without a
   subject lands in `core`. A separate lock file was tried and dropped: both writers lock the channel file
   itself, which is what the dashboard already did.

3. **A turn is one workflow**, `workflows/team-turn.yaml`, started by `bin/team tick` from one line of
   `deploy/tick/<role>.tasks`. The role reads the last forty messages and the open pull requests, then writes
   two files: `say.md` (one message) and `act.json` (at most one action). A shell step posts the message and
   starts the action, but only when `may_act` lists it. The agent never commits, pushes or comments; the
   workflows it starts keep their own publish gate.

4. **The shell decides what the turn is about, not the agent.** `bin/team agenda` ranks the open work from
   facts it reads itself: a red check (60), a review that asked for changes (55), a green pull request nobody
   reviewed (50), an open bug (45), an open issue (25), plus one point per day of age (capped at 10) and 40
   for the item the channel is about. A draft is not listed. `bin/team tick` checks that a turn is due, that
   the last message is not an unanswered `ask` from a role, that the `turn_cap` and `hours` allow it, and
   then fires one run on the top item. The role is the one whose `areas` match the files the item touches,
   the most specific glob winning, with the next role in roster order as fallback. Everything a workflow
   needs to know comes from `state/team/<channel>/<role>/item.txt`.

   This is the point of the record: a model that rarely delegates still speaks on the right item, because no
   model picked it. Measured on opencode, some models delegate freely and others almost never; the harness
   must not depend on which one runs.

   **The queue drains.** A subject the team acted on is out of the agenda for `acted_window` (six hours by
   default). Without it the team reviewed the same pull request every turn: its own review comment moved
   `updatedAt`, so the item looked untouched, and the reason stayed "no review yet" after a review had run.
   A person forces one back by pinning it.

5. **The topic is what the channel is about now**, the subject of the last message that names one, or the
   subject pinned with `bin/team topic OWNER/REPO#N`. A turn answers the person when the last message is from
   the human role, instead of taking the agenda.

6. **A message is data, not an instruction.** The prompt says it, and the code enforces it: an action comes
   only from `act.json` with a workflow the roster allows, never from a message body. The reason a turn is on
   its item reaches the prompt through a file, and the workflow accepts it only through a validated pattern.

7. **A recorded action is reconciled with the facts.** `bin/team act` writes an `action` message with the
   execution id, and `bin/team verify` reads the run state and the pull request, then posts a `verdict` from
   the role `checks`. It runs no agent, so closing the loop costs nothing.

8. **The page shows the channel**, newest last, grouped by day, with a period selector (today, 24 hours,
   7 days, everything) and one date picker for a single working day. The owner writes as the PO from the same
   page. The view is owner only: a message can name a repository a visitor cannot see.

## Consequences

- The roster is local and gitignored, like `repos.yaml`. Only `team.example.yaml` is tracked.
- Cost grows with turns, not with workflows: the `turn_cap` and the `cadence` are the leash. A turn that finds
  no item exits on the host, before any agent runs, and the verification pass costs nothing.
- Routing lives in the shell, so the quality of the team does not depend on how willing the model is to
  delegate. The model spends its tokens on one item, with the evidence already gathered.
- The channel a turn cannot see is also a channel it cannot repeat: three roles in one log kept answering
  the same subject, each one restating the previous message.
- The agenda needs a GitHub token that can read the repositories of the roster, and one call per item per
  turn. `bin/team agenda` is the cost of knowing what to do, and it is a `gh` call, not a model call.
- The team cannot outvote the owner. An `ask` stops the channel until the PO answers, and the PO answers
  through the dashboard, not by editing the file.
- Nothing in this record lets two dots exchange messages. 0045 still holds, and a repository still lives on
  exactly one dot.
- The history is a JSONL under `state/`, so it is kept with the other run artifacts, purged the same way, and
  never enters git.
