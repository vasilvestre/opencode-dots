# 0067. A pull request I authored is mine to push to

- Status: proposed
- Date: 2026-12-08
- Supersedes: 0015
- Superseded by: none

## Context

ADR 0015 made `/dots take` the door for a pull request opened by hand, and kept
the older proxy: `review-pr` pushes only on a `fix/*` branch whose body closes an
issue. It listed "allow every non-`main` branch of mine" as an alternative and
rejected it.

That proxy does not survive a normal workday. Branches are `feat/`, `chore/`,
`fix/`. A review of `feat/bap-13-book-offers` wrote four findings, ran a fix
round, and threw the edits away as "Proposed fix, not pushed", because the branch
carried no `fix/` prefix. `autonomy: act` did not help: autonomy is a ceiling on
what a run may do, not a right to write to a branch.

Meanwhile `reply-pr`, `fix-ci` and `rebase-pr` already push on any branch of mine
they find: they ask `bin/owns` and nothing else. Only `review-pr` added a second
test. Two rules for one question.

## Decision

We keep `bin/owns` as the only ownership test, and `review-pr` stops adding a
branch-name test on top of it. A pull request `bin/owns` grants is mine to push
to, whatever the branch is called and whether or not its body names a work item.
`/dots take` stays for the pull requests I did not author: it is the only way to
let the dot write to someone else's, and only from the base repository, never off
a `tend/` branch.

`/dots stop` becomes the brake it always should have been: a line written by me,
in the body or in a comment, refuses the push on my own pull request too. Without
it, the removal of the branch test would leave no way to say "not this one".

Merge is untouched. `automerge` still requires a `fix/*` branch or an active
`/dots take`, so a review of my `feat/` branch that ends on `merge` still ends in
a human merge.

## Consequences

- A review of any pull request of mine now fixes it, instead of handing back a
  patch. Fewer round trips, and the findings actually land.
- The dot can push on a branch I am still writing by hand. `/dots stop`, then a
  new commit, is how I hold it back. The risk ADR 0015 named is real and is now
  accepted, because the opposite cost was higher: a fix that never ships.
- `review-pr` and the three other workflows now answer the ownership question the
  same way, which makes an `owned` reason readable: it can no longer be
  "branch X is not a fix-issue branch".
- `fix-issue` keeps naming its branches `fix/<N>-<timestamp>`: that is a
  convention the `classify` steps read, not a permission test.
- An `owned` value is still written once, by `fetch`, and only read by `decide`,
  `post` and `push`.

## Alternatives

- **Require `/dots take` on every branch.** What ADR 0015 settled on, and the
  reason this record exists: it turns my own pull request into a two-step manual
  dance for a permission I already have.
- **Allow `fix/`, `feat/` and `chore/` prefixes.** Same problem one prefix later,
  and it moves the permission into a naming list that nothing else reads.
- **Ask for a confirmation on the first push to a branch.** Needs state across
  runs for a decision the operator can already express with `/dots stop`.
