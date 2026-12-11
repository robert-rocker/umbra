---
title: One palette
description: Every color of every theme comes from one map, in three variants.
---

One color map generates every theme file. A fix in the map reaches every app.

## Variants

| Variant | Background | Use |
|---|---|---|
| `umbra` | `#0E0B1A` | the default, dark |
| `void` | `#07060D` | the darkest background |
| `lux` | `#F7F5FE` | light |

This site uses `umbra` for its dark theme and `lux` for its light theme. Switch with the control in the header.

## What follows the variant

| App | Applied |
|---|---|
| zsh and fish colors, fzf, bat | automatically |
| Starship | automatically |
| zellij, Neovim | automatically |
| Ghostty (desktop) | automatically |
| btop, tmux, Alacritty, Kitty, VS Code, Hyprland, Waybar | the three theme files are deployed; you enable one |
| Windows Terminal | an Umbra profile and schemes, on WSL |

## Switching

```sh
UM_THEME=lux chezmoi init --apply
```

umbra-setup also reads your terminal's background: a light background preselects `lux`.

## Contrast

Text roles meet 4.5:1 on the background and on raised surfaces in every variant. The check runs in CI and fails the build on any color outside the map.
