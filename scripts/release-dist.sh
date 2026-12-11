#!/usr/bin/env bash
# release-dist.sh — the release assets of one version, as install.sh and install.ps1 expect them
# (ADR 0050, ADR 0058): static `umbra` and `umbra-tui` archives per platform, `umbra-ai.tar.gz`
# (the tracked files of ai/: the AI-Standard and the Orchestrator, platform independent) and
# checksums.txt. umbra's release workflow runs it in two phases, so that signing can happen between
# them (checksums are computed after signing).
#
# Usage: scripts/release-dist.sh <version> <out dir>
#   RELEASE_PLATFORMS="linux/amd64 ..."   the platforms to build (default: all six)
#   RELEASE_PHASE=build|package|all       build: the binaries into <out dir>/stage/<os>_<arch>/;
#                                         package: archive the staged binaries (removing stage/),
#                                         write the AI archive and checksums.txt (default: all)
set -euo pipefail

version=${1:?usage: release-dist.sh <version> <out dir>}
out=${2:?usage: release-dist.sh <version> <out dir>}
platforms=${RELEASE_PLATFORMS:-linux/amd64 linux/arm64 darwin/amd64 darwin/arm64 windows/amd64 windows/arm64}
phase=${RELEASE_PHASE:-all}
case "$phase" in build | package | all) ;; *) echo "release-dist.sh: RELEASE_PHASE must be build, package or all" >&2; exit 2 ;; esac
ROOT=$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)
cd "$ROOT"
mkdir -p "$out"
out=$(cd "$out" && pwd)

build() {
  local pair os arch ext stage
  for pair in $platforms; do
    os=${pair%/*} arch=${pair#*/} ext=
    [ "$os" = windows ] && ext=.exe
    stage=$out/stage/${os}_${arch}
    mkdir -p "$stage"
    CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.Version=${version}" \
      -o "$stage/umbra$ext" ./cmd/umbra
    (cd tui && CGO_ENABLED=0 GOOS=$os GOARCH=$arch go build -trimpath -ldflags "-s -w -X main.version=${version}" \
      -o "$stage/umbra-tui$ext" ./cmd/umbra-tui)
  done
}

package() {
  local pair os arch stage mtime
  # A stable mtime, order and owner: the same binaries give the same archives and checksums.
  mtime=$(git log -1 --format=%ct HEAD)
  for pair in $platforms; do
    os=${pair%/*} arch=${pair#*/}
    stage=$out/stage/${os}_${arch}
    [ -d "$stage" ] || { echo "release-dist.sh: $stage is missing; run the build phase first" >&2; exit 1; }
    find "$stage" -type f -exec touch -d "@$mtime" {} +
    if [ "$os" = windows ]; then
      rm -f "$out/umbra_${os}_${arch}.zip" "$out/umbra-tui_${os}_${arch}.zip"
      (cd "$stage" && zip -X -q "$out/umbra_${os}_${arch}.zip" umbra.exe && zip -X -q "$out/umbra-tui_${os}_${arch}.zip" umbra-tui.exe)
    else
      tar -C "$stage" --owner=0 --group=0 --numeric-owner -cf - umbra | gzip -n >"$out/umbra_${os}_${arch}.tar.gz"
      tar -C "$stage" --owner=0 --group=0 --numeric-owner -cf - umbra-tui | gzip -n >"$out/umbra-tui_${os}_${arch}.tar.gz"
    fi
  done
  rm -rf "$out/stage"

  # The AI directory: tracked files only (no .venv or caches), in a stable order and owner.
  git ls-files -z ai | tar --null -T - --sort=name --owner=0 --group=0 --numeric-owner \
    --mtime="@$mtime" -cf - | gzip -n >"$out/umbra-ai.tar.gz"

  (cd "$out" && sha256sum umbra_* umbra-tui_* umbra-ai.tar.gz > checksums.txt)
  cat "$out/checksums.txt"
}

if [ "$phase" != package ]; then build; fi
if [ "$phase" != build ]; then package; fi
