# Design · Umbra Powerhouse: `mise`-first toolchain, shell intelligence, prompt styles, Spotlight cheatsheet, and lifecycle CLI

- Status: Accepted (approved by operator: "Approved!", 2026-12-29)
- Date: 2026-12-29
- Source: the operator's 3-round grill session of 2026-12-29 (all recommendations accepted, with `eclipse` updated to heavy `┏━`/`┗━` box-drawing lines)
- ADRs: [0067](../adr/0067-mise-first-layer-b-minimal.md) (`mise`-first & minimal Layer B), [0068](../adr/0068-shell-intelligence-fish-and-antidote-zsh.md) (Fish pins, Antidote Zsh & command hints), [0069](../adr/0069-prompt-styles-and-preview.md) (prompt styles & `ScreenPrompt`), [0070](../adr/0070-spotlight-cheatsheet-and-lifecycle-cli.md) (Spotlight cheatsheet & lifecycle CLI)
- Relates to: [setup-v2-design.md](setup-v2-design.md), [0050](../adr/0050-universal-cross-os-architecture.md), [0055](../adr/0055-one-mode-per-environment.md), [0060](../adr/0060-mise-stays-nix-not-adopted.md), [0064](../adr/0064-fish-is-the-default-shell.md), [0065](../adr/0065-windows-flow-c.md)

## 1. Intent

`umbra setup` already takes a fresh Linux, WSL, Omarchy, or Windows machine from a one-liner to a working environment in stages ([ADR 0062](../adr/0062-umbra-setup-manifest-and-stages.md), [ADR 0065](../adr/0065-windows-flow-c.md)). What comes **after** bootstrap still feels like a minimal dotfiles starter rather than a daily developer powerhouse:

- `mise` locks 23 tools, yet OS packages in `manifests/os/linux.json` still carry `python3`, `zsh-autosuggestions`, `zsh-syntax-highlighting`, and unconditional `build-tools`, while existing `delta` and `btop` configs have no matching catalog entries and Fish skips `mise activate fish`.
- Fish and Zsh lack rich inline/muted command overviews (typing `fz` should surface `fzf · Command-line fuzzy finder`), Fish has only two utility plugins (`fzf.fish`, `autopair.fish`), and Zsh still leans on distro packages instead of a predictable, static userspace bundler.
- `config/starship/starship.toml` ships a single prompt layout (`╭─` / `╰─`) and embeds only `[palettes.umbra]`, leaving `void` and `lux` variants unstyled in the prompt and offering no style preview during setup.
- There is no instant offline command cheatsheet ("Apple Spotlight" for the terminal) and no `umbra update`, `umbra tool`, `umbra clean`, `umbra prompt`, or `umbra theme set` commands for day-two maintenance.

This design turns Umbra into a cohesive, customizable developer powerhouse and bootstrapper while keeping dependencies minimal, corporate-offline compatibility intact, and maintenance predictable.

## 2. Goals, non-goals, anti-goals

**Goals**
- G1. Push `mise` to the center of Umbra's toolchain (`manifests/tools.json` + `manifests/mise.toml` + `manifests/mise.lock`), shrinking OS Layer B to `git`, `curl`, and the login shell (plus conditional `build-tools`).
- G2. Deliver fast, predictable, API-free shell intelligence for both Fish (`fisher` pins) and Zsh (`Antidote` pins) with `carapace` completions and `<1 ms` muted command hints while typing.
- G3. Make Starship prompt **style** (`eclipse`, `zen`, `capsule`, `orbit`) orthogonal to **theme variant** (`umbra`, `void`, `lux`), compile all three palettes from `brand/tokens/umbra.json`, preview prompts in a new TUI `ScreenPrompt` step, and support instant switching afterwards.
- G4. Ship an offline-first, theme-aware "Apple Spotlight" cheatsheet (`umbra cheat` + shell hotkeys) powered by an embedded Umbra catalog, custom user markdown files, local `tealdeer` (`tldr`), and opt-in `cheat.sh`.
- G5. Add cohesive day-two lifecycle commands (`update`, `tool`, `clean`, `prompt`, `theme set`) and richer `doctor` checks, plus clean unmanaged escape hatches for personal customization.

**Non-goals (this design)**
- Replacing `mise` with Nix or Home Manager ([ADR 0060](../adr/0060-mise-stays-nix-not-adopted.md) stands).
- Expanding into desktop WM/compositor redesign (Hyprland/Waybar/GlazeWM remain separate tracks).
- Forcing immediate migration of `config/powershell/packages.json` off `winget` in Phase P1 (tracked as an optional follow-up once the expanded `mise.lock` is verified on `windows-x64`).
- Adding extended heavy tools (`go`, `bun`, `lazydocker`, `k9s`, `hyperfine`) to `full` in this cycle (easy follow-up additions to `manifests/tools.json` later).

