# Workflows

The engine runs workflows; it ships only two of them, as examples. Each one is a small state machine that `awf`
runs to completion. You can run any of them by hand; `awf-gh`, `bin/tend` and the dashboard decide when. On a
team's server they reach a worker through the job queue ([remote.md](remote.md)) instead of running where they are
triggered.

Long agent prompts live in `prompts/`; a step loads one with `prompt_file: "{{.awf.prompts_dir}}/NAME.md"`. awf looks in `.awf/prompts/` and `~/.config/awf/prompts/`, so the folder is mounted or linked next to `workflows/`.

| Workflow | Trigger | Spends an agent pass | Can push code |
| --- | --- | --- | --- |
| `ask-pr` | the Ask button on a pull request card | yes, one per message | no |
| `squash-pr` | by hand, `bin/run squash-pr repo=owner/repo pr=123` | no | yes, force-with-lease on your own pull request branch |

`ask-pr` shows an agent step behind a shell step that owns the side effect. `squash-pr` shows a workflow with no
agent at all. Copy one to start your own.

## The real workflows live in a pack

The workflows that do the work (review a pull request, answer a review, fix an issue or a red check, tend a
repository, release a held change, rebase, the team turns) live in private packs ([pack.md](pack.md)). A pack
is a folder with `workflows/`, `prompts/`, `data/` and `extensions/`, released from its own repository and
installed with `bin/pack install`. The engine keeps the names the watcher, the dashboard and the timers start
(`review-pr`, `reply-pr`, `fix-issue`, `fix-ci`, `tend-repo`, `publish-held`, `file-upstream`, `rebase-pr`);
`bin/pack path` sends each start to the installed pack. Keeping them private is the point: each team tunes its
own copy, its prompts and its integrations, and updates the engine without a merge.

A pack's own `docs/` describes its workflows. Hidden helpers (a name starting with `_` in the engine, without it
in a pack) are called only by another workflow.

Every workflow reads `STATE_DIR` from the environment. With `opencode=local`
that is an absolute host path, because the local opencode server resolves paths
on the host.

Every workflow that writes asks `bin/held REPO BRANCH` before it commits or
pushes. Exit 3 means a human holds a claim on that branch, so the run writes
`stuck.md` (or `held.md`) and pushes nothing. Exit 1 means the check could not
run, which logs a line and does not block. See `docs/claims.md`.

## Autonomy input

`review-pr`, `reply-pr`, `fix-ci`, `fix-issue` and `tend-repo` declare an
optional `autonomy` input: `observe`, `propose`, `act` or `auto`, default empty
(ADR 0040). Before each publication (comment, push, pull request, merge) a shell
step runs `bin/publish-gate` when the input is set, and a declined action exits
0 without publishing. An empty input never calls the script, so the workflow
behaves as it did before the gate. `tend-repo` passes its value to the nested
`review-pr` run. Details and exit codes: `docs/autonomy.md`.

## Inputs the generator fills

`bin/repos generate` hands each rule the inputs of the features a repository turned on in `repos.yaml`
([repos.md](repos.md)); a workflow that does not declare an input ignores it. The ones that guard a publication:

| Input | Feature | What it does |
| --- | --- | --- |
| `autonomy` | `autonomy` | the ceiling: `observe`, `propose`, `act`, `auto` ([autonomy.md](autonomy.md)) |
| `budget` | `budget` | a daily USD cap on autonomous actions ([budget.md](budget.md)) |
| `identity` | `identity` | whether the dot marks what it writes ([identity.md](identity.md)) |
| `sandbox` | `sandbox` | base64 of the repository's `sandbox` block: before a push, the patch guard and an optional container test ([runner.md](runner.md)) |
| `upstream` | `upstream` | the repositories the dot may file issues on ([upstream.md](upstream.md)) |
| `provider` and the `*_model` inputs | `provider`, the presets | the agent CLI and the model of each agent step (below) |
| `delegates` | `settings` | the logins whose `/dots take` counts and whose branches the dot may push, when the token is a bot's ([repos.md](repos.md), ADR 0067) |

All of them go through `bin/publish-gate`, which also refuses everything while an emergency stop applies
([pause.md](pause.md)). `review-pr` also puts a `dots:working` label on the pull request while it runs and takes it off when it ends,
whichever way; `fix-issue` does the same on the issue it works on ([pickup.md](pickup.md)); the other workflows do
not yet. The gate's `sandbox` check covers all four
pushing workflows (`review-pr`, `reply-pr`, `fix-ci`, `fix-issue`).

## Model inputs and presets

