#!/usr/bin/env bash
# verify.sh — the checks of ai/ (ADR 0052): the AI-Standard (Python), the zsh prompt helper and
# the uv workspace. `umbra ai` is the root's cmd/umbra (M4); tools/smoke.sh runs through it. The root's scripts/verify.sh runs it and prefixes its lines with `ai:`; the
# root's own stages cover what is repository-wide (docs and links, no vault, privacy).
# Prints PASS/FAIL per stage; exits non-zero if any failed. A failing stage prints its reason on
# the last line of its output.
#
# Needs: python3, go, zsh, shellcheck, gawk, ripgrep, uv. Run as a normal user: as root,
# umbra-setup-style root screens and PATH wrappers give false failures (baseline F3).
#   UM_VERIFY_ONLY="um-ai uv"   runs only the named stages.
#   UM_VERIFY_SKIP="orchestrator"      skips the named stages.
# shellcheck disable=SC2317,SC2329  # stage_* functions are called through stage() (SC2317 in shellcheck < 0.11)
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$ROOT"


failed=0

report() {
  if (($2 == 0)); then
    echo "PASS $1"
  else
    echo "FAIL $1: $(tail -n 1 <<<"$3")"
    failed=$((failed + 1))
  fi
}

wanted() {
  [[ " ${UM_VERIFY_SKIP:-} " != *" $1 "* ]] || return 1
  [[ -z ${UM_VERIFY_ONLY:-} || " $UM_VERIFY_ONLY " == *" $1 "* ]]
}

stage() {
  local name=$1 rc=0 out
  wanted "$name" || return 0
  out=$("stage_${name//-/_}" 2>&1) || rc=$?
  report "$name" "$rc" "$out"
}

stage_syntax() {
  local f out
  for f in tools/*.py context/*.py; do
    python3 -I -m py_compile "$f" || { echo "py_compile $f"; return 1; }
  done
  for f in share/zsh/*.zsh; do
    zsh -n "$f" || { echo "zsh -n $f"; return 1; }
  done
  for f in scripts/*.sh tools/smoke.sh; do
    bash -n "$f" || { echo "bash -n $f"; return 1; }
    out=$(shellcheck -f gcc "$f" 2>&1) || { echo "shellcheck $(head -n 1 <<<"$out")"; return 1; }
  done
}


# AI-Standard (ADR 0028): adapters match standard/, the standard's own checks, `umbra ai` smoke.
stage_adapters() { python3 -I tools/generate.py --check; }
stage_standard() { python3 -I tools/check.py all; }
stage_um_ai() { bash tools/smoke.sh; }

# The AnyType setup script (refocus Phase 1) against a fake local API.
stage_anytype() {
  local last
  last=$(python3 -I tools/test_anytype_setup.py 2>&1 | tail -n 1) || true
  [[ $last == *", 0 fallos" ]] || { echo "test_anytype_setup.py ended with: $last"; return 1; }
}

# The Orchestrator (ADR 0054): its tests, in the workspace's locked environment, with the ui extra
# so the Streamlit app is driven by AppTest.
stage_orchestrator() {
  command -v uv >/dev/null || { echo "uv not installed"; return 1; }
  local out
  out=$(uv run --frozen --package umbra-orchestrator --extra ui pytest orchestrator 2>&1) ||
    { echo "$out" | tail -n 30; echo "orchestrator tests failed: $(tail -n 1 <<<"$out")"; return 1; }
}

# uv workspace (ADR 0052): the lock matches every member's pyproject.toml.
stage_uv() {
  command -v uv >/dev/null || { echo "uv not installed"; return 1; }
  local out
  out=$(uv lock --check 2>&1) || { echo "uv lock --check failed (stale lock: uv lock --directory ai): $(tail -n 1 <<<"$out")"; return 1; }
}

stage syntax
stage adapters
stage standard
stage um-ai
stage anytype
stage uv
stage orchestrator

exit $((failed > 0))
