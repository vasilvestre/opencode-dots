# An extension

An extension is one folder per integration; the machine discovers it, nobody edits a
central list. The same folder shape works in the repository, in `~/.config/dots/ext/` and
inside an installed workflow pack, so a team can ship its integrations with its private pack.

```text
extensions/jira/
  tick.tasks     the schedule, next to the code it runs
  env.example    the settings the extension reads, never a value
  bin/           its commands, each one callable through bin/ext
  README.md      what it does and how to set it up
```

The engine ships four public examples: `jira`, `sentry`, `advisory` and `weekly`. The private
packs carry `mail` (`extensions/mail/`) as an example of an extension that lives only in a pack.
Copy one as a starting point for an integration of your own.

## Where an extension lives

`bin/ext NAME COMMAND [ARGS...]` runs `bin/COMMAND` of extension `NAME`. It searches, in
order, the repository's `extensions/`, `~/.config/dots/ext/` (or `DOTS_EXT_DIRS`, colon
separated), then every installed pack's `extensions/` (`DOTS_PACK_DIR`, default
`~/.local/share/awf/workflow-packs`). A workflow step or a tick line calls `bin/ext`, never a
hard path, so the same step finds the extension on the host, in the image and in a pack.

`bin/tick` reads `<name>/tick.tasks` from the same three places. The role file
`deploy/tick/<role>.tasks` comes first and wins when two files name one task.

## The rules

- A script that only exists to be called by a tick line or a workflow step belongs
  here, not in `bin/`. `bin/` keeps the commands a human types (`run`, `tend`,
  `pause`, `configure`, `ext`) and the wrappers of an external tool (`shim/`, `gh-token`).
- A `tick.tasks` line names one command and its timeout, nothing else. No `set -a;
  . env; set +a` in a task line; the extension loads its own settings from
  `~/.config/dots/ext/<name>/env` (only when the variables are not already set).
- A tick line calls its own command as `bin/ext NAME COMMAND`, never a path.
- A command that needs the repository root finds it through `DOTS_HOME` or the caller's
  directory; it must also work when the extension sits in `~/.config/dots/ext/` or a pack.
- Settings and state go to `~/.config/dots/ext/<name>/` and `STATE_DIR/<name>/`, so
  `~/.config/dots/` stops collecting `.env` files from every integration.
- Over 60 lines, or json shaping that earns tests, means a Go command in `cmd/`, not
  a longer script.

## Installing a private extension

An extension you ship alone has a `manifest.yaml` (name, version, description) and a
`release.sh` that tags an archive plus `checksums.txt`, like a pack. `bin/ext new NAME`
writes that skeleton.

```bash
bin/ext new jira-dot              # manifest.yaml, bin/, tick.tasks, env.example, README.md, release.sh
./jira-dot/release.sh 1.0.0       # tag, archive, checksums, gh release
bin/ext install acme/jira-dot@1.0.0   # gh download with token, checksum check, into ~/.local/share/dots/ext
bin/ext list                      # NAME VERSION DIR
bin/ext remove jira-dot
```

`~/.config/dots/ext.env` lists what a machine installs: `DOTS_EXT_SRC="acme/jira-dot@1.0.0"`.
The tick task `ext-sync` installs an entry when its version changes, as `pack-sync` does for
a pack. `bin/ext` and `bin/tick` find installed extensions in `~/.local/share/dots/ext`
(`DOTS_EXT_HOME`), and the `awf` service mounts that folder and the installed packs read-only.
An extension is code delivered to a company, so it stays readable and copyable: the private
repository, updates and checksums are the control, not obfuscation. Secrets belong in
`~/.config/dots/ext/<name>/env` and never in the archive.

## In a pack

A pack folder may carry an `extensions/` folder next to `workflows/`, `prompts/` and `data/`.
`bin/pack install` already copies the whole folder, so installing the pack makes its
extensions visible to `bin/ext` and `bin/tick`; no second copy in `~/.config/dots/ext/`.
`bin/pack build` copies the engine's `extensions/` when it builds a pack from this repo.
The `awf` service mounts `~/.config/dots/ext` and the installed packs read-only, so a
workflow step in Docker reaches a private extension through `bin/ext`.

## A private extension

A private extension lives in `~/.config/dots/ext/<name>/`, untracked under `extensions/`, or
in a private pack. Private names never reach git, and the discovery is the same.
