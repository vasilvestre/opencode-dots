# Resuming a stopped run

A worker that stops gives its job back and the next claim starts the workflow again (ADR 0064, 0079). Without a
checkpoint that means the expensive agent work runs again. `bin/checkpoint` saves the worktree and a stage name
after the expensive step so the next run skips what already finished (ADR 0080).

## What a checkpoint is

A save writes two things and leaves the worktree alone:

- a commit snapshot of the worktree under a hidden ref in the clone's object store;
- `<run-dir>/checkpoint`, a manifest with `stage`, `base`, `snap` and `saved`.

A restore resets the worktree to the snapshot with HEAD at its base commit and the changes unstaged. Only shell
steps save and restore; an agent never writes the state.

## Where workflows save

| Workflow | Saved after | Resume goes to |
| --- | --- | --- |
| `fix-issue` | fix agent / retry decision / self review | `verify` / `route` / `review_next` |
| `review-pr` | review loop completes | `post` |
| `reply-pr` | reply agent / push | `push` / `post` |

`fetch` keeps the run directory and restores the snapshot when the manifest exists. The notify and release steps
clear the manifest once the result is posted; a failure keeps it so the next run can resume. The posting step in
`review-pr` and `reply-pr` writes a `posted` marker and skips a second post.

## Check it by hand

```bash
bin/checkpoint stage STATE_DIR/fix/OWNER/REPO/issue-N
bin/test-checkpoint
```

The workflow suites cover resume through `bin/test-e2e resume`.
