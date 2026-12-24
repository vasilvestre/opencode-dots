# Architecture decision records

One file per decision that shaped this project. A record states what we chose,
why, and what it costs. It is history: never rewrite an accepted record. Change
your mind by writing a new one that supersedes it.

## Index

| Number | Title | Status | Date |
| --- | --- | --- | --- |
| [0001](0001-memory-split-in-three.md) | Split agent memory into three stores | accepted | 2026-11-23 |
| [0002](0002-shell-steps-own-side-effects.md) | The agent never writes to a remote; shell steps do | accepted | 2026-11-23 |
| [0003](0003-private-config-not-in-git.md) | Private names never enter git | accepted | 2026-11-23 |
| [0004](0004-dashboard-edits-local-config.md) | The dashboard edits local config files | superseded by 0017 | 2026-11-23 |
| [0005](0005-run-cost-from-opencode-db.md) | Run cost comes from opencode's database | superseded by 0008 | 2026-11-23 |
| [0006](0006-per-pull-request-memory.md) | Memory of one pull request across runs | accepted | 2026-11-23 |
| [0007](0007-ask-the-agent-about-a-pull-request.md) | Ask the agent about a pull request from the dashboard | accepted | 2026-11-23 |
| [0008](0008-run-cost-comes-from-awf.md) | Run cost comes from awf | accepted | 2026-11-23 |
| [0009](0009-review-pr-merges-fix-pulls.md) | review-pr merges its own fix-issue pull requests | accepted | 2026-11-23 |
| [0010](0010-review-fix-loop.md) | review-pr closes its own loop: fix, push, re-review | accepted | 2026-11-23 |
| [0011](0011-sync-managed-clones.md) | Sync managed clones when main moves | accepted | 2026-11-23 |
| [0012](0012-fix-rule-judges-decisions.md) | The fix rule judges decisions, not line counts | accepted | 2026-11-23 |
| [0013](0013-dashboard-on-the-tailnet.md) | The dashboard answers on the tailnet through tailscale serve | accepted | 2026-11-23 |
| [0014](0014-dashboard-editable-model-defaults.md) | The dashboard edits workflow model defaults | superseded by 0018 | 2026-11-24 |
| [0015](0015-dots-take-delegation.md) | The operator delegates a pull request with /dots take | superseded by 0067 | 2026-11-25 |
| [0016](0016-awf-gh-runs-natively.md) | awf-gh can run natively | accepted | 2026-11-25 |
| [0017](0017-dashboard-edits-completion-notifications.md) | The dashboard edits completion notifications | accepted | 2026-11-25 |
| [0018](0018-dashboard-managed-model-presets.md) | The dashboard manages global model presets | superseded by 0019 | 2026-11-25 |
| [0019](0019-claude-model-presets.md) | Model presets are per provider | superseded by 0052 | 2026-11-25 |
| [0020](0020-fix-issue-works-from-a-fork.md) | fix-issue works from a fork when it cannot push upstream | accepted | 2026-11-25 |
| [0021](0021-fix-issue-routes-to-hidden-workflows.md) | fix-issue routes to hidden workflows | accepted | 2026-11-25 |
| [0022](0022-repos-yaml-is-the-source-of-truth.md) | repos.yaml is the source of truth for the repository list | superseded by 0024 | 2026-11-25 |
| [0023](0023-tracker-independent-work-item.md) | A work item is independent of the tracker | accepted | 2026-11-26 |
| [0024](0024-control-plane-database.md) | A database owned by dots is the source of truth for the control plane | accepted | 2026-11-26 |
| [0025](0025-workspace-memory-single-writer.md) | Workspace memory lives in a private repository with one writer | accepted | 2026-11-26 |
| [0026](0026-claims-and-presence.md) | A claim says a human works on a work item | accepted | 2026-11-26 |
| [0027](0027-eu-vps-native-local-mode.md) | The dot runs on one EU VPS in native local mode | accepted | 2026-11-26 |
| [0028](0028-deployment-is-code-in-two-layers.md) | Deployment is code, in two layers | accepted | 2026-11-26 |
| [0029](0029-independent-servers-and-contexts.md) | Servers are independent and each device picks a context | accepted | 2026-11-26 |
| [0030](0030-watcher-is-opt-in.md) | The GitHub watcher is opt-in | accepted | 2026-11-26 |
| [0031](0031-executor-per-repository.md) | A repository names the executor that runs its tasks | accepted | 2026-11-26 |
| [0032](0032-trust-levels-per-repository.md) | A repository has a trust level that limits the rest of its configuration | accepted | 2026-11-26 |
| [0033](0033-hybrid-executors.md) | An executor can be a list, and what every executor runs is checked | superseded by 0048 | 2026-11-26 |
| [0034](0034-dot-identity-in-github.md) | The dot says who it is in GitHub, and the identity is a per-repository choice | accepted | 2026-11-26 |
| [0035](0035-a-dot-is-an-engine-instance-with-a-policy-profile.md) | A dot is an instance of the engine with a policy profile | accepted | 2026-11-26 |
| [0036](0036-model-budgets-and-caps.md) | Model spending has a payer, a budget and a hard cap | accepted | 2026-11-26 |
| [0037](0037-dashboard-users-and-roles.md) | The dashboard has users, roles and an audit trail | accepted | 2026-11-26 |
| [0038](0038-what-two-dots-share.md) | Two dots on one repository share metadata and reviewed lessons, never code or raw memory | superseded by 0045 | 2026-11-26 |
| [0039](0039-work-sources-are-adapters.md) | Work sources are adapters that feed work items | accepted | 2026-11-26 |
| [0040](0040-classification-and-autonomy-ceiling.md) | Each item is classified, each repository has an autonomy ceiling, the action is the lower of the two | superseded by 0078 | 2026-11-26 |
| [0041](0041-linking-work-items-is-a-proposal.md) | Linking work items across sources is a proposal; merging stays explicit | accepted | 2026-11-26 |
| [0042](0042-workstations-are-workers-of-an-instance.md) | A workstation is a worker that joins an instance | accepted | 2026-11-26 |
| [0043](0043-dot-files-issues-on-named-upstream-repositories.md) | The dot may file issues on named upstream repositories | accepted | 2026-11-26 |
| [0044](0044-dashboard-shows-only-the-repositories-a-viewer-can-reach.md) | The dashboard shows a viewer only the repositories GitHub says they can read | superseded by 0046 | 2026-11-27 |
| [0045](0045-dots-do-not-talk-to-each-other.md) | Dots do not talk to each other; the owner keeps a repository on one dot | accepted | 2026-11-27 |
| [0046](0046-the-visitor-brings-their-own-token.md) | The dashboard reads a visitor's rights with the visitor's own token | accepted | 2026-11-27 |
| [0047](0047-owner-is-whoever-reaches-loopback.md) | The owner is whoever reaches the dashboard on loopback; an identity-based owner waits | accepted | 2026-11-27 |
| [0048](0048-workers-pull-jobs-from-a-queue.md) | Workers pull jobs from a queue, through one public entry | accepted | 2026-11-27 |
| [0049](0049-one-tick-timer-per-machine.md) | One tick timer per machine, installed by role | accepted | 2026-11-27 |
| [0050](0050-trust-needs-europe-and-zero-retention.md) | From client up, the code stays in Europe and only zero-retention models read it | proposed | 2026-11-27 |
| [0051](0051-read-access-shows-repository-names.md) | Read access shows repository names | proposed | 2026-11-27 |
| [0052](0052-workflows-read-model-presets-at-run-time.md) | Workflows read the model presets when a run starts | superseded by 0081 | 2026-11-27 |
| [0053](0053-sessions-slide-seven-hours.md) | A sign-in session slides for seven hours, up to a day | accepted | 2026-11-28 |
| [0054](0054-classification-can-be-turned-off-per-repository.md) | Classification can be turned off for a repository | accepted | 2026-11-29 |
| [0055](0055-workflows-are-a-pack.md) | Workflows ship as a pack; the tuned pack stays private | accepted | 2026-12-01 |
| [0056](0056-one-github-token-per-owner.md) | One GitHub token per owner on a server | accepted | 2026-12-02 |
| [0057](0057-tokens-are-written-encrypted-and-never-read.md) | GitHub tokens are written from the dashboard, encrypted, and never read back | accepted | 2026-12-02 |
| [0058](0058-workers-follow-repositories-they-choose.md) | A worker follows the repositories its user chooses, within a ceiling the owner sets | proposed | 2026-12-02 |
| [0059](0059-github-identity-service-or-human.md) | A machine acts with a service token or as the person who runs it | accepted | 2026-12-02 |
| [0060](0060-packs-wait-for-awf-serve.md) | Packs are not activated while awf serve cannot call a workflow inside a pack | superseded by 0074 | 2026-12-02 |
| [0061](0061-runs-on-one-switch.md) | One switch decides where a repository's tasks run | accepted | 2026-12-03 |
| [0062](0062-take-delegates-merge.md) | /dots take also delegates the merge | accepted | 2026-12-03 |
| [0063](0063-worker-fills-an-open-agent-from-its-own-choices.md) | A worker fills an open agent from its owner's own choices | accepted | 2026-12-03 |
| [0064](0064-a-stopped-worker-gives-its-job-back.md) | A stopped worker gives its job back instead of failing it | superseded by 0079 | 2026-12-03 |
| [0065](0065-evidence-export-lists-what-a-repository-sent.md) | An evidence export lists what one repository sent to which model | proposed | 2026-12-03 |
| [0066](0066-purge-of-a-person-deletes-the-runs-that-name-them.md) | A purge of a person deletes the runs that name them | proposed | 2026-12-03 |
| [0067](0067-the-delegates-of-settings-speak-for-the-owner.md) | The delegates of settings speak for the owner | proposed | 2026-12-14 |
| [0068](0068-a-dot-has-a-team-of-roles-that-talk-in-one-channel.md) | A dot has a team of roles that talk in one channel | proposed | 2026-12-08 |
| [0069](0069-a-second-team-studies-the-first.md) | A second team studies the first | proposed | 2026-12-08 |
| [0070](0070-the-teams-frame-lives-outside-the-checkout.md) | The team's frame lives outside the checkout | proposed | 2026-12-09 |
| [0071](0071-a-message-names-its-addressee.md) | A message names its addressee | accepted | 2026-12-09 |
| [0072](0072-the-team-keeps-its-facts-in-tower.md) | The team keeps its facts in tower | proposed | 2026-12-09 |
| [0073](0073-a-role-drafts-the-prompt-and-the-owner-applies-it.md) | A role may draft the prompt it runs under, only the owner applies it | accepted | 2026-12-09 |
| [0074](0074-a-pack-run-survives-the-api.md) | A pack run survives the API | accepted | 2026-12-09 |
| [0075](0075-an-agent-step-runs-in-its-checkout.md) | An agent step runs in its checkout | accepted | 2026-12-10 |
| [0076](0076-the-repos-page-reconciles-instances.md) | the repos page reconciles instances | accepted | 2026-12-14 |
| [0077](0077-a-pull-request-i-authored-is-mine.md) | A pull request I authored is mine to push to | proposed | 2026-12-08 |
| [0078](0078-a-sensitive-change-is-held-on-its-diff.md) | A sensitive change is held on its diff, not on the words of the item | accepted | 2026-12-15 |
| [0079](0079-a-polite-release-does-not-spend-an-attempt.md) | A polite release does not spend an attempt | accepted | 2026-12-16 |
| [0080](0080-a-stopped-run-resumes-from-a-shell-written-checkpoint.md) | A stopped run resumes from a shell-written checkpoint | accepted | 2026-12-16 |
| [0081](0081-a-heavy-model-preset.md) | A heavy model preset for the review roles | accepted | 2026-12-23 |
| [0082](0082-a-second-review-resumes-the-first-ones-session.md) | A second review resumes the first one's session | accepted | 2026-12-24 |