**Anti-goals** (failure even if it technically works)
- Any outbound call to `api.github.com` during default installs or default `umbra update`.
- Any `vfox:` backend inside `manifests/mise.lock` (`TestNoToolUsesAVfoxBackend`).
- Any unsolicited outbound network request (such as automatic `cheat.sh` queries) violating `README.md` §Privacy.
- Any third-party Go dependency added to root `go.mod` or any `tui/` import from `cmd/` / `pkg/` / `internal/` (Rules A1, A3).
- Shadowing standard POSIX commands (`ls`, `cat`, `rm`, `cp`, `mv`) with surprising defaults.
- Overwriting user-owned override files (`local.fish`, `.zshrc.local`, `~/.config/umbra/starship.toml`, `~/.config/umbra/cheats/*.md`).
- Breaking `work` Mode boundaries (`work_safe: false` filtering, Rule A5, [ADR 0055](../adr/0055-one-mode-per-environment.md)).

## 3. Constraints

- **A1 (zero-dep core):** root `go.mod` keeps zero external `require` entries; Bubble Tea v2 / Lip Gloss v2 stay strictly inside `tui/`.
- **A2 (pure core packages):** `pkg/umbra`, `internal/domain`, and `internal/tokens` perform no OS, filesystem, network, or wall-clock I/O.
- **A3 (localized TUI):** root packages never import `tui/`; Spotlight UI lives in `tui/`, while indexing lives in stdlib-only `internal/cheat/`.
- **A5 (Mode safety):** `work` Mode blocks every non-`work_safe` tool, config, or hook across `plan`, `apply`, `setup`, and `umbra tool`.
- **No GitHub API at install/update time:** `mise` installs from `manifests/mise.lock` with `--locked` ([ADR 0060](../adr/0060-mise-stays-nix-not-adopted.md)); Fish and Zsh plugins install from SHA-256 content-pinned `codeload.github.com` tag tarballs ([ADR 0064](../adr/0064-fish-is-the-default-shell.md)).
- **Privacy:** no telemetry; `cheat.sh` is strictly opt-in (`Ctrl+O` or `--online`).
- **E2E timing discipline:** `minimal`, `default`, and `full` stay measured in `cmd/umbra-e2e` ([ADR 0063](../adr/0063-e2e-setup-suite.md)).

## 4. Approaches considered

### 4.1 Zsh plugin manager (`oh-my-zsh` vs `zimfw` vs `Antidote`)

| Criterion | `oh-my-zsh` | `zimfw` | `Antidote` (selected) |
|---|---|---|---|
| **Startup latency** | 150–500 ms+ (heavy sequential init) | ~15–25 ms (static `init.zsh` + `.zwc`) | ~15–25 ms (static `.zsh_plugins.zsh`, **0 ms manager overhead**) |
| **Config predictability** | Low (100+ implicit aliases/options, opaque load order) | Medium-High (opinionated modules overlap `config/zsh/core.zsh`) | **Very High** (pure bundler, zero framework opinions, explicit order & `kind:defer`) |
| **Offline / corporate install** | Runtime monolithic git repo clone | `git clone` against GitHub | **SHA-256 content-pinned `codeload.github.com` tarballs**, zero GitHub API, leaves `antidote` usable |
| **Maintainability** | High drift / override sprawl | Must reconcile `.zimrc` with Umbra's `core.zsh` | **Minimal**: parity with `fisher` (`manifests/zsh.json` mirrors `manifests/fish.json`) |

- **Picked:** `Antidote` via shared content-verified tarball extraction ([ADR 0068](../adr/0068-shell-intelligence-fish-and-antidote-zsh.md)).

### 4.2 Inline command descriptions while typing

- **(a) Pre-indexed `<1 ms` hint (`cmd-hints.tsv`) + `carapace` Tab menus (picked):** Zsh uses native `zle -M` 1-line status message below the prompt; Fish uses muted `fish_right_prompt` while typing token 1 (zero cursor/scroll jitter on 2-line `eclipse` prompts). Zero subshell forks per keystroke; coexists cleanly with `fzf-tab` and `zsh-autosuggestions`.
- **(b) Tab menus only (`carapace` + `fzf-tab` / Fish pager):** clean, but does not satisfy the user's desire to see a muted description as they type `fz` before pressing `Tab`.
- **(c) Full keystroke dropdown (`marlonrichert/zsh-autocomplete`):** conflicts with `fzf-tab`, adds visual noise, and degrades badly on WSL `/mnt/*` filesystem traversal.

### 4.3 Spotlight cheatsheet launcher

