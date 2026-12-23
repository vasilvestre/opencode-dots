# The dashboard



`make dashboard` builds `cmd/dashboard` and serves a page on
http://127.0.0.1:8099. From another machine on the tailnet, the same page
answers on the tailnet address that `tailscale serve` publishes. Copy
`systemd/dots-dashboard.env.example` to `systemd/dots-dashboard.env` and set
`DOTS_ALLOW_HOST` to that name. The process still binds loopback and nothing
listens on a public interface. The dashboard has no login: every device on the
tailnet can then edit workflows, change model defaults and start runs, so only
trusted devices may join the tailnet (see
[ADR 0013](../ADR/0013-dashboard-on-the-tailnet.md)).
It shows:

- awf executions running now, with their current step and a live log that
  includes what the agent said on its turn
- the run history, its success, failure and average duration counters, and the
  price of each run that spent an agent turn
- Replay on a finished run: it reopens the run dialog of the same workflow with
  exact inputs when the browser kept them, otherwise recovered inputs you check
- Activity is centred on one repository at a time: a rail of repositories
  (a blue count for items being worked on, a red one for a failed last run),
  and for the chosen one its pull requests and issues grouped as In progress,
  Waiting and Done (merged or closed, folded after five). An item joins the
  review and reply artifacts (`state/reviews/`, `state/replies/`: title, state,
  author) with the runs whose target is `owner/repo#N`; a click unfolds its
  runs, the review, the reply and the diff. The state of a pull request is
  refreshed from GitHub every ten minutes by `bin/pr-states` (a `pr-state` file
  beside the artifact), so a merge shows without another run. The item also
  carries `checks`: failing, pending, passing, or empty when no check ran. An unfinished item
  carries a quick button that starts the workflow that fits it with no dialog:
  Fix on an issue, Review again and Reply on a pull request. The target comes
  from the item, the other inputs from the last run of that workflow. The same
  task describes every pull request and issue the runs touched in `state/items/`
  (kind, state, title, author), which gives the real state to an item no review
  or reply describes; one `gh` cannot see is left alone for a day. The full run table stays below as
  "All runs"
- Ask on a reviewed or answered pull request: a conversation with the agent,
  kept in `state/asks/<owner>/<repo>/pr<N>/thread.md`, which answers one
  question per run and can read the reply and checkout an earlier run left;
  when the answer names a next workflow, the message carries a button that
  opens the run dialog for it
- a Workflows tab: a workflow drawn as a diagram, with a detail panel per step,
  plus an editor linked to the diagram that
  saves, validates and runs the file without leaving the page
- a launcher on every view: a button in the corner, then a repository, a task and
  what the task works on. The target list is the Jira tickets `extensions/jira/bin/jira-poll`
  recorded for the repository's `jira:` project, then the open issues and pull
  requests from `gh`; a click fills the run dialog with `repo`, `issue` or `pr`,
  and `ticket`. The dialog also gets the repository's own run inputs from
  `tend.list` (autonomy, identity, verify), which the page would otherwise drop
  because it posts to awf directly. Nothing starts before Run.
- a Settings tab: the local configs in the same editor, plus Model defaults for
  global presets and per-role overrides, the Discord webhook, the desktop
  notification switch and the theme. A name, accent color and logo per instance
  come from `branding.json` and `branding/` ([branding.md](branding.md))
- a Cost tab: every pull request, issue and repository the runs touched, the
  total spent on it and which workflow spent what. The grouping comes from the
  run logs, so it covers the runs the dashboard recorded
- a Memory tab: per repository, the rules in `state/tend/<owner>/<repo>/lessons.md`
  and the facts in `memory.md`, with the date the last pass covered
- a Repos tab: one row per repository in `repos.yaml`, with a checkbox for
  review, reply, fix issue, fix CI, tend and sync and a select for the agent CLI.
  A click edits `repos.yaml` at once (the file is written again from its parsed content, so comments are lost; the previous file is
  stamped as a backup) and the watcher files are regenerated; a change the
  generator refuses is not written. The row's details show the watcher rules, the
  PRs already seen and a warning when Tower indexes a repository whose
  `.towerignore` is missing or lists no pattern. Custom rules (a block or a list)
  show a gear and stay editable in the YAML editor.

The page proxies `/awf/*` to `http://127.0.0.1:2511`, so it needs `awf serve`
running (`make up`). It binds loopback only. It writes `state/logs/` (awf
forgets an execution's events once the run leaves its session registry, so the
dashboard records them while it runs and deletes files older than 30 days),
`state/asks/` (the Ask conversation), and the files you edit from the page.

