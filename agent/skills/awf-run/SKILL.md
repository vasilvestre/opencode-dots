---
name: awf-run
description: Use when asked to review or reply to a pull request, fix an issue or the CI, or to run a dots workflow. Starts the workflow that owns the cadence instead of doing the work by hand, then reads the run with `dots`.
---

# Run a workflow instead of imitating it

A workflow holds the steps, the publish gate and the autonomy ceiling. Doing the same work
in a conversation loses the gate and leaves no record. Start the workflow, then read what
the run did.

## Which workflow

| The person asks | Workflow | Inputs |
| --- | --- | --- |
| review this pull request | `review-pr` | `repo`, `pr` |
| answer the review comments | `reply-pr` | `repo`, `pr` |
| fix this issue | `fix-issue` | `repo`, `issue` |
| repair the failing checks | `fix-ci` | `repo`, `pr` |
| the daily pass on a repository | `tend-repo` | `repo` |

Give `repo` and `pr` (or `issue`): `bin/run` fills `sha` from GitHub. Every other input
(`autonomy`, `identity`, `model`, `sandbox`, `dry_run`) takes the workflow's default.
Pass one only when the person asks for it.

## Start it

```bash
bin/run review-pr repo=owner/repo pr=123 --follow
```

- It prints `workflow id`. Without `--follow`, read the run with `bin/dots`.
- `--here` fills `repo`, `pr` and `sha` from the current branch's pull request, so `bin/run review-pr --here` runs from the checkout.
- Without `repo`, `bin/run` reads it from the checkout it runs in. Copy the call by its absolute path; never `cd` into another repository first.
- It exits non-zero when awf refuses the run: 404 unknown workflow, 422 bad input.
- The emergency stop (`bin/pause`) and the daily budget still apply. The workflow refuses
  a stopped repository; `bin/run` only dispatches.

## Read the run

```bash
bin/dots show last        # steps, first failure, its last events
bin/dots logs last --tail 40
bin/dots session last     # tool calls, tokens, silences of the agent steps
```

Report the first failing step and its error. The step that wraps it fails after and only
echoes the inner error.

## Do not

- Do not chain workflows by hand (review, then fix, then reply). If the order is stable, it
  belongs in a workflow `body:`.
- Do not copy a workflow's prompt into the conversation. Edit `prompts/*.md`; the step reads
  the file.
- Do not start a run to answer a question about code. Read the code.
- The dashboard offers the same start as a button on each issue and pull request. When a
  person is already on the page, they can click it.
