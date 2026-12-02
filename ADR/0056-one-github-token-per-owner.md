# 0056. One GitHub token per owner on a server

- Status: accepted
- Date: 2026-12-02
- Supersedes: none
- Superseded by: none

## Context

A server reads one `GH_TOKEN` from its `.env`. A token limited to one organization cannot reach the
repositories of another, and the client projects of a team live in several organizations. The other choices
were a server per client ([0029](0029-independent-servers-and-contexts.md)) or a GitHub App per client; the
owner chose several tokens on one server.

## Decision

We keep the machine's `GH_TOKEN` as the default and add a map, `~/.config/dots/gh-tokens`: one line per owner,
`OWNER /path/to/a/token/file`. The token is never in the map, and a token file that others can read is refused.
`bin/gh-token OWNER` prints the token or fails. Three places use it, all falling back to the default:
a `gh` shim (`bin/shim/gh`, first on the `PATH` of awf, tick and tend) picks the token from the owner named by
`-R`, an API path, a URL, `OWNER/REPO` or the current checkout; `gh auth setup-git` points git at
`bin/git-credential-dots` with `useHttpPath`, so a push uses the owner's token; and `bin/awf-gh-run` watches
each mapped owner in its own pass, with its token and only its repositories.

## Consequences

Easier: one server serves clients of several organizations, each with a token that sees only that
organization. Nothing changes for a machine with no map.

Harder: the owner is read from the command line, so a call that names no repository and runs outside a
checkout uses the default token. An owner without a line also uses the default, which may reach more than the
owner needs: the default token should be the narrowest one. A new `gh` call that hides its repository from the
command line gets the default token.

## Alternatives

A server per client: the strongest separation, one more machine each, and the pack and the workers already
allow it. A GitHub App per client: short tokens made on demand and no stored secret, but it needs an app, a key
and a token service, which is longer to build.
