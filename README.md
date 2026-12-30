<p align="center">
  <img src="brand/logo/eclipse.svg" alt="Umbra" width="96" height="96">
</p>

# Umbra

**Dark by default. Sharp by design.**

A minimal-dependency, cross-OS developer environment engine and design-token system for **Linux (Native & WSL — Ubuntu/Debian, Arch, Fedora, Omarchy), macOS, and Windows PowerShell**, with one color palette everywhere (`umbra`, `void`, `lux`) and strict `personal` vs. `work` boundaries ([ADR 0050](docs/adr/0050-universal-cross-os-architecture.md)).

- [Architecture ADR 0050](docs/adr/0050-universal-cross-os-architecture.md)
- [Architecture Case Study](docs/architecture-case-study.md)
- [Docs & ADRs](docs/README.md) · [Roadmap](ROADMAP.md) · [Changelog](CHANGELOG.md)

## Quick start

The one-liners install the latest release of this repository: the `umbra` binary, `um` linked to it, and the AI directory (the AI-Standard and the Orchestrator) in `~/.local/share/umbra/ai`. The installer checks every file against the release's `checksums.txt`. No GitHub account is needed. Linux (Native & WSL), Omarchy, or macOS:

```sh
curl -fsSL https://raw.githubusercontent.com/robert-rocker/umbra-bootstrapper/main/install.sh | bash
```

Windows (PowerShell 5.1 or PowerShell 7, no admin required, never changes ExecutionPolicy, zero unsigned `.exe` binaries — works with Windows 11 Smart App Control enabled):

```powershell
irm https://raw.githubusercontent.com/robert-rocker/umbra/main/install.ps1 | iex
```

The `umbra-bootstrapper` one-liner URLs stay stable and forward to this repository's installer. On Windows, `install.ps1` runs purely in PowerShell using Microsoft-signed `pwsh`, `winget`, and `wsl.exe` to configure either **Umbra PowerShell 7 (native Windows)** or a **WSL2 Linux distro** (Arch, Ubuntu, or Fedora), then hands off directly to the Linux Corona TUI (`umbra` + `umbra-tui`) inside WSL.

The installer downloads the latest release of this repository, checks every file against the release's `checksums.txt`, and installs:

- `umbra` and `umbra-tui` to `~/.local/bin`, with `um` as a short link to `umbra` when that name is free;
- the AI directory (the AI-Standard and the Orchestrator) to `~/.local/share/umbra/ai` (not on Windows).

On Windows, the installer puts `umbra.exe` and `umbra-tui.exe` in `%LOCALAPPDATA%\umbra\bin` and then runs `umbra setup`, which takes the machine to a ready Linux environment ([ADR 0065](docs/adr/0065-windows-flow-c.md)):

1. it turns on WSL if it is off. This is the only step that needs administrator rights: Windows shows one UAC prompt, then asks for a restart, and setup continues on its own after you sign in again;
2. it installs the distro you pick (Ubuntu LTS, Fedora or Arch Linux), or uses the one you already have;
3. it adds an Umbra profile to Windows Terminal, with a Nerd Font and the theme you pick. It never edits your Terminal `settings.json`, and every change is per user;
4. it runs the Linux setup inside the distro.

It never changes the PowerShell execution policy. `UMBRA_NO_TUI=1` installs `umbra.exe` alone; `umbra setup --distro ubuntu|fedora|arch` runs the same steps without the screens.

`UMBRA_VERSION=vX.Y.Z` installs a fixed release: a pin of `v3.0.0` or higher comes from this repository's releases, a `v2.x` pin from `umbra-bootstrapper`'s. v1 and older install with that tag's own installer, for example `curl -fsSL https://raw.githubusercontent.com/robert-rocker/umbra-bootstrapper/v1.0.0/install.sh | bash`. `UMBRA_NO_AI=1` installs the binary only.

Release candidates (`vX.Y.Z-rc.N`) come from the `dev` branch: try one with `UMBRA_VERSION=vX.Y.Z-rc.N`.

Or build from source (zero third-party Go dependencies in core):

```sh
go build -o umbra ./cmd/umbra
./umbra setup  --mode work                   # run ~/.config/umbra/manifest.json in stages (ADR 0062)
./umbra plan   --mode work --theme lux        # preview any Mode
./umbra apply  --mode work --theme lux        # the first apply records the Mode
./umbra diff                                  # later commands use it
./umbra doctor
./umbra mode set personal --dry-run           # what a Mode change would do
./umbra theme  verify
```

Optional interactive Bubble Tea v2 wizard (isolated in its own Go module under `tui/`):

```sh
(cd tui && go run ./cmd/umbra-tui)
```

## Repo map

Each top-level directory is listed here; `scripts/verify.sh` checks that.

