# 0060 · mise stays; Nix and Home Manager are not adopted

- Status: Accepted (M6 approved: "Aprobado, empieza M7", 2026-12-08)
- Date: 2026-12-08
- Confirms: [0050](0050-universal-cross-os-architecture.md) layer 2 (one `manifests/mise.toml` for the cross-OS tools)
- Amends: [0050](0050-universal-cross-os-architecture.md) (the `mise.lock` it promised is not in the tree; it becomes a follow-up, and installs use it with `--locked`)
- Plan: [consolidation.md](../plans/consolidation.md) M6

## Context

[0050](0050-universal-cross-os-architecture.md) chose mise over the Track B plan (Nix, Home Manager, nix-darwin and WinGet DSC) on argument, not measurement. [0052](0052-one-monorepo-umbra.md) left the question open for a 3-hour spike: install the same subset of `manifests/mise.toml` with Nix (Home Manager) and with mise, and compare packages and disk, rootless use on a corporate machine, time to a ready environment, native Windows and macOS, and a clean exit.

The spike ran on 2026-12-08 in an Ubuntu 24.04 container (the WSL Ubuntu stand-in), on a filtered network like a company's: `cache.nixos.org`, `channels.nixos.org` and GitHub release downloads were reachable; `api.github.com`, `mise-versions.jdx.dev` and `nixos.org` were not.

**The subset.** 14 of the 19 tools: ripgrep, fd, bat, eza, fzf, zoxide, starship, just, lazygit, neovim, node, uv, gh, kubectl, at the same versions on both sides (the ones nixos-26.11 had: ripgrep 15.2.0, node 24.22.3, gh 2.106.0, kubectl 1.37.2, …). Left out: fastfetch, pnpm, rust, helm, k3d; they add size on both sides and change no conclusion.

**Nix.** Nix 2.34.6, multi-user (root, a daemon, `/nix`), the nixos-26.11 channel, Home Manager standalone: one `home.nix` with the 14 packages, built and activated.

**mise.** mise 2026.12.5, one static binary in a normal user's `~/.local`, nothing as root. With `"latest"`, and with pinned versions, the registry tools failed: the aqua backend reads release metadata from `api.github.com` or `mise-versions.jdx.dev`. Two ways passed: the `http:` backend with each release URL (measured below), and a `mise.lock` with each tool's URL and checksum installed with `mise install --locked`, which made no API calls (checked with ripgrep and gh from the registry).

## Results

| | Nix + Home Manager | mise |
|---|---|---|
| **Packages** | all 14 from nixpkgs, built by Hydra, from the binary cache (177 paths copied, nothing compiled) | all 14 from upstream releases (12 GitHub release archives, node from nodejs.org, kubectl from dl.k8s.io) |
| **Disk** | HM generation closure 1,000 MiB in 223 paths (glibc-locales 223, nodejs 76, kubectl 59, perl 55, systemd 49, uv 47, gh 43); the 14 packages alone 627 MiB; `/nix/store` 1.9 GiB with Nix and the nixpkgs source | 455 MiB of installs (node 208, kubectl 60, uv 44, neovim 41, gh 41) + 185 MiB download cache (can be cleared) + the mise binary 196 MiB |
| **Rootless on a corporate machine** | The installer needs root: `/nix`, a daemon, 32 build users and a group, `/etc/nix`, hooks in `/etc/bash.bashrc`, `/etc/zshrc`, `/etc/zsh/zshrc`, `/etc/profile.d`. Without root, a store in `$HOME` (`nix --store ~/nixroot`) worked here through user namespaces (ripgrep in 24 s, 653 MiB with the nixpkgs source), but its programs run only inside `nix shell`, so Home Manager's generation is not usable as-is; and Ubuntu 23.10 and later restrict unprivileged user namespaces with AppArmor, which many company images keep. Needs two hosts (`cache.nixos.org`, `channels.nixos.org`). | One binary and `~/.local/share/mise`; no root, no daemon, no `/etc` change. Needs `api.github.com` for version lookups unless installs come from `mise.lock` with `--locked`; then only the download hosts. |
| **Time to a ready environment** (cold, after the tool itself is installed) | 43 s: nixpkgs channel 20.8 s, build and download 21.5 s, activation 0.7 s | 9.1 s (`mise install`, 14 tools in parallel) |
| **Native Windows** | No: Nix runs on Windows only inside WSL; Windows would keep WinGet (0050's adapter) and a second tool list | Yes: `winget install jdx.mise`, the same `mise.toml` |
| **macOS** | Yes, but the installer needs root and adds an APFS volume for `/nix`; nix-darwin for the rest | Yes: `brew install mise` or the binary, the same `mise.toml` |
| **Clean exit** | Multi-user: as root, undo the installer's 7 steps (the receipt in `/nix/receipt.json`): `/nix`, the build users and group, `/etc/nix`, four shell hooks, the init service, `/etc/tmpfiles.d`. Here the installer binary was gone, so it is by hand; the spike did not remove `/nix` (the session's safety check stops that removal; the container is thrown away). Home Manager: `home-manager uninstall`, then `nix-collect-garbage`. The user-store test: `chmod -R u+w` then remove the directory, done. | `mise implode --yes --config`: nothing left in `$HOME`. Checked. The `mise activate` line is in Umbra's own `config/zsh/zshrc` and `config/powershell/profile.ps1`, which `umbra uninstall` removes. |

