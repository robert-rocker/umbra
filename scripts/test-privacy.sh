#!/usr/bin/env bash
# test-privacy.sh — "Privacy by structure" (bootstrapper/docs/philosophy.md) as a test.
#   1. The pre-commit hook blocks vault paths and key files, and lets ordinary files through
#      (fixtures in a throwaway repo).
#   2. No tracked file holds a real home path or a personal e-mail address.
#   3. Findings are printed masked: path and line number, never the matched text.
# Usage: scripts/test-privacy.sh        Needs git and rg. Runs in CI (.github/workflows/matrix.yml).
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$ROOT"
# shellcheck source=lib/privacy.sh disable=SC1091 # verify.sh runs shellcheck without -x
. scripts/lib/privacy.sh
email_skip_globs=()
for g in "${UM_PRIVACY_EMAIL_SKIP[@]}"; do email_skip_globs+=(-g "!$g"); done

fails=0
ok() { echo "  ok   $1"; }
bad() { echo "  FAIL $1"; fails=$((fails + 1)); }

# --- 1. the hook, against fixtures -------------------------------------------------------------
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
git init -q "$tmp/repo"
mkdir -p "$tmp/repo/scripts"
cp -r scripts/hooks scripts/lib "$tmp/repo/scripts/"
chmod +x "$tmp/repo/scripts/hooks/"*
git -C "$tmp/repo" config core.hooksPath scripts/hooks
git -C "$tmp/repo" config user.name test
git -C "$tmp/repo" config user.email test@localhost

# try_commit <path>: stages one fixture file and tries to commit it; the index is reset afterwards.
try_commit() {
  local rc=0
  mkdir -p "$tmp/repo/$(dirname "$1")"
  echo fixture >"$tmp/repo/$1"
  git -C "$tmp/repo" add -f -- "$1"
  git -C "$tmp/repo" commit -qm fixture >/dev/null 2>&1 || rc=$?
  git -C "$tmp/repo" reset -q
  rm -f "$tmp/repo/$1"
  return $rc
}

for blocked in vault/inbox/note.md vault/tasks/today.md .env config/prod.env id_ed25519.key certs/server.pem; do
  if try_commit "$blocked"; then bad "hook blocks $blocked"; else ok "hook blocks $blocked"; fi
done
for allowed in README.md docs/vault.md src/environment.sh; do
  if try_commit "$allowed"; then ok "hook allows $allowed"; else bad "hook allows $allowed"; fi
done

# --- 2. tracked files: no home paths, no personal addresses -----------------------------------
# masked <label> <rg args...>: counts matches and prints where they are, never what they are.
masked() {
  local label=$1 hits
  shift
  hits=$(git ls-files -z | xargs -0 rg --no-messages -n -o "$@" 2>/dev/null | cut -d: -f1,2 || true)
  if [ -z "$hits" ]; then
    ok "$label"
  else
    bad "$label: $(wc -l <<<"$hits") finding(s), shown as file:line"
    head -n 20 <<<"$hits" | while IFS= read -r hit; do echo "         $hit"; done
  fi
}

# The patterns and the e-mail scan's exceptions are in scripts/lib/privacy.sh, shared with the hook.
masked "no real home path in tracked files" -P "$UM_PRIVACY_HOME_RE"
masked "no personal e-mail address in tracked files" -P "$UM_PRIVACY_EMAIL_RE" "${email_skip_globs[@]}"

# --- 3. the vault never enters the index ------------------------------------------------------
if git ls-files --error-unmatch vault >/dev/null 2>&1 || [ -n "$(git ls-files 'vault/*')" ]; then
  bad "nothing under vault/ is tracked"
else
  ok "nothing under vault/ is tracked"
fi

# --- 4. the census scan: work terms come only from UM_PRIVACY_WORK_TERMS ---------------------
# The terms are never committed, so an unset variable must be visible, not look like a clean run.
git init -q "$tmp/scan"
echo "notes about zorblax-labs work" >"$tmp/scan/notes.md"
git -C "$tmp/scan" add notes.md
err=$(env -u UM_PRIVACY_WORK_TERMS python3 -I scripts/privacy-scan.py tree "$tmp/scan" 2>&1 >/dev/null || true)
if grep -qx 'work-term: not checked (UM_PRIVACY_WORK_TERMS unset)' <<<"$err"; then
  ok "scan says when work terms are not checked"
else
  bad "scan says when work terms are not checked"
fi
out=$(UM_PRIVACY_WORK_TERMS='nothing-here|zorblax-labs' python3 -I scripts/privacy-scan.py tree "$tmp/scan" 2>/dev/null || true)
if grep -q "^work-term	$tmp/scan/notes.md:1	" <<<"$out" && ! grep -q 'zorblax-labs' <<<"$out"; then
  ok "scan finds a supplied work term, masked"
else
  bad "scan finds a supplied work term, masked"
fi

echo "privacy: $fails failure(s)"
exit $((fails > 0))
