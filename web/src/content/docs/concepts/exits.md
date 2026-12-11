---
title: Exits
description: Every default has a way out, and running again is safe.
---

A default saves you a decision. An exit gives the decision back. Umbra ships both for every choice it makes.

## The four exits

| Exit | Use it when | Example |
|---|---|---|
| Untick the menu item | you are at a terminal | untick "Kubernetes tools" in umbra-setup |
| An environment variable | you script the install, or want a different default | `UM_THEME=lux`, `UM_ENABLE_K8S=0` |
| `--skip` | you want everything but a few components | `--skip k8s,lang` |
| `~/.zshrc.local` | a setting belongs to one machine | `export UM_NO_FASTFETCH=1` |

`--skip` wins over `--components`. `~/.zshrc.local` is sourced last and never touched by Umbra.

## Running again

A second run with the same choices changes nothing: no file is rewritten and no backup is created. Run again with different choices to add a component or switch variant.

```sh
UM_THEME=lux chezmoi init --apply   # switch variant
bash install.sh --yes               # re-run everything
```

## Your edits

Files chezmoi manages are restored on the next apply; `chezmoi diff` shows what would change first. Files it does not manage, such as `~/.zshrc.local` and `~/.config/zsh/local.zsh`, are left alone.

The full list of flags and variables is on the [reference page](../../reference/configuration/). To turn nearly everything off, see [Opting out of everything](../../guides/opting-out/).
