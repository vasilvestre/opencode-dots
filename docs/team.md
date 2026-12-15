# The team

A dot runs workflows one at a time, started by an event or by you. A team adds roles that decide among
themselves what to run next, and a channel where you read what they said. The engine does not change: a turn
is a workflow, and the shell steps keep every side effect behind the publish gate. See
[ADR 0068](../ADR/0068-a-dot-has-a-team-of-roles-that-talk-in-one-channel.md).

## What a turn is

1. `bin/tick` runs the task line `team 15m 120 bin/team tick`.
2. `bin/team agenda` ranks the open work from facts: a red check, a review that asked for changes, a green
   pull request nobody reviewed, an open issue. The shell does this, with no model involved.
3. `bin/team tick` checks the roster, the channels and the cadence, then starts
   the pack's `workflows/team-turn.yaml` on the top item, for the role whose `areas` cover the files that item touches.
   Both team workflows (`team-turn`, `research-turn`) and their prompts ship in the private pack, not in this repository.
   The turn reads and writes the channel of that item, never a shared log.
4. The role reads the last forty messages, the open pull requests, and its item with the reason it ranks
   first. It writes `say.md` and `act.json`. A shell step posts the message, records the action, and starts
   at most one workflow the roster allows.
5. `bin/team verify` reconciles each recorded action with the facts, and posts a `verdict` from the shell. It
   runs no agent, so it costs nothing.
6. You read the result on the Team page, and answer as the PO when a message asks you a question.

The agent of a turn never commits, pushes or comments. The workflow it starts does that, with its own gate.

## The roster

Copy the example once, then edit it. The roster is local and gitignored; put it in the frame
(next section), so a turn cannot reach it and a change has a history.

```bash
cp team.example.yaml ~/.config/dots/frame/team.yaml
```

```yaml
version: 1
team: core
channel: core
cadence: 45m       # shortest time between two turns
hours: "8-19"      # local hours when a turn may start, empty for always
turn_cap: 20       # messages per day, the cost leash
acted_window: 6h   # a subject the team acted on stays quiet this long
act: [review-pr, reply-pr, fix-issue, fix-ci]   # what any role may start
members:
  - role: lead
    duties: [challenge, triage, dispatch]
    areas: []
  - role: back
    repos: [acme/webapp]
    duties: [php, database, tests]
    areas: ["src/**", "tests/**"]
  - role: front
    repos: [acme/webapp]
    duties: [dashboard, templates]
    areas: ["templates/**", "assets/**"]
  - role: po
    human: true
```

- `role`: a lowercase word. It is the name on every message.
- `duties`: what the role is for. The prompt reads it, nothing enforces it.
- `areas`: the code the role takes, as globs against the paths of a pull request, or against the labels of an
  issue. The most specific match wins, so `cmd/dashboard/**` beats `cmd/**`. An item no area claims falls to
  the next role in speaking order.
- `repos`: the repositories the role reads. `bin/team agenda` scans every repository any member names.
- `act`: the workflows any role may start, one per turn. A role that needs a shorter list gives its own
  `may_act`, and that list wins.
- `human: true`: no agent speaks as this role. You write as the PO from the dashboard.

The roster order is the fallback order, not the routing rule: which dev takes a problem depends on the
problem, and `areas` decides that.

## A local frame

The roster and a role's prompt can live outside the checkout, in a frame:

```
~/.config/dots/frame/
  team.yaml             # the roster in force on this machine
  prompts/team-turn.md  # optional: replaces prompts/team-turn.md for every turn
```

`DOTS_FRAME` names another directory. When `team.yaml` exists there, `bin/team`, the turn and the
Team page read it instead of the checkout's, and `bin/team roster-path` prints the file in force.
The prompt works the same way: `collect` copies `prompts/team-turn.md` from the frame into the
turn directory as `frame.md`, and the pack's own prompt hands over to it.

Make the frame a git repository of its own:

```bash
mkdir -p ~/.config/dots/frame && cd ~/.config/dots/frame
git init && cp ~/projects/perso/opencode-dots/team.example.yaml team.yaml
```

A change to the team then has a diff and a history without touching the code. A turn never writes
there: `record` refuses a run whose checkout changed, and the frame is not in the checkout at all.