- **(a) Centered `umbra-tui spotlight` modal + offline `tealdeer` + opt-in `cheat.sh` (picked):** matches Umbra's Bubble Tea v2 theme tokens (`umbra`/`void`/`lux`), inserts selected commands directly into the active shell prompt buffer, works completely offline, and degrades gracefully to stdout/`--json` when non-interactive.
- **(b) `fzf --preview` wrapper only:** fast, but cannot deliver the cohesive Umbra Spotlight card layout, custom keybind hints (`Ctrl+O` for `cheat.sh`), or unified `umbra`/`void`/`lux` chrome.
- **(c) Automatic `cheat.sh` fallback on miss:** rejected because it violates `README.md` §Privacy (unsolicited outbound network calls on typos or internal command names).

### 4.4 `umbra update` policy

- **(a) Reproducible by default, `--latest` opt-in (picked):** updates `umbra`/`umbra-tui` (+ `ai/`) to the latest checksum-verified release, syncs `mise` tools and Fish/Zsh plugins to that release's tested `mise.lock` and content pins (`--locked`, zero `api.github.com`), runs `mise prune`, refreshes `tealdeer` and hint caches. Users who want bleeding-edge upstream versions ahead of an Umbra release pass `--latest`.
- **(b) Floating upstream by default:** breaks corporate networks blocking `api.github.com` and sacrifices reproducible lockfile testing.

## 5. Decisions

| # | Decision | Source |
|---|---|---|
| D1 | Expand `manifests/tools.json` + `manifests/mise.toml` with 8 non-`vfox` CLI tools (23 → 31 total), locked in `manifests/mise.lock` for all 5 platforms | R1 A3, R3 A1 |
| D2 | Profile tiering: `minimal` adds `tealdeer`, `delta`, `carapace`; `default` adds `jq`, `yq`, `btop`, `glow`; `full` adds `dust` | R3 A1 |
| D3 | Remove OS `python3` from `manifests/os/linux.json`; `stage_ai.go` runs `ai/tools/umbra_ai.py` via `uv` (pinned by `ai/.python-version`) | R1 A3 |
| D4 | Remove OS `zsh-autosuggestions` and `zsh-syntax-highlighting` from `manifests/os/linux.json`; deliver Zsh plugins via userspace tarballs | R1 A1, A3 |
| D5 | Gate `build-tools` (`build-essential` / `base-devel` / `@development-tools`) on selected tools requiring native compilation (e.g., `rust`) | R1 A3 |
| D6 | Activate `mise` interactively in `config/fish/conf.d/umbra.fish` and pre-cache version-keyed init/completion scripts under `~/.cache/umbra/shell/` | R1 A3 |
| D7 | Adopt `Antidote` (`mattmc3/antidote`) for Zsh via SHA-256 content-pinned `codeload.github.com` tarballs (`manifests/zsh.json`), compiling a static bundle | R1 A1 |
| D8 | Generalize `internal/fishplug` into a shared content-verified archive installer serving both Fish and Zsh on Linux and macOS | R1 A1, R2 A2 |
| D9 | Fish pins: keep `fisher`, `fzf.fish`, `autopair.fish`; add `sponge`, `puffer-fish`, `fish-abbreviation-tips` (`done` was removed later: [ADR 0068](../adr/0068-shell-intelligence-fish-and-antidote-zsh.md)) | R2 A2 |
| D10 | Zsh pins: `antidote`, `Aloxaf/fzf-tab`, `zsh-autosuggestions`, `zsh-completions`, `fast-syntax-highlighting` (last) + daily cached `compinit -C` | R2 A2 |
| D11 | Command descriptions: `carapace` (via `mise`) powers Fish native muted pager & Zsh `fzf-tab`; pre-built `cmd-hints.tsv` powers `<1 ms` live hints | R1 A2, R2 A3 |
| D12 | Live hint placement: Zsh uses native `zle -M` below the prompt (clears on space/Enter); Fish uses muted `fish_right_prompt` (no jitter on 2-line `eclipse`) | R2 A3 |
| D13 | Shared non-shadowing ergonomics in Fish (`abbr`) & Zsh (functions/aliases): `ll`, `la`, `lt`, `mkcd`, `g`, `lg`, `pn`, `..`, `...` (never shadow `ls`/`cat`/`rm`/`cp`/`mv`) | R2 A2 |
| D14 | Compile all 3 palettes (`umbra`, `void`, `lux`) from `brand/tokens/umbra.json` into Starship configs | R1 A4, R2 A1 |
| D15 | Ship 4 orthogonal prompt styles: `eclipse` (heavy `┏━`/`┗━` 2-line cockpit), `zen` (minimal frameless), `capsule` (Nerd Font rounded pills), `orbit` (1-line with `[mode]` badge) | R1 A4, R2 A1 |
| D16 | Bump `SetupManifestVersion` from 2 → 3 adding `"prompt"`, migrating v1/v2 manifests seamlessly to `eclipse` | R2 A1 |
| D17 | Add TUI `ScreenPrompt` right after `ScreenTheme` with 3-state live prompt mockups (clean, dirty + runtimes + duration, error `✗`); `t` live-cycles theme | R2 A1, R3 A3 |
| D18 | Windows Flow C (`--from-windows`): keep skipping `ScreenTheme` inside WSL (carried from Windows), show `ScreenPrompt` in WSL using carried theme; native PowerShell shows `ScreenPrompt` after `ScreenTheme` | R3 A3 |
| D19 | Build centered `umbra-tui spotlight` modal launched by `umbra cheat [query]` + shell hotkeys (`Alt+/`, `Ctrl+/` / `^_`), inserting chosen command onto live prompt buffer | R1 A5, R2 A4 |
| D20 | Spotlight offline-first 3-tier sources: (1) embedded Umbra catalog/keybinds, (2) `~/.config/umbra/cheats/*.md`, (3) local `tealdeer`; opt-in `cheat.sh` via `Ctrl+O` or `--online` | R1 A5, R2 A4 |
| D21 | `umbra update` (`--self`, `--tools`, `--latest`, `--check`, `--dry-run`, `--json`): reproducible `--locked` default; `--latest` opts into floating upstream upgrades | R2 A4, R3 A2 |
| D22 | `umbra tool <list|add|remove|info>` (`--json`): updates `manifest.json` deltas honoring `work_safe` & `requires`, executes via `MiseProvider` | R2 A4 |
| D23 | `umbra clean` (`--cache`, `--dry-run`, `--json`): runs `mise prune` (and `mise cache clear` with `--cache`), trims stale logs and old backups | R2 A4 |
| D24 | Expand `umbra doctor` with `mise` lock/shim, theme & prompt drift, Fish/Zsh plugin freshness, and `tealdeer`/hint cache checks | R1 A3, R2 A4 |
| D25 | Preserve unmanaged local customization escape hatches: `~/.config/fish/conf.d/local.fish`, `~/.zshrc.local`, `~/.config/umbra/cheats/*.md`, `~/.config/umbra/starship.toml` | R2 A4 |
| D26 | Add `umbra prompt [list|set <style>]` and `umbra theme set <umbra|void|lux>` for instant post-setup switching without re-running the wizard | R2 A1 |

