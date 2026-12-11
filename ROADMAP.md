# Roadmap

| Phase | Scope | Exit criterion | Status |
|---|---|---|---|
| 0 Skeleton | tree, ADRs, CI, `um` CLI migrated, brand seed | `scripts/verify.sh` passes locally and in CI | done (`v0.1.0`) |
| 1 Brand → themes | `tokens.json` generator producing Omarchy `colors.toml`, Windows Terminal, zsh/fish colors, fzf, bat | same palette visible in Omarchy, Windows Terminal and fzf/bat, generated from one file | implemented: one generator (ADR 0013); color map v0.2 with umbra, void and lux, and Alacritty, Kitty, tmux, zellij, btop, Neovim, VS Code, Hyprland and Waybar targets (ADR 0025, housecleaning); the Omarchy theme is its own public repo, installed by `omarchy theme install` (ADR 0019, `v0.3.0`); drift 0, contrast and format checks in CI; exit criterion pending the visual checks (testing.md manual checklist: theme-omarchy, theme-wt, theme-tools, theme-variants, theme-new-targets) |
| 2 Environment | WSL Arch/Ubuntu bootstrap, zsh, git, `um doctor` | a fresh WSL is ready with one command | in progress: one command for WSL, native Ubuntu/Arch and Omarchy with a component menu, in the public `umbra-bootstrapper` (`v0.3.0`, ADR 0016–0018); from a fresh distro on real WSL, gated for Arch and Ubuntu 26.04 with no terminal (ADR 0021–0024, on the public `main` since 2026-10-31); real-terminal checklist open |
| 3 AI assistant (`um-ai/`) | Syncthing, Hyprland keybind, reminders, `um review` (`claude -p`), triage with Ollama, Copilot instructions generator for work mode | daily use for one month | planned |
| 4 Toolkit | curated MCP, prompts and local models, each with rationale and work-safety flag | AI tooling comes from one place | in progress: the AI-Standard in `ai/` (formerly `umbra-ai`; generic rules, generated adapters for Claude Code, Copilot and Antigravity, profiles, plan routing with a local decision-model tie-break, evals; ADR 0028); open: Antigravity smoke and evals (agy not installed), real Ollaya, TDD rules for source edits |
| 5 Open | `omarchy-umbra-theme` mirror, docs, license, Rust pieces | someone else installs it unaided | in progress: `umbra-bootstrapper` and `omarchy-umbra-theme` public with licenses (ADR 0014, 0015, `v0.3.0`); public docs (Getting started, Philosophy, Stack) in `umbra-bootstrapper` (ADR 0029); homepage built (ADR 0020); homepage publication and the omarchy.org listing pending (platform Stage 9); `umbra-ai` public since 2026-11-03 with a fresh history (ADR 0026); bootstrapper tag `v0.2.0` |

Release notes: [CHANGELOG.md](CHANGELOG.md).

## Deferred

Recorded during the lux-* migration, the platform run and the housecleaning run (their records are archived in the operator's private notes).

| Item | Where it is today | When |
|---|---|---|
| Homepage publication (GitHub Pages, public deploy repo), omarchy.org listing PR, theme tag `v1.0.0` | `site/`, plan in `docs/plans/homepage.md` §9 | platform Stage 9: after manual testing and the real `preview.png` |
| Omarchy void and lux themes | `brand/tokens/umbra.json` has the variants | Planned (ADR 0025) |
| Discord, Spotify and more TUI app themes | — | Planned (housecleaning decision 33) |
| macOS and native Windows | `bootstrapper/docs/stack/planned.md` | Planned (decision 35) |
| `CONTRIBUTING.md` for `umbra`; private vulnerability reporting enabled | — | when contributions are wanted |
| More automations: bug fix from a ticket, backport, PR draft, review fixes, failing tests, local dev, CI explanation | interview F1 (generic form) | Phase 4 candidates |
| Session memory proposals, habit tracking of prompts, session-end checkpoint hook | interview I3 | Phase 3 candidates |
| ~~Full-screen interactive tool picker~~ | done: gum selector in `install.sh` (`v0.3.0`), later replaced by umbra-setup (ADR 0037, 0038) | — |
| `um install` entry point for the WSL bootstrapper | `env/wsl/bootstrap.sh` | Phase 2 |
| `lux` vault CLI as reference for reminders, checkout and gates | lux-dotfiles tag `lux-g3-v0.1.0` | Phase 3 |
| `um` enforcement of the first vault's conventions (owner rules, immutable sources, human-only gates) | conventions in the operator's private notes | Phase 3 |
| Pinned, checksummed vendor installers (rustup, uv, fnm, pnpm, Claude Code, opencode, starship on Ubuntu, helm, k3d, kubectl `stable.txt`, fisher via `git.io`); release binaries and chezmoi are pinned since ADR 0006 | `env/wsl/install/` | Phase 2 |

## Open questions

- Seamless fish integration with Omarchy settings ([ADR 0004](docs/adr/0004-shells-zsh-first-fish-theme-only.md)).
- ~~Exact keys of Omarchy `colors.toml`~~: resolved in Phase 1 (plan V14, `themes/omarchy/README.md`).
- i18n of `um` messages. They are in Spanish today.
- License: public repos are MIT for code and config, CC BY 4.0 for images ([ADR 0015](docs/adr/0015-licenses-for-public-repos.md)); `umbra-ai` was MIT; it is archived, and its code is `ai/` in this repo ([ADR 0052](docs/adr/0052-one-monorepo-umbra.md)). The root `LICENSE` is MIT (Copyright (c) 2026 Robert Carrillo), and the repo goes public ([ADR 0066](docs/adr/0066-umbra-is-public.md)).
- gitleaks: add in Phase 4, when `toolkit/` holds MCP configs that may carry tokens.
- ~~Chezmoi trigger~~: resolved, chezmoi adopted ([ADR 0006](docs/adr/0006-chezmoi-for-dotfiles.md)).
- How to deliver `work-readable/` to a work machine. One-way copy, pending company policy.

## Principles

- One active layer at a time.
- Each layer works standalone.
- Dependencies only when needed.