Why not a pack: a pack run survives the API since awf `v0.13.1` (ADR 0074), so a team can ship its
workflows and prompts as a private pack. The frame stays a plain home folder because a pack carries
`workflows/`, `prompts/` and a `manifest.yaml`, and this one carries a roster; the team's workflows
are in this repository, so a pack would hold nothing the checkout does not already have. Turn the
frame into a pack the day the roster and the tuned workflows have to reach another machine.

## What the team works on

The shell ranks the work, so a model that rarely delegates still speaks on the right item.

```bash
bin/team agenda                 # rank, item, reason, title
bin/team agenda --all           # including what the team already handled
bin/team done owner/repo#123    # close a subject for good
bin/team remember "a rule"      # a rule every turn reads
bin/team agenda --json --limit 5
```

The ranking is fixed and readable:

| Fact | Rank |
| --- | --- |
| red CI | 60 |
| the review asked for changes | 55 |
| green, no review yet | 50 |
| open issue with a `bug` label | 45 |
| open issue, any label | 25 |
| each day since the item moved | +1, capped at 10 |
| the item is the channel topic | +40 |

A draft is not work yet, and an item with nothing to do is not listed. The role of the turn is the one whose
`areas` match the files the item touches, so a dashboard pull request goes to `front` and a query change
goes to `back`, whatever the order of the roster.

### One channel per subject

A channel holds one conversation, and a conversation with a subject gets its own channel named after it:
`vasilvestre/opencode-dots#114` lives in `w-vasilvestre-opencode-dots-114`. Everything without a subject
lands in `core`. A turn reads its channel, writes its channel, and sees nothing of the others, so a
discussion about one work item cannot be buried under another.

```bash
bin/team channel vasilvestre/opencode-dots#114   # the channel that subject uses
bin/team channels                                # the channels with a message
```

The Team page shows a channel selector, "all channels" being the whole day.

### Who answers whom

Every message carries an `id`, and the two fields that say where it points: `to`, the member it is
aimed at, and `reply_to`, the id of the message it answers. The shell writes them, never guesses them.

```bash
bin/team say --role back --to front --reply-to 2026-12-09T14:18:25.713Z-6a31 --body "…"
bin/team tail --json | jq -r '.[] | "\(.at) \(.role) -> \(.to) on \(.reply_to)"'
```

A turn gets its parent for free: `collect` writes the id of the open question in the channel to
`parent`, and `record` passes it. A role that answers a different message names it with `RE: <id>` and
its addressee with `TO: role`, both read from `history.jsonl` headers. A scheduled turn answers
nobody, so it leaves both empty.

The Team page renders `→ role` in the header, links `↳ role` back to the parent message when its id is
in the window, and its reply button fills `to` and `reply_to` for you.

Both writers, `bin/team` and the page, write the same shape and lock the same file: `at` in
milliseconds, then `id`, `channel`, `role`, `kind`, `subject`, `ref`, `to`, `reply_to`, `body`.

### A question stays open until a verdict answers it

An `ask` with no `verdict` replying to it is a decision nobody closed. `bin/team pending` lists them,
one per line: time, channel, role, message id, first line. The Team page shows the same list above the
feed as "En attente de toi", with a Valider and a Refuser button that post a verdict replying to the
question.

```bash
bin/team pending --channel design-core
bin/team say --role po --kind verdict --reply-to <id> --body "A, and keep the selector"
```

A channel that asks and never concludes keeps producing work and settles nothing. So a role reads the
open list before starting: when its own question has no verdict, the turn restates the decision it
blocks instead of opening a new one.

### What a turn reads

Besides its channel, a turn reads the roster, and, when the item is a pull request, its diff
(`gh pr diff`) and the list of files it touches. It reads `state/team/rules.md` when that file exists:
the rules the team decided to keep, written by `bin/team remember "a rule"`. A turn cannot change the
roster: `collect` hashes `team.yaml` and `record` refuses a message when the hash moved, because the
file is gitignored and the tree check cannot see it.

Each role can run a different model: `bin/model team-turn/<role>` wins over `team-turn/model`, so
`model-presets.yaml` can say the lead reasons and the back reads code. Each role can read a different
prompt too: `prompts/team-turn.<role>.md` in the frame wins over the frame's `prompts/team-turn.md`, so
the roles differ in what they are told, not only in their label.

### A subject has one owner

The first role a turn starts on a subject owns it (`state/team/owners.tsv`), and `tick` gives every
later turn on that subject to the owner, whatever the areas say. The owner ends it in its message:
`DONE:` on its own line closes the item (`bin/team done --role ROLE`, refused for a role that does not
own it), and `HANDBACK:` lets it go, so the next turn routes by areas again. Both act on the turn's
item only, never on a subject named in the text.

