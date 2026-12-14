# Repositories the dots stack manages

Some of your repositories are worked by the `opencode-dots` stack
(`~/projects/perso/opencode-dots`): `awf` workflows review PRs, answer comments,
fix issues and tend repositories once a day.

**The list lives in that project, never in this file.** Two files decide it:

- `~/projects/perso/opencode-dots/tend.list`: `owner/repo auto_merge`, read by
  `bin/tend`
- `~/projects/perso/opencode-dots/repos.map`: `owner/repo=/absolute/checkout`,
  read by the review and fix workflows

## Before you write code in a repository

Resolve the identity from the remote, then check both files:

```bash
repo=$(git remote get-url origin | sed -n 's#.*github.com[:/]\([^/]*/[^/]*\)\.git#\1#p')
grep -qx "$repo" <(awk '!/^#/ && NF {print $1$2}' ~/projects/perso/opencode-dots/tend.list) &&
  echo managed || echo not managed
grep -E "^$repo=" ~/projects/perso/opencode-dots/repos.map
```

## When the repository is managed

Do not implement by default. Hand the work to the stack, then report what ran:

| The task | Dispatch |
| --- | --- |
| Fix an issue | `workflows/fix-issue.yaml` |
| Review a PR | `workflows/review-pr.yaml` |
| Answer review comments | `workflows/reply-pr.yaml` |
| Routine pass over the repo | `bin/tend` |

Open or reuse an issue first when the request has no issue, so the run has a
record. Then report the run and its result instead of doing the edit yourself.

Implement inline only when the user asks for it, or when the workflow cannot do
the job (a change outside a pull request, a release, a config file). Say which
case applies in one line before you start editing.

A repository that is managed but untouched stays inert: being listed is not
permission to push, build or open pull requests on it.
