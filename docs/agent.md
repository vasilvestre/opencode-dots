# The agent configuration



`agent/` is mounted as the container's opencode config root, so the bot's
instructions, agents and skills are versioned here and never mixed with your
personal `~/.config/opencode`.

- `agent/AGENTS.md`: the standing rules.
- `agent/agents/assistant.md`: the agent, its model and its permissions.

This mount applies to `opencode=docker`. With `opencode=local`, the agent uses
your own `~/.config/opencode` and its default agent instead.

## Where the sessions live

The agent runs where the dot runs, not in your editor. On a server made by
`deploy/`, one opencode server runs for the user that owns the checkout
(`dots`), as `dots-opencode.service`, and every awf step talks to it. The
transcripts of every repository on that machine sit in the same place:

| What | Path |
| --- | --- |
| the database | `~/.local/share/opencode/opencode.db` |
| the binary | `~/.opencode/bin/opencode` |
| the log | `~/.local/share/opencode/log/opencode.log` |

The binary is not on `PATH` outside a login shell, so call it by its full path
when you read the sessions by hand.

A session records the directory it was opened in, and that directory is
`STATE_DIR` (`~/dots/state` with the default `DOTS_HOME`), not the repository:
the workflow changes directory inside its steps. `opencode session list` shows
the sessions of the current directory only.

```bash
# As the user that runs the service.
ssh dots@server
cd ~/dots/state
~/.opencode/bin/opencode session list -n 20
# --sanitize strips secrets; mktemp makes the file (mode 600), so no other
# local user can read it or redirect it through a symlink in /tmp.
tmp=$(mktemp)
~/.opencode/bin/opencode session export --sanitize <session-id> > "$tmp"
echo "$tmp"
~/.opencode/bin/opencode --session <session-id>   # -c resumes the last one

# When you log in as another user, switch with -H: without it HOME stays yours
# and opencode opens the wrong database.
sudo -H -u dots bash -lc 'cd ~/dots/state && ~/.opencode/bin/opencode session list -n 20'
```

Sessions stay on the machine that ran them. A worker keeps its own database,
and the server does not read it. The dashboard shows the same runs with their
live log, without a shell ([dashboard.md](dashboard.md)).
