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

## From the dashboard (write only)

Settings, section Dot, card "GitHub tokens" (the owner only, through the tunnel for a server): type the
owner and the token, then Store. The dashboard asks GitHub whose token it is, refuses one GitHub refuses,
encrypts it with `systemd-creds` bound to the owner's name, and clears the field. The page lists owners and
whether each token still decrypts; there is no way to read a value back. On the command line:
`printf '%s' "$TOKEN" | bin/gh-tokens set OWNER`, `bin/gh-tokens list`, `bin/gh-tokens remove OWNER`
(ADR 0057). An encrypted token wins over a line of the map. The key belongs to the machine and the user: a copied
file or backup is safe, a shell as that user is not.

## Where it applies

- `gh` calls of workflows, `bin/tend`, `bin/publish-gate` and the tick tasks: the shim `bin/shim/gh`, first on the
  `PATH` of `dots-awf`, `dots-tick` and `dots-tend`. The owner comes from `-R`, an API path, a URL, `OWNER/REPO`, or
  the current checkout.
- `git` fetch and push: each workflow step that talks to a remote points git at a config of its own,
  `$STATE_DIR/gitconfig` (`GIT_CONFIG_GLOBAL`), and `gh auth setup-git` fills it under a lock with
  `bin/git-credential-dots`, which reads the owner from the repository path. A run never writes your
  `~/.gitconfig`. `bin/sync` runs on the host as you, so it keeps your own git config and helper.
- The watcher: `bin/awf-gh-run` runs one pass per mapped owner, with its token and its repositories, then one for the
  rest. When this machine is a worker of a remote server (`DOTS_WORKER_URL` in `~/.config/dots/worker.env` is not
  loopback), it skips the repositories in `~/.config/dots/served`, the ones that worker serves: the server's watcher
  dispatches them, and polling them here would dispatch every event twice and spend a second GitHub rate limit. A
  worker of a loopback queue still watches its repositories, and so does a repository the server does not serve.

Run `bin/test-gh-token` and `bin/test-awf-gh-run` to see each rule.

## Not covered

A command that names no repository and runs outside a checkout uses the default token. The pack repository
(`bin/pack`) is read with the token of its owner, so add that owner's line too.

## Acting as a person (`human` mode)

`DOTS_GH_MODE` in `~/.config/dots/pack.env` (or the environment) is `service` (the default: `GH_TOKEN` and the tokens above)
or `human` (ADR 0059): the dot acts with the `gh auth login` of the person who runs the machine, in every organization
they belong to, with the rights they hold. The `gh` shim and the git helper drop `GH_TOKEN` from the call, `bin/gh-token`
gives nothing, and `bin/publish-gate` treats an empty autonomy ceiling as `propose`, so a click stays the default; an
explicit `act` or `auto` in `repos.yaml` is kept. `bin/gh-mode` prints the mode and refuses any other value.

The mode is that of the process. The watcher's polling keeps the `.env` token; every workflow one `awf serve` runs shares
the machine's mode. The agent step can still call `gh` itself, which in this mode is the person's sign-in.

## An instance for a client: whose token

When you run the dot for someone else (a client, another company), do not give that instance your personal
`GH_TOKEN`. Your personal token spends your own rate limit next to your own work, everything the instance writes
appears under your account, and revoking it at the end of the engagement means touching your own login.

Give the instance an identity of its own instead:

1. **The client's own token.** The client's organisation creates it with the rights the dot needs, and you store it
   on the server with the encrypted store (`bin/gh-tokens set OWNER`, or the "GitHub tokens" card). The client
   revokes it without touching you, and the attribution is theirs.
2. **A machine account you dedicate to the instance.** Add it to the client's organisation with the rights the dot
   needs, log it in on the server, and set `DOTS_GH_MODE=human` so the dot acts as that account
   ([Acting as a person](#acting-as-a-person-human-mode)). A fine-grained token of that account in the map works
   the same way.
3. **A GitHub App.** Not built: ADR 0034 defers it until a team asks.

Put one token per client organisation in the map, as [Set it up](#set-it-up) says. A token that covers two clients
gives one client the rights of the other.

`identity` in `repos.yaml` still marks what the dot writes, whichever account it acts with ([identity.md](identity.md)).
The model quota is separate: [budget.md](budget.md) records the cost of each run, but it does not say whose card
paid.
