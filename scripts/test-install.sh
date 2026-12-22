#!/usr/bin/env bash
# test-install.sh — install.sh against a fake release (no network, no root): umbra-tui is fetched
# and verified with the other assets, arguments pass through, and a bare run ends in `umbra setup`
# only when a terminal can be opened. Prints PASS/FAIL/SKIP per check; exits non-zero on a FAIL.
# shellcheck disable=SC2317,SC2329 # the t_* checks are called by name through check() (SC2317 in shellcheck < 0.11)
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
T=$(mktemp -d)
trap 'rm -rf "$T"' EXIT
failed=0

pass() { echo "PASS $1"; }
fail() { echo "FAIL $1"; failed=$((failed + 1)); }
# check <name> <function>: runs the function in a subshell; its output is shown on failure.
check() { if ("$2") >"$T/check.log" 2>&1; then pass "$1"; else fail "$1"; sed 's/^/  | /' "$T/check.log"; fi; }

case "$(uname -s)" in Linux) os=linux ;; Darwin) os=darwin ;; *) echo "SKIP unsupported OS"; exit 0 ;; esac
case "$(uname -m)" in x86_64 | amd64) arch=amd64 ;; aarch64 | arm64) arch=arm64 ;; *) echo "SKIP unsupported arch"; exit 0 ;; esac

# The fake release: a stub umbra that records its arguments, a stub umbra-tui, the AI archive.
rel=$T/release
mkdir -p "$rel" "$T/stage/ai"
cat >"$T/stage/umbra" <<'STUB'
#!/bin/sh
echo "$*" > "$HOME/args"
STUB
printf '#!/bin/sh\nexit 0\n' >"$T/stage/umbra-tui"
chmod +x "$T/stage/umbra" "$T/stage/umbra-tui"
: >"$T/stage/ai/README"
tar -C "$T/stage" -czf "$rel/umbra_${os}_${arch}.tar.gz" umbra
tar -C "$T/stage" -czf "$rel/umbra-tui_${os}_${arch}.tar.gz" umbra-tui
tar -C "$T/stage" -czf "$rel/umbra-ai.tar.gz" ai
(cd "$rel" && sha256sum -- * >checksums.txt)

# install <name> [env...] -- [args...]: install.sh into a fresh HOME ($H); the log is $T/<name>.log.
install_with() {
  local name=$1
  shift
  H=$T/home-$name
  mkdir -p "$H"
  env HOME="$H" UMBRA_RELEASE_URL="file://${REL:-$rel}" UMBRA_NO_AI=1 "$@" >"$T/$name.log" 2>&1 </dev/null
}

t_tui_installed() {
  install_with ok bash "$ROOT/install.sh" version
  [ -x "$H/.local/bin/umbra-tui" ] && [ -x "$H/.local/bin/umbra" ]
}

t_args() {
  install_with args bash "$ROOT/install.sh" version
  [ "$(cat "$H/args")" = version ]
}

t_tampered() {
  cp -r "$rel" "$T/bad"
  echo tampered >>"$T/stage/umbra-tui"
  tar -C "$T/stage" -czf "$T/bad/umbra-tui_${os}_${arch}.tar.gz" umbra-tui
  REL=$T/bad
  if install_with bad bash "$ROOT/install.sh" version; then return 1; fi
  grep -q "sha256 mismatch for umbra-tui" "$T/bad.log" && [ ! -e "$H/.local/bin/umbra" ] && [ ! -e "$H/.local/bin/umbra-tui" ]
}

t_no_tui() {
  install_with notui UMBRA_NO_TUI=1 bash "$ROOT/install.sh" version
  [ -x "$H/.local/bin/umbra" ] && [ ! -e "$H/.local/bin/umbra-tui" ]
}

t_no_terminal() {
  install_with notty setsid bash "$ROOT/install.sh"
  grep -qF 'umbra: no terminal; run "umbra setup --manifest <file>"' "$T/notty.log" && [ ! -e "$H/args" ]
}

# base <env...>: the download base install.sh resolves (UMBRA_DRY_BASE=1 prints it and exits 0).
base() { env -u UMBRA_REPO -u UMBRA_RELEASE_URL -u UMBRA_VERSION UMBRA_DRY_BASE=1 "$@" bash "$ROOT/install.sh"; }