```bash
bin/team owner owner/repo#123          # who owns it
bin/team own owner/repo#123 back       # give it to a role by hand; no role hands it back
```

Two turns of one role share one directory, so `collect` takes a lease in `state/team/.run/` before it
wipes it. A run that finds a live lease stops; a crash leaves one that expires after thirty minutes,
longer than any agent step.

### The team can propose

A role that sees a track worth taking writes it under `PROPOSE:` in its message. `record` files each
line with `bin/team propose`, and the agenda ranks it like any item, with the synthetic subject
`proposal/<channel>#<n>` and rank 35. A proposal therefore has a subject every team command accepts:
`bin/team done proposal/core#2` closes one, and a turn on it spends the roster normally.

```bash
bin/team proposals              # every proposal, newest last
bin/team promote proposal/core#2 acme/webapp   # file it as an issue, then close it
```

A role never files the issue itself: `promote` is a person's command, and it runs `gh issue create`
with the proposal's text and the role that wrote it.

### Does the team pull its weight

`bin/team ledger` counts what each role produced, and lists every action with the verdict it earned:

```
USEFUL  3     2 merged, 1 closed

ROLE    SAYS  ASKS  ACTIONS
back    4     0     1
checks  0     0     0
```

The first line is the one number: the pull requests a verdict saw merged, plus the subjects closed with
`done`, in the period. It counts what the team finished with, not what it caused: a person's merge
after a team review counts.

An action with no verdict, or the same verdict twice, is the loop failing to close. `--since` limits
it to a date.

### The same gate for every way in

`bin/team due [CHANNEL]` holds pause, hours and the day cap, and refuses a turn with the reason on
stdout. `bin/team tick` calls it, and `workflows/team-turn.yaml` runs it as its first step, so a run
started by hand or by a script meets the same roster. Without that, the roster was advice: turns
started with `bin/run` ran outside hours and above the cap.

### The queue drains

Only a dispatched action takes a subject out of the agenda. Talk does not: a role that writes about a
pull request leaves it on the list, so nothing is lost because somebody mentioned it.

An acted subject stays out until one of three things happens: the verdict the agenda gave it changes
(CI turns red, a review decision arrives, a label moves), the window `acted_window` expires (six hours
by default), or you pin the subject. `bin/team act` records that verdict when it starts the action, so
the comparison reads a fact the team cannot write. `updatedAt` is not such a fact: the comment
`review-pr` publishes moves it, and a drain rule built on it re-arms the item it just handled.

A subject you closed stays out for good: `bin/team done owner/repo#123`.

The topic is what the channel is about now: the subject of the last message that says something, or the
subject you pin. An action or a verdict carries a subject too, and neither sets the topic.

```bash
bin/team topic                            # what the channel is about
bin/team topic acme/webapp#7              # pin it: that item ranks first
bin/team topic clear                      # follow the channel again
```

After a turn that starts a workflow, `bin/team verify` reads the run state and the pull request, then posts a
`verdict` from the role `checks`. It records what really happened, with no agent and no cost.

```bash
bin/team verify --dry-run
```

## What a turn remembers

The channel is the trace, not the memory. A role that needs a fact from three turns ago searches
tower, a memory the daemon keeps for one workspace. Facts share one store and split on two fields:
`provenance.source_agent` names the member who kept it, the tag `team` marks what the whole team
should know. A role reads both before it judges, and writes what a later turn cannot rederive from
the checkout: a rule, a defect proved and closed, a decision you made.

```bash
tower status    # the daemon, its workspace, how many files it indexed
```

Four settings make it work:

- `workflows/team-turn.yaml` lists the memory tools in `allowed_tools`, or the turn never receives
  them, and lists `mcp_enable` too, because the client defers every MCP server at startup.
- `agent/agents/dots-worker.md` names them in `permissions`. The base policy already allows them, so
  the block is intent rather than rescue, but it is where a reader looks first.
- `systemd/dots-awf.service` creates `.tower/config.toml` in the checkout before the daemon starts.
  Tower 0.1.8 serves its 14 base tools alone when that file is absent, which looks exactly like a
  memory with nothing in it. The file is runtime state, so never commit it. `.tower/` is ignored in
  this repository, and it must be ignored in every checkout a turn works in, or a turn leaves an
  untracked folder in someone else's project.
