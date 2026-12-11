# 0034 · Release and install of the um binary

- Status: Accepted (approved: 1.1, 2026-11-04); amended by C1 (2026-11-07); superseded by [0058](0058-one-binary-umbra.md) (2026-12-08: the root `install.sh` installs `umbra` and links `um`)
- Date: 2026-11-04

## Context

A Go `um` (ADR 0030) must reach WSL Arch, WSL Ubuntu, Omarchy and Android Termux. The operator suggested "GoReleaser, and/or a universal install script, similar to the bootstrapper", and chose "Config + script, you publish" (decisions O7, O11). The bootstrapper already pins downloads by sha256 (ADR 0016).

## Decision

- `ai/cli/.goreleaser.yaml` builds linux/amd64 and linux/arm64 with `CGO_ENABLED=0`. A Termux target, either `android/arm64` or the static linux binary, is chosen after a test on the phone (marked verify). Checksums are GoReleaser's default sha256 file.
- `ai/cli/install.sh` becomes the universal installer. It downloads the pinned release and checks its sha256, and otherwise runs `go build`. It never uses sudo, never overwrites a `um` that is not ours (D8), and installs the zsh completion without editing `.zshrc`.
- Snapshot builds (`--snapshot`, nothing uploaded) are local checks only. The operator publishes releases. Agents never push, tag or publish.

## Consequences

- Until the first release exists, every device builds from source, which needs Go.
- The bootstrapper's `umbra-ai.sh` keeps calling `cli/install.sh`.

## Revisit when

- Releases are automated in CI.

## Amendment (2026-11-07, C1)

The installer is `scripts/install-umbra.sh`, with its pin in `scripts/umbra-release.env`. It builds `build/umbra` and links `umbra` and `um`. GoReleaser (`.goreleaser.yaml` at the root) names the archives `umbra_<version>_<os>_<arch>`. Where releases are published (the monorepo is private) is decided in C6. Note templates are embedded, so a release binary no longer needs a checkout. The bootstrapper calls `scripts/install-umbra.sh` (ADR 0018).
