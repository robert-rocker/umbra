---
title: Omarchy
description: On Omarchy, Umbra adds a theme, a shell and a few tools, and changes nothing else.
---

On [Omarchy](https://learn.omacom.io), Omarchy owns its defaults.

## Only the theme

The theme installs on its own. You do not need the rest of Umbra.

```sh
omarchy theme install https://github.com/robert-rocker/omarchy-umbra-theme.git
omarchy theme set umbra
```

Or open Install > Style > Theme and paste the repo URL.

## The theme and the add-ons

Run [the command](../install/). On Omarchy the menu offers:

| Piece | How |
|---|---|
| The Umbra theme | `omarchy theme install`, as above |
| fish (the default; zsh is the other choice) and Starship | the shell, its configs and `~/.config/starship.toml`; Omarchy keeps its login shell, so `chsh` never runs |
| Missing CLI tools | `pacman -S --needed` for what Omarchy lacks; never `pacman -Syu` |

## What is never touched

Omarchy's editor, terminal, fonts, updates, `~/.bashrc` and login shell. Omarchy themes Neovim, btop, Waybar, Hyprland and the terminals itself, so Umbra deploys none of its own files for them here.

## Good to know

- The Omarchy theme is `umbra` only. Void and lux Omarchy themes are planned.
- More in the guide: [Umbra on Omarchy](../../guides/omarchy/).
