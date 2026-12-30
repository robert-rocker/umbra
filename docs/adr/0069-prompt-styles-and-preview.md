# 0069 · Orthogonal Starship prompt styles, multi-palette compilation, and TUI preview

- Status: Accepted (approved by operator: "Approved!", 2026-12-29)
- Date: 2026-12-29
- Design: [powerhouse-design.md](../plans/powerhouse-design.md) D14–D18, D26
- Relates to: [0013](0013-theme-generator.md), [0025](0025-color-map-variants.md), [0055](0055-one-mode-per-environment.md), [0062](0062-umbra-setup-manifest-and-stages.md), [0065](0065-windows-flow-c.md)

## Context

`config/starship/starship.toml` currently hardcodes a single prompt layout (`╭─` / `╰─` light box-drawing frame) and embeds only `[palettes.umbra]`, even though [ADR 0025](0025-color-map-variants.md) and `brand/tokens/umbra.json` define three full color variants (`umbra`, `void`, `lux`). Switching to `void` or `lux` leaves the Starship prompt stuck on the `umbra` palette.

Additionally, developers have strong preferences for prompt density (framed cockpit vs. minimal vs. Nerd Font pills vs. single-line with explicit Mode visibility), and want to preview prompt styles visually during setup right after picking a theme—and switch either axis instantaneously afterwards.

## Decision

1. **Multi-palette Starship compilation in `internal/tokens`.**
   - Generate all three palettes (`[palettes.umbra]`, `[palettes.void]`, `[palettes.lux]`) from `brand/tokens/umbra.json` into every compiled Starship config so `umbra`, `void`, and `lux` variants apply automatically across Fish, Zsh, Bash, and PowerShell (`umbra theme verify` enforces drift 0 and contrast).
2. **Four orthogonal prompt styles (`PromptStyle` in `pkg/umbra`).**
   - **`eclipse` (default):** signature 2-line cockpit upgraded to **heavy box-drawing lines** (`┏━` / `┗━`) in `ultraviolet`, showing user/SSH host, directory, git branch/status, active runtimes/docker/k8s, right-aligned `$cmd_duration`, and `➜`/`✗` character.
   - **`zen`:** two lines after Starship's `pure-preset`. Line 1: user and host (SSH or root only), directory, git branch, git operation in progress, `*` for any change with `⇡`/`⇣`/`⇕`, and the duration of a command over 2 s. Line 2: the Python venv and `❯`. Nothing on the right and no runtime versions.
   - **`capsule`:** modern Nerd Font rounded pills (`` / ``) styled with Umbra `surface`/`dusk` pill backgrounds and `ultraviolet`/`plasma`/`ion` foreground accents.
   - **`orbit`:** single-line high-density cockpit prefixed with an explicit `[work]` / `[personal]` Mode safety badge (reinforcing [ADR 0055](0055-one-mode-per-environment.md) visually on every prompt).
   - **Custom override escape hatch:** if `~/.config/umbra/starship.toml` exists, Umbra deploys/links it verbatim and never overwrites the user's custom prompt.
3. **Manifest v3 (`SetupManifestVersion = 3`).**
   - Add `"prompt": "eclipse" | "zen" | "capsule" | "orbit"` to `~/.config/umbra/manifest.json` (strictly validated alongside `theme` in `internal/setupfile/setupfile.go`).
   - Loading remains backwards-compatible: version 1 and version 2 manifests migrate automatically in memory to version 3 with `PromptEclipse` (`"eclipse"`).
4. **TUI `ScreenPrompt` step and Windows Flow C placement.**
   - Add `ScreenPrompt` to `tui/internal/wizard` immediately after `ScreenTheme`.
   - The right-hand `LIVE PREVIEW` panel renders three realistic terminal mockups for the highlighted style (clean repo, dirty repo with active runtimes and command duration, and failed command `✗`), while pressing `t` live-cycles `umbra` / `void` / `lux` palettes so users preview the full Theme × Prompt matrix.
   - **Windows Flow C ([0065](0065-windows-flow-c.md)):** during `--from-windows` handoff into WSL, `ScreenTheme` continues to be skipped (carried from Windows), while `ScreenPrompt` was at first shown inside WSL. Now the prompt is chosen on Windows, carried with `--prompt` like the theme, and not asked again. For the native Windows `powershell` target, `ScreenPrompt` runs on Windows right after `ScreenTheme`.
5. **Post-setup instant switching.**
   - Add `umbra prompt [list|set <style>]` and `umbra theme set <umbra|void|lux>` so users can switch either axis independently at any time: the command updates `manifest.json` and re-renders/deploys the active prompt and theme files immediately without re-running the full setup wizard.

## Consequences

- **Positive:** Every theme variant (`umbra`, `void`, `lux`) pairs cleanly with all four prompt styles (`3 × 4 = 12` combinations) from a single token source of truth (`brand/tokens/umbra.json`).
- **Positive:** Heavy-line `eclipse` sharpens Umbra's cockpit identity while `zen`, `capsule`, and `orbit` serve minimalist, pill-style, and Mode-explicit workflows.
- **Positive:** Existing v1/v2 manifests continue to load cleanly with zero breaking changes.
- **Trade-off:** `orbit`'s `[work]`/`[personal]` badge must read the Mode file (`~/.local/state/umbra/mode`) without spawning a slow process on every prompt; shells export `UMBRA_MODE` once from that file on startup or Starship reads it cleanly via a cached/env module (without violating D30: the file remains the sole source of truth for enforcement).
- **Trade-off:** `capsule` requires a Nerd Font (already installed by Umbra on Windows/macOS); plain-TTY fallbacks in the TUI preview and docs should note Nerd Font usage.

## Revisit when

- A fifth prompt style (or right-prompt customization toggle) is requested frequently enough to warrant a catalog schema instead of a fixed enum.
- Starship adds native conditional file-based palette selection that simplifies generating per-style × per-variant templates.
