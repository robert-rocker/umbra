---
title: Ubuntu and Arch
description: Umbra on native Ubuntu 26.04 and Arch Linux.
---

Supported: Ubuntu 26.04 and Arch Linux, on real hardware or in a VM. Run [the command](../install/) as your user, in a terminal.

## What you get

- Every component except WSL tuning: packages, shell, prompt, Neovim, Kubernetes tools, zellij, language toolchains, fastfetch.
- **Desktop** (pre-selected when a desktop session runs): Ghostty and JetBrainsMono Nerd Font.

## What is never touched

The display manager, desktop environment settings, `/etc`, system fonts, the default-terminal setting, and other terminals' configs.

## Where packages come from

| | Arch | Ubuntu |
|---|---|---|
| Most tools | `pacman`, official repos | `apt` |
| The rest | `sshs` from the AUR | `lazygit`, `glow`, `lazydocker`, `zellij`, `yazi` and `sshs` as pinned, sha256-checked release binaries in `~/.local/bin` |

## Good to know

- Other distros are not supported yet. Fedora is on the [roadmap](../../roadmap/).
- `tldr` may have no candidate on Ubuntu; `tealdeer` replaces it.
