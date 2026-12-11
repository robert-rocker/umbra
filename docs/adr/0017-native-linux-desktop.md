# 0017 · Native Linux desktop pieces

- Status: Accepted
- Date: 2026-10-29

## Context

On native Ubuntu and Arch (not WSL, not Omarchy) the single command installs the same components as on WSL, without WSL tuning (P6), plus a themed terminal and fonts. Question O2 chose the terminal.

## Decision

- Component `desktop`, native Ubuntu and Arch only: Ghostty and JetBrainsMono Nerd Font.
- Arch: `pacman -S --needed ghostty ttf-jetbrains-mono-nerd`. Ubuntu: Ghostty from apt when the archive has it, otherwise a pinned, sha256-checked `.deb`; the font from a pinned, checked nerd-fonts release into `~/.local/share/fonts/umbra/`.
- The Ghostty theme is generated from `brand/tokens/umbra.json` by `themes/generate.py`; chezmoi deploys `~/.config/ghostty/config` and `~/.config/ghostty/themes/umbra`.
- Never touched: the display manager, desktop environment settings, `/etc`, system fonts, the default-terminal setting, other terminals' configs.

## Consequences

- One more generator target and one more container scenario per distro.
- Real desktop rendering stays a manual check.

## Revisit when

- Ubuntu ships Ghostty in its archive for every supported release.
- A user asks for another terminal.