## 6. Detailed Architecture

### 6.1 `mise` catalog expansion & Layer B slimming

**New tools added to `manifests/tools.json` and `manifests/mise.toml` (all non-`vfox`):**

| ID | `mise_pkg` (target backend) | Command | Profiles | Notes |
|---|---|---|---|---|
| `tealdeer` | `tealdeer` (`aqua:`) | `tldr` | `minimal`, `default`, `full` | Offline `tldr-pages` cache backing Spotlight |
| `delta` | `delta` (`aqua:`) | `delta` | `minimal`, `default`, `full` | Activates existing `config/git/umbra.gitconfig` in `manifests/configs.json` |
| `carapace` | `aqua:carapace-sh/carapace-bin` | `carapace` | `minimal`, `default`, `full` | Multi-shell completions & muted descriptions |
| `jq` | `jq` (`aqua:`) | `jq` | `default`, `full` | JSON processor |
| `yq` | `yq` (`aqua:`) | `yq` | `default`, `full` | YAML/JSON/TOML processor |
| `btop` | `btop` (`aqua:`/`github:`) | `btop` | `default`, `full` | Activates existing `themes/btop/umbra*.theme` in `manifests/configs.json` |
| `glow` | `glow` (`aqua:`) | `glow` | `default`, `full` | Terminal Markdown renderer |
| `dust` | `dust` (`aqua:`) | `dust` | `full` | Visual disk usage analyzer |

**OS Layer B (`manifests/os/linux.json`) before vs. after:**

| Package ID | Before | After |
|---|---|---|
| `git` | `required: true` | `required: true` (kept) |
| `curl` | `required: true` | `required: true` (kept) |
| `fish` / `zsh` | `required: true` | Kept only when chosen as the shell |
| `python3` | `required: true` | **Removed** — `stage_ai.go` invokes `uv` + `ai/.python-version` |
| `zsh-autosuggestions` | `required: false` | **Removed** — delivered via `manifests/zsh.json` |
| `zsh-syntax-highlighting` | `required: false` | **Removed** — replaced by `fast-syntax-highlighting` in `manifests/zsh.json` |
| `build-tools` | `required: true` | **Conditional** — installed only when a selected tool requires native compilation (e.g., `rust`) |

