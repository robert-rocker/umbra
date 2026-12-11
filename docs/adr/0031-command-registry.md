# 0031 · One command registry

- Status: Accepted (approved: 1.1, 2026-11-04); amended by C1 (2026-11-07)
- Date: 2026-11-04

## Context

Today the command list exists four times: `um::main`, `um::usage`, each command's usage string and the README table. The interactive work adds completion, shell highlighting and suggestions, wizard help text and a generated docs reference (U2). A fifth hand-written list would drift.

## Decision

- `ai/cli/registry/commands.json`, embedded in the binary, describes every command, subcommand, flag and argument: name, aliases, summary (60 characters or fewer), description, typed arguments with choices or dynamic sources, defaults, wizard order, mode availability, examples and exit codes. The fields are listed in `docs/um-tui/ux-spec.md` §3.1.
- Text fields hold i18n keys (ADR 0033), not prose.
- `um help`, `--help`, zsh and fish completion, shell highlighting and menus, wizard prompts and the docs reference read the registry or are generated from it.
- A parity test fails when the dispatcher and the registry disagree, in either direction.

## Consequences

- Adding a command means one registry entry plus one handler, and the test enforces both.
- Dynamic values (habits, projects, task ids) come from a hidden `um __complete`, so generated completion files stay static.

## Revisit when

- The registry needs logic that JSON cannot express.

## Amendment (2026-11-07, C1)

The registry is now at `internal/core/registry/commands.json`, and the reference it generates is `docs/umbra/reference.md`.
