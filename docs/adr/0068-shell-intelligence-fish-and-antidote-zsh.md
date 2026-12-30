# 0068 · Shell intelligence: expanded Fish pins, Antidote for Zsh, and `<1 ms` command hints

- Status: Accepted (approved by operator: "Approved!", 2026-12-29)
- Date: 2026-12-29
- Design: [powerhouse-design.md](../plans/powerhouse-design.md) D7–D13
- Relates to: [0050](0050-universal-cross-os-architecture.md), [0060](0060-mise-stays-nix-not-adopted.md), [0064](0064-fish-is-the-default-shell.md), [0067](0067-mise-first-layer-b-minimal.md)

## Context

[ADR 0064](0064-fish-is-the-default-shell.md) made Fish the default login shell with three pinned plugins (`fisher`, `fzf.fish`, `autopair.fish`) installed from content-checksummed `codeload.github.com` tarballs without calling the GitHub API or running `git clone`. Zsh remains an optional first-class shell across Linux, WSL, Omarchy, and macOS, yet its plugin story relies on distro packages (`manifests/os/linux.json`, missing on macOS) and lacks `fzf-tab`, modern syntax highlighting, and cached completions.

The operator also wants muted inline command overviews while typing (for example, typing `fz` surfaces a muted hint such as `fzf · Command-line fuzzy finder`), plus predictable, fast Zsh plugin management compared against `oh-my-zsh`, `zimfw`, and `Antidote`, and shared non-destructive shell ergonomics across Fish, Zsh, and PowerShell.

## Decision

1. **Zsh plugin manager: adopt `Antidote` (`mattmc3/antidote`) with content-pinned tarballs.**
   - **`oh-my-zsh` rejected:** 150–500 ms+ startup latency, 100+ implicit aliases/options that obscure config ownership, and a monolithic runtime git repo.
   - **`zimfw` rejected:** fast (~15–25 ms), but ships opinionated configuration modules (`input`, `utility`, `completion`) that overlap and compete with `config/zsh/core.zsh`, and installs via `git clone`.
   - **`Antidote` selected:** pure plugin bundler (~15–25 ms total shell startup, **0 ms manager overhead** after static compilation), zero framework opinions, explicit load order, and full parity with `fisher` ([0064](0064-fish-is-the-default-shell.md)).
   - Generalize `internal/fishplug` into a shared content-verified archive installer driven by `manifests/fish.json` and a new `manifests/zsh.json`. Umbra downloads tag tarballs from `codeload.github.com`, verifies every SHA-256 content checksum before writing anything, extracts plugins into userspace, writes `~/.config/zsh/.zsh_plugins.txt`, and compiles the static bundle (`~/.cache/zsh/plugins.zsh`). No GitHub API, no `git clone`, and no root packages are required; the user can still run `antidote` commands afterwards.
2. **Pinned plugin rosters.**
   - **Fish (`manifests/fish.json`):** keep `jorgebucaran/fisher`, `PatrickF1/fzf.fish`, and `jorgebucaran/autopair.fish`, and add:
     - `meaningful-ooo/sponge` — purges typos and failed commands from history so autosuggestions stay clean.
     - `nickeb96/puffer-fish` — `...` → `../..` and `!!` / `!$` expansions.
     - `gazorby/fish-abbreviation-tips` — muted reminder when an Umbra abbreviation exists.
     - `franciscolourenco/done` was removed later: in WSL it starts `powershell.exe` with the Windows profile, which prints execution policy errors on managed machines. The fish sync and `umbra update` remove the copy Umbra installed.
   - **Zsh (`manifests/zsh.json`):**
     - `mattmc3/antidote` — static plugin bundler.
     - `Aloxaf/fzf-tab` — Umbra-themed fuzzy Tab completion menu.
     - `zsh-users/zsh-autosuggestions` — Fish-like inline history suggestions.
     - `zsh-users/zsh-completions` — additional completion definitions.
     - `zdharma-continuum/fast-syntax-highlighting` — loaded last, paired with daily cached `compinit -C` in `config/zsh/core.zsh`.
3. **Muted command and flag descriptions (`<1 ms`, zero scroll jitter).**
   - **Tab menus:** `carapace` (installed via `mise`, [0067](0067-mise-first-layer-b-minimal.md)) feeds command and flag specs into Fish's native muted completion pager (`fish_pager_color_description` mapped to Umbra `ash` `#8A84A8`) and Zsh's Umbra-themed `fzf-tab` menu.
   - **Pre-indexed hint cache:** during setup and `umbra update`, Umbra builds `~/.cache/umbra/cmd-hints.tsv` (`<command>\t<short summary>`) from `manifests/tools.json`, Umbra CLI commands and abbreviations, local `tealdeer` summaries, and `whatis`.
   - **Live typing hint while entering token 1 (in-memory `<1 ms`, zero subshell forks):**
     - **Zsh:** renders via native ZLE `zle -M` as a 1-line muted message below the prompt while typing the command token, clearing on space or Enter so it never collides with `zsh-autosuggestions`'s `POSTDISPLAY`.
     - **Fish:** renders as a muted `fish_right_prompt` hint while typing the command token, avoiding cursor/scroll jitter on 2-line `eclipse` prompts.
   - Keystroke-triggered full completion tables (`marlonrichert/zsh-autocomplete`) are **not** adopted due to conflicts with `fzf-tab` and WSL `/mnt/*` latency.
4. **Shared non-destructive ergonomics and local escape hatches.**
   - Bring PowerShell's non-shadowing helpers (`ll`, `la`, `lt` via `eza`, `mkcd`, `g`, `lg`, `pn`, `..`, `...`) to Fish as transparent `abbr` expansions and to Zsh as functions/aliases. Umbra never shadows `ls`, `cat`, `rm`, `cp`, or `mv`.
   - Preserve unmanaged local override files never modified or deleted by Umbra: `~/.config/fish/conf.d/local.fish` and `~/.zshrc.local`.

## Consequences

- **Positive:** Fish and Zsh now share the same reproducible, API-free, checksummed plugin delivery model; Linux and macOS Zsh setups gain feature parity without OS plugin packages; typing a command prefix gives immediate muted context without stalling the prompt.
- **Positive:** Static compilation keeps Zsh startup fast and predictable while leaving `config/zsh/core.zsh` as the single owner of history, options, and `compinit`.
- **Trade-off:** Adding four Fish plugins and five Zsh pins expands the pin maintenance surface (`scripts/fish-pins.sh` and its Zsh counterpart must run when bumping tags) and adds tarball fetches during the shell stage. All content pins must be verified against `codeload.github.com` archives on the first networked E2E run ([0064](0064-fish-is-the-default-shell.md)).
- **Trade-off:** no desktop notification when a long command ends.
- **Note:** `cmd-hints.tsv` reflects the installed toolchain at setup/`update` time; newly installed unmanaged binaries appear after rebuilding the cache or via `carapace`/`whatis` on Tab.

## Revisit when

- `antidote` changes its static bundle format or stops compiling cleanly against the latest Zsh release.
- Fish gains native ZLE-equivalent non-jittering below-prompt status lines that outperform `fish_right_prompt` on multi-line prompts.
- Any pinned plugin introduces `.gitattributes` `export-ignore`/`export-subst` rules causing clone vs. codeload content checksum drift.
