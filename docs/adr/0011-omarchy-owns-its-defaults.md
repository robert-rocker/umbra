# 0011 · On Omarchy, Omarchy owns its defaults

- Status: Accepted
- Date: 2026-10-29

## Context

Omarchy is opinionated: LazyVim as editor, Alacritty as terminal, JetBrainsMono Nerd Font, mise for language runtimes, a minimal Starship prompt, aliases in `~/.bashrc`, and system updates through its own menu, which warns that running `pacman -Syu` directly can miss configuration migrations (Omarchy manual: Neovim, Terminal, Fonts, Development Tools, Prompt, Dotfiles, Updates). Umbra's WSL environment makes its own choices for the same things. The Omarchy plan (`docs/plans/omarchy.md`, decisions 24–27) decides which side wins on Omarchy.

## Decision

- On Omarchy, Omarchy owns: the editor and `~/.config/nvim`, the terminal and its config, fonts, language runtimes (mise), system updates, `~/.bashrc`, and the login shell.
- Umbra deploys its zsh files and `~/.config/starship.toml`, and installs only tools Omarchy lacks, with `pacman -S --needed`. It never runs `pacman -Sy` or `-Syu` there.
- fish stays theme-only (ADR 0004); its integration with Omarchy remains an open question.

## Consequences

- Umbra on Omarchy is smaller than on WSL: an add-on, not a replacement.
- Users keep Omarchy's updates, theme switching and menus working as documented.
- Facts not in the manual are verified on an Omarchy machine before implementation (plan §5).

## Revisit when

- Omarchy changes one of these defaults.
- The fish↔Omarchy question is answered.
