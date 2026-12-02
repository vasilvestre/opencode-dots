# 0057. GitHub tokens are written from the dashboard, encrypted, and never read back

- Status: accepted
- Date: 2026-12-02
- Supersedes: none
- Superseded by: none

## Context

[0056](0056-one-github-token-per-owner.md) reads a token per owner from files that the owner of the machine
creates by hand. An administrator should be able to add or replace a token from the dashboard, and the token
must not sit in the clear on the disk or come back out of the system.

## Decision

We add `bin/gh-tokens` (`set`, `remove`, `list`) and an owner-only dashboard endpoint, `/api/gh-tokens`
(`PUT`, `DELETE`, and a `GET` that lists owners). A token is encrypted with `systemd-creds --user`, bound to its
owner's name, and written to `~/.config/dots/gh-tokens.d/OWNER.cred` with mode 600. `bin/gh-token` decrypts
it when a run needs it and reads the encrypted file before the map of 0056. There is no read: no command and
no endpoint returns a value; a listing gives the owner, where the token is kept and whether it still decrypts.
The dashboard asks GitHub once whose token it is before storing it, and refuses a token GitHub refuses or a
check that cannot run. The token travels in the request body and on the standard input of `bin/gh-tokens`,
never in a command line, a log or the audit row, which names the owner only.

## Consequences

Easier: an administrator rotates a client's token from the browser, over the owner's tunnel, without a shell on
the server.

Harder: the encryption key belongs to the machine (and the user), so it protects a copied file, a backup or a
repository, not a person who has a shell as that user: that person can run a workflow, which runs `gh` with the
token. A machine whose `systemd-creds` cannot encrypt refuses to store the token. A token set in the dashboard
exists on that server only; a worker keeps its own.

## Alternatives

A password manager or a vault service: stronger and shareable, one more service to run. `age` or `gpg` with a key
file next to the data: same protection as `systemd-creds`, with a key to manage by hand. A readable field with a
"show" button: rejected, a value that can be shown can be taken.
