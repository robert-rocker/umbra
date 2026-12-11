# 0006 · chezmoi manages the dotfiles

- Status: Accepted; amended by [0044](0044-packages-shell-make-default.md); to be replaced in v2 by Home Manager and WinGet Configuration ([umbra-ui.md](../plans/umbra-ui.md), U6)
- Date: 2026-10-28

## Context

ADR 0003 deferred chezmoi until more than two profiles need templating, and said `.chezmoiroot` would point to `env/`. Umbra now has three targets (WSL Ubuntu, WSL Arch, Omarchy) times two profiles (personal, work), and the migrated bootstrapper already branches on profile, shell and theme. It links configs with symlinks and finds the repo through them. None of its downloads is checksummed. The plan is in `docs/plans/chezmoi.md`; operator decisions 18–23 apply.

## Decision

- chezmoi manages the dotfiles in `$HOME` as copies, with templates where profile, shell, theme or os matter.
- `.chezmoiroot` at the repo root points to `env/`. Config files move to chezmoi names under `env/`; the bootstrapper's scripts, tests and docs stay in `env/wsl/` and are ignored as targets. `env/core/` is no longer a separate split.
- `bash env/wsl/bootstrap.sh` stays the entry point. It installs chezmoi and runs `chezmoi init --apply --source <checkout>`. The existing install phases run as `run_onchange_` scripts; `install/link.sh` retires.
- Template data (`os`, `profile`, `shell`, `theme`) lives in `~/.config/chezmoi/chezmoi.toml`: os detected, profile asked once unless `UM_MODE` or `--profile` is set.
- chezmoi comes from pacman on Arch and Omarchy, and from a pinned release with a stored sha256 on Ubuntu. Release binaries of the installer are pinned and checksummed; vendor `curl | sh` scripts remain a Phase 2 item.
- On Omarchy, chezmoi manages nothing until the Omarchy plan is approved.

## Consequences

- `chezmoi diff`, `verify` and `apply` describe the state of `$HOME`; editing a dotfile means editing the source and applying.
- Existing v0.2.0 machines go through a one-time step that retires the old symlinks and backs up any other existing file.
- New dependency: chezmoi. Tests replace link checks with chezmoi checks.
- ADR 0003 becomes `Superseded by 0006` when this ADR is accepted.

## Revisit when

- The Omarchy plan defines which targets chezmoi may manage there.
- Secrets need templating (Phase 2 git identity, Phase 4 MCP tokens).
- The vendor `curl | sh` installers are replaced.

## Amendment (2026-11-06, ADR 0044, operator: "Mend ADR 0006, is specific to Pwsh")

One exception to pinned downloads: PowerShell 7 (component `pwsh7`) is the latest stable `Microsoft.PowerShell` from winget, which verifies it against its manifest hash. Every other download stays pinned.
