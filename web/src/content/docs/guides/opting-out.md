---
title: Opting out of everything
description: Start from nothing and add only what you want.
---

Umbra's defaults are a starting point. This guide goes the other way: the smallest install, then one piece at a time.

## See the plan first

```sh
bash install.sh plan --mode work
```

It installs `umbra`, then prints what would be installed and changes nothing else. Once `umbra` is installed, `umbra plan` and `umbra setup --dry-run` do the same.

## The smallest install

```sh
bash install.sh --yes --components packages
```

The dotfiles are always deployed by chezmoi; the components decide which tools are installed.

## Turn single defaults off

| You do not want | Do this |
|---|---|
| fish | pick zsh, or bash to keep your login shell, on the shell screen (`shell.name` in the [manifest](../../reference/configuration/#the-setup-manifest)) |
| The dark variant | `UM_THEME=lux` |
| Kubernetes tools | `UM_ENABLE_K8S=0` or `--skip k8s` |
| Language toolchains | `--skip lang` |
| Neovim, zellij | `--skip nvim,zellij` |
| Some optional packages | `--skip-packages name,name` |
| The greeting on each shell | `export UM_NO_FASTFETCH=1` in `~/.zshrc.local` |
| The shell leaving `/mnt/*` on WSL | `export UM_NO_AUTOCD=1` in `~/.zshrc.local` |
| The AI layer in the menu | `UM_AI_ACCESS=0` |
| The Windows Terminal profile | `bash $UM_ENV_DIR/install/terminal.sh --remove` |

## Your own settings win

Put machine-specific settings in `~/.zshrc.local`. It is sourced last and Umbra never touches it.

## Removing Umbra

There is no uninstall command. A full guide is on the [roadmap](../../roadmap/). Today, by hand:

```sh
chezmoi managed          # list the files Umbra deployed
chezmoi purge            # remove chezmoi's state and config (the files stay)
chsh -s /bin/bash        # only if the installer changed your login shell
```

Then delete the files `chezmoi managed` listed that you no longer want, and `~/.local/share/umbra`. Packages stay installed; remove them with your package manager.
