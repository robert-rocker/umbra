# 0025 · Single color map with three variants

- Status: Accepted
- Date: 2026-11-03
- Amends: [0013](0013-theme-generator.md) (its "light variant" revisit)

## Context

The housecleaning census found 76 color values outside the brand tokens (four legacy Windows Terminal schemes and a logo white), a terminal background conflict (`void` is described as the terminal background, while every generated terminal uses `umbra`), and a foreign zellij theme. The operator wants three variants: umbra (normal), void (dark) and lux (light). The name `lux` is unrelated to the legacy lux repos.

## Decision

- `brand/tokens/umbra.json` v0.2 holds every color value. `palette` names each value. `variants` (umbra, void, lux) map roles to palette names, with an ANSI table per variant.
- `themes/generate.py` (python3 stdlib) writes every target from the map: Omarchy (umbra only), Windows Terminal, Ghostty, Alacritty, Kitty, tmux, zellij, btop, Neovim, VS Code, Hyprland and Waybar outside Omarchy, bat, zsh/fish colors, starship and the homepage tokens. The umbra outputs are unchanged from v0.1.
- `lux` is derived by a fixed rule:
  - background `dawn` and surface `mist` take the hue of `starlight`;
  - each accent keeps its hue, with OKLCH lightness lowered until it reaches 4.5:1 on both;
  - bright ANSI shades reach 3:1.
- The legacy lux-dotfiles themes are archived in the operator's private notes, and their names fall back to umbra.
- `scripts/verify.sh` stage `themes` fails on a regeneration diff, on any color outside the map (drift), on a contrast ratio below the map's targets, and on an output that does not parse.

## Consequences

- Changing a color means editing one file.
- There are more generated files (three per target), all checked.
- The bootstrapper's `theme` value picks the variant. Old values such as `tron` render umbra.
- Some install paths and syntaxes (tmux hex colours, Hyprland `source`, Waybar `@define-color`, VS Code unpacked extensions) are marked `verify` until a manual check confirms them.
- Omarchy void and lux themes, Discord, Spotify and more TUI apps are Planned.

## Revisit when

- Omarchy themes for void or lux are wanted.
- A target needs a color role the map does not have.
