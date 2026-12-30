#!/usr/bin/env bash
# install.sh — thin checksum-verified installer for Umbra (Linux, WSL, Omarchy, macOS; ADR 0050).
# Zero business logic: downloads the verified static `umbra` binary from a release of this repo
# (umbra-bootstrapper only for v2.x pins) and `umbra-tui` next to it, links `um` to `umbra`, unpacks the
# release's AI directory (the AI-Standard and the Orchestrator) where `umbra ai` finds it, and
# forwards arguments to `umbra`. With no arguments it ends in `umbra setup` on the terminal.
# Nothing here needs a GitHub account: the releases are public.
#
#   UMBRA_VERSION=vX.Y.Z      a release tag (default: the latest)
#   UMBRA_BIN_DIR=dir         where umbra, umbra-tui and um go (default ~/.local/bin)
#   UMBRA_DATA_DIR=dir        where ai/ goes (default ${XDG_DATA_HOME:-~/.local/share}/umbra)
#   UMBRA_NO_AI=1             skip the AI directory
#   UMBRA_NO_TUI=1            skip umbra-tui
#   UMBRA_REPO=owner/name     another repository; UMBRA_RELEASE_URL=url overrides the download base
#   UMBRA_DRY_BASE=1          test-only: print the resolved download base URL and exit 0
#
# Releases come from robert-rocker/umbra (latest and v3+). A pin below v3 (UMBRA_VERSION=v0.* to v2.*) comes from
# robert-rocker/umbra-bootstrapper, where those releases live. UMBRA_REPO and UMBRA_RELEASE_URL
# always win over that cutoff.
set -euo pipefail

VERSION="${UMBRA_VERSION:-latest}"
if [ -n "${UMBRA_REPO:-}" ]; then
  REPO="$UMBRA_REPO"
elif [[ "$VERSION" =~ ^v[0-2]\. ]]; then
  REPO="robert-rocker/umbra-bootstrapper"
else
  REPO="robert-rocker/umbra"
fi
BIN_DIR="${UMBRA_BIN_DIR:-$HOME/.local/bin}"
DATA_DIR="${UMBRA_DATA_DIR:-${XDG_DATA_HOME:-$HOME/.local/share}/umbra}"

# status <text>: one line on a terminal that the next one replaces, and that setup's screen or an
# error message starts clean of; nothing in a log.
status() {
  [ ! -t 2 ] || printf '\r\033[K%s' "${1:+  $1}" >&2
}

die() {
  status ""
  echo "umbra: $1" >&2
  exit 1
}

detect_os() {
  case "$(uname -s)" in
    Linux)  echo "linux" ;;
    Darwin) echo "darwin" ;;
    *) echo "umbra: unsupported OS $(uname -s)" >&2; exit 1 ;;
  esac
}

detect_arch() {
  case "$(uname -m)" in
    x86_64|amd64)  echo "amd64" ;;
    aarch64|arm64) echo "arm64" ;;
    *) echo "umbra: unsupported arch $(uname -m)" >&2; exit 1 ;;
  esac
}

sha256_file() {
  if command -v sha256sum >/dev/null 2>&1; then
    sha256sum "$1" | awk '{print $1}'
  elif command -v shasum >/dev/null 2>&1; then
    shasum -a 256 "$1" | awk '{print $1}'
  else
    echo "umbra: need sha256sum or shasum to verify download" >&2
    exit 1
  fi
}

if [ -n "${UMBRA_RELEASE_URL:-}" ]; then
  base_url="$UMBRA_RELEASE_URL"
elif [ "$VERSION" = "latest" ]; then
  base_url="https://github.com/${REPO}/releases/latest/download"
else
  base_url="https://github.com/${REPO}/releases/download/${VERSION}"
fi

if [ -n "${UMBRA_DRY_BASE:-}" ]; then
  echo "$base_url"
  exit 0
fi

tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT
status "Downloading Umbra..."

