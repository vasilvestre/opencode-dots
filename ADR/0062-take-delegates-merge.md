# 0062. /dots take also delegates the merge

- Status: accepted
- Date: 2026-12-03
- Supersedes: none
- Superseded by: none

Relates to [0015](0015-dots-take-delegation.md). It reverses one line of it ("Merge
is not delegated") and nothing else.

## Context

`automerge` required a `fix/*` branch with `Closes #N`. A pull request I opened by
hand (`feat/`, `chore/`), delegated with `/dots take`, was fixed and pushed by the
dot and then waited for me to click merge, although I had already said the dot may
act on it.

## Decision

We let the owner's `/dots take` grant the merge too. `fetch` writes `delegated`
next to `owned` when the take path made the branch mine; `automerge` then skips the
`fix/*` and `Closes #N` tests, and passes `GATE_MERGE_SCOPE=all` to `bin/publish-gate`
for that run (the author is already proven to be me, so the dot-marker test adds
nothing). Everything else stays: a ceiling of `auto`, a `merge` verdict, green or
absent checks, an unmoved head, the budget and the sandbox. No `/dots take`, or a
later `/dots stop`, leaves the old rule.

## Consequences

A hand-written pull request merges itself once I write `/dots take` and the review
says merge, at `auto`. Below `auto` nothing changes. Never on a fork or a `tend/`
branch, as before.

## Alternatives

A per-repository key for the scope: more surface for one sentence of intent.
`GATE_MERGE_SCOPE=all` globally: widens the merge to every author's pull request.
