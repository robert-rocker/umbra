# 0012 · Delivering the Umbra Omarchy theme

- Status: Accepted; mechanism on Omarchy amended by [0019](0019-omarchy-theme-via-theme-install.md)
- Date: 2026-10-29

## Context

Omarchy reads custom themes from `~/.config/omarchy/themes`; `colors.toml` is the central file, and public `omarchy-<name>-theme` repositories install from Install > Theme (`themes/omarchy/README.md`). ADR 0001 plans a public mirror, `omarchy-umbra-theme`, but keeps the umbra repo private until Phase 5. Decision 28 of the Omarchy plan chose how the theme reaches Omarchy before then.

## Decision

- Phase 1 generates the theme from `brand/tokens/umbra.json` into `themes/omarchy/umbra/` (`colors.toml` and optional files).
- chezmoi deploys that folder to `~/.config/omarchy/themes/umbra/` on `os = omarchy`; the operator selects it in Style > Theme.
- In Phase 5 the folder is mirrored to the public `omarchy-umbra-theme` repository.

## Consequences

- The theme works on the operator's machines while the repo is private.
- The mirror is generated, never edited by hand (ADR 0001).
- The exact `colors.toml` keys come from a bundled theme (plan §5, V14).

## Revisit when

- The repo opens (Phase 5).
- Omarchy changes its theme format.
