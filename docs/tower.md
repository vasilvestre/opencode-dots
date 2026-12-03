# Tower (agent memory MCP)



Tower indexes a workspace in a daemon and exposes it to agents over MCP, plus a
durable agent-memory store. Since v0.1.2 the Linux release tarballs carry the
binary and its extensions, so install from a release with `bin/tower update`
below. To build from source instead:

```bash
git clone https://github.com/awf-project/tower /tmp/tower-src
cd /tmp/tower-src
make install                 # tower -> ~/.local/bin
make install-extensions GLOBAL=1
```

The `agent_memory` extension gets storage access only when its binary sits next
to `tower`, and `make install` does not copy it yet (PR awf-project/tower#100).
Until that lands, link it:

```bash
ln -sfn ~/.local/share/tower/extensions/agent_memory/agent_memory_extension \
  ~/.local/bin/agent_memory_extension
```

Then declare `tower mcp` in `~/.config/opencode/opencode.jsonc` under
`mcp.servers`. With `DOT_OPENCODE=local` that is enough: the opencode server
runs on the host, so it finds `tower` on `PATH`. `tower init` in a repository
scaffolds `.towerignore` and `.tower/config.toml`; without `tower init` the
daemon warns and indexes every non-hidden file.

On a server, opencode runs as a systemd user unit and gets the unit's `PATH`,
not your shell's. `systemd/dots-opencode.service` puts `~/.local/bin` on it,
because `tower` lives there. A unit without that line keeps a tower MCP that is
configured and never starts; opencode reports it as `failed: NotFound:
ChildProcess.spawn (tower mcp)` and keeps running. Reinstall the units after
changing that file:

```bash
bin/dots-units install --role server --prune
systemctl --user restart dots-opencode.service
```

The deploy checks the result, not the config. `deploy/types/local/mcp.sh` and
`deploy/types/local/user.sh` run `opencode mcp list` on the server and stop
with the server's own line when tower is configured but not connected. By hand:

```bash
ssh dots@server '~/.opencode/bin/opencode mcp list'
# ✓ tower      connected
```

The image build keeps `WITH_TOWER=0` by default. It reads the tower version and
both architecture checksums from `deploy/versions.env` and verifies the release
tarball before installing it, so a mismatch fails the build. Since v0.1.2 the
tarball carries the binary and its extensions, so `WITH_TOWER=1` yields a
working tower. The default stays off because tower is a bonus, never a
requirement: the workflows write their own memory of a thread to
`state/replies/pr<N>/worklog.md` and `state/fix/<repo>/issue-<N>/worklog.md`,
and the agent reads and rewrites that file on every run. When tower memory is
reachable, the same agent also stores one `session_summary` record per run with
the pull request or issue number as provenance.

## Update and monitor

Releases since v0.1.2 carry the binary and the extensions, so an installed
tower updates from the official tarball. `bin/tower` does that check and
install.

| Command | What it does |
| --- | --- |
| `bin/tower version` | prints the installed version, and exits 2 when tower is missing |
| `bin/tower check` | compares the installed version with the latest GitHub release |
| `bin/tower update` | downloads, verifies and installs the latest release |

`check` reads the latest release of `awf-project/tower` from the GitHub API and
compares it with `tower -V`. It exits 0 when the installed version is current,
1 when a newer release exists, and 2 when it cannot tell. It sends `GH_TOKEN`
when one is set (environment, then `.env`) and needs no token for a public
repository.

`check` writes one JSON object to `$STATE_DIR/tower.json` with `installed`,
`latest`, `checked_at` (RFC 3339, UTC) and, when the release lists it, `asset`.
The write is atomic. A failed check keeps the previous values and adds `error`,
so a reader still sees the last known versions; `cmd/health` still warns when
those versions show an outdated install.

`update` accepts `x86_64` and `aarch64` and refuses any other architecture. It
downloads `tower-<tag>-<arch>-unknown-linux-gnu.tar.gz` and the matching
`.sha256`, then verifies the checksum with `sha256sum -c`. A mismatch stops the
install. Both files come from the same release over the same channel, so the
checksum catches a corrupt or truncated download, not a substituted release.
On success it keeps the previous binary as `tower.<version>.bak` and
the previous extensions as `extensions.bak-<version>`, installs the new
extensions under `~/.local/share/tower/extensions`, and refreshes the
`agent_memory_extension` symlink next to the binary. It then asks the daemon to
shut down and restarts the active opencode unit (`dots-opencode.service` or
`opencode.service`).

Flags:

- `--force` installs even when the installed version is current.
- `--dry-run` prints the plan and changes nothing.
- `--no-restart` skips the restart of the active opencode unit.

`bin/tick` runs `bin/tower check` once a day (`tower` in
`deploy/tick/*.tasks`). `cmd/health` reads `tower.json` and warns when the
installed version is behind. The health check never touches the network.
