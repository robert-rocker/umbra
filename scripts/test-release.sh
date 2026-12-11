#!/usr/bin/env bash
# test-release.sh — release-dist.sh's build and package phases (the signing step runs between them)
# for the host platform only, and the order of release.yml's steps. Prints PASS/FAIL per check;
# exits non-zero on a FAIL.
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
export RELEASE_PLATFORMS="$os/$arch"
dist() { RELEASE_PHASE=$1 bash "$ROOT/scripts/release-dist.sh" v0.0.0-test "$2" >/dev/null; }

# build, then package, gives the checksums.txt that one run of all phases gives.
t_phases_equal_all() {
  dist all "$T/all"
  dist build "$T/split"
  [ -x "$T/split/stage/${os}_${arch}/umbra" ] || { echo "no staged umbra"; return 1; }
  dist package "$T/split"
  cmp "$T/all/checksums.txt" "$T/split/checksums.txt"
}

# a binary changed between the phases (the signing step) changes its checksum line.
t_package_after_change() {
  dist build "$T/chg"
  dist package "$T/chg"
  cp "$T/chg/checksums.txt" "$T/before.txt"
  dist build "$T/chg"
  printf 'signed' >>"$T/chg/stage/${os}_${arch}/umbra"
  dist package "$T/chg"
  ! cmp -s "$T/before.txt" "$T/chg/checksums.txt" || { echo "checksums unchanged"; return 1; }
  [ "$(diff "$T/before.txt" "$T/chg/checksums.txt" | grep -c '^>')" = 1 ] || { echo "more than one line changed"; return 1; }
}

# release.yml: build, then the gated signing step, then package.
t_workflow_order() {
  local wf=$ROOT/.github/workflows/release.yml b s p
  b=$(grep -n 'RELEASE_PHASE=build' "$wf" | head -n 1 | cut -d: -f1)
  s=$(grep -n 'SIGNPATH_ENABLED' "$wf" | head -n 1 | cut -d: -f1)
  p=$(grep -n 'RELEASE_PHASE=package' "$wf" | head -n 1 | cut -d: -f1)
  if [ -z "$b" ] || [ -z "$s" ] || [ -z "$p" ]; then echo "a step is missing (build=$b sign=$s package=$p)"; return 1; fi
  if [ "$b" -ge "$s" ] || [ "$s" -ge "$p" ]; then echo "wrong order (build=$b sign=$s package=$p)"; return 1; fi
}

# release.yml: no `&&` chain on a run line of the test step; under bash -e a failure inside an
# && list does not exit the shell, so a failing go vet or go test would be swallowed.
t_workflow_no_swallowed_failure() {
  local hit
  hit=$(awk '/- name: test before packaging/{f=1; next} f && /^ *- /{f=0} f && /&&/' "$ROOT/.github/workflows/release.yml")
  [ -z "$hit" ] || { echo "&& chain in the test step: $hit"; return 1; }
  grep -q 'go vet ./...$' "$ROOT/.github/workflows/release.yml" || { echo "no standalone go vet line"; return 1; }
}

# install.sh installs from what release-dist.sh produces (asset names, the ai/ layout, checksums.txt):
# a scratch HOME, no network, `umbra version` prints the version the release was built with.
t_install_from_release() {
  local want=${WANT_VERSION:-v0.0.0-test} h=$T/ih
  dist all "$T/inst"
  mkdir -p "$h"
  HOME=$h UMBRA_BIN_DIR=$h/bin UMBRA_DATA_DIR=$h/data UMBRA_NO_TUI=1 UMBRA_RELEASE_URL="file://$T/inst" \
    bash "$ROOT/install.sh" version >"$T/inst.out" 2>&1 || { cat "$T/inst.out"; return 1; }
  [ -x "$h/bin/umbra" ] || { echo "no umbra in $h/bin"; return 1; }
  [ -d "$h/data/ai" ] || { echo "no ai directory in $h/data"; return 1; }
  grep -q "$want" "$T/inst.out" || { echo "version $want not printed:"; cat "$T/inst.out"; return 1; }
}

check t_phases_equal_all t_phases_equal_all
check t_package_after_change t_package_after_change
check t_workflow_order t_workflow_order
# release.yml: a tag with a "-" is created as a pre-release, so `latest` never resolves to it.
t_workflow_prerelease() {
  local wf=$ROOT/.github/workflows/release.yml
  grep -q -- '--prerelease' "$wf" || { echo "no --prerelease"; return 1; }
  grep -Eq '\*-\*\)' "$wf" || { echo "no tag-contains-dash test"; return 1; }
  grep -q "gh release create .*[$]pre" "$wf" || { echo "gh release create does not use the pre-release flag"; return 1; }
}

check t_workflow_no_swallowed_failure t_workflow_no_swallowed_failure
check t_workflow_prerelease t_workflow_prerelease
check t_install_from_release t_install_from_release

exit $((failed > 0))
