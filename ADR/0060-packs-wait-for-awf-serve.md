# 0060. Packs are not activated while awf serve cannot call a workflow inside a pack

- Status: superseded by 0074
- Date: 2026-12-02
- Supersedes: none
- Superseded by: 0074

## Context

[0055](0055-workflows-are-a-pack.md) moved the workflows into a pack run as `PACK/workflow`. Its test ran the real
workflows through the `awf` command line, and a pack workflow validated through `awf serve`. A real run on 2026-12-02,
started through the API the way the queue, the watcher and `bin/jira-take` start it, showed what the tests missed:
`awf serve` has no pack loader, so a `call_workflow` from inside a pack fails ("pack workflow loader not configured for
namespaced call", or "workflow not found" for a bare name). In the awf sources the command line sets the pack context
(`WithPackContext`) and the API run path does not. Every pack workflow that calls another (`fix-issue`, `review-pr`,
`tend-repo`) fails through the API at that step. The pack had been switched on for three machines; the nightly `tend-repo`
of the company server failed in the pack scope on 2026-12-02, and the pack was switched off the same day.

## Decision

We do not set `DOTS_PACK` on a machine, nor `settings.pack` in `repos.yaml`, until `awf serve` resolves `call_workflow`
inside a pack. `bin/pack`, the pack repositories and the settings stay, unused. The documentation says it in the first
lines. Switching a machine on needs a check that goes through the API: a run of a workflow that calls another one, to the
end of the call, not a validation. The fix belongs in awf (wire the pack context in the API run path), reported as
[awf-project/cli#464](https://github.com/awf-project/cli/issues/464); until it is released, the workflows run from awf's own folders as before.

## Consequences

Easier: the machines run what they ran before, and the failure cannot come back by a setting.

Harder: the private pack of a team cannot be used yet, and the workflows have to be changed in this repository. The tests
of [0055](0055-workflows-are-a-pack.md) are correct for what they cover and do not cover the API.

## Alternatives

Namespacing every call with the pack name: tried, the API answers that the loader is not configured. Inlining the helper
workflows in their callers: removes the model role of each helper (one model setting per role), a larger change for a
limit that awf can lift. Running packs through the command line instead of the API: loses the queue and the history.