**Shell init caching:** `~/.cache/umbra/shell/` stores version-stamped output files (`mise.<shell>`, `starship.<shell>`, `zoxide.<shell>`, `carapace.<shell>`) with a manifest stamp (`versions.json`). On shell startup, if the cache exists, it is sourced directly (0 subprocess forks). `umbra setup`, `umbra update`, and `umbra prompt set` regenerate stale entries.

### 6.2 Shell intelligence (Fish + Antidote Zsh + `<1 ms` hints)

**Shared content-verified archive installer (`internal/shellplug`, evolved from `internal/fishplug`):**
- Reads pin JSON (`repo`, `ref`, `url`, `sha256`).
- Downloads tarballs strictly from `https://codeload.github.com/<owner>/<repo>/tar.gz/refs/tags/<ref>` (no GitHub API, no `git clone`).
- Computes the deterministic sorted `<relpath>\t<sha256>\n` content checksum before writing a single byte; any mismatch aborts the stage cleanly.
- Extracts into the target shell directory:
  - **Fish:** `functions/`, `conf.d/`, `completions/` → `~/.config/fish/`, writes `~/.config/fish/fish_plugins`.
  - **Zsh:** full plugin tree → `~/.local/share/antidote/plugins/<slug>/`, writes `~/.config/zsh/.zsh_plugins.txt`, compiles static `~/.cache/zsh/plugins.zsh`.

**Pinned plugin rosters:**

| Shell | Plugin Repo | Role |
|---|---|---|
| Fish | `jorgebucaran/fisher` | Plugin manager (kept; `fisher update` remains usable) |
| Fish | `PatrickF1/fzf.fish` | Interactive fzf bindings for history, git, files, processes (kept) |
| Fish | `jorgebucaran/autopair.fish` | Auto-close matching brackets and quotes (kept) |
| Fish | `meaningful-ooo/sponge` | Removes typos/failed commands from history |
| Fish | `nickeb96/puffer-fish` | `...` → `../..`, `!!`, and `!$` text expansions |
| Fish | `gazorby/fish-abbreviation-tips` | Muted reminder when a shorter abbreviation exists |
| Zsh | `mattmc3/antidote` | Static plugin bundler (0 ms runtime manager cost) |
| Zsh | `Aloxaf/fzf-tab` | Umbra-themed fuzzy Tab completion menu |
| Zsh | `zsh-users/zsh-autosuggestions` | Fish-like inline history suggestions |
| Zsh | `zsh-users/zsh-completions` | Additional completion definitions |
| Zsh | `zdharma-continuum/fast-syntax-highlighting` | Syntax highlighting (loaded last) |

**Command-summary hint cache (`~/.cache/umbra/cmd-hints.tsv`):**
- Tab-separated, sorted, deduplicated: `<command>\t<concise one-line description>`.
- Built during `umbra setup` and `umbra update` from:
  1. `manifests/tools.json` (`command`, `alt_commands`, `description` / `description_es` matching `LANG`).
  2. Umbra CLI subcommands and shell abbreviations (`ll`, `la`, `lt`, `mkcd`, `g`, `lg`, `pn`).
  3. First-line descriptions parsed from cached `tealdeer` (`tldr`) pages.
  4. Fallback `whatis` scan for core system binaries (skipped cleanly if `whatis` is absent).
- **Prefix lookup UX (zero forks, `<1 ms`):**
  - Load `cmd-hints.tsv` once into an associative array (Zsh) or global cached map (Fish) on interactive shell start.
  - **Zsh (`zle -M`):** on `zle-line-pre-redraw`, extract token 1 when cursor is on token 1 (`len >= 2`); find exact match or shortest prefix match (e.g., `fz` → `fzf · Command-line fuzzy finder`); display via `zle -M` in muted color below the prompt. Clear immediately on space or Enter. Never touches `POSTDISPLAY`, keeping `zsh-autosuggestions` intact.
  - **Fish (`fish_right_prompt`):** when `commandline -opc` has 1 token (`len >= 2`), output the muted `ash` description on the right prompt (`fzf · Command-line fuzzy finder`), clearing as soon as arguments begin. Eliminates cursor/scroll jitter on 2-line `eclipse` prompts.

**Shared non-shadowing ergonomics (Fish `abbr`, Zsh functions/aliases):**
`ll` (`eza -la --icons=auto --git --group-directories-first`), `la`, `lt` (`eza --tree --level=2`), `mkcd`, `g` (`git`), `lg` (`lazygit`), `pn` (`pnpm`), `..`, `...`. Standard commands (`ls`, `cat`, `rm`, `cp`, `mv`) are never shadowed.

### 6.3 Prompt styles, Manifest v3 & `ScreenPrompt`

**Four orthogonal prompt styles (all paired with `[palettes.umbra]`, `[palettes.void]`, and `[palettes.lux]`):**

