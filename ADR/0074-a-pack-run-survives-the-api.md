# 0074. A pack run survives the API

- Status: accepted
- Date: 2026-12-09
- Supersedes: 0060
- Superseded by: none

## Context

[0060](0060-packs-wait-for-awf-serve.md) stopped the activation because `awf serve` carried no pack loader and no pack name
per run: the first `call_workflow` inside a pack failed through the API, and every pack workflow that calls a helper
(`fix-issue`, `review-pr`, `tend-repo`) failed there.

The fix is [awf-project/cli#464](https://github.com/awf-project/cli/issues/464), merged as
[PR 485](https://github.com/awf-project/cli/pull/485) on 2026-12-09 and released in `v0.13.1`. The server wires the pack
loader once, and the facade passes the pack name and the installation directory with the run, so a bare child call
resolves in the same installation as its parent, including after a resume.

Check on 2026-12-09 with the `v0.13.1` release binary, on a throwaway pack holding one workflow that calls `helper` bare,
then `tp/helper`:

```
POST /api/workflows/tp/main/run   -> completed
child helper run 1: PackName tp, PackDir .awf/workflow-packs/tp, output "helper-ran"
child helper run 2: PackName tp, PackDir .awf/workflow-packs/tp, output "helper-ran"
```

Both calls ran the helper from the pack, and both children name the parent run. That is the check 0060 asked for: a real
run through the API, to the end of the call, not a validation.

## Decision

Machines may set `DOTS_PACK`, and `repos.yaml` may set `settings.pack`. Every machine that runs a pack needs `awf` at
`v0.13.1` or above.

The check stays: after a machine is switched on, run one workflow that calls another through the API and read it to the
end. A workflow that passes `awf validate` proves nothing about `call_workflow`.

## Consequences

Easier: the private pack of a team can carry the tuned workflows and prompts again, and the engine updates without a merge.

Harder: a machine left on an older `awf` fails at the first `call_workflow`, and only a real API run shows it. The pack
tier of `prompts_dir` and `scripts_dir` resolution now applies to API runs, so a pack that relied on the global folders
must ship its own files.

## Alternatives

Running packs through the command line only: loses the queue, the history and the dashboard. Keeping the workflows in
this repository: forces a merge for every tuning, and gives up the private pack.
