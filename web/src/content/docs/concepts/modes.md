---
title: Modes
description: Personal and work, one per environment, with a strict boundary between them.
---

Umbra has two Modes, personal and work. Each environment (a machine, a WSL distro, a Windows user) has exactly one.

| | Personal | Work |
|---|---|---|
| AI tools | your own accounts and local models | only the tools your company allows (its Copilot and Claude Code, offline local models) |
| Personal AI account | yes | never |
| Vault | read and write | reads only `work-readable/`; writes only tasks and habits |
| External MCP servers | as you choose | none |
| opencode | installed | not installed |
| Windows `.wslconfig` | only with `--enable-wslconfig` | never written |

## Choosing and changing it

The first `umbra apply --mode personal|work` records the Mode, or the first choice in the menu. After that, every command uses it: leave `--mode` out. A command that names the other Mode is refused, so a work environment never turns personal by accident.

To change it, run `umbra mode set personal|work`. It shows what changes first: what it installs, which configs it writes, removes or restores, and which packages and tools stay installed, because Umbra never uninstalls those. It applies nothing until you confirm. `--dry-run` only shows; `umbra mode` prints the current Mode.

The Mode is one line in Umbra's state directory (`~/.local/state/umbra/mode`, or `%LOCALAPPDATA%\umbra\mode` on Windows), never in a repo. Nothing else overrides it: the old `UM_MODE` variable and `um mode` no longer change it.

## What work Mode is, and is not

Work Mode limits what Umbra does. It does not replace your company's rules. Check them before you install anything on a work machine.

The simplest setup is a WSL distro used only for work, installed in work Mode. See [A work-only WSL](../../guides/wsl-work/).
