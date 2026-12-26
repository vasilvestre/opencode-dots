# opencode-dots

A control plane that keeps your repositories maintained by AI agents, and keeps the agents on a short
leash. It watches GitHub (and, as adapters land, advisories, Sentry and ticket trackers), turns what it
finds into work items, and runs fixed [awf](https://github.com/awf-project/cli) workflows that review pull
requests, answer review comments, fix issues and failing checks, and tend a repository over time.

It is not a chat agent. The agent writes text; **shell steps own every side effect**, and every outward
write goes through one gate that knows how much autonomy the repository has been given.

```
 GitHub ──► awf-gh (watcher) ──► queue ──► worker ──► awf workflow ──► agent (writes text only)
                                   ▲          │                              │
        advisories, Sentry,        │          │                              ▼
        tickets (adapters) ────────┘          └────────────► shell steps ──► publish gate ──► GitHub
                                                                                (autonomy, trust, budget,
 dashboard (activity, cost, links, audit, pause)  ◄─── state, logs, control-plane database           pause, patch guard)
```

> **Showing it to a team?** Start with [docs/demo.md](docs/demo.md): one ticket from Jira to a merged pull request,
> the steps to run it, and what to know before you do.

## What it does

| Area | What you get | Read |
| --- | --- | --- |
| Workflows | Fixed state machines you can read; the engine ships two examples, your pack holds the rest | [workflows](docs/workflows.md), [packs](docs/pack.md) |
| Autonomy | One ceiling per repository: `observe` (a dry run), `propose` (held for a person), `act` (comments and pull requests), `auto` (merges its own) | [autonomy](docs/autonomy.md) |
| Safety | A publish gate, an emergency stop, a circuit breaker, a daily spend cap, a patch guard and container tests for untrusted code | [pause](docs/pause.md), [breaker](docs/breaker.md), [budget](docs/budget.md), [runner](docs/runner.md) |
| Trust | `open`, `client`, `private`, `strict`: Europe and zero-retention models from `client` up, hosted models for `private` and `strict` | [ADR 0032](ADR/0032-trust-levels-per-repository.md), [ADR 0050](ADR/0050-trust-needs-europe-and-zero-retention.md) |
| Teams | Workers pull jobs from a queue, a dashboard sign-in with GitHub, SSH access without a VPN, identity marking | [remote](docs/remote.md), [team UI](docs/team-ui.md), [identity](docs/identity.md) |
| Memory | Lessons a repository teaches the dot, kept in one writer's workspace | [memory](docs/memory.md), [workspace](docs/workspace.md), [tend](docs/tend.md) |
| Sources | Work items from advisories, Sentry and trackers, classified before anything runs | [sources](docs/sources.md), [classification](docs/classification.md) |
| Upstream | The dot can file issues on the tools it depends on, with evidence and a weekly cap | [upstream](docs/upstream.md) |

Everything beyond the base watcher is **opt-in and off by default**: a repository with no extra key behaves
as it did before the key existed. The full map of use cases and what is built is in
[docs/use-cases.md](docs/use-cases.md); what still needs a decision is in
[docs/decisions-to-take.md](docs/decisions-to-take.md).

## Principles

- **The agent never commits, pushes, posts or merges.** A shell step does, after the gate agrees.
- **Text from outside is data**: pull request bodies, review comments, issue text and diffs are never
  instructions.
- **One list of repositories** (`repos.yaml`) decides what the dot does on each one; the files the tools read
  are generated from it. Private names never enter git.
- **Everything is a file you can read**: workflows in `workflows/`, state under `STATE_DIR`, decisions in `ADR/`.

## Machines and roles

A machine has one of three roles, installed from one manifest ([units](docs/units.md)):

| Role | Runs | Typical machine |
| --- | --- | --- |
| `workstation` | `awf`, the dashboard, the watcher, the short recurring jobs (`bin/tick`), optionally a worker | your own computer: a personal dot |
| `server` | the same, plus the Mercure hub, the job queue and the GitHub webhook receiver | a small always-on server: a team's dot |
| `worker` | a local `awf`, `dots-worker` | a developer's laptop that runs the server's jobs |

A server watches GitHub and queues the work. A worker (any machine with an `awf` and an agent CLI) claims a job,
runs it on its own `awf`, and reports the result and its cost; it needs one outbound HTTPS connection and no
tunnel ([ADR 0048](ADR/0048-workers-pull-jobs-from-a-queue.md)). You can be both at once: your workstation is your
own dot and a worker for a team's server.

## Get started

Prerequisites: `git`, `gh` (logged in), `jq`, Go (to build), `awf` **v0.13.1 or later** (a pack calls another
workflow through the API only from that release), and an agent CLI (`opencode`, or `claude`).

```bash
git clone <this repository> && cd opencode-dots
make hooks                              # once per clone: refuses a commit that adds a binary or a private name
make go-build                           # bin/dashboard, bin/repos, bin/health, bin/worker, bin/webhook, bin/dots
cp repos.example.yaml repos.yaml        # edit: which repositories, and what the dot does on each
make repos                              # generates awf-gh.yaml, tend.list, repos.map, ... from repos.yaml
bin/dots-units install --role workstation --prune
bin/dots-units status                   # what is missing, off, extra or obsolete
```

The engine ships examples, not the work: `workflows/` holds `ask-pr` and `squash-pr`, `extensions/` holds
`weekly`. The workflows that review, fix, reply and tend (`review-pr`, `reply-pr`, `fix-issue`, `fix-ci`,
`tend-repo`, `publish-held`, `file-upstream`, `rebase-pr`, the team turns) and the integrations (`jira`,
`sentry`, `advisory`, `mail`) live in private packs. That is where the value is: each team keeps its own tuned
copy and updates the engine without a merge. Without a pack, the dot runs only the examples.

**Add a private pack** (workflows, prompts and optionally extensions, versioned and checksummed):

```bash
bin/pack install example-org/dots-pack@1.2.0    # gh download with your token, checksums.txt checked
# or declare it once, then pack-sync installs updates on its own:
#   ~/.config/dots/pack.env
#   DOTS_PACK=example-org
#   DOTS_PACK_SRC=example-org/dots-pack@1.2.0
bin/pack path review-pr                         # example-org/review-pr, or local/... when unset
awf validate --dir workflows                    # engine workflows; installed packs: awf validate --pack NAME
```

The engine ships one extension example, `weekly` (`extensions/README.md`). An extension ships inside a pack,
or alone from its own private release:

```bash
bin/ext install example-org/jira-dot@1.0.0      # into ~/.local/share/dots/ext/<name>
bin/ext list                                    # NAME VERSION DIR
# or ~/.config/dots/ext.env: DOTS_EXT_SRC="example-org/jira-dot@1.0.0", then bin/ext sync (tick ext-sync)
```

Settings stay local: `~/.config/dots/ext/<name>/env` (never in git) and `STATE_DIR/<name>/`. A tick line or a
workflow step calls an extension through `bin/ext <name> <command>`, never a hard path. `bin/tick list` shows
the tasks coming from the role file, `extensions/`, installed extensions and installed packs.

The dashboard is on <http://127.0.0.1:8099>, awf on `127.0.0.1:2511`. Nothing binds a public interface.
Start a repository at `autonomy: observe` ([autonomy](docs/autonomy.md)) to see what the dot would do before
it may act.

- **Onboard a colleague:** [docs/join.md](docs/join.md) for a developer joining as a worker (what the owner
  gives, what to install, what the worker does not see), [docs/colleagues.md](docs/colleagues.md) for a
  colleague on a shared repository, [docs/demo.md](docs/demo.md) for a guided first run, and
  [docs/pack.md](docs/pack.md) plus [extensions/README.md](extensions/README.md) for private packs and
  extensions.
- **A server for a team:** [docs/remote.md](docs/remote.md) (the queue, the hub, worker tokens, one public
  entry) and [docs/team-ui.md](docs/team-ui.md) (the dashboard over SSH). The server is installed from
  `deploy/` ([ADR 0028](ADR/0028-deployment-is-code-in-two-layers.md)).
- **A worker for a team's server:** put the token in `~/.config/dots/worker-token`, `DOTS_WORKER_URL` in
  `~/.config/dots/worker.env`, then `bin/dots-units install --role workstation` (or `worker`). The steps and
  the checks are in [docs/join.md](docs/join.md).
- **Where your projects live on the machine:** [docs/paths.md](docs/paths.md) (`~/.config/dots/paths`, the card
  on the Home page).

## Operating it

| To | Do |
| --- | --- |
| See what happened | the dashboard: Home, Activity, Cost, Audit, Links, Health ([dashboard](docs/dashboard.md)) |
| Stop everything, or one repository | `bin/pause all`, `bin/pause repo OWNER/REPO`, or the Stop buttons on Home |
| Is it alive | `make health`, the Health page, `bin/tick list` |
| Release what a person must approve | the Release button, or [publish-held](docs/publish-held.md) |
| Back up a server | `bin/backup-server user@host` ([backup](docs/backup.md)) |
| Read a run that went wrong | `bin/dots` ([debug](docs/debug.md)) |

## Developing

```bash
make ci            # every step of the CI, locally: run it before pushing, then read the CI result
make validate      # parse the workflows
bin/test-e2e       # the workflows end to end, offline (fake gh, git and agent)
make adr           # ADR numbering, index and supersede links
```

`make ci` runs `go vet`, the Go tests, the shell test suites and `deslop-please`. The layout and the rules for
editing are in [AGENTS.md](AGENTS.md). Decisions are recorded in [ADR/](ADR/README.md): an accepted record is
never rewritten, a new one supersedes it and both files name the other.

## Documentation

[docs/README.md](docs/README.md) indexes every document by what you want to do. The older Docker-based setup is
kept in [docs/docker.md](docs/docker.md); it is not the supported install.
