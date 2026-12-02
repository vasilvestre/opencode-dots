# The workflow pack

> **Do not set `DOTS_PACK` yet (ADR 0060).** `awf serve` cannot call a workflow from inside a pack, so a pack run started
> through the API (the queue, the watcher, `bin/jira-take`) fails at its first `call_workflow`: `fix-issue`, `review-pr`
> and `tend-repo` all do. The command line is not affected, which is why the offline suite passes. Leave `DOTS_PACK` and
> `settings.pack` unset until awf resolves it, and check with a real run through the API. Tracked in [awf-project/cli#464](https://github.com/awf-project/cli/issues/464).

The workflows can run as an awf *pack* (ADR 0055): a folder with a `manifest.yaml`, `workflows/`, `prompts/`
and `data/`, installed into awf's global pack folder and run as `PACK/workflow`. This lets a team keep its
tuned workflows and prompts in a private repository and update the engine without a merge.

Nothing changes until you set `DOTS_PACK`. Unset, every script starts workflows as before (`local/NAME`).

## The setting

`DOTS_PACK=NAME` in the environment of `bin/jira-take`, `bin/tend` and `bin/propose-links` (for the timers,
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

## What is not done

- The dashboard's workflow editor edits `workflows/` of the engine checkout, not an installed pack: edit a pack
  in its own repository. Model roles keep the keys `_classify-item/model`: the presets are unchanged.
- `E2E_PACK=1 bin/test-e2e` runs the offline suite as the installed pack.
