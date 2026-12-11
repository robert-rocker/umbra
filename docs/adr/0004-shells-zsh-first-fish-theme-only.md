# 0004 · Shells: zsh first, fish theme only

- Status: Superseded by [0064](0064-fish-is-the-default-shell.md) (fish is the default shell); was amended by [0044](0044-packages-shell-make-default.md)
- Date: 2026-10-28

## Context

The `um` CLI is written in zsh. Terminals should share one visual identity in fish and zsh. Supporting two shells fully doubles the config work.

## Decision

- zsh is first-class: config, integration and the CLI.
- fish is theme only for now: it gets Umbra colors, nothing else.

## Consequences

- `env/core/` targets zsh.
- Phase 1 generates zsh and fish colors.
- fish users get the look, not the shell integration.
- Open question, tracked and not solved: seamless fish integration with Omarchy settings.

## Revisit when

- The fish integration with Omarchy settings question has an answer.

## Amendment (2026-11-06, ADR 0044)

fish is a login-shell choice on umbra-setup's Shell screen: theme, Starship and fzf.fish, with zsh kept installed for `um`. It still has no `um` integration.