The generic editor saves only `workflows/*.yaml`, `awf-gh.yaml`, `tend.list`,
`repos.map` and `notifications.json`; the previous content stays as a stamped
`.bak` beside the file. The Model defaults form also writes the tracked root
`model-presets.yaml`. The page never commits: read the diff and commit yourself.
See [ADR 0004](../ADR/0004-dashboard-edits-local-config.md),
[ADR 0052](../ADR/0052-workflows-read-model-presets-at-run-time.md) and
[ADR 0017](../ADR/0017-dashboard-edits-completion-notifications.md).

Branding is local to the instance: set the name, accent colors and logo files
through `branding.json` and `branding/` (see [branding.md](branding.md)). Both
are gitignored so a customer name or logo never enters the public repository.

The Config view manages global presets in `model-presets.yaml` (version 1).
`light` covers `ask-pr/model`, `fix-ci/model`, `reply-pr/model` and
`review-pr/address_model`. `default` covers `_fix-issue-owned/model`, `_fix-issue-external/model`, `tend-repo/model`
and `create-pr/model`. `heavy` is the reviewer preset: `review-pr/review_model`,
`fix-issue/review_model` and `create-pr/review_model`. A role can set an optional custom override; an
override wins over its preset.

A repository routed to `provider: claude` cannot use those IDs: the `claude`
CLI takes `sonnet`, `haiku` or `claude-sonnet-4-5`, not `provider/model`. So
the file holds a second pair, `claude_default` (`review-pr/claude_review_model`)
and `claude_light` (`review-pr/claude_address_model`), with their own syntax.
`review-pr` picks the pair that matches its `provider` input.

Workflows read the file when a run starts (`bin/model`), so a saved change
applies to the next run without restarting awf or OpenCode, and nothing else is
written. The Run dialog still overrides one run, and a running request keeps its
started model. A `tend-repo` override does not change the resolved roles of its
nested `review-pr` run. See [ADR 0052](../ADR/0052-workflows-read-model-presets-at-run-time.md) and
[ADR 0081](../ADR/0081-a-heavy-model-preset.md).

Prices come from awf itself: since v0.12.0 it records what each agent step cost
(`cost_usd`) in the run log, and the page sums that per run. A run started by an
older awf has no price and shows none.

Ask starts `workflows/ask-pr.yaml` with the message as input. The conversation
is a file, so every turn remembers the previous ones, and the agent reads what
is already on disk (`state/replies/pr<N>/`) before the fresh GitHub data. It
may write only its answer: the workflow makes no clone and the prompt forbids
commits, pushes and comments. Nothing feeds back into a verdict by itself. See
[ADR 0007](../ADR/0007-ask-the-agent-about-a-pull-request.md).

Replay has two sources. A dashboard-started run keeps its exact inputs in the
browser that started it. For any other run, the page reads them back from the
run log, where every prompt spells `owner/repo#123`; it labels that as a guess
so you check the fields before running. Replaying an automatic run may omit
model inputs and use the current saved defaults.

Flags: `-addr`, `-state`, `-root` (repository holding the editable files),
`-awf`, `-ui`, `-awfgh` (watcher config, default `awf-gh.yaml`),
`-opencode-db` (empty finds it under `$XDG_DATA_HOME`, `~/.local/share` or
`state/`), `-opencode` (default the opencode config under `$XDG_CONFIG_HOME`),
`-transcripts` (empty finds awf's per-run transcripts in the same
way).

```bash
./bin/dashboard -state ~/elsewhere/state -awf http://127.0.0.1:2511
```

## Transcript

Each agent step of a run maps to one opencode session (see `cmd/dashboard/sessions.go`). A transcript button, wired elsewhere, calls `openTranscriptModal({ session, title })` from `ui/transcript.js`. The modal lists one block per message: the role and a relative time in a header, the message text as plain text, and the tool calls as a list of name and title.

The endpoint is `GET /api/transcript?session=<opencode session id>`. It answers:

```json
{"session":"ses_abc12345","messages":[{"role":"assistant","time":1796723488449,"text":"…","tools":[{"name":"read","title":"Read x","status":"completed"}]}]}
```

A bad id answers 400; an unknown id or an unreadable database answers an empty list, never a 500. The payload is capped at 400 messages and 2000 characters per message, and the top-level `truncated` flag is true when anything was cut. The database is read-only, through `internal/opencodelog`.

## Language

The page is in English and French. Settings, Appearance, Language picks `auto` (the browser's language), `en` or `fr`; the choice is kept in this browser (`dots-lang`) and reloads the page. Every visible string is a key in `ui/locale-en.js`, with its French in `ui/locale-fr.js`; code calls `t("key", [args])` from `ui/i18n.js`, and a missing key falls back to English. A new language is one more `ui/locale-xx.js` registered in `i18n.js`. The files are flat because the dashboard serves only flat assets and `ui/views/*.js`.
