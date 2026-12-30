#!/usr/bin/env bash
# release-tag.sh — the version tag of one merged pull request (ADR 0071): computes it, pushes it
# to origin and prints it. Prints nothing when the merge releases nothing (the reason: stderr).
#
# Usage: scripts/release-tag.sh <main|dev> <pull request title> <its branch> <merge commit>
#
#   main  vX.Y.Z       release: raises X, feat: raises Y, fix: raises Z. A merge of dev releases at
#                      least the version its release candidates were for.
#   dev   vX.Y.Z-rc.N  the next candidate of the version the merges since the last release add up to.
#
# The kind comes from the title ("feat(tui): ..."), else from the branch ("feat/...").
set -euo pipefail

usage='usage: release-tag.sh <main|dev> <title> <branch> <commit>'
base=${1:?$usage} title=${2?$usage} head=${3:?$usage} sha=${4:?$usage}
case "$base" in main | dev) ;; *) echo "release-tag.sh: no releases from $base" >&2; exit 2 ;; esac

# v3.0.0 had candidates only: the first release counts from it.
first=3.0.0

# kind: major, minor, patch, or nothing for any other pull request.
kind() {
  local word
  local re='^([A-Za-z]+)(\([^)]*\))?!?:'
  if [[ $title =~ $re ]]; then word=${BASH_REMATCH[1]}; else
    case "$head" in */*) word=${head%%/*} ;; *) word= ;; esac
  fi
  case "$(tr '[:upper:]' '[:lower:]' <<<"$word")" in
    release) echo major ;;
    feat | feature) echo minor ;;
    fix | hotfix | bugfix) echo patch ;;
  esac
}

# bump <X.Y.Z> <kind>
bump() {
  local x y z
  IFS=. read -r x y z <<<"$1"
  case "$2" in
    major) echo "$((x + 1)).0.0" ;;
    minor) echo "$x.$((y + 1)).0" ;;
    patch) echo "$x.$y.$((z + 1))" ;;
  esac
}

# highest: of the X.Y.Z lines on stdin.
highest() { sort -t. -k1,1n -k2,2n -k3,3n | tail -n 1; }

# next <tags, one per line>: the tag of this merge.
next() {
  local tags=$1 k last rc want='' n
  k=$(kind)
  last=$({ echo "$first"; sed -nE 's/^v([0-9]+\.[0-9]+\.[0-9]+)$/\1/p' <<<"$tags"; } | highest)
  # The version being prepared on dev: the highest one with candidates, unless it is out already.
  rc=$(sed -nE 's/^v([0-9]+\.[0-9]+\.[0-9]+)-rc\.[0-9]+$/\1/p' <<<"$tags" | highest)
  [ "$(printf '%s\n' "$last" "$rc" | highest)" != "$last" ] || rc=
  [ -z "$k" ] || want=$(bump "$last" "$k")

  if [ "$base" = dev ]; then
    [ -n "$want$rc" ] || want=$(bump "$last" patch)
    want=$(printf '%s\n' "$want" "$rc" | sed '/^$/d' | highest)
    n=$(sed -nE "s/^v${want//./\\.}-rc\.([0-9]+)$/\1/p" <<<"$tags" | sort -n | tail -n 1)
    echo "v$want-rc.$((${n:-0} + 1))"
    return
  fi
  if [ "$head" = dev ]; then want=$(printf '%s\n' "$want" "$rc" | sed '/^$/d' | highest); fi
  if [ -n "$want" ]; then echo "v$want"; fi
}

if [ "$base" = dev ] && [ "$head" = main ]; then
  echo "no candidate: main merged back into dev" >&2
  exit 0
fi

# Two merges at once compute the same tag and one push loses: that one counts again.
for _ in 1 2 3 4 5; do
  refs=$(git ls-remote --tags origin)
  tags=$(sed -nE 's#^[0-9a-f]+[[:space:]]+refs/tags/([^^]+)$#\1#p' <<<"$refs")
  # A re-run of the same merge keeps its tag.
  re='v[0-9]+\.[0-9]+\.[0-9]+'
  [ "$base" = main ] || re+='-rc\.[0-9]+'
  tag=$(sed -nE "s#^${sha}[[:space:]]+refs/tags/($re)\$#\1#p" <<<"$refs" | tail -n 1)
  if [ -z "$tag" ]; then
    tag=$(next "$tags")
    [ -n "$tag" ] || { echo "no release: neither the title nor the branch says release, feat or fix" >&2; exit 0; }
    git push --quiet origin "$sha:refs/tags/$tag" >&2 || { sleep "${RETRY_DELAY:-2}"; continue; }
  fi
  echo "$tag"
  exit 0
done
echo "release-tag.sh: could not push a tag for $sha" >&2
exit 1
