#!/usr/bin/env bash
# verify.sh — runs every repository check: first each project's own scripts/verify.sh (lines
# prefixed with the project path; projects.tsv lists them, ADR 0045), then the root's stages.
# Prints PASS/FAIL per check; exits non-zero if any failed.
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$ROOT"
# shellcheck source=lib/doclinks.sh disable=SC1091 # shellcheck runs without -x
. scripts/lib/doclinks.sh


failed=0

# report <name> <status> <output>: a failing stage prints its reason on the last line of output.
report() {
  if (($2 == 0)); then
    echo "PASS $1"
  else
    echo "FAIL $1: $(tail -n 1 <<<"$3")"
    failed=$((failed + 1))
  fi
}

# project_paths: the paths of projects.tsv, one per line.
project_paths() {
  grep -v '^#' projects.tsv | cut -f1
}

stage_syntax() {
  local f out
  for f in install.sh scripts/*.sh scripts/hooks/pre-commit scripts/lib/*.sh; do
    bash -n "$f" || { echo "bash -n $f"; return 1; }
    out=$(shellcheck -f gcc "$f" 2>&1) || { echo "shellcheck $(head -n 1 <<<"$out")"; return 1; }
  done
}



stage_no_vault_tracked() {
  local tracked
  tracked=$(git ls-files vault/)
  [[ -z $tracked ]] || { echo "tracked: $(head -n 1 <<<"$tracked")"; return 1; }
}

stage_brand() {
  local f
  python3 -m json.tool brand/tokens/umbra.json >/dev/null || { echo "invalid JSON in tokens/umbra.json"; return 1; }
  for f in brand/logo/*.svg; do
    python3 -c "import sys, xml.dom.minidom as m; m.parse(sys.argv[1])" "$f" 2>/dev/null \
      || { echo "invalid SVG $f"; return 1; }
  done
  python3 - <<'PY' || return 1
import re, sys
tokens = open("brand/tokens/umbra.json").read().upper()
readme = open("brand/README.md").read()
if "## Colors" not in readme:
    sys.exit("brand/README.md has no '## Colors' table")
table = readme.split("## Colors", 1)[1].split("\n## ", 1)[0]
missing = [h for h in re.findall(r"#[0-9A-Fa-f]{6}\b", table) if h.upper() not in tokens]
if missing:
    sys.exit("colors not in tokens: " + " ".join(missing))
PY
}

stage_docs() {
  local d f h adrs=()
  # Every top-level directory is described in the root README's repo map (ADR 0029: one index
  # instead of a README per directory).
  for d in */; do
    d=${d%/}
    grep -qF "\`$d/\`" README.md || { echo "README.md repo map lacks \`$d/\`"; return 1; }
  done
  shopt -s nullglob
  adrs=(docs/adr/*.md)
  shopt -u nullglob
  ((${#adrs[@]})) || { echo "no ADRs in docs/adr/"; return 1; }
  for f in "${adrs[@]}"; do
    for h in "## Context" "## Decision" "## Consequences" "## Revisit when"; do
      grep -qx "$h" "$f" || { echo "$f lacks '$h'"; return 1; }
    done
  done
  # The one-liners fetch from umbra or the umbra-bootstrapper shim; no other repository serves an
  # installer (a page once sent Windows users to umbra-ui, a 404). History is exempt.
  local bad
  bad=$(git grep -nE 'raw\.githubusercontent\.com/[^/]+/[^/ ]+/[^/ ]+/install\.(sh|ps1)' \
    -- ':!docs/adr' ':!docs/plans' ':!CHANGELOG.md' | grep -vE 'robert-rocker/umbra(-bootstrapper)?/' || true)
  [[ -z $bad ]] || { echo "installer URL outside umbra or umbra-bootstrapper: ${bad%%$'\n'*}"; return 1; }
  local mds=()
  # The site's pages link to built routes, not files; web/scripts/links.mjs checks those.
  mapfile -d '' mds < <(git ls-files -z '*.md' ':!web/src/content')
  # Plain bash (scripts/lib/doclinks.sh), shared with the pre-commit hook.
  for f in "${mds[@]}"; do
    # shellcheck disable=SC2094 # read only
    doclinks_scan "$f" <"$f" || return 1
  done
}


# themes: generated theme files match the color map (ADR 0013, 0025, 0050): pure-Go compiler
# checks outputs, wallpaper stamps, color drift (0), WCAG AA contrast, and format/Omarchy keys.
stage_themes() {
  command -v go >/dev/null || { echo "go not installed"; return 1; }
  go run ./cmd/umbra theme verify || { echo "generated themes check failed: run go run ./cmd/umbra theme build"; return 1; }
}

# core: zero-dependency Go core + localized /tui Go module (ADR 0050): vet, unit/AST tests, build.
stage_core() {
  local tmp
  command -v go >/dev/null || { echo "go not installed"; return 1; }
  go vet ./... || { echo "go vet ./... failed"; return 1; }
  go test -count=1 ./... >/dev/null || { echo "go test ./... failed"; return 1; }
  (cd tui && go vet ./... && go test -count=1 ./... >/dev/null) || { echo "tui go vet/test failed"; return 1; }
  tmp=$(mktemp -d)
  if ! go build -o "$tmp/umbra" ./cmd/umbra; then
    rm -rf "$tmp"
    echo "go build ./cmd/umbra failed"
    return 1
  fi
  if ! (cd tui && go build -o "$tmp/umbra-tui" ./cmd/umbra-tui); then
    rm -rf "$tmp"
    echo "go build ./tui/cmd/umbra-tui failed"
    return 1
  fi
  rm -rf "$tmp"
}

# projects: no submodules are left, each project of projects.tsv is in the tree, and mirror.sh
# publishes them (ADR 0045).
stage_projects() {
  local p
  [ ! -e .gitmodules ] || { echo ".gitmodules is back: the projects are imported, not submodules"; return 1; }
  while IFS= read -r p; do
    [ -n "$(git ls-files "$p" | head -n 1)" ] || { echo "project $p has no tracked files"; return 1; }
  done < <(project_paths)
  out=$(bash scripts/test-projects-mirror.sh 2>&1) || { grep FAIL -A5 <<<"$out" | head -n 20; echo "test-projects-mirror.sh: $(tail -n 1 <<<"$out")"; return 1; }
}

# install: install.sh against a fake release (umbra-tui verified and installed, arguments passed
# through, no terminal handled); needs no network and no root.
stage_install() {
  local out
  out=$(bash scripts/test-install.sh 2>&1) || { grep FAIL -A5 <<<"$out" | head -n 20; echo "test-install.sh: $(tail -n 1 <<<"$out")"; return 1; }
}

# release: release-dist.sh's build and package phases give the same checksums as one run, and
# checksums follow a change made between them (signing); release.yml lists the steps in order.
# release-tag.sh gives each kind of merge its version.
stage_release() {
  local out
  out=$(bash scripts/test-release.sh 2>&1) || { grep FAIL -A5 <<<"$out" | head -n 20; echo "test-release.sh: $(tail -n 1 <<<"$out")"; return 1; }
  out=$(bash scripts/test-release-tag.sh 2>&1) || { echo "test-release-tag.sh: $(grep -m 1 FAIL <<<"$out")"; return 1; }
}

# Each project runs its own checks; their lines carry the project path. ai/ is a project too (ADR
# 0052) but has no mirror, so it is not in projects.tsv.
while IFS= read -r sub; do
  if [ ! -x "$sub/scripts/verify.sh" ]; then
    echo "FAIL $sub: no scripts/verify.sh"
    failed=$((failed + 1))
    continue
  fi
  out=$("$sub/scripts/verify.sh" 2>&1) || out+=$'\nFAIL exit non-zero'
  while IFS= read -r line; do
    echo "${line%% *} $sub:${line#* }"
    [[ $line != FAIL* ]] || failed=$((failed + 1))
  done <<<"$out"
done < <(project_paths; echo ai)

# Stages are called directly (not by name) so every shellcheck version can see they are used.
rc=0; out=$(stage_syntax 2>&1) || rc=$?; report syntax "$rc" "$out"
rc=0; out=$(stage_no_vault_tracked 2>&1) || rc=$?; report no-vault-tracked "$rc" "$out"
rc=0; out=$(stage_brand 2>&1) || rc=$?; report brand "$rc" "$out"
rc=0; out=$(stage_docs 2>&1) || rc=$?; report docs "$rc" "$out"
rc=0; out=$(stage_themes 2>&1) || rc=$?; report themes "$rc" "$out"
rc=0; out=$(stage_projects 2>&1) || rc=$?; report projects "$rc" "$out"
rc=0; out=$(stage_core 2>&1) || rc=$?; report core "$rc" "$out"
rc=0; out=$(stage_install 2>&1) || rc=$?; report install "$rc" "$out"
rc=0; out=$(stage_release 2>&1) || rc=$?; report release "$rc" "$out"

exit $((failed > 0))
