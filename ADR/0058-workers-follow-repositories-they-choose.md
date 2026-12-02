# 0058. A worker follows the repositories its user chooses, within a ceiling the owner sets

- Status: proposed
- Date: 2026-12-02
- Supersedes: none
- Superseded by: none

## Context

A worker token ([0048](0048-workers-pull-jobs-from-a-queue.md)) lists its repositories when it is issued. A repository
added to the server afterwards reaches no worker until the owner issues a new token, and a developer who already has a
clone of it cannot tell the dot to use it. The `login` of a token is a label: GitHub is never asked what that person may
do. [0046](0046-the-visitor-brings-their-own-token.md) set the rule that the server never holds a user's token.

## Decision

We split the choice in two. The owner of the server sets a **ceiling** on the token, a list of repositories that may
hold patterns (`example-org/*`). The user of the worker chooses, inside the ceiling, **which repositories this worker
follows**, and the worker claims jobs only for those.

- The server answers a worker, on the worker listener and with its token, with the repositories the dot knows inside the
  ceiling (names only). Nothing outside the ceiling is listed, so nothing outside it is learnt.
- The worker keeps its choice in `~/.config/dots/worker-repos`: followed, declined or pending, per repository. It
  never writes to the token. A repository that is not followed is not claimed, so another worker takes the job.
- A repository new to the ceiling is **pending**, and the local dashboard asks: "New repository `example-org/x`: you can
  push to it. Follow it?" (`ask`, the default). A setting `auto` follows it by itself when the check passes.
- The check asks GitHub for the permission on the repository (pull for a review, push for a fix), through the same `gh`
  shim that will do the work, so it answers with the identity that will run the job: the machine's tokens in `service`
  mode, the person's own sign-in in `human` mode ([0059](0059-github-identity-service-or-human.md)). Followed
  repositories are checked again from time to time; a permission lost stops the claims.
- A button, "Follow a new repository", lists what the ceiling offers and the worker does not follow yet, with where a
  clone already lives on this machine (`bin/where`), so a project already on disk is found and chosen in one click.
- A Mercure update on a topic shared by the workers of a dot (the repository name only) wakes the worker when a
  repository is added. It decides nothing: the worker asks the server and GitHub again.

## Consequences

Easier: a new repository of an organization reaches the people who work on it without a new token; a developer finds
the projects their machine could serve, with the clone it already has.

Harder: the ceiling is the owner's to widen, so a repository outside it needs a new token. The server has no say on
who follows what inside the ceiling: it trusts the token's ceiling, not the worker's word, and GitHub's answer, read on
the user's machine, is the second filter. Two workers can follow the same repository, as today.

Rules out: a worker that raises its own ceiling, and a server that checks a user's rights with a token the user gave it.

## Alternatives

A worker that asks the server to add a repository to its token: the server would have to believe the request, and its
own token can check a person only where the dot can push ([0046](0046-the-visitor-brings-their-own-token.md)). The owner
approving each new repository before a worker may see it: safer, and a chore for every repository; the ceiling already
holds that decision at the level of an organization.
