# 0013 · One generator for every theme target

- Status: Accepted; light variant and color map v0.2 by [0025](0025-color-map-variants.md)
- Date: 2026-10-29

## Context

Phase 1's exit criterion is the same palette in Omarchy, Windows Terminal and fzf/bat, generated from one file. `brand/tokens/umbra.json` is that file (P6). The migrated starship and Windows Terminal themes from lux-dotfiles use other colors. Omarchy's `colors.toml` keys were read from the bundled themes on an Omarchy machine (plan V14): 24 core keys plus optional border keys; `orange` and `brown` are optional.

## Decision

- `themes/generate.py` (python3, standard library only) renders every target from the tokens: Omarchy `colors.toml` and `icons.theme`, a Windows Terminal scheme, zsh and fish color files (fzf colors, `BAT_THEME`, fish highlighting), a bat `.tmTheme`, and an `umbra` starship theme.
- Generated files are committed; `scripts/verify.sh` stage `themes` fails if they differ from the tokens or use a color outside them.
- chezmoi deploys them by `include` (no copies in `env/`). `umbra` is the default starship theme; the five migrated themes stay selectable.
- Mapping: `selection` is dusk, not ultraviolet, because Omarchy's terminal templates draw foreground text on it; ultraviolet is the accent and, with plasma, the border gradient.

## Consequences

- Changing a brand color is one edit in `brand/tokens/umbra.json` plus `python3 -I themes/generate.py`.
- Seeing the result in Omarchy, Windows Terminal and the terminal tools is a manual check.
- Obsidian on Omarchy follows the Omarchy theme through Omarchy's own template; no separate Obsidian CSS is generated.

## Revisit when

- Omarchy adds required keys to `colors.toml`.
- A light variant is wanted (`light.mode`).
