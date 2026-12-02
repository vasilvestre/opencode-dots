# One GitHub token per organization

A server has one `GH_TOKEN` (`.env`). A token limited to one organization cannot reach another, and client
projects sit in several. With a map of tokens, one server works on several organizations (ADR 0056). Without the
map nothing changes.

## Set it up

1. Create one token per organization, limited to what the dot needs there. Put each in a file only you can read
   (`chmod 600`). The dot never asks for the token and never prints it.
2. Write `~/.config/dots/gh-tokens`, one line per owner:

   ```
   example-org   ~/.config/dots/tokens/example-org
   acme          ~/.config/dots/tokens/acme
   ```

3. Check: `bin/gh-token acme >/dev/null && echo ok`. A file others can read is refused.

An owner with no line uses `GH_TOKEN`: keep it the narrowest token you have.

## Where it applies

- `gh` calls of workflows, `bin/tend`, `bin/publish-gate` and the tick tasks: the shim `bin/shim/gh`, first on the
  `PATH` of `dots-awf`, `dots-tick` and `dots-tend`. The owner comes from `-R`, an API path, a URL, `OWNER/REPO`, or
  the current checkout.
- `git` fetch and push: `gh auth setup-git` is followed by `bin/git-credential-dots`, which reads the owner from
  the repository path.
- The watcher: `bin/awf-gh-run` runs one pass per mapped owner, with its token and its repositories, then one for the
  rest.

Run `bin/test-gh-token` and `bin/test-awf-gh-run` to see each rule.

## Not covered

A command that names no repository and runs outside a checkout uses the default token. The pack repository
(`bin/pack`) is read with the token of its owner, so add that owner's line too.
