# Case Study: Restructuring Umbra into a Zero-Dependency, Cross-OS Developer Environment Engine

> **Audience:** Staff / Tech Lead engineering portfolio, architecture review, and tech-talk source material.  
> **Decision Record:** [ADR 0050](adr/0050-universal-cross-os-architecture.md) · **Migration PRs:** #50–#55

---

## 1. The Problem

By v1.0.0, **Umbra** had grown to **~42,000 lines across ~750 files**, yet supported only Ubuntu, Arch, WSL, and Omarchy — with **zero** native Windows PowerShell, macOS, or Fedora support:

- **Accidental layering:** a Go/Bubble Tea TUI (~7,700 LOC, ~25 transitive dependencies) shelled out to ~6,368 lines of Bash scripts, which invoked `chezmoi` templates, which in turn ran more Bash `run_onchange_` scripts.
- **Hidden runtime dependencies:** theme generation and validation depended on Python 3 (`themes/generate.py`, 1,085 LOC), which fails out-of-the-box on native Windows due to the Microsoft Store stub.
- **Monorepo drag:** ~10,200 lines of frozen `umbra-ai` code, a retired static `site/`, duplicated `bootstrapper/themes/` outputs, and `git subtree split` mirror machinery slowed down every change.

**Goal:** Restructure Umbra around **minimal dependencies**, **universal cross-OS tooling** (Linux Native & WSL, Windows PowerShell, macOS), **plain exit paths**, and **compiler-enforced architectural boundaries**.

---

## 2. Alternatives Considered

| Option | Runtime Dependencies | Cross-OS Parity | Work-Laptop Safety | Exit Path | Verdict |
|---|---|---|---|---|---|
| **Keep v1 (Bash + `chezmoi` + Go TUI)** | Bash, `chezmoi`, Python 3, `fnm`, `uv`, `rustup`, `umbra-setup` | Linux/WSL only | Medium (sudo + distro drift) | Tied to `chezmoi` templates | **Rejected** — maintenance scales linearly per distro |
| **v2 Draft (Nix + Home Manager + WinGet DSC)** | Nix daemon, `/nix/store`, Home Manager, nix-darwin, WinGet DSC, Python 3 | Split across 2 unrelated ecosystems | Low (Nix daemon often blocked by corporate IT) | Tied to Nix DSL | **Rejected** — violates minimal-dependency & universal-tooling goals |
| **Adopted (ADR 0050): Zero-Dep Go Core + Localized `/tui` + `mise` + Thin Native PM** | **1 static binary** + **`mise`** (single binary) + built-in OS PM | **Linux (Ubuntu/Arch/Fedora/Omarchy), WSL, macOS, Windows PowerShell** | **High** (rootless `mise`, symlink-to-copy fallback, strict `work` policy) | **Plain `config/` + `mise.toml`** | **Accepted** — one core engine, zero supply-chain bloat |

---

## 3. System Architecture

```mermaid
flowchart TB
    subgraph Entry["1. Thin Entrypoints (~60 lines, SHA-256 verified)"]
        SH["install.sh (Linux / WSL / macOS)"]
        PS["install.ps1 (Windows PowerShell)"]
    end

    subgraph Core["2. Zero-Dependency Root Go Module: go.mod (0 external deps)"]
        CLI["cmd/umbra (plan · diff · apply · uninstall · doctor · theme)"]
        PKG["pkg/umbra (Pure public contract) + pkg/umbra/runtime (Composition root)"]
        DOM["internal/domain (Pure manifests, personal|work policy, Planner, Doctor)"]
        TOK["internal/tokens (Pure Go theme compiler, WCAG AA, drift, PNG stamps)"]
        DEP["internal/deploy (Atomic writes, SHA-256 ledger, backups, marked blocks)"]
        PRV["internal/providers (mise · apt · pacman · dnf · brew · winget)"]
        PLT["internal/platform (Probe-abstracted Linux/WSL/Omarchy/macOS/Windows)"]
    end

    subgraph TUI["3. Localized Go Module: tui/go.mod"]
        WIZ["tui/cmd/umbra-tui (Bubble Tea v2 + Lip Gloss v2, en/es, live theme preview)"]
    end

    SH --> CLI
    PS --> CLI
    CLI --> PKG
    WIZ --> PKG
    PKG --> DOM
    PKG --> TOK
    PKG --> DEP
    PKG --> PRV
    PKG --> PLT
```

---

## 4. Key Architectural Decisions & Inner Details

### 4.1 Compiler- & AST-Enforced Module Boundaries (`internal/archtest`)
Rather than relying on code-review convention, five architectural invariants execute on every `go test ./...`:

1. **Rule A1 (Zero-dep core):** parses root `go.mod` and fails if any `require` directive exists.
2. **Rule A2 (Pure domain, tokens, and contract):** walks Go ASTs of `pkg/umbra`, `internal/domain`, and `internal/tokens`, failing on any import of `os`, `os/exec`, `io/fs`, `net`, `syscall`, or any `time.Now()` call.
3. **Rule A3 (Localized `/tui`):** walks all root-module `.go` files and forbids importing `charm.land/*`, `github.com/charmbracelet/*`, or `tui/*`. Because `tui/` is an independent Go module (`tui/go.mod`), Go's compiler additionally forbids `tui/` from importing any `internal/*` package — forcing all UI-to-core interaction through the narrow `pkg/umbra` facade.
4. **Rule A4 (Domain isolation):** forbids `internal/domain` from importing `platform`, `providers`, `deploy`, `runtime`, or `cmd`.
5. **Rule A5 (Work-mode policy invariant):** parses the real repository manifests and verifies that no `work_safe: false` tool, config, or OS hook is permitted under the `work` profile.

### 4.2 Deterministic State Reconciliation & Windows Resilience (`internal/deploy`)
- Every managed config file is tracked in `<StateDir>/state.json` with its SHA-256 hash, deployment mode (`symlink` or `copy`), and backup path.
- **Idempotency:** `umbra diff` and re-running `umbra apply` perform zero writes when desired content matches disk (`configs_changed=0`).
- **Windows corporate-laptop resilience:** when symlinks are requested (`--symlink`) on Windows without Developer Mode privileges, deployment falls back gracefully to a hash-tracked managed copy and refuses to overwrite hand-edited files unless `--force` is passed.
- **Reversibility:** `umbra uninstall` removes managed files, restores pre-existing backups, and strips marked `# >>> umbra >>>` blocks from PowerShell `$PROFILE` without touching surrounding user lines.

### 4.3 Pure-Go Design Token Compiler & Accessibility Gate (`internal/tokens`)
- Replaced 1,085 lines of Python (`themes/generate.py`) with a pure stdlib Go compiler verified **byte-for-byte** against all existing outputs across `umbra`, `void`, and `lux`.
- Computes WCAG 2.1 relative luminance and contrast ratios programmatically (`umbra theme contrast`), scans all theme assets for unauthorized hex values (`umbra theme drift`), validates JSON/XML plist/TOML/Omarchy core keys (`umbra theme validate`), and parses PNG `IHDR`/`tEXt` chunks in pure Go (`encoding/binary` + `crypto/sha256`) to verify 4K wallpaper stamps without external binaries.

### 4.4 Universal Layer A (`mise`) + Thin Native Layer B
- Moving ~75% of CLI and language tools (`starship`, `ripgrep`, `fd`, `bat`, `eza`, `fzf`, `zoxide`, `neovim`, `lazygit`, `node`, `pnpm`, `uv`, `rust`, `kubectl`, `helm`, `k3d`, `gh`) into one declarative `manifests/mise.toml` eliminated per-distro package-name branching and root/sudo requirements across Linux, WSL, macOS, and Windows PowerShell.
- Native OS adapters (`apt`, `pacman`, `dnf`, `brew`, `winget`) are reduced to ~140 lines of Go covering only OS/GUI primitives (`git`, `zsh`, `PowerShell 7`, `Windows Terminal`, `Ghostty`, Nerd Fonts).

---

## 5. Measurable Impact & Reproducible Evidence

| Metric | Before (v1.0.0) | After (v2 / ADR 0050) |
|---|---|---|
| Core external Go dependencies | ~25 transitive deps (Charm stack in core) | **0** (100% Go stdlib; Charm isolated in `tui/go.mod`) |
| Shell / `chezmoi` installer footprint | 6,368 LOC across 156 files (`bootstrapper/env`) | **~130 LOC total** (`install.sh` + `install.ps1` thin wrappers) |
| Python runtime dependency | Required (`themes/generate.py`, 1,085 LOC) | **Eliminated** (pure-Go `umbra theme verify`) |
| Supported OS targets | Ubuntu, Arch, WSL, Omarchy | **Ubuntu/Debian, Arch, Fedora, Omarchy, WSL, macOS, Windows PowerShell** |
| Uninstall & rollback | Manual / unsupported | **First-class `umbra uninstall`** (removes managed files, restores backups) |
| Architecture enforcement | Review-only | **Automated AST & `go.mod` tests** (`TestA1`–`TestA5` in CI) |

### Automated Cross-OS Proof Matrix (`.github/workflows/matrix.yml`)
Every pull request executes the full lifecycle (`plan → apply (with pre-existing file backup) → diff (0 pending) → re-apply (0 changed) → uninstall (backup restored, ledger deleted)`) across:
- **Native runners:** `ubuntu-latest`, `macos-latest`, `windows-latest` (both `personal` and `work` profiles, across `umbra`, `void`, `lux`).
- **Fresh Linux containers:** `ubuntu:26.04` (`apt`), `archlinux:latest` (`pacman`), `fedora:latest` (`dnf`).
- **Privacy & security gate:** vault leak guard, home-path/email scan, and pre-commit hook fixture tests.
