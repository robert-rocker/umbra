#!/usr/bin/env bash
# mise-lock.sh — regenerates manifests/mise.lock from manifests/mise.toml (ADR 0060).
#
# Run it on a machine that reaches api.github.com (a GITHUB_TOKEN in the environment avoids
# its rate limit), after changing tools.json and mise.toml, or to move "latest" forward. It
# locks every tool for linux-x64, linux-arm64, macos-x64, macos-arm64 and windows-x64, keeps
# the new lock only if `go test ./manifests` accepts it, and leaves the old one otherwise.
# Commit manifests/mise.lock and manifests/.mise afterwards: the engine embeds it and installs with --locked.
set -euo pipefail

ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
PLATFORMS=linux-x64,linux-arm64,macos-x64,macos-arm64,windows-x64

command -v mise >/dev/null || { echo "mise-lock: mise is not installed" >&2; exit 1; }
command -v go >/dev/null || { echo "mise-lock: go is not installed (it checks the new lock)" >&2; exit 1; }

work=$(mktemp -d)
trap 'rm -rf "$work"' EXIT
cp "$ROOT/manifests/mise.toml" "$work/mise.toml"

# A scratch directory, trusted for this run only, so the lock covers exactly manifests/mise.toml
# and nothing in the user's own mise configuration is changed.
(cd "$work" && MISE_TRUSTED_CONFIG_PATHS="$work" mise lock --platform "$PLATFORMS")
[ -s "$work/mise.lock" ] || { echo "mise-lock: mise lock wrote no mise.lock" >&2; exit 1; }

cp "$ROOT/manifests/mise.lock" "$work/mise.lock.old"
# The npm tools' aube sidecars (.mise/locks) are part of the lock: the engine deploys them
# beside the global lockfile.
rm -rf "$work/locks.old"
[ -d "$ROOT/manifests/.mise/locks" ] && cp -R "$ROOT/manifests/.mise/locks" "$work/locks.old"
cp "$work/mise.lock" "$ROOT/manifests/mise.lock"
rm -rf "$ROOT/manifests/.mise/locks"
if [ -d "$work/.mise/locks" ]; then
  mkdir -p "$ROOT/manifests/.mise"
  cp -R "$work/.mise/locks" "$ROOT/manifests/.mise/locks"
fi
if ! (cd "$ROOT" && go test -count=1 -run 'TestMise' ./manifests); then
  cp "$work/mise.lock.old" "$ROOT/manifests/mise.lock"
  rm -rf "$ROOT/manifests/.mise/locks"
  if [ -d "$work/locks.old" ]; then
    mkdir -p "$ROOT/manifests/.mise"
    cp -R "$work/locks.old" "$ROOT/manifests/.mise/locks"
  fi
  echo "mise-lock: the new lock is incomplete (above); manifests/mise.lock is unchanged" >&2
  exit 1
fi
echo "mise-lock: manifests/mise.lock updated for $PLATFORMS; review and commit it"
