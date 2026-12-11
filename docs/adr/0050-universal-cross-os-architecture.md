# 0050 · Universal cross-OS architecture: zero-dep Go core, localized /tui module, and mise

- Status: Accepted (approved 2026-12-03)
- Date: 2026-12-03
- Amended: 2026-12-11 by [0066](0066-umbra-is-public.md) (`umbra` is public and releases itself; `umbra-bootstrapper` is a shim)
- Amended: 2026-12-07 by [0052](0052-one-monorepo-umbra.md) (`umbra-ai` returns as `ai/`; `umbra-bootstrapper` becomes the public mirror instead of retiring; a time-boxed A1 exception for glamour)
- Confirmed: 2026-12-08 by [0060](0060-mise-stays-nix-not-adopted.md) (the Nix spike: mise stays; the `mise.lock` below is not in the tree yet)
- Supersedes: [umbra-ui.md](../plans/umbra-ui.md) Track B (Nix + Home Manager + WinGet DSC), [0006](0006-chezmoi-for-dotfiles.md) (chezmoi manages dotfiles), and [0045](0045-private-monorepo-public-mirrors.md)'s multi-project monorepo + `umbra-bootstrapper` mirror model
- Extends: [0048](0048-core-module-boundaries.md) (AST-enforced module boundaries)
- Relates to: [0013](0013-theme-generator.md), [0019](0019-omarchy-theme-via-theme-install.md), [0025](0025-color-map-variants.md), [0037](0037-umbra-setup-tui.md), [0046](0046-core-language-go-for-v1.md)

## Context

By v1.0.0 (`2026-12-01`), `umbra` had grown to ~42,000 lines across ~750 files:

- `bootstrapper/env/` held ~6,368 lines of distro-specific Bash scripts, `chezmoi` templates, `.chezmoiscripts/`, and per-distro package tables while still supporting only Ubuntu, Arch, WSL, and Omarchy (no native Windows PowerShell, macOS, or Fedora).
- `bootstrapper/cmd/` and `bootstrapper/internal/` added ~7,728 lines of Go + Bubble Tea v2 (~25 transitive dependencies) whose primary role was invoking Bash and `chezmoi`.
- Frozen `umbra-ai` copies (`cmd/`, `internal/`, `ai/`, `test/`, `share/`) remained in the tree (~10,200 lines) alongside legacy `site/` and duplicated theme files under `bootstrapper/themes/`.
- `themes/generate.py` required Python 3, which is unreliable on native Windows.

The 2026-12-01 Track B plan ([umbra-ui.md](../plans/umbra-ui.md)) proposed replacing `chezmoi` and Bash with Nix + Home Manager + nix-darwin on Unix and WinGet DSC on Windows. That approach conflicts with four goals for v2:

1. **Minimal dependencies:** Nix requires a system daemon, `/nix/store`, and significant disk/privilege overhead that often fails on restricted work machines.
2. **Universal tooling across every OS:** Nix + WinGet DSC splits configuration across two unrelated declarative ecosystems.
3. **Future-proof exit paths:** Dotfiles and tool manifests should remain plain, readable files that work even if a user stops using Umbra.
4. **Architectural clarity:** The repository should demonstrate clean systems boundaries (zero-dependency core, localized UI dependencies, deterministic plan/apply reconciliation, and reproducible cross-OS verification).

## Decision

Restructure `umbra` into a single clean repository organized around four orthogonal layers:

1. **Zero-dependency Go core (`go.mod` at root) + localized `/tui` Go module (`tui/go.mod`, wired via `go.work`).**
   - Root module `github.com/robert-rocker/umbra` uses only the Go standard library (zero external `require` entries) and compiles static binaries for `linux/{amd64,arm64}`, `darwin/{amd64,arm64}`, and `windows/{amd64,arm64}`.
   - A small, stdlib-only public facade in `pkg/umbra` exposes `Environment`, `Selection`, `Plan`, `Action`, `Event`, `DoctorReport`, and `Engine`.
   - `tui/` is a separate Go module (`github.com/robert-rocker/umbra/tui`) that imports only `pkg/umbra` and Bubble Tea v2 / Lip Gloss v2, localizing all terminal UI dependencies to `/tui`.
   - `cmd/umbra` (`plan`, `diff`, `apply`, `doctor`, `theme`, `uninstall`, `--json`, `--yes`) works standalone everywhere without the TUI.

