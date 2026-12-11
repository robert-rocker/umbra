---
title: Umbra on Omarchy
description: Install the theme alone or with the add-ons, and see exactly what changes.
---

## 1. Install the theme

```sh
omarchy theme install https://github.com/robert-rocker/omarchy-umbra-theme.git
omarchy theme set umbra
```

The theme repo holds `colors.toml`, `icons.theme`, two 4K wallpapers and a preview. Omarchy renders the config of every app it themes from `colors.toml`: Ghostty, Alacritty, Kitty, btop, Hyprland, Hyprlock, Mako, SwayOSD, Walker and Waybar.

Stop here if the theme is all you want.

## 2. Add zsh, Starship and the missing tools

Run [the command](../../start/install/). The menu on Omarchy is short: the theme, the shell, the prompt and extra tools.

What it does:

- deploys `~/.zshrc`, `~/.config/zsh/` and `~/.config/starship.toml`;
- installs missing CLI tools with `pacman -S --needed`.

What it does not do:

- change your login shell or `~/.bashrc`;
- replace Omarchy's Neovim, terminal or fonts;
- run a system update. It never runs `pacman -Syu`.

## 3. Switch back and forth

```sh
omarchy theme set umbra        # back to Umbra
UM_THEME=void chezmoi init --apply   # the prompt and zsh colors in another variant
```

The Omarchy theme itself is `umbra` only for now.
