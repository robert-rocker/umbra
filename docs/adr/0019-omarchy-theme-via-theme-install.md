# 0019 · On Omarchy, the theme arrives by `omarchy theme install`

- Status: Accepted
- Date: 2026-10-29

## Context

ADR 0012 had chezmoi deploy the generated theme folder to `~/.config/omarchy/themes/umbra/` while the repo was private. The platform run makes `omarchy-umbra-theme` its own public repo (ADR 0014), and question O3 chose "theme + ADR 0011 add-ons" for the single command on Omarchy (`docs/plans/platform.md` §6). Omarchy's own `omarchy theme install <repo>` clones a theme repo into the same folder and applies it (observed read-only on Omarchy 4, 2026-10-29).

## Decision

- On Omarchy, `install.sh` runs `omarchy theme install https://github.com/robert-rocker/omarchy-umbra-theme.git` when the repo is reachable.
- When it is not (before publication, offline, containers), `install.sh` copies the bootstrapper's generated copy into `~/.config/omarchy/themes/umbra/` and runs `omarchy theme set umbra`.
- chezmoi no longer deploys the theme folder; on Omarchy it deploys only the zsh files and `~/.config/starship.toml` (ADR 0011).
- Amends ADR 0012's delivery mechanism; its target folder and the generated-only rule stay.

## Consequences

- Omarchy's `theme update` and `theme remove` work on the installed theme, since it is a git clone.
- A theme installed from the bundled copy is a plain folder; once the repo is reachable, re-running `install.sh` replaces it with the git clone (`omarchy theme install` removes the old folder first). The fallback never overwrites an existing clone.

## Revisit when

- Omarchy changes `theme install` or the theme folder.
- The theme gains files only the repo carries (wallpapers, Stage 4) that the bundled copy lacks.