- Tower finds its workspace by walking up from the working directory, not from `TOWER_WORKSPACE`.
  Measured: with the variable pointed at `state/` and no file in the checkout, a probe launched from
  the checkout still answers the 14 base tools. A turn runs in the dot's checkout, so the memory it
  reads is the dot's, whatever repositories it is thinking about.
- `.env` holds `DOTS_OPENCODE_STANDALONE=1`. Without it the run borrows the shared opencode server,
  which keeps the workspace of the shell it started from, usually `$HOME`, and tower refuses to
  prepare there: the memory tools never reach the role.

To check it by hand, without spending a turn:

```bash
printf '[extensions]\ndisabled = []\n' > .tower/config.toml
tower mcp   # then tools/list: 28 tools, seven of them tower_memory_*
```

`awf-project/tower#150` reads a user file first, `~/.config/tower/config.toml`, and merges the
workspace file over it. When it ships, the section is written once per machine and the unit's
`ExecStartPre` line goes away.

`rules.md` stays what it was: the rules you ratified with `bin/team remember`. Memory holds what no
file says. The Team page shows the channel, not the memory.

## The prompt a role would rewrite

A turn runs under `prompts/team-turn.md`, and that file decides what every role does. A role that
finds the wording wrong writes the whole replacement to its turn directory and says why in one
line:

```
PROMPT: the rule on the diff made me read a file I do not have
```

`record` files it. The Team page then shows a card with the diff against the prompt in force, and
a button. Applying the draft writes it to `<frame>/prompts/team-turn.md` and keeps the previous
text beside it as `team-turn.md.bak-<timestamp>`. The frame wins over the checkout, so an accepted
draft is in effect at the next turn, with no merge.

The diff compares against the prompt in force: the frame copy when there is one, else the
checkout's. Reading `docs/team.md` shows what the role was told; the card shows what it wants
said instead.

A role can propose and cannot install. That is deliberate: the prompt is what keeps a role inside
its roster, and a prompt a role can rewrite is a guard that answers to its subject (ADR 0073).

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

The team is off until you turn it on. Enable it on a machine with one file:

```bash
mkdir -p ~/.config/dots
printf 'DOTS_ENABLE_TEAM=1\n' > ~/.config/dots/team.env
```

`bin/team`, `bin/research` and the dashboard read `~/.config/dots/team.env`. The environment variable
`DOTS_ENABLE_TEAM` wins over the file. When the flag is off, the tick task lines still exit 0 and
start no turn, and other `bin/team` and `bin/research` commands refuse. The Team page is hidden and
`/api/team*` answers 404.

With the flag on and the roster in place, the tick timer starts one turn (`bin/dots-units status`):

```bash
bin/team tick            # what the tick line runs; starts one turn when one is due
TEAM_DRY_RUN=1 bin/team tick   # prints what it would start
```

Stop it with `bin/pause all`, which the team checks before every turn. Remove the `team` line from
`deploy/tick/<role>.tasks` to stop it for one machine only.

A turn costs one agent pass. The `turn_cap` and the `cadence` bound that, and a turn with nothing to do
exits before any agent runs: no item on the agenda, no message due, an unanswered `ask`, outside `hours`,
or the daily cap reached. A `bin/team verify` costs nothing at all, since it runs no agent.

When you write in the channel, the next turn answers you instead of taking the agenda.

## Refusals you will see

- `team act: back may not start review-pr` when `act.json` names a workflow outside what the roster allows:
  the role's `may_act` when it has one, else the team-level `act` list.
- `team act: one action per turn` when the agent tries two.
- `team say: empty message` when `say.md` has no body, which fails the run.
- `team: waiting for the PO` in the tick log while an `ask` from a role is unanswered.
- `team: nothing on the agenda` when no open item needs a person: the turn costs nothing.
- `team topic: expected OWNER/REPO#N` when a pinned topic is not a pull request or an issue.

## A guild of its own

A guild is a team with its own roster and its own prompt, kept in its own frame directory. A turn
runs in a guild by naming that frame:

```bash
bin/run team-turn frame=1arrt channel=design-core role=ui repo=vasilvestre/1arrt why="the PO asks" --follow
```

The frame sits in `~/.config/dots/frames/<name>/` and holds `team.yaml` and
`prompts/team-turn.md`, the same two files as the default frame. Entering the name exports
`DOTS_FRAME` for every `bin/team` call of the turn, so the gate, the roster hash and the message
all use the same policy.