## When to write one

Write a record before the code when any of these is true:

- the change needs a choice between two reasonable designs;
- an issue needs more than about forty lines, a new dependency, or a new
  interface;
- the change touches memory, state layout, security, or what the agent may do
  on its own;
- you expect someone to ask "why is it like this?" in six months.

A bug fix that only restores intended behaviour needs no record.

## Lifecycle

`proposed` → `accepted` → `superseded by NNNN`.

Keep `proposed` only while the discussion is open. A record that nobody acts on
becomes `rejected` with the reason in one line.

To supersede, write the new record and set both fields:

- the new file gets `Supersedes: NNNN`;
- the old file gets `Superseded by: NNNN` in its status and in its header. Do
  not edit anything else in the old file.

## Commands

```bash
bin/adr new drop-docker-mode   # create ADR/0004-drop-docker-mode.md
bin/adr check                  # numbering, one index row per record (title, status, date), supersede links
bin/adr proposed               # the records still waiting for a decision
bin/adr accept 0023 0025       # proposed -> accepted in the record and the index; a record that supersedes
                               # another one also marks the old one "superseded by"
```

`bin/adr check` runs in `make adr` and in `make validate`.

## Issue too large

When an issue needs a design decision, the fix workflow does not guess. The
agent writes a draft record into its answer, and the draft is posted as a
comment on the issue. To turn it into a record:

```bash
bin/adr new <slug>
# paste the draft under Context and Decision, then set Status: proposed
```

The record is accepted when the maintainer says so in the issue.