1. **`eclipse` (default — heavy 2-line cockpit):**
   ```text
   ┏━ ~/dev/umbra  main !1 +2   1.27 ·  24                        2.4s
   ┗━ ➜
   ```
2. **`zen` (minimal frameless Pure-style):**
   ```text
   ~/dev/umbra main *⇡ 2s
   ❯
   ```
3. **`capsule` (Nerd Font rounded pills):**
   ```text
     umbra    main !1    1.27                             2.4s 
   ❯
   ```
4. **`orbit` (single-line high-density with Mode badge):**
   ```text
   [work] ~/dev/umbra ·  main ↑1 ·  1.27 ❯                         2.4s
   ```

> **Mode badge note:** `orbit` reads `$UMBRA_MODE` exported once at shell startup from `~/.local/state/umbra/mode` (Windows: under `%LOCALAPPDATA%`) so prompts remain fast with zero subprocess spawns. Enforcement of Mode safety continues to read the file directly (preserving D30 in [setup-v2-design.md](setup-v2-design.md)).

**Manifest v3 (`~/.config/umbra/manifest.json`):**

```json
{
  "version": 3,
  "theme": "umbra",
  "prompt": "eclipse",
  "lang": "en",
  "profile": "default",
  "tools": { "add": ["kubectl"], "remove": ["dust"] },
  "shell": { "name": "fish", "make_default": true },
  "ai": { "tools": ["claude", "copilot"], "md_sources": [] },
  "agents": { "orchestrator": true },
  "logins": ["gh", "claude", "copilot"]
}
```

- `SetupManifestVersion = 3` in `pkg/umbra/types.go`.
- `internal/setupfile/setupfile.go` upgrades v1 and v2 manifests strictly in memory to v3 with `prompt: "eclipse"`.
- New CLI commands `umbra prompt [list|set <style>]` and `umbra theme set <umbra|void|lux>` mutate `manifest.json` and deploy the active configs immediately.

**TUI `ScreenPrompt` & Windows Flow C:**

```text
Linux / macOS:     ... -> ScreenTools -> ScreenTheme -> ScreenPrompt -> ScreenAITools -> ...
Windows (WSL):     Win: WSL -> Distro -> [Target/Name] -> ScreenTheme -> Terminal -> Review
                   WSL (--from-windows): ... -> ScreenTools -> (skip Theme) -> ScreenPrompt -> ...
Windows (pwsh):    WSL -> Distro(pwsh) -> ScreenTheme -> ScreenPrompt -> Terminal -> Review
```

- Left panel lists `eclipse`, `zen`, `capsule`, and `orbit` with short descriptions (Nerd Font indicator on `capsule`).
- Right panel (`LIVE PREVIEW`) shows three terminal mockups for the highlighted style:
  1. Clean repo (`~/dev/umbra`, `main`).
  2. Dirty repo with active runtimes and command duration (`!1 +2`, `Go`, `Node`, `2.4s`).
  3. Non-zero exit state (`✗` error character).
- Pressing `t` live-cycles `umbra` / `void` / `lux` across both panels without leaving `ScreenPrompt`.

### 6.4 "Apple Spotlight" cheatsheet (`umbra cheat`)

**Architecture:**
- `internal/cheat` (stdlib-only in root module): parses embedded catalog (`manifests/cheats.json` or generated from `tools.json` + `commands` registry + shell abbreviations + curated keybinds), parses `~/.config/umbra/cheats/*.md`, executes local `tldr --raw <cmd>` (or reads cached markdown pages), and performs explicit opt-in `GET https://cheat.sh/<query>?T` when `--online` / `Ctrl+O` is triggered.
- `umbra-tui spotlight` (Bubble Tea v2): centered floating modal styled with active theme tokens, instant fuzzy filtering, right/bottom preview pane showing syntax-highlighted examples & flags, and category chips (`all`, `umbra`, `tools`, `keys`, `tldr`, `custom`).
- Non-TTY / piped / `--json` / direct query (`umbra cheat rg`) executes directly inside `cmd/umbra` with zero TUI dependency.

**Keybinds inside Spotlight:**

| Key | Action |
|---|---|
| `Enter` | Insert selected command onto the live prompt buffer (or print to stdout) |
| `Ctrl+Y` | Copy command to clipboard (OSC 52 / `wl-copy` / `pbcopy` / `clip`) |
| `Ctrl+O` | Explicitly query `cheat.sh` online for the current query (only network action) |
| `Tab` | Cycle category filter (`all` → `umbra` → `tools` → `keys` → `tldr` → `custom`) |
| `Esc` | Close without changing the shell buffer |

**Shell hotkeys:** `Alt+/` (primary, works everywhere) and `Ctrl+/` (`\x1f` / `^_`) in Fish, Zsh, and PowerShell invoke `umbra cheat --insert` via a temporary result file (keeping `/dev/tty` interactive for `umbra-tui`) and populate `commandline -r` / ZLE `BUFFER` / `PSReadLine::Insert` without executing automatically.