2. **Universal dev/CLI toolchain via `mise` + thin native OS adapters.**
   - One declarative `manifests/mise.toml` (with `mise.lock` checksums) manages shared dev runtimes and CLI tools (~75% of the former `packages.tsv`) identically across Linux (Native & WSL), Windows PowerShell, and macOS, rootless and work-machine safe.
   - Thin per-OS manifests (`manifests/os/{linux,macos,windows}.json`) handle only the ~20% OS-native and GUI primitives (`apt`/`pacman`/`dnf` base primitives, `winget` for PowerShell 7 / Windows Terminal / PowerToys / GlazeWM / Nerd Font, `brew` for Ghostty / Nerd Font / zsh, plus optional WSL `/etc/wsl.conf` and Omarchy additive Lua overrides).

3. **Plain `config/` + built-in reconciliation engine (replaces `chezmoi` and Bash phases).**
   - Shared configs live as plain files under `config/`.
   - `umbra` reconciles desired vs. actual state via `Detect -> Plan -> Apply`, recording managed files, SHA-256 hashes, backup paths, and link mode in a state ledger (`$XDG_STATE_HOME/umbra/state.json` or `%LOCALAPPDATA%\umbra\state.json`).
   - On Windows without symlink privileges (no Developer Mode), deployment automatically falls back to hash-tracked managed copies and refuses to overwrite user edits without `--force`.
   - `umbra diff`, `umbra doctor`, and `umbra uninstall` are first-class commands.

4. **Design token compiler in pure Go (`internal/tokens`).**
   - Ports `themes/generate.py` to Go stdlib (`umbra theme build|check|contrast|drift`), removing Python 3 from build/verification and eliminating duplicated `bootstrapper/themes/` outputs.

5. **Enforced boundary rules (`internal/archtest/arch_test.go`).**
   - **A1 Zero-dep core:** root `go.mod` contains zero external `require` entries.
   - **A2 Pure domain & tokens:** `internal/domain`, `internal/tokens`, and `pkg/umbra` never import `os`, `os/exec`, `net`, `syscall`, or call `time.Now`.
   - **A3 Localized TUI:** no package outside `tui/` imports `charm.land/*`, `github.com/charmbracelet/*`, or `tui/*`.
   - **A4 Provider isolation:** `internal/providers/*` implements `domain.Provider`; domain never imports OS-specific packages.
   - **A5 Work-mode boundary:** `internal/domain/policy` enforces `personal` vs. `work` separation with exhaustive unit tests.

6. **Repository consolidation.**
   - Remove frozen `umbra-ai` copies (`cmd/`, `internal/`, `ai/`, `test/`, `share/`, root core `go.mod`/`go.sum`, `.goreleaser.yaml`, `scripts/install-umbra.sh`, `scripts/umbra-release.env`, `scripts/check-frozen.sh`).
   - Retire legacy `site/` and `scripts/site-check.sh`; keep `web/` (Astro + Starlight) as the documentation site.
   - Retire the `umbra-bootstrapper` subtree mirror once v2 ships; keep v1.0 `bootstrapper/` working on `main` during incremental phases 0–3, then replace it in Phase 4.

## Consequences

- Removes ~10,200 lines of frozen `umbra-ai` code immediately in Phase 0 and replaces ~6,368 lines of Bash + `chezmoi` across Phases 1–4.
- Unifies Linux (Native & WSL), Windows PowerShell, and macOS under one zero-dependency core engine, one `mise.toml`, and plain `config/` files.
- Keeps Bubble Tea v2 isolated inside `tui/go.mod`, enforced by the Go module boundary and `arch_test.go`.
- Requires porting `themes/generate.py` with byte-for-byte parity tests before retiring the Python generator (Phase 2).
- `mise` becomes the single cross-OS tool manager dependency for Layer A tools, with `--skip-tools` and plain `mise.toml` as clean exit paths.
- Before pushing any v2 history publicly, the operator's publication audit must pass on filtered history (per the 2026-11-07 incident).

## Revisit when

- A supported OS requires kernel- or service-level declarative management beyond user-space tools and configs.
- `mise` drops first-class Windows PowerShell support or lacks checksummed backends for core tools.
- A measured bottleneck in `internal/tokens` or `cmd/umbra` justifies revisiting Rust ([ADR 0046](0046-core-language-go-for-v1.md)).