t_pin_old_release() {
  [ "$(base UMBRA_VERSION=v2.1.0)" = https://github.com/robert-rocker/umbra-bootstrapper/releases/download/v2.1.0 ]
}

t_pin_new_release() {
  [ "$(base UMBRA_VERSION=v3.0.0)" = https://github.com/robert-rocker/umbra/releases/download/v3.0.0 ]
}

t_latest() {
  [ "$(base UMBRA_VERSION=)" = https://github.com/robert-rocker/umbra/releases/latest/download ]
}

t_override_wins() {
  [ "$(base UMBRA_REPO=me/fork UMBRA_VERSION=v2.1.0)" = https://github.com/me/fork/releases/download/v2.1.0 ] &&
    [ "$(base UMBRA_RELEASE_URL=file:///x UMBRA_VERSION=v2.1.0)" = file:///x ]
}

# install.ps1 is zero-signing: pure PowerShell + winget + WSL handoff to install.sh (no unsigned .exe).
t_ps1_zero_signing() {
  grep -q 'robert-rocker/umbra"' "$ROOT/install.ps1" &&
    ! grep -q 'umbra_windows_' "$ROOT/install.ps1" &&
    ! grep -q 'umbra-tui_windows_' "$ROOT/install.ps1"
}

# The published scripts are the tree itself; these guard them (moved from the mirror's test).
t_ps1_ascii() {
  local f
  for f in install.ps1 scripts/e2e-wsl.ps1; do
    [ -f "$ROOT/$f" ] || { echo "$f is missing"; return 1; }
    ! LC_ALL=C grep -qP '[^\x00-\x7F]' "$ROOT/$f" || { echo "$f has a non-ASCII byte"; return 1; }
    [ "$(head -c3 "$ROOT/$f" | od -An -tx1 | tr -d ' ')" != efbbbf ] || { echo "$f has a BOM"; return 1; }
  done
}

t_ps1_flow() {
  grep -q 'config\\powershell\\bootstrap.ps1' "$ROOT/install.ps1" &&
    grep -q 'raw.githubusercontent.com/.*main/install.sh' "$ROOT/install.ps1" &&
    grep -q 'setup --theme' "$ROOT/install.ps1" &&
    grep -q 'distro_restart' "$ROOT/install.ps1" &&
    grep -q 'wsl.exe --terminate' "$ROOT/install.ps1" &&
    grep -q 'Get-WslDefaultUser' "$ROOT/install.ps1"
}

# irm | iex runs install.ps1 in the person's session: an exit would close their window.
t_ps1_no_exit() { ! grep -qiE '^[[:space:]]*exit([[:space:]]|$)' "$ROOT/install.ps1"; }

t_ps1_no_policy() { ! grep -qi 'Set-ExecutionPolicy' "$ROOT/install.ps1"; }

t_e2e_unregister() {
  grep -q 'distro_install' "$ROOT/scripts/e2e-wsl.ps1" && grep -q 'not unregistering' "$ROOT/scripts/e2e-wsl.ps1"
}

t_e2e_runonce() {
  grep -q 'RunOnce' "$ROOT/scripts/e2e-wsl.ps1" &&
    ! grep -q 'run umbra.exe setup --resume --json and this script again' "$ROOT/scripts/e2e-wsl.ps1"
}

t_e2e_no_user_flag_after_terminate() {
  grep -q 'wsl.exe --terminate' "$ROOT/scripts/e2e-wsl.ps1" &&
    grep -q 'AllShells' "$ROOT/scripts/e2e-wsl.ps1" &&
    grep -q 'expected_shell' "$ROOT/scripts/e2e-wsl.ps1"
}

t_public_files() {
  grep -q 'Copyright (c) 2026 Robert Carrillo' "$ROOT/LICENSE" && [ -f "$ROOT/SECURITY.md" ] &&
    grep -q '^## Code signing policy' "$ROOT/README.md" && grep -q '^## Verify a release' "$ROOT/README.md" &&
    grep -q '^## Privacy' "$ROOT/README.md" &&
    grep -q 'LOCALAPPDATA%.umbra.bin' "$ROOT/README.md" && grep -q 'UMBRA_NO_TUI=1' "$ROOT/README.md" &&
    grep -q 'umbra setup --distro' "$ROOT/README.md" && grep -q 'UMBRA_VERSION=vX.Y.Z' "$ROOT/README.md" &&
    grep -q 'UMBRA_NO_AI=1' "$ROOT/README.md" && grep -q 'umbra-bootstrapper.* stay' "$ROOT/README.md" &&
    grep -q 'umbra-bootstrapper/v1.0.0/install.sh' "$ROOT/README.md" && grep -q 'v2.x. pin' "$ROOT/README.md"
}

check "pin below v3 resolves to umbra-bootstrapper" t_pin_old_release
check "pin v3 or higher resolves to umbra" t_pin_new_release
check "latest resolves to umbra" t_latest
check "UMBRA_REPO and UMBRA_RELEASE_URL win over the cutoff" t_override_wins
check "install.ps1 is zero-signing (no unsigned Windows .exe downloads)" t_ps1_zero_signing
check "install.ps1 and e2e-wsl.ps1 are ASCII with no BOM (irm | iex runs one string)" t_ps1_ascii
check "install.ps1 supports PowerShell 7 bootstrap and WSL handoff to install.sh" t_ps1_flow
check "install.ps1 never exits" t_ps1_no_exit
check "install.ps1 never changes the execution policy" t_ps1_no_policy
check "e2e-wsl.ps1 unregisters only a distro this run installed" t_e2e_unregister
check "e2e-wsl.ps1 knows RunOnce resumes interactively" t_e2e_runonce
check "e2e-wsl.ps1 terminates and checks fresh login across shells" t_e2e_no_user_flag_after_terminate
check "LICENSE, SECURITY.md and the README's public sections are at the root" t_public_files
check "umbra-tui installed" t_tui_installed
check "args pass through" t_args
check "a tampered umbra-tui is refused" t_tampered
check "UMBRA_NO_TUI=1 skips umbra-tui" t_no_tui
if command -v setsid >/dev/null 2>&1; then
  check "no terminal: exits 0 with the hint" t_no_terminal
else
  echo "SKIP no terminal: exits 0 with the hint (setsid not available)"
fi

exit $((failed > 0))