**Custom user cheatsheet format (`~/.config/umbra/cheats/*.md`):**

```markdown
## Deploy staging
> Run staging migration and smoke check
`just deploy staging && just smoke`
```

Simple Markdown headings (`## Title`), optional `> summary`, and fenced/backtick command snippet—zero frontmatter required, never overwritten by Umbra.

### 6.5 Powerhouse lifecycle CLI & customization escape hatches

| Command | Flags | Behavior |
|---|---|---|
| `umbra update` | `--self`, `--tools`, `--latest`, `--check`, `--dry-run`, `--json` | Default: download checksum-verified latest `umbra` + `umbra-tui` (+ `ai/`), sync `mise` (`--locked`) & shell pins, `mise prune`, `tldr --update` (warn if offline), rebuild shell init & `cmd-hints.tsv`. `--latest`: floating `mise upgrade` + `fisher update` + `antidote update`. |
| `umbra tool` | `list`, `add <id...>`, `remove <id...>`, `info <id>`, `--json` | Validates against `manifests/tools.json`, Mode `work_safe` (Rule A5), and `requires` closure; writes `manifest.json` deltas; installs/uninstalls via `MiseProvider`. |
| `umbra clean` | `--cache`, `--dry-run`, `--json` | Runs `mise prune` (plus `mise cache clear` with `--cache`), trims old setup logs, removes superseded config backups (keeps latest recovery backup). |
| `umbra prompt` | `list`, `set <style>`, `--json` | Lists styles or updates `manifest.json` `prompt` and redeploys Starship config immediately. |
| `umbra theme set` | `<umbra\|void\|lux>`, `--json` | Updates `manifest.json` `theme` and redeploys active theme/prompt/terminal files immediately. |
| `umbra cheat` | `[query]`, `--online`, `--insert`, `--json` | Opens `umbra-tui spotlight` on TTY; prints/searches offline catalog + `tealdeer` (+ opt-in `cheat.sh`) otherwise. |
| `umbra doctor` | `--skip-tools`, `--json` | Existing checks plus `mise` lock/shim health, theme & prompt drift, Fish/Zsh plugin freshness, `tealdeer` & `cmd-hints.tsv` readiness. |

**Unmanaged user customization escape hatches (never overwritten or removed by Umbra):**

| Path | Purpose |
|---|---|
| `~/.config/fish/conf.d/local.fish` | Personal/machine-local Fish aliases, env vars, and functions |
| `~/.zshrc.local` | Personal/machine-local Zsh overrides |
| `~/.config/umbra/starship.toml` | Full custom Starship prompt replacing Umbra's generated style |
| `~/.config/umbra/cheats/*.md` | Custom searchable entries indexed in `umbra cheat` Spotlight |

## 7. Phased Implementation Roadmap

### P1 · `mise` Full-Tilt & Layer B Slimming ([ADR 0067](../adr/0067-mise-first-layer-b-minimal.md))
- **Scope:** add 8 tools (`tealdeer`, `delta`, `carapace`, `jq`, `yq`, `btop`, `glow`, `dust`) to `manifests/tools.json` + `manifests/mise.toml`; wire `config/git/umbra.gitconfig` and `themes/btop/umbra*.theme` in `manifests/configs.json`; regenerate `manifests/mise.lock` via `scripts/mise-lock.sh` (requires `api.github.com`); update `pkg/umbra/runtime/stage_ai.go` to invoke `uv`; slim `manifests/os/linux.json` (drop `python3`, OS `zsh-*`, make `build-tools` conditional on native compile needs); add `mise activate fish` and shell init caching.
- **Verification:** `go test -count=1 ./manifests ./internal/... ./pkg/...` (`TestMiseTomlMatchesTheToolCatalog`, `TestMiseLockIsComplete`, `TestNoToolUsesAVfoxBackend`, `TestA5_WorkModePolicyInvariant`); `scripts/verify.sh`.
- **Exit criterion:** all 31 tools locked across 5 platforms with zero `vfox:`, `minimal` installs without `build-tools` or OS `python3`, and `.mise.toml` `[env]` hooks activate in Fish.