A guild owns a channel prefix: `design-` for the design guild, `research` and `theory-` for the
research team. `bin/team tick` never lets another guild's channel set the pace of the dev team,
and `bin/team due` does not count those channels against the day cap.

Nothing else changes: one store, one dashboard, one queue. A guild is a policy, not a process.

## A design turn draws its screen

A role can draw a mockup instead of describing one. It writes `mock/<screen>.html` in its own
turn directory, self-contained, and the HTML step `render` photographs each file with Chrome
headless at 1440x900. The PNGs land in `state/team/artifacts/<channel>/<role>/`, and the posted
message carries them:

```markdown
![library-empty](/team/artifacts/design-core/ui/library-empty.png)
```

The dashboard serves that folder to the owner alone. The markdown reader accepts an image only
from `/team/artifacts/`: a remote image in a message would tell its author when you read it. With
no browser on the machine, no image is produced and the message says so instead of showing
nothing.

A mockup answers three questions, and the seat that draws it answers them in the body: what the
eye reads first, which device it targets, and what the empty, loading and failing states look
like. A screen that exists only in its happy state is not a screen.

## The research team

A second roster watches the first and tries to break the explanations it gives for its own
behaviour (ADR 0069). It reads the first team's log, writes a theory, and tests it.

```bash
cp research.example.yaml research.yaml   # once
bin/research theories                    # id, status, text
bin/research tick                        # what the scheduler runs: one turn, if due
```

Three roles take turns. `observer` files a theory: a claim plus the check that would prove it
false. `tester` tries to falsify it with the observation bundle. `judge` rules `validated`,
`invalidated` or `untested`. `bin/research tick` picks the role from the state of the theory,
so no model decides who speaks next.

The research team reads the same tower memory and writes to it (ADR 0072), because its cost is
rechecking a theory it already settled. A settled theory becomes a `decision` record with the line
that decided it, an `observation` holds a durable fact about the first team, and the theory text
stays in `theories.tsv` alone.

The observation is files, never a command: `bin/research bundle DIR` writes `team.tsv` (one
line per message of the first team), `ledger.txt`, `rules.md`, `proposals.jsonl`,
`theories.tsv` and `git.txt`. A research turn runs nothing else, edits nothing and starts no
workflow: the roster has no `act:` list on purpose, so the team cannot change what it studies.

One channel per theory, `theory-<id>`, and the general one, `research`. The Team tab lists
them with no other change. A verdict is a new line in `state/research/theories.jsonl` for the
same id, with the evidence that decides; the latest line wins and the text stays.

`bin/model` can give the judge a model the tester does not run. `research-turn/judge` in
`model-presets.yaml` names another family, `claude-agent/sonnet`, so a habit of the model that
gathered the evidence is not read as a proof. The first nineteen theories were judged by the
tester's own model, and it validated fifteen of them, a rate both models reach when they agree.

Each theory line carries the commit it was filed on, and each verdict the commit it was ruled on.
`bin/research theories` appends a fourth column, 1 when a validated theory was ruled on a commit
that is no longer HEAD. `bin/research tick` then re-tests the oldest stale theory before filing
another observation, and the theory stops being stale once a verdict lands on the current commit.
A fix that landed makes its theory stale, never true: `validated` means the claim held on the
commit named in the line, and a reader checks that before acting on it.

`bin/research alert` is how you hear about it without watching the page. It sends one desktop
notification, on the `dots` app, naming the theories filed and the verdicts ruled since the
previous note, and nothing when the store has not moved. The marker is a line count, not a
timestamp, so a verdict written in the same millisecond as the theory it judges is still
reported. `deploy/tick/workstation.tasks` runs it every five minutes:

```bash
bin/research alert        # nothing when the store has not moved since the last note
bin/research theories     # the full list, when you want to read the claims
```

Set `RESEARCH_NOTIFY_CMD` to send the note somewhere else; it receives `-a dots -u normal
"Recherche" "<summary>"`.

A theory is a claim, not a change. Turning a `validated` one into an issue or a commit stays
with a person or a first-team role.

## Next

```bash
cp team.example.yaml ~/.config/dots/frame/team.yaml   # once
bin/test-team                         # the offline checks of the channel
bin/team agenda                       # what the team would pick up next
bin/team tail --last 5                # what the roles said
bin/research theories                 # what the research team thinks, and on what
bin/research tick                     # one research turn, if the roster allows it
make dashboard                        # the Team tab
```
