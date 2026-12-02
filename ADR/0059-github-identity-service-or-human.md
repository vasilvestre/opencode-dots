# 0059. A machine acts with a service token or as the person who runs it

- Status: accepted
- Date: 2026-12-02
- Supersedes: none
- Superseded by: none

## Context

[0056](0056-one-github-token-per-owner.md) and [0057](0057-tokens-are-written-encrypted-and-never-read.md) give a
server one token per owner. That fits a server: the owner of the dot chooses what each token may reach. It does not fit
a worker on a developer's workstation, which acts for a real person who already has rights in several organizations.
A token per developer and per organization would be created, renewed and revoked by hand for every one of them, and it
would still say less than the person's own sign-in. On a personal dot, the `GH_TOKEN` of the `.env` reaches every
repository of one account, whoever runs the worker.

## Decision

We add a setting per machine, `DOTS_GH_MODE`, read from `~/.config/dots/pack.env` or the environment, with two values.

- `service` (the default, and today's behaviour): the machine's `GH_TOKEN`, and the per-owner tokens of 0056.
- `human`: the dot acts with the `gh auth login` of the person who runs the machine. `bin/shim/gh` and
  `bin/git-credential-dots` remove `GH_TOKEN` and `GITHUB_TOKEN` from the environment of the call, so `gh` uses its own
  sign-in, which covers every organization the person belongs to with the rights they hold. The owner map and the
  encrypted tokens are not read. A permission lost on GitHub is lost for the dot at once, with nothing to revoke.

In `human` mode the autonomy ceiling of a repository is at most `propose` unless the person raises it for that
repository: what the dot publishes goes out under a real name, so a click stays the default. The check that
[0058](0058-workers-follow-repositories-they-choose.md) makes before a repository is followed runs through the same shim,
so it answers with the identity that will do the work.

The mode belongs to the environment of a process. The watcher's own polling (`awf-gh`, which sets `GH_TOKEN` itself) keeps
its token. Every workflow that one `awf serve` runs, whoever queued it, shares that machine's mode: a machine that must
act as the owner for some jobs and as a service for others needs two `awf serve`, which this record does not set up.

## Consequences

Easier: no token to create per developer or per organization; the worker has exactly the person's rights and loses them
when they do. The check for a repository and the work on it use one identity.

Harder: commits, pull requests and comments carry the person's name (the signature of `dot-sign` still says the text
came from the dot). A step that runs `gh` can do whatever the person can. The agent step already inherits the
environment, and it can call `gh` itself: in `human` mode that is the person's sign-in, which is wider than a scoped
token. The shell steps own every effect (0002), and a `gh` the agent cannot reach is the next step; this record does not
claim it.

Rules out: a shared token for people's workers, and a server that learns a person's token.

## Alternatives

A token per developer and organization: the most separated, and a chore that scales with the team. A GitHub App
installed by each organization: short tokens made on demand and no stored secret, but it acts as the app, not as the
person, and needs a service to mint tokens. Reading the keyring token and passing it as `GH_TOKEN`: the same rights as
`human`, but the secret then sits in the environment of every step.