| Path | What it holds |
|---|---|
| `cmd/` | the one zero-dependency cross-OS binary, `umbra` (`um` is a link to it, [ADR 0058](docs/adr/0058-one-binary-umbra.md)): `plan`, `diff`, `apply`, `uninstall`, `mode`, `doctor`, `ai`, `theme`, `completion`, `version`, `--json` |
| `pkg/` | stable stdlib-only public contract (`pkg/umbra`) and runtime composition root (`pkg/umbra/runtime`) consumed by `cmd/` and `tui/` |
| `internal/` | core packages: `domain` (pure manifests, `personal`/`work` policy, planner, doctor), `tokens` (pure-Go theme compiler, WCAG AA contrast, drift & format checks), `deploy` (atomic file deployer, SHA-256 ledger, backups, uninstall), `providers` (`mise`, `apt`, `pacman`, `dnf`, `brew`, `winget`), `platform` (Linux/WSL/Omarchy/macOS/Windows detection), `archtest` (rules A1–A5) |
| `tui/` | localized Go module (`tui/go.mod`) isolating Bubble Tea v2 / Lip Gloss v2 for the optional interactive `umbra-tui` wizard (`en`/`es`, live theme preview) |
| [`ai/`](ai/README.md) | the AI side, imported from `umbra-ai` with its history ([ADR 0052](docs/adr/0052-one-monorepo-umbra.md)): the AI-Standard (`standard/`, `adapters/`, `profiles/`, `routing/`, `evals/`, `tools/`), `context/` and [`orchestrator/`](ai/orchestrator/README.md) (from M3); a uv workspace; its own `scripts/verify.sh` |
| `config/` | embedded plain shared dotfiles across Linux, WSL, Omarchy, macOS, and Windows PowerShell (Starship, Zsh, PowerShell `$PROFILE`, Neovim, Zellij, Ghostty, fastfetch, Omarchy Lua) |
| `manifests/` | embedded declarative manifests: `mise.toml` (universal Layer A toolchain) and its `mise.lock` (ADR 0060), profiles (`personal`, `work`), OS primitives (`linux`, `macos`, `windows`), tool catalog, and `config/` mappings |
| [`brand/`](brand/README.md) | single color map (`brand/tokens/umbra.json`) and brand SVG logos |
| `themes/` | generated plain theme outputs compiled by `umbra theme build`; `themes/omarchy/umbra/` is mirrored to `omarchy-umbra-theme` (public, [ADR 0019](docs/adr/0019-omarchy-theme-via-theme-install.md)) |
| [`web/`](web/README.md) | documentation site (Astro + Starlight): landing, philosophy, docs, manifest-generated reference ([plan](docs/plans/site.md)) |
| [`docs/`](docs/README.md) | ADRs (0002–0050), [Architecture Case Study](docs/architecture-case-study.md), testing, release records |
| [`packaging/`](packaging/msix/README.md) | Windows Microsoft Store MSIX manifest, Eclipse Store icon assets, and `pack-msix.ps1` bundle builder |
| `scripts/` | `verify.sh`, pre-commit hook, privacy guard, project mirrors, `release-dist.sh` (release assets) ([testing](docs/testing.md)) |

The glossary is [CONTEXT.md](CONTEXT.md); the consolidation in progress is [docs/plans/consolidation.md](docs/plans/consolidation.md).

## Work on Umbra

```sh
git clone git@github.com:robert-rocker/umbra.git && cd umbra
scripts/install-hooks.sh   # pre-commit hook: vault leak guard and fast checks on staged files
scripts/verify.sh          # static checks, zero-dep core + archtest (A1-A5), tui, themes, docs
```

## Verify a release

Each release carries `checksums.txt` and build provenance for every file listed in it:

```sh
gh attestation verify umbra_linux_amd64.tar.gz --repo robert-rocker/umbra
```

## Code signing policy

Free code signing provided by [SignPath.io](https://about.signpath.io), certificate by [SignPath Foundation](https://signpath.org).

- **What is signed:** the Windows binaries `umbra.exe` and `umbra-tui.exe` in the `umbra_windows_*.zip` and `umbra-tui_windows_*.zip` release files. Nothing else is signed with this certificate.
- **How:** only binaries built by this repository's [release workflow](.github/workflows/release.yml) on GitHub-hosted runners, from a tagged commit of this repository, are submitted for signing. Nothing built on a personal machine is signed.
- **Approval:** each signing request is approved by hand for a release tag. A request that does not come from that workflow and tag is rejected.
- **Team roles:** [robert-rocker](https://github.com/robert-rocker) is the sole maintainer: the reviewer and merger of every commit published here, and the approver of every signing request.
- **Until signing is in place:** releases published before the first signed one are unsigned; their `checksums.txt` and build provenance (above) still let you verify them.

## Privacy

This program will not transfer any information to other networked systems unless specifically requested by the user or the person installing or operating it. Umbra collects no telemetry. It downloads only what the environment you choose needs: its own release files from this repository, and the packages, tools, fonts and Linux distribution that setup installs, from their official sources.

This repository is public, so what is committed here is public. Run `scripts/install-hooks.sh` in each clone: the pre-commit hook blocks home paths, personal e-mail addresses, `.env`, `.pem` and `.key` files. `python3 -I scripts/privacy-scan.py tree .` scans the tree; it reads work, employer and client names from `UM_PRIVACY_WORK_TERMS` (`a|b`, never committed) and prints `work-term: not checked (UM_PRIVACY_WORK_TERMS unset)` when it is unset.

## License

Code and configs are MIT: see [LICENSE](LICENSE). Brand artwork and wallpapers are [CC BY 4.0](https://creativecommons.org/licenses/by/4.0/) ([ADR 0015](docs/adr/0015-licenses-for-public-repos.md)). Security reports: see [SECURITY.md](SECURITY.md).
