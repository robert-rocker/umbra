---
title: Philosophy
description: The rules that decide what goes into Umbra and how it behaves.
---

*Dark by default. Sharp by design.*

Umbra layers on top of your Linux. It is not a distro, a cloud service or an agent framework. These rules decide what goes in and how it behaves. Each one is tested on every release; the [verify guide](../guides/verify/) shows how.

## Opinionated defaults, with exits

Every choice has a default that works without questions: fish, Starship, Neovim, zellij, the `umbra` variant (`lux` is the light one).

Every default also has an exit:

- a menu item you can untick;
- an environment variable (`UM_THEME=lux`, `UM_ENABLE_K8S=0`);
- `--skip`;
- `~/.zshrc.local` for anything machine-specific.

Re-running is safe: a second run changes nothing.

Read more in [Exits](../concepts/exits/).

## Layers that stand alone

The environment, the themes and the AI layer each work without the others.

- The bootstrapper runs without any other Umbra repo.
- The Omarchy theme installs without the bootstrapper.
- On Omarchy, Omarchy owns its defaults. Umbra adds zsh, Starship and missing tools, and never replaces Omarchy's editor, terminal, fonts or updates.

Read more in [Layers](../concepts/layers/).

## Personal and work modes, with a strict boundary

| | Personal | Work |
|---|---|---|
| AI tools | your own accounts and local models | only the tools your company allows (its Copilot and Claude Code, offline local models); never a personal AI account |
| Vault | read and write | reads only `work-readable/`; writes only tasks and habits |
| Integrations | as you choose | no external MCP servers, no personal accounts |

Work mode limits what Umbra does. It does not replace your company's rules: check them before you install anything on a work machine. A work-only WSL instance keeps the separation simple.

Read more in [Modes](../concepts/modes/).

## Privacy by structure

Private material is kept out by where things live, not by trusting yourself to be careful.

- The vault is its own private repo, never a submodule of a public one.
- A pre-commit hook blocks vault paths and key files.
- Generated files carry no personal data.
- Scanners print findings masked.

## Dependencies only when needed

A new tool needs a reason and a way out. Release binaries are pinned and sha256-checked. Generators and checks use the Python standard library and shell. Optional tools fall back to something plain when they are absent.

## One palette

Every color of every theme comes from one map. CI fails on any other value, and on text contrast below WCAG AA. The variants share roles, so a fix in the map reaches every app.

Read more in [One palette](../concepts/palette/).
