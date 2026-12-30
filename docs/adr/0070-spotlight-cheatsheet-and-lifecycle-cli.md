# 0070 · Spotlight cheatsheet launcher and powerhouse lifecycle CLI

- Status: Accepted (approved by operator: "Approved!", 2026-12-29)
- Date: 2026-12-29
- Design: [powerhouse-design.md](../plans/powerhouse-design.md) D19–D25
- Relates to: [0050](0050-universal-cross-os-architecture.md), [0058](0058-one-binary-umbra.md), [0060](0060-mise-stays-nix-not-adopted.md), [0067](0067-mise-first-layer-b-minimal.md)

## Context

Umbra currently ships setup, reconciliation, diagnostic, and theme commands (`setup`, `plan`, `diff`, `apply`, `uninstall`, `mode`, `doctor`, `theme`, `ai`, `orchestrator`, `completion`, `version`). Once an environment is bootstrapped, users still lack:

1. **Instant command discovery:** remembering aliases, `fzf`/`zellij`/`lazygit`/`nvim` keybinds, installed `mise` tools, and `umbra` subcommands without leaving the terminal or opening a browser.
2. **Everyday lifecycle commands:** updating Umbra + tools + caches safely, adding/removing a single `mise` tool without re-running the full wizard, and pruning stale tool versions, caches, logs, and old config backups.

Any cheatsheet or update design must uphold Umbra's architectural boundaries (Rules A1–A5 in `internal/archtest/arch_test.go`), corporate offline/filtered network guarantees ([ADR 0060](0060-mise-stays-nix-not-adopted.md)), and privacy contract (zero unsolicited outbound network requests).

## Decision

1. **"Apple Spotlight" cheatsheet (`umbra cheat [query]` + shell hotkey `Alt+/` and `Ctrl+_`/`Ctrl+/`).**
   - **Boundary preservation (Rules A1 & A3):** add a pure/stdlib indexing package (`internal/cheat`) in the root Go module. Interactive TTY invocations launch a centered, theme-aware Spotlight modal in `umbra-tui` (`umbra-tui spotlight`); non-TTY invocations, direct queries, and `--json` run directly in `cmd/umbra` without Bubble Tea.
   - **Offline-first sources + opt-in network:**
     1. Embedded Umbra catalog (Umbra CLI commands, `tools.json` utilities, shell abbreviations, and `fzf` / `zellij` / `lazygit` / `nvim` keybinds).
     2. User custom Markdown cheatsheets in `~/.config/umbra/cheats/*.md` (unmanaged escape hatch never overwritten by Umbra).
     3. Local `tealdeer` (`tldr`) offline page cache (`<5 ms`, zero network).
     4. Explicit opt-in `cheat.sh` lookup (`Ctrl+O` inside Spotlight or `umbra cheat --online <topic>`), preserving zero unsolicited network traffic.
   - **Shell prompt insertion:** invoking Spotlight via `Alt+/` or `Ctrl+/` (`0x1F` `^_`) in Fish, Zsh, or PowerShell prints the chosen command template to a temp/stdout channel and inserts it directly onto the active prompt buffer (`commandline -r`, ZLE `BUFFER`, or `PSReadLine::Insert`) for immediate editing.
2. **Reproducible-by-default `umbra update`.**
   - Flags: `--self`, `--tools`, `--latest`, `--check`, `--dry-run`, `--json`.
   - **Default (reproducible, zero `api.github.com`):** checks and installs the latest checksum-verified `umbra` + `umbra-tui` (+ `ai/`) release, syncs `mise` tools and Fish/Zsh plugins to that release's tested `mise.lock` and content pins (`--locked`), runs `mise prune`, refreshes `tealdeer` offline pages (`tldr --update`), and rebuilds shell init and `cmd-hints.tsv` caches.
   - **`--latest` (explicit opt-in):** runs floating upstream `mise upgrade`, `fisher update`, and `antidote update` for users wanting bleeding-edge versions ahead of an Umbra release.
3. **Single-tool CLI management: `umbra tool <list|add|remove|info>` (`--json`).**
   - Mutates `manifest.json` `tools.add` / `tools.remove` deltas while enforcing Mode `work_safe` filtering (Rule A5, [0055](0055-one-mode-per-environment.md)) and tool dependency closure (`requires`), then installs or uninstalls through `MiseProvider` without re-running the full setup wizard.
4. **Housekeeping: `umbra clean` (`--cache`, `--dry-run`, `--json`).**
   - Runs `mise prune` (plus `mise cache clear` when `--cache` is passed), trims stale setup logs, and removes superseded config backups while keeping the latest recovery backup.
5. **Expanded `umbra doctor`.**
   - Add diagnostic checks for `mise` lock/shim health, active theme variant and prompt style drift, Fish/Zsh plugin bundle freshness, and `tealdeer` / `cmd-hints.tsv` cache readiness.

## Consequences

- **Positive:** Turns Umbra from a one-shot bootstrapper into a daily developer cockpit with zero third-party Go dependencies in `cmd/umbra` and zero unsolicited network requests.
- **Positive:** Reproducible `umbra update` guarantees corporate environments behind `api.github.com` filters can stay current strictly through verified releases and lockfiles, while `--latest` unlocks floating upgrades when desired.
- **Positive:** `~/.config/umbra/cheats/*.md` lets teams and individuals index project- or domain-specific runbooks inside the same Spotlight modal.
- **Trade-off:** Launching `umbra-tui spotlight` spawns a separate Bubble Tea binary (~10–20 ms startup) on hotkey press to keep `cmd/umbra` dependency-free (Rule A1); non-interactive CLI queries stay in `cmd/umbra` with sub-5 ms startup.
- **Trade-off:** `tldr --update` inside `umbra update` requires network access to fetch the `tldr-pages` archive; when offline or blocked, it logs a warning and keeps the existing local cache intact.

## Revisit when

- `umbra-tui` and `umbra` are merged into a single binary (for example, if Windows code-signing requires one executable, as noted in `setup-v2-design.md` D3).
- Users ask to publish or subscribe to shared remote cheatsheet packs inside Spotlight (would require explicit opt-in and checksum/privacy review).
- `umbra tool` needs to manage non-`mise` OS packages or optional plugins in addition to `manifests/tools.json`.
