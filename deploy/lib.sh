# Helpers shared by the deploy scripts. Source it; it sets no options of its own.

log() { printf 'deploy: %s\n' "$*"; }
warn() { printf 'deploy: warning: %s\n' "$*" >&2; }
die() { printf 'deploy: %s\n' "$*" >&2; exit 1; }

# True when a systemd user manager is reachable. In a container or a plain chroot it
# is not, and the scripts then write the files and skip the enabling.
have_systemd_user() {
  [ -d /run/systemd/system ] && command -v systemctl >/dev/null 2>&1 &&
    systemctl --user show-environment >/dev/null 2>&1
}

# Merges the tower MCP entry into an opencode config (plain JSON) and touches no other
# key. It is shared by mcp.sh, which ships it to the server with `declare -f`, and by
# user.sh, so the two cannot drift. It needs only bash and jq, and prints "changed" or
# "unchanged". Returns 2 when the file does not parse as plain JSON (a JSONC file with
# comments, say: it is never guessed at), 3 when jq cannot merge. A changed file keeps
# the previous one as <file>.bak-<timestamp>; the new one is validated, then renamed in.
merge_tower_mcp() { # merge_tower_mcp <config file>
  local f=$1 tmp bak want='{"type":"local","command":["tower","mcp"],"enabled":true}'
  if [ -e "$f" ]; then
    jq -e . "$f" >/dev/null 2>&1 || return 2
    if [ "$(jq -c --argjson w "$want" '.mcp.tower == $w' "$f" 2>/dev/null)" = true ]; then
      echo unchanged
      return 0
    fi
  fi
  tmp=$(mktemp "$f.XXXXXX") || return 3
  if [ -e "$f" ]; then
    jq --argjson w "$want" '.mcp.tower = $w' "$f" >"$tmp" 2>/dev/null
  else
    jq -n --argjson w "$want" '{mcp: {tower: $w}}' >"$tmp" 2>/dev/null
  fi || { rm -f "$tmp"; return 3; }
  jq -e '.mcp.tower.command[0] == "tower"' "$tmp" >/dev/null 2>&1 || { rm -f "$tmp"; return 3; }
  if [ -e "$f" ]; then
    bak="$f.bak-$(date +%Y%m%d%H%M%S)"
    cp -p "$f" "$bak"
    chmod --reference="$f" "$tmp" 2>/dev/null || true
  fi
  mv -f "$tmp" "$f"
  echo changed
}

# Asks the running opencode server whether it started the tower MCP, and prints the
# line it answers with. The config entry alone proves nothing: opencode spawns
# `tower mcp` with the PATH it inherited, so a unit without ~/.local/bin keeps a
# configured MCP that never starts ("failed: NotFound"). Returns 0 when tower is not
# configured (nothing to check) or when the server reports it connected, 1 when the
# server did not start tower, 2 when the config cannot be read (a JSONC file with a //
# comment): a check that cannot run refuses rather than passing. Shared by mcp.sh and
# `declare -f`, like merge_tower_mcp.
verify_tower_mcp() { # verify_tower_mcp <opencode binary> <config file>
  local bin=$1 conf=$2 line
  [ -e "$conf" ] || return 0
  if jq -e '.mcp.tower.enabled == true' "$conf" >/dev/null 2>&1; then
    : # tower is configured: ask the server below
  elif jq -e . "$conf" >/dev/null 2>&1; then
    return 0 # plain JSON without tower: nothing to check
  else
    echo "cannot read the config at $conf (a // comment?): tower was not checked"
    return 2
  fi
  [ -x "$bin" ] || {
    echo "no opencode at $bin"
    return 1
  }
  # The server spawns its MCP servers after it is up: `mcp list` may not name tower on
  # the first ask. Wait for it, as start_services waits for service.json.
  local i
  for i in $(seq 1 30); do
    line=$("$bin" mcp list 2>&1 | grep -E '(^|[[:space:]])tower[[:space:]]+(connected|failed)' | head -n 1) || true
    [ -n "$line" ] && break
    sleep 1
  done
  if [ -z "$line" ]; then
    echo "opencode mcp list did not name tower"
    return 1
  fi
  printf '%s\n' "$line"
  case $line in *connected*) return 0 ;; *) return 1 ;; esac
}

# The machine's architecture as the release archives of awf name it.
awf_arch() {
  case "$(uname -m)" in
    x86_64) echo amd64 ;;
    aarch64 | arm64) echo arm64 ;;
    *) die "unsupported architecture: $(uname -m)" ;;
  esac
}
