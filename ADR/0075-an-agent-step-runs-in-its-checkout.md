# 0075. An agent step runs in its checkout

- Status: accepted
- Date: 2026-12-10
- Supersedes: none
- Superseded by: none

## Context

awf honoured `dir:` on a command step and silently ignored it on an agent step: the provider CLI ran in awf's own
working directory. A tool that resolves its project from the working directory then sees the wrong tree. opencode
loads the `AGENTS.md` and the skills of the directory it starts in, so the agent read awf's instructions instead of
the repository's. A server that indexes the working directory (`tower mcp` writes `<cwd>/.tower`) indexed awf's own
checkout.

Every dots prompt worked around this by naming the checkout path in full. That is slower and error-prone, and it never
fixes what the tool resolves on its own.

The fix is [awf-project/cli#448](https://github.com/awf-project/cli/issues/448), merged as
[PR 467](https://github.com/awf-project/cli/pull/467) at `35dee24` on 2026-12-09. The execution service resolves the
step's `dir` like a command step's (interpolation, `{{.env.*}}`, the AWF path variables) and hands it to the provider
as its working directory. `v0.13.1` does not contain it; the first release that does is later than `v0.13.1`.

## Decision

An agent step that works on a run's checkout declares `dir:` with that worktree:

| Workflow | Step | `dir:` |
| --- | --- | --- |
| `tend-repo` | `learn` | `{{.env.STATE_DIR}}/tend/{{.inputs.repo}}/work` |
| `fix-issue` children | `fix` | `{{.env.STATE_DIR}}/fix/{{.inputs.repo}}/issue-{{.inputs.issue}}/work` |
| `fix-ci` | `fix` | `{{.env.STATE_DIR}}/ci-fix/{{.inputs.repo}}/pr{{.inputs.pr}}/{{.inputs.sha}}/work` |
| `rebase-pr` | `resolve` | `{{.env.STATE_DIR}}/rebase-pr/{{.inputs.repo}}/pr{{.inputs.pr}}/work` |
| `reply-pr` | `reply` | `{{.env.STATE_DIR}}/replies/pr{{.inputs.pr}}/work` |
| `review-pr` | `review`, `address` | `{{.env.STATE_DIR}}/reviews/pr{{.inputs.pr}}-{{.inputs.sha}}/work` |

The step keeps naming the files it may write: `dir:` decides where the tool starts, not what it may touch.

No `dir:` where the checkout is optional or absent. A missing directory fails the step, and these prompts treat an
absent checkout as normal: `_classify-item` `analyse`, `ask-pr` `ask`. No `dir:` where the step only reads JSON of its
own (`file-upstream`, `_propose-links`) or has no per-run checkout (`research-turn`, `team-turn`, which the prompt
already tells to use full paths). `fix-advisory` `analyse` works on the real project checkout that `bin/where` names,
and that path is neither an input nor an interpolable output yet: giving it a `dir:` needs one shell step that prints
the path.

`dir:` interpolates `{{.env.STATE_DIR}}` and nothing else. awf renders templates with `missingkey=error`, so a host
without `STATE_DIR` fails the step instead of falling back to `/state`. Every unit and `compose.yaml` set it.

## Consequences

- The agent sees the repository: its `AGENTS.md`, its skills, and a `git status` that means the checkout it edits.
- Proven offline by `bin/test-e2e`. The opencode stub logs its working directory, and every `fix-issue` case asserts
  that the agent ran inside `state/fix/<repo>/issue-<n>/work`.
- `deploy/versions.env` still pins `v0.13.1`, which ignores `dir:` without failing. A newly provisioned server runs the
  workflows as before until the next release; the machines that run them today carry a build of `main`. Update the pin
  with the release, then install it by hand as for `v0.13.1`.
