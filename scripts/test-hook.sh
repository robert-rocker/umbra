#!/usr/bin/env bash
# test-hook.sh — the pre-commit hook's fast checks (U3, docs/plans/umbra-ui.md), against fixtures in
# a throwaway repo. The vault and key-file block is covered by test-privacy.sh.
#   privacy: a staged home path or personal e-mail is blocked; placeholders pass.
#   index:   the hook reads what is staged, not the working tree.
#   docs:    a staged Markdown file with a broken relative link is blocked.
#   shell:   shellcheck runs on CI's list only (root scripts/, bootstrapper/scripts/shellcheck-files.txt).
#   go:      go vet on the packages of staged .go files.
# A case whose tool is missing prints "skip" instead of ok/FAIL; CI has every tool.
# Usage: scripts/test-hook.sh        Needs git, and rg or grep -P. Runs in CI (.github/workflows/matrix.yml).
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)

fails=0
ok() { echo "  ok   $1"; }
bad() { echo "  FAIL $1"; fails=$((fails + 1)); }
skip() { echo "  skip $1"; }

tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
repo=$tmp/repo
git init -q "$repo"
mkdir -p "$repo/scripts" "$repo/bootstrapper/scripts" "$repo/bootstrapper/env"
cp -r "$ROOT/scripts/hooks" "$ROOT/scripts/lib" "$repo/scripts/"
chmod +x "$repo/scripts/hooks/"*
printf '# fixture list\nenv/listed.sh\n' >"$repo/bootstrapper/scripts/shellcheck-files.txt"
echo '# target' >"$repo/other.md"
git -C "$repo" config core.hooksPath scripts/hooks
git -C "$repo" config user.name test
git -C "$repo" config user.email test@localhost
git -C "$repo" add -A
git -C "$repo" commit -qm base --no-verify

# commits <path> <content>: stages one file with this content and tries to commit it. Returns the
# hook's status; the commit, if made, is undone so every case starts from the base.
commits() {
  local rc=0
  mkdir -p "$repo/$(dirname "$1")"
  printf '%s\n' "$2" >"$repo/$1"
  git -C "$repo" add -f -- "$1"
  git -C "$repo" commit -qm fixture >"$tmp/out" 2>&1 || rc=$?
  if ((rc == 0)); then git -C "$repo" reset -q --hard HEAD~1; else git -C "$repo" reset -q; rm -f "$repo/$1"; fi
  return $rc
}
# expect <blocks|allows> <label> <path> <content>
expect() {
  local want=$1 label=$2 rc=0
  commits "$3" "$4" || rc=$?
  if [[ $want == blocks && $rc != 0 ]] || [[ $want == allows && $rc == 0 ]]; then
    ok "$label"
  else
    bad "$label"
    sed 's/^/         /' "$tmp/out"
  fi
}

# --- privacy ----------------------------------------------------------------------------------
# The fixtures are assembled at run time: written out, they would fail test-privacy.sh's scan of
# this very file.
home=/home users=/Users at=@
expect blocks "privacy: a real home path" notes.txt "see $home/alice/projects"
expect blocks "privacy: a macOS-style home path" notes.txt "cd $users/alice/dev"
expect allows "privacy: the container test user" notes.txt "cd $home/tester/dev"
expect blocks "privacy: a personal e-mail address" notes.txt "mail bob.smith${at}gmail.com"
expect allows "privacy: a placeholder address" notes.txt "mail you${at}example.com"
expect allows "privacy: an address in go.sum is not scanned" go.sum "x v1 h1:a${at}b.com"

# --- the index, not the working tree ----------------------------------------------------------
printf 'see %s/alice/x\n' "$home" >"$repo/staged.txt"
git -C "$repo" add staged.txt
printf 'clean now\n' >"$repo/staged.txt"
if git -C "$repo" commit -qm fixture >"$tmp/out" 2>&1; then
  bad "index: the staged home path is blocked although the working tree is clean"
  git -C "$repo" reset -q --hard HEAD~1
else
  ok "index: the staged home path is blocked although the working tree is clean"
  git -C "$repo" reset -q
fi
rm -f "$repo/staged.txt"

# --- docs links -------------------------------------------------------------------------------
expect blocks "docs: a broken relative link" README.md '[gone](missing.md)'
expect allows "docs: a link to a file that exists" README.md '[target](other.md#target)'
# shellcheck disable=SC2016 # the backticks are literal
expect allows "docs: links inside code and external links are not checked" README.md \
  '`[x](nowhere.md)` and [site](https://example.com) and [top](#top)'
expect blocks "docs: a broken link in a subdirectory resolves from that directory" docs/a.md '[up](other.md)'

# --- shellcheck -------------------------------------------------------------------------------
bad_sh=$'#!/usr/bin/env bash\necho $1'
good_sh=$'#!/usr/bin/env bash\necho "$1"'
if command -v shellcheck >/dev/null; then
  expect blocks "shell: a listed bootstrapper script with a warning" bootstrapper/env/listed.sh "$bad_sh"
  expect allows "shell: a listed bootstrapper script that is clean" bootstrapper/env/listed.sh "$good_sh"
  expect allows "shell: an unlisted bootstrapper script is left to its migration (ADR 0023)" bootstrapper/env/legacy.sh "$bad_sh"
  expect blocks "shell: a root script with a warning" scripts/new.sh "$bad_sh"
  expect allows "shell: a script below scripts/ that CI does not shellcheck" scripts/scenarios/x.sh "$bad_sh"
else
  skip "shell: shellcheck not installed"
fi
expect blocks "shell: a root script with a syntax error (bash -n)" scripts/broken.sh $'#!/usr/bin/env bash\nif then'

# --- go ---------------------------------------------------------------------------------------
if command -v go >/dev/null; then
  printf 'module fixture\n\ngo 1.21\n' >"$repo/go.mod"
  git -C "$repo" add go.mod
  git -C "$repo" commit -qm go.mod --no-verify
  expect blocks "go: go vet finds a bad format string" pkg/p.go $'package p\n\nimport "fmt"\n\nfunc F() { fmt.Printf("%d\\n", "s") }'
  expect allows "go: a clean package" pkg/p.go $'package p\n\nimport "fmt"\n\nfunc F() { fmt.Printf("%d\\n", 1) }'
else
  skip "go: go not installed"
fi

echo "hook: $fails failure(s)"
exit $((fails > 0))
