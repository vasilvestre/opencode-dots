# An extension

An extension is one folder per integration; the machine discovers it, nobody edits a
central list. The same folder shape works in the repository and in a private directory.
`bin/tick` reads `<name>/tick.tasks` from each folder of `DOTS_TICK_EXTENSIONS`
(default: `extensions/` in the repository, then `~/.config/dots/ext/`).

```text
extensions/mail/
  tick.tasks     the schedule, next to the code it runs
  env.example    the settings the extension reads, never a value
  bin/           its commands
  README.md      what it does and how to set it up
```

The rules:

- A script that only exists to be called by a tick line or a workflow step belongs
  here, not in `bin/`. `bin/` keeps the commands a human types (`run`, `tend`,
  `pause`, `configure`) and the wrappers of an external tool (`shim/`, `gh-token`).
- A `tick.tasks` line names one command and its timeout, nothing else. No `set -a;
  . env; set +a` in a task line; the extension loads its own settings.
- Settings and state go to `~/.config/dots/ext/<name>/` and `STATE_DIR/<name>/`, so
  `~/.config/dots/` stops collecting `.env` files from every integration.
- A task name must not collide with a name in `deploy/tick/<role>.tasks`: the role
  file wins when two files name the same task.
- Over 60 lines, or json shaping that earns tests, means a Go command in `cmd/`, not
  a longer script.

A private extension lives in `~/.config/dots/ext/<name>/` or untracked under
`extensions/`. Private names never reach git, and the discovery is the same.
