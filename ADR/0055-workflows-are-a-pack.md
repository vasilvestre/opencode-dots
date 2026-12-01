# 0055. Workflows ship as a pack; the tuned pack stays private

- Status: accepted
- Date: 2026-12-01
- Supersedes: none
- Superseded by: none

## Context

The repository is public, and so is its history: the workflows and prompts in it are known. What
a team can sell as a service on top (tuned prompts, per-client verify scripts, classification
rules) must be able to live elsewhere, and the core must keep updating without conflicts. A fork
that swaps the workflow files conflicts on every update, because both sides edit the same paths.

[0021](0021-fix-issue-routes-to-hidden-workflows.md) turned packs down for a purely local split.
A test on 2026-12-01, with the real workflows and `awf` as built today, settled what a pack does:

- The twelve workflows validate as `dots/<name>`, and the offline end-to-end suite passes 659
  checks run as a pack. The ten failures are the `race` test, which calls `awf run review-pr`
  without the pack.
- `call_workflow` inside a pack works, but only for a workflow listed in `manifest.yaml`, and a
  name must match `^[a-z][a-z0-9-]*$`. The underscore of a hidden helper is refused.
- `awf serve` runs a pack workflow at `/api/workflows/<pack>/<name>/run`.
- Prompts are found in the pack's own `prompts/` folder.
- `awf workflow install owner/repo` fails on a private repository with `HTTP 404`: the token lists
  releases but is not sent when the files are downloaded.

## Decision

We split the workflows from the engine. The public repository keeps the engine and a pack of
example workflows (`pack/`, same format, same names). A private repository, one per owner, holds the
tuned pack: workflows, prompts, classification words, per-client verify scripts. The name of the pack
that runs is one setting, `DOTS_PACK` (default `dots`), read by every caller: the queue, the
workers, `bin/jira-take`, `bin/tend`, the tick tasks and the dashboard.

A private pack installs with `gh release download`, `sha256sum -c` and extraction into
`.awf/workflow-packs/<name>/`, done by `bin/dots-units`. The public pack installs the same way.
A machine's `~/.config/dots/pack.env` holds `DOTS_PACK` and `DOTS_PACK_SRC`; a tick task installs the source when it changes. The
watcher takes its scope from `settings.pack` of `repos.yaml`, and `settings.packs` gives an executor its own. The pack's `manifest.yaml` names the engine version it needs, and an install that does not match
is refused, never skipped.

The hidden helpers lose their underscore (`classify-item`, `fix-issue-owned`, `fix-issue-external`,
`propose-links`). They are listed in the manifest, so `awf` can run them. The dashboard hides a
helper by a `hidden` list in the manifest, not by a name.

## Consequences

Easier: the engine updates with `git pull` and no conflict; the tuned pack has its own versions,
rollback and release notes; a second client's pack can sit beside the first.

Harder: two repositories to release, a version pairing to keep, and an install step that awf does
not do alone for a private repository. A workflow no longer runs from a bare checkout without a
pack installed. [0021](0021-fix-issue-routes-to-hidden-workflows.md) stays accepted, but its
underscore convention is replaced by the manifest list.

The token of a machine must be able to read the private pack repository: a token limited to chosen repositories needs the pack
repository added, or the pack is copied by hand.

Rules out: hiding what is already public. Nothing here removes the workflows in the history.

## Alternatives

A private fork with the tuned workflows: every upstream update conflicts on the same files.
A `DOTS_WORKFLOWS` folder read instead of `workflows/`: it works, but gives no versions, no
checksum and no manifest, which a pack gives already.
`awf workflow install` from the private repository: refused by the test above; revisit when awf
sends the token on download.
