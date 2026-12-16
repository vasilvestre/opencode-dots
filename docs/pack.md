# The workflow pack

> **A pack can run through the API, from awf `v0.13.1` (ADR 0074).** Before that release `awf serve` carried no pack
> loader, so a pack run started through the API (the queue, the watcher, `extensions/jira/bin/jira-take`) failed at its first
> `call_workflow`. The command line was never affected, which is why the offline suite passed. Check a machine with a real
> run through the API, not a validation.

The workflows can run as an awf *pack* (ADR 0055): a folder with a `manifest.yaml`, `workflows/`, `prompts/`,
`data/` and an optional `extensions/` folder, installed into awf's global pack folder and run as `PACK/workflow`.
An `extensions/<name>/` folder travels with the pack; `bin/ext` and `bin/tick` find it once the pack is
installed (extensions/README.md). The private packs of this setup ship `extensions/mail`. This lets a team keep its
tuned workflows and prompts in a private repository and update the engine without a merge.

Nothing changes until you set `DOTS_PACK`. Unset, every script starts workflows as before (`local/NAME`).

## The setting

`DOTS_PACK=NAME` in the environment of `extensions/jira/bin/jira-take`, `bin/tend` and `bin/propose-links` (for the timers,
the role's env file) sends their runs to `NAME/fix-issue`, `NAME/tend-repo`, `NAME/propose-links`. The job queue
and the workers pass the path through, so they need no setting.

One file configures a machine, `~/.config/dots/pack.env`, read by `bin/pack` itself (the environment wins):

```
DOTS_PACK=acme
DOTS_PACK_SRC=example-org/dots-pack@1.2.0
```

A tick task, `pack-sync`, installs `DOTS_PACK_SRC` when it differs from what was installed: to update a
machine, change the version in this file. For the watcher, `settings: {pack: acme, packs: {far: other}}` in
`repos.yaml` sets the `scope` of every generated rule, and `packs` gives an executor (another awf serve, with
its own packs) a pack of its own.

## Commands

```bash
bin/pack build ./out dots          # this repository's workflows as a pack (helpers lose their underscore)
bin/pack install ./out             # a folder: into ~/.local/share/awf/workflow-packs/dots
bin/pack install example-org/dots-pack@1.2.0   # a release: downloaded with gh, checked against checksums.txt
bin/pack path _propose-links       # the awf path a script uses: local/_propose-links, or dots/propose-links
```

A release is a `.tar.gz` of the pack folder plus a `checksums.txt` (SHA-256), as awf expects. `awf workflow
install` is not used: it sends no token when it downloads, so a private repository answers 404.

## A pack workflow is not listed

`awf serve` runs a pack workflow but `/api/workflows` lists the global ones only: on `v0.13.1` a pack
run completed while the list held `global` alone. A pack also repeats the global names, so a path
that trusts the list answers `global` for `review-pr` and the tuned copy never runs. `bin/run` asks
`bin/pack path` first: when the machine names a pack that holds `workflows/NAME.yaml`, that scope
wins. A workflow the pack does not hold is still refused, by name. The dashboard's scope lookup does the
same: it reads `DOTS_PACK` (the environment, else `pack.env`) and checks the installed pack's
`workflows/NAME.yaml` before asking awf.

The dashboard's `/awf/api/workflows` answer also merges the workflows of every pack
installed under `DOTS_PACK_DIR` (default `~/.local/share/awf/workflow-packs`): it
reads each pack's `manifest.yaml` and workflow YAML headers. The Workflows page opens
a pack entry as `<pack>/<name>` because names repeat across packs.

## What is not done

- The dashboard's workflow editor edits `workflows/` of the engine checkout, not an installed pack: edit a pack
  in its own repository. Model roles keep the keys `_classify-item/model`: the presets are unchanged.
- `E2E_PACK=1 bin/test-e2e` runs the offline suite as the installed pack.
