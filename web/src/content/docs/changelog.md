---
title: Changelog
description: Notable changes to Umbra, newest first.
---

Versions from 3.0.0 are tags of [umbra](https://github.com/robert-rocker/umbra/releases); earlier ones are tags of [umbra-bootstrapper](https://github.com/robert-rocker/umbra-bootstrapper/releases). The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

## Unreleased

### Changed

- SECURITY.md says that the `v1.0.0` tags are unsigned: the cosign signature on the release assets is the signature for 1.0.0, and tags are signed from 1.0.1 on.
- The installer runs umbra-setup 1.0.0 (was 0.6.0), so the scan fix listed under 1.0.0 (the `sudo -n true` without a controlling terminal) now reaches you.

### Fixed

- On Ubuntu 26.04, whose `date` is uutils coreutils, every event in `~/.local/state/um/setup-*.events` had a malformed timestamp, and some were out of order. Timestamps now come from bash's own clock.

## 1.0.0 · 2026-12-01

The first public release: the Windows command (`install.ps1`) and the Linux command (`install.sh`), both on the [install page](../start/install/).

### Fixed

- A fresh WSL install from the Windows command now finishes. On a Windows Terminal whose `profiles.defaults` set no color scheme or font, the Windows Terminal step stopped the install with no message.
- On Ubuntu 24.04, Neovim showed an error on every start (apt's 0.9.5 is older than the config's plugins need). The installer now installs Neovim 0.12.6 from its pinned, checksum-verified release when the system's is older than 0.11, and the doctor fails on an old Neovim or on errors when it starts.
- A fresh WSL install needs only one restart. Before, part of `/etc/wsl.conf` (the drive mount options) only applied after a second restart that nothing asked for.
- On a machine with passwordless sudo, umbra-setup's scan could lose the terminal's answer about its background (so a light terminal did not always get lux preselected) or a key typed in the first second. The scan's `sudo -n true` now runs without a controlling terminal.
- A machine installed with the work profile stays work when a later run names no profile. Before, `install.sh --yes` or `bootstrap.sh --yes` with no `--profile` installed the personal profile over it. Naming `--profile personal` on a work machine still switches, and now says what changes.
- The doctor's dev-stack check (`env/wsl/tests/07_devstack.sh`) sometimes reported "No default Node version set in fnm" when one was set.

### Added

- `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, `SECURITY.md`, issue and pull request templates, and `CHANGELOG.md`.
- Fedora is listed under Planned platforms.

### Changed

- `scripts/verify.sh` names the failing Go or PTY test in its result line.

## Earlier releases

The notes of every earlier release are on [GitHub](https://github.com/robert-rocker/umbra-bootstrapper/releases).
