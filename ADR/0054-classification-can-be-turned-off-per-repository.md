# 0054. Classification can be turned off for a repository

- Status: accepted
- Date: 2026-11-29
- Supersedes: none
- Superseded by: none

## Context

[0040](0040-classification-and-autonomy-ceiling.md) rates each item 1, 2 or 3 and holds level 3 for a
person, at every ceiling. That policy was asked for on client repositories. On the owner's own
repositories it blocks the dot without protecting anyone: a personal dot at `autonomy: auto`
still posted nothing on a pull request whose issue was rated 3, and the only way out was to read
the note on the server.

## Decision

We add a `classify` key per repository, `on` (default) or `off`. With `off`, `fix-issue` and
`review-pr` do not rate the item and the gate receives no class, which it already reads as "only
the ceiling counts". The ceiling, the breaker, the sandbox and the pause still apply. `off` is
refused under trust `client` and `strict`, like `auto` and `silent`.

## Consequences

Easier: a personal repository at `auto` acts on its own pull requests without a diagnosis step.

Harder: nothing rates the risk of an item there, so a wrong fix is stopped only by the ceiling,
the sandbox and review. A repository that turns it off accepts that.

0040 stays as it is: `on` is unchanged.

## Alternatives

A lower class for personal repositories: still a model call and still a hold in doubt.
Raising the ceiling instead: `act` and `auto` both hold class 3, so it changes nothing.