Every agent step reads its model from a validated workflow input. A model
identifier is `provider/model`, with an optional `#variant`. The step's own
`provider:` field is a different thing: it selects the awf adapter (CLI) that
runs the step, not the model provider. `review-pr`'s agent steps read it from
a `provider` input, `opencode` by default, so an `awf-gh.yaml` repo entry can
route that one repository to Claude Code instead with `inputs: {provider:
claude}` (needs `DOT_CLAUDE` configured; see `bin/configure` and the root
`README.md`).

Single-agent workflows (`reply-pr`, `tend-repo`, `fix-issue`, `create-pr`, `fix-ci` and
`ask-pr`) use `model`. `review-pr` uses `review_model` for the reviewer and
`address_model` for the fixer. Their effective models must differ so the
reviewer does not approve its own work.

The Config view manages the tracked root `model-presets.yaml` (version 1)
through `GET /api/models` and `PUT /api/models`. Its role mapping is fixed:

| Preset | Roles |
| --- | --- |
| `light` | `ask-pr/model`, `fix-ci/model`, `rebase-pr/model`, `_classify-item/model`, `reply-pr/model`, `review-pr/address_model` |
| `default` | `_fix-issue-owned/model`, `_fix-issue-external/model`, `tend-repo/model`, `create-pr/model` |
| `heavy` | `review-pr/review_model`, `fix-issue/review_model`, `create-pr/review_model` |
| `claude_default` | `review-pr/claude_review_model` |
| `claude_light` | `review-pr/claude_address_model` |

All five presets are required. `heavy` is the reviewer preset: the stronger model the
review roles use. The claude pair uses claude names (`sonnet`,
`claude-sonnet-4-5`, `sonnet[1m]`), because awf passes the model to the `claude`
CLI unchanged. A role can set an optional custom override, which wins over its
assigned preset.

The model inputs default to empty, which means "the preset". Each workflow
starts with a `pick_model` shell step that prints the input when the run gave
one and otherwise `bin/model ROLE PRESET`, which reads `model-presets.yaml` when
the run starts; the agent step reads `{{.states.pick_model.Output}}`.
`review-pr` has two such steps, `pick_review_model` and `pick_address_model`,
that also choose the opencode or the claude role by `inputs.provider`. See
[ADR 0052](../ADR/0052-workflows-read-model-presets-at-run-time.md) and
[ADR 0081](../ADR/0081-a-heavy-model-preset.md).

Automatic runs from `awf-gh`, Ask and `bin/tend` omit model inputs and use the
saved presets. The Run dialog can override a model for one run.

A saved change applies to the next run without restarting awf or OpenCode. A
running request keeps the model it started with.

Only a dashboard-started run keeps its exact original inputs in browser
`localStorage`, including a model override. Replay uses that record when
available. An automatic run has no browser record, so replay may use the current
saved default instead of the historical model.

The form validates identifier syntax, not provider availability. An unavailable
model fails the next agent step. It refuses an update whose effective review and
address models are equal for a provider.

A `tend-repo` override changes only its own role. Its nested `review-pr` run uses
`review-pr`'s own resolved `review_model` and `address_model`.

### A prompt that names its session

A prompt whose last line is `<!-- dots:session ses_dotsXXXX -->` runs in that opencode session: `bin/shim/opencode` takes
the line off and adds `-s`. opencode creates the session the first time and continues it the next. `review-pr` uses it so
the second review of a run keeps what the first one read ([ADR 0082](../ADR/0082-a-second-review-resumes-the-first-ones-session.md)).

### When a model runs out of quota

A free or metered model can stop answering in the middle of the night: a rate limit, a spent
quota, an empty balance. `DOTS_MODEL_FALLBACKS` in `.env` lists the models to try next:

```
DOTS_MODEL_FALLBACKS=mistral/mistral-small-latest,opencode-go/<model>
```

The shim `bin/shim/opencode`, which awf already uses for every `opencode run`, also adds
`--archived` so a scripted turn stays out of the TUI and web session lists. It runs the same
task again on the next model when a run fails with a quota or rate-limit error. It retries only
a run that wrote nothing to stdout, so work that already started is never repeated, and it never
hides another kind of error (`Model unavailable`, a crash). Unset, nothing changes.

Limits: it covers the `opencode` provider, not `claude` (the Claude Code CLI), and it matches the
error text, which a provider can change. `test/shim.sh` runs it against a stub, in CI.

## ask-pr

Answers one written question about one pull request. The dashboard's Ask button
starts it; you do not run it by hand.