### P2 · Prompt Styles, Multi-Palette Starship Compiler & `ScreenPrompt` ([ADR 0069](../adr/0069-prompt-styles-and-preview.md))
- **Scope:** extend `internal/tokens` to emit `[palettes.umbra]`, `[palettes.void]`, `[palettes.lux]` and all 4 prompt styles (`eclipse` heavy `┏━`/`┗━`, `zen`, `capsule`, `orbit`); add `PromptStyle` to `pkg/umbra`; bump `SetupManifestVersion = 3` in `internal/setupfile` (auto-migrating v1/v2); add `~/.config/umbra/starship.toml` override handling; add `ScreenPrompt` (3-state preview + live `t` cycling + Flow C rule) to `tui/internal/wizard`; add `umbra prompt [list|set]` and `umbra theme set`.
- **Verification:** `go run ./cmd/umbra theme verify`, `go test -count=1 ./...`, `(cd tui && go test -count=1 ./...)` including golden snapshots for all 4 styles × 3 palettes and v1/v2→v3 manifest migration tests.
- **Exit criterion:** 12 Theme × Prompt combinations compile with drift 0 and pass contrast/golden checks; `ScreenPrompt` works on Linux, macOS, WSL handoff, and native PowerShell.

### P3 · Shell Intelligence (`shellplug`, Fish + Antidote Zsh, `carapace`, `<1 ms` Hints) ([ADR 0068](../adr/0068-shell-intelligence-fish-and-antidote-zsh.md))
- **Scope:** generalize `internal/fishplug` into `internal/shellplug`; expand `manifests/fish.json` (7 pins) and create `manifests/zsh.json` (5 pins) with pin-check tests and pin-refresh script; update `stage_shell.go` for Antidote static bundle compilation and cached `compinit -C`; add `cmd-hints.tsv` builder + Zsh `zle -M` widget + Fish `fish_right_prompt` hint hook; deploy shared non-shadowing ergonomics (`ll`, `la`, `lt`, `mkcd`, `g`, `lg`, `pn`, `..`, `...`) and document `local.fish`/`.zshrc.local`.
- **Verification:** unit tests for `shellplug` checksum verification & atomic abort on mismatch, manifest pin tests, codeload verification on a networked container run, shell startup timing benchmarks (`zsh -i -c exit` and `fish -i -c exit`).
- **Exit criterion:** both Fish and Zsh install offline from pins (no GitHub API / `git clone`), show muted descriptions on typing + Tab via `carapace`, and keep interactive startup fast.

### P4 · "Apple Spotlight" Cheatsheet ([ADR 0070](../adr/0070-spotlight-cheatsheet-and-lifecycle-cli.md))
- **Scope:** build stdlib-only `internal/cheat` (embedded catalog + `~/.config/umbra/cheats/*.md` + local `tealdeer` + opt-in `cheat.sh`); add `umbra cheat` CLI command (`--online`, `--insert`, `--json`); build `umbra-tui spotlight` centered modal with theme tokens, category chips, preview pane, `Ctrl+O` online lookup, and clipboard copy; wire `Alt+/` and `Ctrl+/` prompt-buffer insertion in Fish, Zsh, and PowerShell.
- **Verification:** `internal/archtest` Rules A1–A3 green, unit tests verifying zero network calls without `--online`, TUI golden tests for Spotlight modal, shell integration smoke tests for buffer insertion.
- **Exit criterion:** pressing `Alt+/` opens Spotlight instantaneously offline, searches all local sources, inserts the chosen command cleanly onto the prompt, and only hits `cheat.sh` on explicit opt-in.

### P5 · Lifecycle CLI (`update`, `tool`, `clean`, `doctor`) & E2E Timing Gate ([ADR 0070](../adr/0070-spotlight-cheatsheet-and-lifecycle-cli.md))
- **Scope:** implement `umbra update` (reproducible `--locked` default + `--latest` opt-in), `umbra tool <list|add|remove|info>`, `umbra clean`, and expanded `umbra doctor` checks; update `umbra completion zsh|fish` and `web/` docs reference; re-run `cmd/umbra-e2e` matrix across Ubuntu, Fedora, and Arch × `minimal`/`default`/`full` to establish new baseline timing thresholds.
- **Verification:** unit tests for `--locked` vs `--latest`, `work_safe` refusal in `umbra tool add`, `umbra clean --dry-run` safety, `scripts/verify.sh`, and `cmd/umbra-e2e` fresh-container suite.
- **Exit criterion:** full lifecycle works end-to-end with verified release/lockfile defaults, `scripts/verify.sh` passes, and updated baseline measurements are recorded in `docs/measurements/`.

## Resolved questions (2026-12-29)

- `btop` and `dust` registry backends are resolved and platform-gated from `manifests/mise.lock` across the five supported platforms (`TestMiseLockIsComplete`, `TestNoToolUsesAVfoxBackend`).
- `umbra update --self` verifies `checksums.txt` SHA-256 and runs `gh attestation verify` when `gh` is present and signed in (gracefully skipping attestation when offline or unsigned).
- Existing E2E timing thresholds remain baseline until the next fresh-container `cmd/umbra-e2e` matrix run measures `minimal`, `default`, and `full`.
