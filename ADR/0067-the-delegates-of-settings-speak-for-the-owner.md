# 0067. The delegates of settings speak for the owner

- Status: proposed
- Date: 2026-12-14
- Supersedes: 0015
- Superseded by: none

Relates to [0062](0062-take-delegates-merge.md), which gave the owner's
`/dots take` the merge. This record replaces the ownership rule of
[0015](0015-dots-take-delegation.md): it says who counts as the owner.

## Context

`review-pr` read `me=$(gh api user --jq .login)`, the identity of the token, and
used it twice in `fetch`: to keep only the `/dots take` and `/dots stop` lines
written by `me`, and to hand `bin/owns` the login whose branches are the dot's.

With one account that is the owner. With a token of a dedicated bot account
(ADR 0056, one token per organization) it is the bot, so both tests fail on the
owner's own work: the owner's `/dots take` reads as another author's text and
`owned` says "not my branch to fix". The owner then has no way to delegate to a
bot token, which is the reason to run one.

Who may trigger the run is settled by the same list, outside the workflow: the
generated `command` rule carries `only_authors`, so a `/dots take` from another
login never starts a run. This record is about the run.

## Decision

`settings.delegates` is a list of GitHub logins, empty by default. `bin/repos`
writes it as the `delegates` input of every generated `review-pr` rule, joined by
commas, and adds a `command` rule with `on: [command]` and the same logins as
`only_authors`, so a `/dots take` starts a review only in a delegate's name. Given
an empty list it writes neither, so an installation that never set it generates
the same file as before.

`review-pr` takes an optional `delegates` input. When it is set, `fetch` uses its
logins in place of the token's login for both tests: a command line counts when a
delegate wrote it, and `bin/owns` accepts a list of logins, so a branch is the
dot's when a delegate authored it and the head repository is the base repository
or one of the delegates' forks. When the input is empty, both fall back to the
token's login and a run behaves as before.

`push` still commits as the token's identity, and `notify` still names the token:
the bot stays the author of the commit, the person stays the owner of the work.

The check is exact and local: a line that is exactly `/dots take` or
`/dots stop`, written by a delegate, which is the rule ADR 0015 already set.
Free text that mentions the dot stays data; no mention becomes a command.

## Consequences

A bot token with `delegates: [me]` reads my `/dots take` on my own pull request,
sets `owned=ok` and pushes. A `/dots take` from a login outside the list is
ignored, and `owned` says so. A repository with no `delegates` setting generates
a byte-identical `awf-gh.yaml`.

A wrong login in the list is refused when `repos.yaml` is generated, and one that
does not exist forgets the owner silently: the run says `delegates` and the
refusal, so the log names the cause.

`bin/owns` keeps its single-login behaviour for `fix-ci`, `reply-pr` and
`rebase-pr`, which still pass the token's login.

## Alternatives

Reading `@dots` mentions as commands: it makes untrusted text an instruction.
Trusting `headRepositoryOwner`: an organization owns a branch a delegate wrote, so
the owner's name says nothing (ADR 0015).