if [ -z "${UMBRA_RELEASE_URL:-}" ] && [ "$VERSION" = "latest" ]; then
  if ! curl -fsL "${base_url}/checksums.txt" -o "${tmp}/checksums.txt" 2>/dev/null; then
    # `latest` skips pre-releases and may point at a release without assets: take the newest
    # release (pre-releases included) that actually publishes checksums.txt.
    tag="$(curl -fsSL -H 'Accept: application/vnd.github+json' "https://api.github.com/repos/${REPO}/releases?per_page=30" \
      | sed -n 's#.*"browser_download_url"[[:space:]]*:[[:space:]]*"[^"]*/releases/download/\([^"/]*\)/checksums\.txt".*#\1#p' | head -n 1)"
    [ -n "$tag" ] || die "no release of ${REPO} publishes checksums.txt"
    base_url="https://github.com/${REPO}/releases/download/${tag}"
    curl -fsSL "${base_url}/checksums.txt" -o "${tmp}/checksums.txt" || die "could not download checksums.txt from ${base_url}"
  fi
else
  curl -fsSL "${base_url}/checksums.txt" -o "${tmp}/checksums.txt" || die "could not download checksums.txt from ${base_url}"
fi

# fetch <asset>: download one release asset into $tmp and check it against checksums.txt.
fetch() {
  curl -fsSL "${base_url}/$1" -o "${tmp}/$1" || die "could not download $1 from ${base_url}"
  local expected actual
  expected="$(awk -v f="$1" '$2 == f || $2 == "*" f {print $1; exit}' "${tmp}/checksums.txt")"
  [ -n "$expected" ] || die "checksum entry missing for $1"
  actual="$(sha256_file "${tmp}/$1")"
  [ "$actual" = "$expected" ] || die "sha256 mismatch for $1"
}

# Every asset is checked before anything is installed.
archive="umbra_$(detect_os)_$(detect_arch).tar.gz"
tui_archive="umbra-tui_$(detect_os)_$(detect_arch).tar.gz"
fetch "$archive"
[ "${UMBRA_NO_TUI:-0}" = 1 ] || fetch "$tui_archive"
[ "${UMBRA_NO_AI:-0}" = 1 ] || fetch umbra-ai.tar.gz
status ""
mkdir -p "$BIN_DIR"
tar -xzf "${tmp}/${archive}" -C "$tmp" umbra
install -m 0755 "${tmp}/umbra" "${BIN_DIR}/umbra"
if [ "${UMBRA_NO_TUI:-0}" != 1 ]; then
  tar -xzf "${tmp}/${tui_archive}" -C "$tmp" umbra-tui
  install -m 0755 "${tmp}/umbra-tui" "${BIN_DIR}/umbra-tui"
fi

# `um` is the same binary (ADR 0058). Link it when the name is free or already a link to an
# `umbra`; anything else named `um` belongs to someone else and is left alone.
um="${BIN_DIR}/um"
if [ ! -e "$um" ] && [ ! -L "$um" ] || { [ -L "$um" ] && [ "$(basename "$(readlink "$um")")" = umbra ]; }; then
  ln -sfn umbra "$um"
else
  echo "umbra: ${um} is not Umbra's; left as it is (use umbra)" >&2
fi

# The AI directory replaces the previous one whole, keeping the Python environment uv made in it.
if [ "${UMBRA_NO_AI:-0}" != 1 ]; then
  mkdir -p "$DATA_DIR"
  rm -rf "${DATA_DIR}/ai.new" "${DATA_DIR}/ai.old"
  mkdir "${DATA_DIR}/ai.new"
  tar -xzf "${tmp}/umbra-ai.tar.gz" -C "${DATA_DIR}/ai.new" --strip-components=1 ai
  if [ -d "${DATA_DIR}/ai" ]; then
    [ -d "${DATA_DIR}/ai/.venv" ] && mv "${DATA_DIR}/ai/.venv" "${DATA_DIR}/ai.new/.venv"
    mv "${DATA_DIR}/ai" "${DATA_DIR}/ai.old"
  fi
  mv "${DATA_DIR}/ai.new" "${DATA_DIR}/ai"
  rm -rf "${DATA_DIR}/ai.old"
fi

if [ "$#" -eq 0 ]; then
  # -r can be true with no controlling terminal, so open /dev/tty for real before relying on it.
  if [ -r /dev/tty ] && (: </dev/tty) 2>/dev/null; then
    exec "${BIN_DIR}/umbra" setup </dev/tty
  fi
  echo 'umbra: no terminal; run "umbra setup --manifest <file>"'
  exit 0
fi
exec "${BIN_DIR}/umbra" "$@"
