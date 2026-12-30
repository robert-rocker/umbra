# 0067 · `mise`-first toolchain expansion and minimal OS Layer B

- Status: Accepted (approved by operator: "Approved!", 2026-12-29)
- Date: 2026-12-29
- Design: [powerhouse-design.md](../plans/powerhouse-design.md) D1–D6, D24
- Relates to: [0050](0050-universal-cross-os-architecture.md), [0060](0060-mise-stays-nix-not-adopted.md), [0068](0068-shell-intelligence-fish-and-antidote-zsh.md), [0070](0070-spotlight-cheatsheet-and-lifecycle-cli.md)

## Context

[ADR 0050](0050-universal-cross-os-architecture.md) and [ADR 0060](0060-mise-stays-nix-not-adopted.md) established `mise` as Umbra's universal cross-OS tool manager backed by `manifests/mise.toml` and `manifests/mise.lock` (`mise install --locked`, zero `api.github.com` calls, zero `vfox:` backends). However, four gaps keep Umbra from using `mise` to its fullest potential:

1. **Orphaned configs and duplicated Windows packages.** `config/git/umbra.gitconfig` configures `delta` and `themes/btop/` ships compiled `btop` themes, yet neither tool is in `manifests/tools.json`. Meanwhile, `config/powershell/packages.json` installs `carapace`, `tealdeer`, `delta`, `jq`, `btop`, and `dust` separately via `winget` instead of sharing `manifests/mise.toml`.
2. **Oversized OS Layer B.** `manifests/os/linux.json` still installs `python3` via `apt`/`pacman`/`dnf` solely because `pkg/umbra/runtime/stage_ai.go` checks `LookPath("python3")`—even though `uv` is already in `manifests/mise.toml` and `ai/.python-version` pins the wheel-compatible CPython version. It also installs `zsh-autosuggestions` and `zsh-syntax-highlighting` via Linux distro packages (missing on macOS), and marks `build-tools` (`build-essential` / `base-devel` / `@development-tools`) unconditionally `required: true`, adding ~200 MiB and 20–45 s on `minimal`/`default` installs where every `mise` tool is a prebuilt binary.
3. **Incomplete interactive activation in Fish.** `config/fish/conf.d/umbra.fish` prepends `~/.local/share/mise/shims` without running `mise activate fish | source` (unlike `config/zsh/zshrc` and PowerShell), so project-local `.mise.toml` `[env]` variables and directory-scoped runtimes do not activate automatically in Fish.
4. **No unified lifecycle wiring.** `mise` already provides `upgrade`, `prune`, `cache clear`, and `doctor`, none of which are exposed through Umbra's CLI commands.

## Decision

1. **Expand `manifests/tools.json` and `manifests/mise.toml` with 8 powerhouse CLIs (23 → 31 tools)**, all using non-`vfox` (`aqua:`, `github:`, or core) backends locked in `manifests/mise.lock` for `linux-x64`, `linux-arm64`, `macos-x64`, `macos-arm64`, and `windows-x64` (enforced by `TestMiseTomlMatchesTheToolCatalog`, `TestMiseLockIsComplete`, and `TestNoToolUsesAVfoxBackend` in `manifests/mise_test.go`):
   - **`minimal` adds:**
     - `tealdeer` (`tldr`): fast offline cheatsheets powering Spotlight ([0070](0070-spotlight-cheatsheet-and-lifecycle-cli.md)).
     - `delta`: syntax-highlighted Git diff pager, wiring the existing `config/git/umbra.gitconfig` into `manifests/configs.json`.
     - `carapace` (`aqua:carapace-sh/carapace-bin`): single static binary providing completions and muted descriptions across Fish, Zsh, Bash, and PowerShell ([0068](0068-shell-intelligence-fish-and-antidote-zsh.md)).
   - **`default` adds:**
     - `jq`: JSON CLI processor.
     - `yq`: YAML/JSON/TOML CLI processor.
     - `btop`: terminal resource monitor, wiring the existing `themes/btop/umbra*.theme` files into `manifests/configs.json`.
     - `glow`: terminal Markdown renderer.
   - **`full` adds:**
     - `dust`: visual disk usage analyzer.
2. **Shrink OS Layer B (`manifests/os/linux.json`) to the irreducible system minimum (`git`, `curl`, login shell):**
   - **Remove the OS `python3` package:** `pkg/umbra/runtime/stage_ai.go` executes `ai/tools/umbra_ai.py` via `uv` (installed through `mise` and pinned by `ai/.python-version`), removing system CPython drift (such as Fedora shipping a newer CPython than wheels cover).
   - **Remove `zsh-autosuggestions` and `zsh-syntax-highlighting` OS packages:** Zsh plugins move to SHA-256 content-pinned userspace archives ([0068](0068-shell-intelligence-fish-and-antidote-zsh.md)), unifying Linux and macOS without root.
   - **Gate `build-tools` on native compilation needs:** `build-essential` / `base-devel` / `@development-tools` is no longer unconditionally `required: true` for `minimal` or `default`; it installs only when a selected tool declares a native compilation dependency (such as `rust`).
3. **Full interactive `mise` activation and pre-cached shell init:**
   - Update `config/fish/conf.d/umbra.fish` to activate `mise` in interactive sessions (matching Zsh and PowerShell) so project-local `.mise.toml` `[env]` hooks and directory-scoped versions work consistently across shells.
   - Pre-cache version-keyed shell initialization and completion scripts (`mise`, `starship`, `zoxide`, `carapace`) under `~/.cache/umbra/shell/`, regenerating only when a tool's version changes (bringing PowerShell's cached-init model to Fish and Zsh for near-0 ms startup overhead).
4. **Lifecycle integration:** wire `mise install --locked`, `mise upgrade`, `mise prune`, `mise cache clear`, and `mise doctor` into `umbra update`, `umbra tool`, `umbra clean`, and `umbra doctor` ([0070](0070-spotlight-cheatsheet-and-lifecycle-cli.md)).

## Consequences

- **Positive:** Smaller, faster `minimal` and `default` installs (no OS `build-tools`, no OS `python3`, no distro-packaged Zsh plugins), identical CLI versions and checksummed provenance across Linux/WSL/Omarchy/macOS/Windows, and working `.mise.toml` project hooks in Fish.
- **Positive:** Existing assets (`config/git/umbra.gitconfig`, `themes/btop/umbra*.theme`) become active instead of orphaned.
- **Trade-off:** Adding 3 tools to `minimal` (`tealdeer`, `delta`, `carapace`) slightly increases `minimal` download size and setup time in exchange for Spotlight, themed diffs, and rich command descriptions working in every profile. E2E baseline limits ([0063](0063-e2e-setup-suite.md)) must be re-measured in Phase P5.
- **Trade-off:** `scripts/mise-lock.sh` must be run on a machine with `api.github.com` access to lock the 8 new tools before Phase P1 lands in CI.
- **Note on PowerShell:** `config/powershell/packages.json` unification onto `manifests/mise.toml` was left optional/deferred so Windows native PowerShell stability is not coupled to Phase P1; both share the same tool IDs and config semantics.

## Revisit when

- A selected `mise` tool drops prebuilt binaries or requires system headers/compilers on `linux-x64` or `linux-arm64`.
- `uv` fails to download managed Python in an air-gapped or proxy-restricted corporate environment where only OS `python3` is available.
- A tool's upstream backend switches to `vfox:` or breaks `--locked` resolution for one of the five supported platforms.
