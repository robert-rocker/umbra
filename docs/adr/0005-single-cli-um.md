# 0005 · Single CLI: um

- Status: Accepted; amended by C1 (2026-11-07) and by [0058](0058-one-binary-umbra.md) (the one CLI is `umbra`; `um` is a link to it)
- Date: 2026-10-28

## Context

The CLI was first prototyped as `jv` under `assistant/jv/`. Later layers need commands too (themes, environment, doctor). One entry point is simpler than one tool per layer. A niche, unrelated tool named `um` exists (personal man pages, packaged in Homebrew), and an AUR package named `um` exists (not inspected).

## Decision

- One CLI for the whole platform, named `um` (short for Umbra). The installer also links `umbra` to the same binary.
- Environment prefix `UM_`, state directory `~/.local/state/um`, function prefix `um::`.
- Vault commands stay top level: `um add`, `um task`, `um habit`, `um stats`, `um search`, `um mode`, `um init`, `um doctor`. Later layers add subcommands, for example `um theme`.
- The installer never overwrites a `um` that is not ours.
- The CLI code lives in `cli/`. `um-ai/` holds the AI assistant layer: workflows, prompts and skills built on `um`.
- `assistant/` and `assistant/jv/` are retired.

## Consequences

- One command to learn and document.
- On a machine with another `um`, `cli/install.sh` stops with an error.

## Revisit when

- The name `um` collides on a target machine.
- `um` grows beyond what one zsh entry point can hold.

## Amendment (2026-11-07, C1)

The binary is `umbra`, and `um` is its short alias (direction §10). `scripts/install-umbra.sh` links `um` only when that name is free or already points to Umbra. A foreign `um` is now left in place with a warning, and the install goes on; `umbra` itself still stops on a foreign file. `test/umbra/extra.zsh` checks both cases and that `um X` and `umbra X` give the same output.
