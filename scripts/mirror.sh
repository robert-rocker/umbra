#!/usr/bin/env bash
# mirror.sh — publishes each project of projects.tsv to its own repo (ADR 0045). Used by
# .github/workflows/mirror.yml; runs the same way locally against test remotes.
#
# Usage: scripts/mirror.sh <ref>          ref: refs/heads/main, or refs/tags/<repo>/vX.Y.Z
#   MIRROR_URL_BASE  where the mirrors are: <base>/<repo>.git
#                    (default https://x-access-token:$MIRROR_TOKEN@github.com/robert-rocker)
#   MIRROR_DRY_RUN=1 computes, checks and prints; pushes nothing
#
# 1. Split: `git subtree split` of each project's path.
# 2. Check, fail closed. When the split has the mirror's root commits, its tip must fast-forward
#    the mirror's main. When the roots differ (the monorepo restarted its history), the split
#    cannot fast-forward: a project whose tree equals the mirror's main tree pushes nothing, and
#    a changed one becomes one snapshot commit on top of the mirror's main, "Snapshot of <path>
#    at <monorepo sha>", so the mirror's history and tags stay. A tag on a new root lands on the
#    mirror's main tip when main holds the tag's tree, else it is refused (push main first). If any project fails, nothing is
#    pushed for any project.
# 3. Push, no --force; a mirror already at the split is left alone.
set -euo pipefail

ref=${1:?usage: scripts/mirror.sh <ref>}
# The snapshot commit's identity: the monorepo's fresh root.
SNAPSHOT_NAME="Robert Carrillo"
SNAPSHOT_EMAIL="32170285+robert-rocker@users.noreply.github.com"
ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$ROOT"
if [ -z "${MIRROR_URL_BASE:-}" ]; then
  [ -n "${MIRROR_TOKEN:-}" ] || { echo "MIRROR_TOKEN is not set: nothing published" >&2; exit 1; }
  MIRROR_URL_BASE="https://x-access-token:${MIRROR_TOKEN}@github.com/robert-rocker"
fi

roots() { git rev-list --max-parents=0 "$1" | sort; }

# plan: one line per project: path repo target-ref sha
plan=()
while IFS=$'\t' read -r path repo _; do
  case $ref in
    refs/heads/main) src=$ref; dest=refs/heads/main ;;
    refs/tags/"$repo"/v*) src=$ref; dest=refs/tags/${ref#refs/tags/"$repo"/} ;;
    *) continue ;;
  esac
  sha=$(git subtree split -q --prefix="$path" "$src")
  plan+=("$path $repo $dest $sha $(git rev-parse "$src")")
done < <(grep -v '^#' projects.tsv)

# checks against each mirror's current main
failed=0
declare -A current
for i in "${!plan[@]}"; do
  read -r path repo dest sha src_sha <<<"${plan[$i]}"
  url="$MIRROR_URL_BASE/$repo.git"
  if ! git fetch -q "$url" "+refs/heads/main:refs/mirror-check/$repo" 2>/dev/null; then
    echo "FAIL $repo: cannot fetch its main" >&2; failed=1; continue
  fi
  cur=$(git rev-parse "refs/mirror-check/$repo")
  current[$repo]=$cur
  why=
  if [ "$(roots "$sha")" != "$(roots "$cur")" ]; then
    # A new root: no fast-forward is possible. Same tree: the mirror already has this content.
    if [ "$(git rev-parse "$sha^{tree}")" = "$(git rev-parse "$cur^{tree}")" ]; then
      sha=$cur
    elif [ "$dest" != refs/heads/main ]; then
      # A tag must land on a commit of the mirror's main: main has to take the snapshot first.
      why="push main first: the mirror's main does not hold this tree"
    else
      sha=$(GIT_AUTHOR_NAME=$SNAPSHOT_NAME GIT_AUTHOR_EMAIL=$SNAPSHOT_EMAIL \
            GIT_COMMITTER_NAME=$SNAPSHOT_NAME GIT_COMMITTER_EMAIL=$SNAPSHOT_EMAIL \
            git commit-tree "$sha^{tree}" -p "$cur" -m "Snapshot of $path at $src_sha")
    fi
    plan[i]="$path $repo $dest $sha $src_sha"
  elif [ "$dest" = refs/heads/main ] && ! git merge-base --is-ancestor "$cur" "$sha"; then
    why="not a fast-forward of the mirror's main (${cur:0:9}): the mirror has commits the monorepo does not"
  fi
  git update-ref -d "refs/mirror-check/$repo"
  if [ -n "$why" ]; then
    echo "FAIL $path -> $repo ${sha:0:9}: $why" >&2; failed=1
  else
    echo "ok   $path -> $repo $dest at ${sha:0:9} (mirror at ${cur:0:9})"
  fi
done
if [ "$failed" -ne 0 ]; then
  echo "nothing pushed: fix the failures above" >&2
  exit 1
fi
[ "${MIRROR_DRY_RUN:-0}" = 1 ] && { echo "dry run: nothing pushed"; exit 0; }

for line in "${plan[@]}"; do
  read -r path repo dest sha _ <<<"$line"
  # Nothing to send: a push would still need the token, and a main push that does not touch
  # the project must not fail on it.
  if [ "$dest" = refs/heads/main ] && [ "$sha" = "${current[$repo]}" ]; then
    echo "up to date: $path -> $repo"; continue
  fi
  git push "$MIRROR_URL_BASE/$repo.git" "$sha:$dest"   # no --force: a non-fast-forward fails
done
