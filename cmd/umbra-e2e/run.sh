#!/usr/bin/env bash
# run.sh — one e2e run, inside a fresh container, as root (cmd/umbra-e2e; setup v2 §8).
# Installs Umbra from the release mounted at /umbra/dist with install.sh, then runs
# `umbra setup` with /umbra/manifests/$PROFILE.json and writes its JSON report to
# /umbra/out/$NAME.json (its stderr to $NAME.err). The report is what is measured: only the
# setup's timed stages count, not what this script does first.
# It exits 0 whenever setup ran, even when setup failed: the report says so. A non-zero exit
# means the run itself broke (the harness then records an environment error).
# Setup runs from root: the user stage creates the person (umbra) and hands the rest to them.
# Afterwards the person's environment is checked as that user in a login shell, and the findings
# go to /umbra/out/$NAME.checks.json. The harness passes TOOLS (the commands the manifest
# installs, space-separated) and AGENTS (1 when the manifest has the Orchestrator).
set -euo pipefail
: "${PROFILE:?}" "${NAME:?}" "${TOOLS:?}" "${AGENTS:?}"

# Outside the clock: what install.sh needs (curl, CA certificates, tar, gzip). The WSL images
# ship them; some container images do not.
need=()
command -v curl >/dev/null || need+=(curl)
command -v tar >/dev/null || need+=(tar)
command -v gzip >/dev/null || need+=(gzip)
[ -e /etc/ssl/certs/ca-certificates.crt ] || [ -e /etc/pki/tls/certs/ca-bundle.crt ] || need+=(ca-certificates)
if [ ${#need[@]} -gt 0 ]; then
  if command -v apt-get >/dev/null; then
    apt-get update -qq && DEBIAN_FRONTEND=noninteractive apt-get install -y -qq --no-install-recommends "${need[@]}" >/dev/null
  elif command -v dnf >/dev/null; then
    dnf install -y -q "${need[@]}" >/dev/null
  elif command -v pacman >/dev/null; then
    pacman -Syu --noconfirm --needed "${need[@]}" >/dev/null
  fi
fi

# The person's own instruction files, there before setup: it must keep them (a copy of /etc/skel
# is what a new user starts from).
mkdir -p /etc/skel/.claude /etc/skel/.config/opencode
printf '# person\nkeep-this-line\n' >/etc/skel/.claude/CLAUDE.md
printf '# person\nkeep-this-line\n' >/etc/skel/.config/opencode/AGENTS.md

export HOME=/root
UMBRA_RELEASE_URL=file:///umbra/dist bash /umbra/install.sh version
# The password goes through stdin only, never argv or the environment.
printf 'e2e-pass\n' | "$HOME/.local/bin/umbra" setup --manifest "/umbra/manifests/$PROFILE.json" --mode personal \
  --password-stdin --json >"/umbra/out/$NAME.json" 2>"/umbra/out/$NAME.err" || true

# The checks run as the person in their chosen login shell, so mise's shims and ~/.local/bin are
# on PATH as at a real login. The script captures stdout's last line as JSON; root captures it, so
# there is no shared directory. An empty capture leaves no file: the harness then reports that the
# checks did not run, and the checks' stderr is in $NAME.checks.err.
want_shell="${SHELL:-fish}"
if getent passwd umbra >/dev/null; then
  user_shell=$(getent passwd umbra | cut -d: -f7)
  missing=""
  if [ "$(basename "$user_shell")" = "fish" ]; then
    tool_probe="for t in $TOOLS; type -q \$t; or echo \$t; end"
    while IFS= read -r t; do
      [ -n "$t" ] && missing="$missing\"$t\","
    done < <(runuser -u umbra -- env -i HOME=/home/umbra USER=umbra LOGNAME=umbra PATH=/usr/local/bin:/usr/bin:/bin \
      "$user_shell" -lic "$tool_probe" </dev/null 2>>"/umbra/out/$NAME.checks.err" || true)
  else
    tool_probe="for t in $TOOLS; do command -v \$t >/dev/null 2>&1 || echo \$t; done"
    while IFS= read -r t; do
      [ -n "$t" ] && missing="$missing\"$t\","
    done < <(runuser -u umbra -- env -i HOME=/home/umbra USER=umbra LOGNAME=umbra PATH=/usr/local/bin:/usr/bin:/bin \
      "$user_shell" -lic "$tool_probe" </dev/null 2>>"/umbra/out/$NAME.checks.err" || true)
  fi
  runuser -l umbra -c "bash -s -- '$AGENTS' '$want_shell' '${missing%,}'" 2>>"/umbra/out/$NAME.checks.err" <<'CHECKS' | tail -n1 >"/umbra/out/$NAME.checks.json" || true
agents=$1 want_shell=$2 missing=$3
shell=$(getent passwd "$(id -un)" | cut -d: -f7)
doctor=false
umbra doctor --json </dev/null >/dev/null 2>&1 && doctor=true
claude=false
grep -qx keep-this-line "$HOME/.claude/CLAUDE.md" 2>/dev/null && claude=true
agentsmd=false
grep -qx keep-this-line "$HOME/.config/opencode/AGENTS.md" 2>/dev/null && agentsmd=true
orch=null
if [ "$agents" = 1 ]; then
  orch=false
  umbra orchestrator check --level install --json </dev/null 2>/dev/null | grep -Eq '"ok": *true' && orch=true
fi
printf '{"login_shell":"%s","expected_shell":"%s","missing_tools":[%s],"doctor_ok":%s,"claude_md_kept":%s,"agents_md_kept":%s,"orchestrator_ok":%s}\n' \
  "$shell" "$want_shell" "$missing" "$doctor" "$claude" "$agentsmd" "$orch"
CHECKS
  [ -s "/umbra/out/$NAME.checks.json" ] || rm -f "/umbra/out/$NAME.checks.json"
fi
exit 0
