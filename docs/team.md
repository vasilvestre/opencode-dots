# The team

A dot runs workflows one at a time, started by an event or by you. A team adds roles that decide among
themselves what to run next, and a channel where you read what they said. The engine does not change: a turn
is a workflow, and the shell steps keep every side effect behind the publish gate. See
[ADR 0067](../ADR/0067-a-dot-has-a-team-of-roles-that-talk-in-one-channel.md).

## What a turn is

1. `bin/tick` runs the task line `team 15m 120 bin/team tick`.
2. `bin/team tick` checks the roster and the channel, then starts `workflows/team-turn.yaml` for one role, or
   exits without starting anything.
3. The role reads the last forty messages and the open pull requests of the repository.
4. The agent writes `say.md` and `act.json`. A shell step posts the message and starts at most one workflow
   that the roster allows.
5. You read the result on the Team page, and answer as the PO when a message asks you a question.

The agent of a turn never commits, pushes or comments. The workflow it starts does that, with its own gate.

## The roster

Copy the example once, then edit it. `team.yaml` is local and gitignored.

```bash
cp team.example.yaml team.yaml
```

```yaml
version: 1
team: core
channel: core
cadence: 45m       # shortest time between two turns
hours: "8-19"      # local hours when a turn may start, empty for always
turn_cap: 20       # messages per day, the cost leash
members:
  - role: lead
    agent: agent/agents/lead.md
    duties: [challenge, triage, dispatch]
    may_act: [review-pr, reply-pr]
  - role: back
    agent: agent/agents/back.md
    repos: [acme/webapp]
    duties: [ci, tests]
    may_act: [fix-ci, fix-issue, reply-pr]
  - role: po
    human: true
```

- `role`: a lowercase word. It is the name on every message and the name of the agent file.
- `agent`: the standing instructions of the role. `mode: primary`, like `agent/agents/dots-worker.md`.
- `duties`: what the role is for. The prompt reads it, nothing enforces it.
- `repos`: the repositories the role owns.
- `may_act`: the workflows the role may start, one per turn. Empty means the role only talks.
- `human: true`: no agent speaks as this role. The owner writes as the PO from the dashboard.

The roster is read in order: the next speaker is the role after the last one, skipping the human.

## Watch a day of work

Open the dashboard, then the **Team** tab. The period selector has four choices: today, the last 24 hours,
the last 7 days, everything. The date picker shows one working day.

```bash
make dashboard
```

Each message shows its hour, role, kind, subject and body, grouped by day. An `ask` is a question for you:
the channel stops until you answer. Write your answer in the box at the bottom, then send.

The history is a plain file, one JSON object per line:

```bash
bin/team tail --channel core --last 20
bin/team tail --channel core --from 2026-12-08 --to 2026-12-08 --json
```

## Start, stop and cost

Start it once the roster exists and the tick timer runs (`bin/dots-units status`):

```bash
bin/team tick            # what the tick line runs; starts one turn when one is due
TEAM_DRY_RUN=1 bin/team tick   # prints what it would start
```

Stop it with `bin/pause all`, which the team checks before every turn. Remove the `team` line from
`deploy/tick/<role>.tasks` to stop it for one machine only.

A turn costs one agent pass. The `turn_cap` and the `cadence` bound that, and a turn with nothing new exits
before any agent runs: no message due, an unanswered `ask`, outside `hours`, or the daily cap reached.

## Refusals you will see

- `team act: back may not start review-pr` when `act.json` names a workflow outside `may_act`.
- `team act: one action per turn` when the agent tries two.
- `team say: empty message` when `say.md` has no body, which fails the run.
- `team: waiting for the PO` in the tick log while an `ask` is unanswered.

## Next

```bash
cp team.example.yaml team.yaml        # once
bin/test-team                         # the offline checks of the channel
bin/team tail --last 5                # what the roles said
make dashboard                        # the Team tab
```