Two more observations:

- With a test `HOME`, Home Manager wrote into the real user's Nix profile (`~/.nix-profile` points at `/nix/var/nix/profiles/per-user/<user>`); a Nix profile is per user, not per `HOME`.
- Nix gave the same 14 binaries from one locked source and a signed cache; mise gets that only with a `mise.lock` (URL and checksum per platform). That lockfile is what makes mise work behind a filter on `api.github.com`, which is likely on the work machine.

## Decision

1. **mise stays** the cross-OS tool manager, as [0050](0050-universal-cross-os-architecture.md) decided. Nix and Home Manager are not adopted, not even as an option for Linux: they need root to install and to leave, use about twice the disk for the same tools, and do not run on native Windows, so Windows would keep a second tool list.
2. **A `mise.lock`, as 0050 promised.** `manifests/mise.lock`, made by `mise lock` for `linux-x64`, `linux-arm64`, `macos-arm64`, `macos-x64` and `windows-x64`, is committed next to `manifests/mise.toml`; the engine installs with `mise install --locked`, so a machine needs only the download hosts, and every artifact is checked against its checksum. A test fails when a tool in `mise.toml` has no lock entry for a supported platform. This is a follow-up (after M7), not part of the spike.

   **Implemented 2026-12-08.** `scripts/mise-lock.sh` runs `mise lock` for the five platforms on a copy of `manifests/mise.toml` and keeps the result only if `go test ./manifests` accepts it; it needs `api.github.com`, so the first lock is made on the operator's machine (this container could not). `manifests/mise.toml` now lists exactly `tools.json`'s `mise_pkg` entries (zellij and opencode were missing), and a test checks it. For a tool in the embedded lock, the engine runs `mise config set --global tools.<tool> <request>`, copies that tool's lock entries into the global lockfile (`~/.config/mise/mise.lock`, or `MISE_CONFIG_DIR`; the user's other entries stay), and runs `mise install --locked <tool>`. A tool not in the lock, a global config set by `MISE_GLOBAL_CONFIG_FILE`, or a global lockfile of another format version installs as before, with `mise use --global`. `mise use --global` itself was tried with a lock and still called the API, which is why the engine does not use it for locked tools.

## Consequences

- Nothing in the engine changes now. 0050's layer 2 is confirmed with measurements; its "with `mise.lock` checksums" becomes true when the follow-up lands.
- Until the first `scripts/mise-lock.sh` lands its lock, mise's first run on the work machine needs `api.github.com`; if the company filters it, the registry tools fail to install. After it, the work machine needs only the download hosts (GitHub release downloads, nodejs.org, dl.k8s.io, …).
- Track B ([umbra-ui.md](../plans/umbra-ui.md)) stays superseded.

## Revisit when

- Umbra must manage system services or kernel settings declaratively on Linux (0050's own trigger).
- A company image allows a root Nix install and Windows support stops mattering.
- mise drops checksummed lockfiles or native Windows.