```bash
curl -X POST http://127.0.0.1:2511/api/workflows/global/ask-pr/run \
  -H 'Content-Type: application/json' \
  -d '{"inputs":{"repo":"owner/repo","pr":"42","question":"Do we merge after the checks?"}}'
```

Steps:

1. `fetch` writes `pr.json`, `diff.patch` and `pr.thread.json` (comments and
   reviews merged, oldest first) to
   `state/asks/<owner>/<repo>/pr<N>/`. It never wipes the folder: `thread.md`
   lives there.
2. `ask` is one agent step. It reads `thread.md` first, then the files above,
   then `state/replies/pr<N>/reply.md` and the read-only checkout under
   `state/replies/pr<N>/work` when an earlier run left them. It writes
   `answer.md` and nothing else.
3. `done`.

The conversation is the file. Every turn reads the whole `thread.md`, so the
agent knows what it already said, and no awf session is involved. The prompt
forbids commits, pushes and comments, and the workflow makes no clone, so there
is nothing to push. The page appends the answer and deletes `answer.md`, which
is why a failed run leaves the thread unchanged.

The answer is a comment for you, not a verdict: `review-pr` and `reply-pr` still
decide and act on their own triggers.

## Run one by hand

```bash
bin/run reply-pr repo=owner/repo pr=42 --follow
bin/run review-pr --here
```

`--here` fills `repo`, `pr` and `sha` from the open pull request of the
current branch, so you run it from the checkout instead of typing the names.
Without `repo`, `bin/run` reads it from the checkout you run it in, so
`bin/run fix-ci pr=19` works from the repository's directory.

It posts to `awf serve`, or to the dashboard's job queue when the repository has an assignee or
you pass `for=<login>`; either way the run lands in the history and the dashboard records its
log. `bin/run` fills `sha` from GitHub when you give `pr`. Add any other input as `key=value`, for
example `autonomy=propose` or `model=provider/model#variant`; for `review-pr` use
`review_model=` and `address_model=`. `awf validate <workflow>` checks the file before you
spend a run.

An agent in a conversation reads the same table from `agent/skills/awf-run/SKILL.md`. The
dashboard starts the same call from a button on each issue and pull request.

## Anatomy of a workflow

Every file has the same shape: `name`, `version`, optional `inputs`, then
`states` with an `initial` state.

```yaml
name: hello
version: "1.0.0"
inputs:
  - name: repo
    type: string
    required: true
  - name: model
    type: string
    required: false
    default: opencode-go/deepseek-v4.1-flash
    description: model for the agent step
    validation:
      pattern: '^[A-Za-z0-9][A-Za-z0-9._+-]*/[A-Za-z0-9][A-Za-z0-9._:+/@-]*(#[A-Za-z0-9][A-Za-z0-9._:+-]*)?$'
states:
  initial: greet
  greet:
    type: step
    command: |
      set -eu
      echo "hello {{.inputs.repo}}"
    timeout: 60
    on_success: done
    on_failure: error
  done:
    type: terminal
    status: success
  error:
    type: terminal
    status: failure
```

Two rules that save time:

- A state needs `on_success` and `on_failure`, and at least one `type: terminal`
  state must exist, or the file does not parse.
- An optional input that the file interpolates must be given a value at run
  time, or the command fails with `undefined variable`. Keep optional inputs
  out of `command` blocks.

An agent step looks like this:

```yaml
  think:
    type: agent
    provider: opencode
    options:
      model: "{{.inputs.model}}"
    prompt: |
      Read {{.env.STATE_DIR}}/input.md and write the answer to
      {{.env.STATE_DIR}}/answer.md.
    timeout: 600
    on_success: done
    on_failure: error
```

Every agent step must read a model that `bin/model` resolved from a preset (a
`pick_model` step), never a literal. Use `provider/model`, with an optional
`#variant`, in `model-presets.yaml`. The free default
hits a shared rate limit within minutes and every agent step then fails with
`provider.free-limit`.

## squash-pr

Squashes the commits of one of your own pull requests into a single commit, and pushes it back with
`--force-with-lease`. Shell does everything: there is no agent step, so the run is deterministic and spends no model
pass.

```bash
bin/run squash-pr repo=awf-project/cli pr=467
```

The commit subject is the pull request title and its body is the pull request body, so the squash keeps the summary a
reviewer already read. The tree must equal the head's tree: a squash rewrites history, never content, and a tree that
moved writes `stuck.md` instead of pushing. The push goes behind `bin/publish-gate push`.

Skips, and pushes nothing: not open, not your branch, `main`/`master`, a human claim (ADR 0026), a branch that already
holds one commit, and a branch that moved while the run read it (the lease would refuse anyway).
