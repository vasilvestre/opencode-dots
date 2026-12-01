# The workflow pack

The workflows can run as an awf *pack* (ADR 0055): a folder with a `manifest.yaml`, `workflows/`, `prompts/`
and `data/`, installed into awf's global pack folder and run as `PACK/workflow`. This lets a team keep its
tuned workflows and prompts in a private repository and update the engine without a merge.

Nothing changes until you set `DOTS_PACK`. Unset, every script starts workflows as before (`local/NAME`).

## The setting

`DOTS_PACK=NAME` in the environment of `bin/jira-take`, `bin/tend` and `bin/propose-links` (for the timers,
the role's env file) sends their runs to `NAME/fix-issue`, `NAME/tend-repo`, `NAME/propose-links`. The job queue
and the workers pass the path through, so they need no setting.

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

- `awf-gh` still dispatches by plain workflow name; check how it names a pack workflow before enabling a pack
  where it runs.
- The dashboard's model roles and workflow editor know the plain names (`_classify-item`) and edit `workflows/`.
- `bin/dots-units` does not install a pack yet; run `bin/pack install` on each machine.
- `E2E_PACK=1 bin/test-e2e` runs the offline suite as the installed pack.
