# 0032 · Interaction contract

- Status: Accepted (approved: 1.1, 2026-11-04)
- Date: 2026-11-04

## Context

Termux:Widget background tasks, systemd timers, the planned ntfy listener and tests run `um` without a terminal. A command that waits for input there hangs forever (U1). The interactive work adds wizards and a shell.

## Decision

- A command with complete arguments behaves exactly as today, with or without a TTY: same bytes, files and exit code.
- Interaction happens only when stdin and stdout are both TTYs, the input is incomplete (per the registry), there is no `--no-input`, and `UM_NO_INPUT` is empty or unset.
- Otherwise incomplete input fails at once with one stderr line naming the missing argument and exit code 2. It never reads the TTY.
- `um add` reads piped stdin as complete input, as today.
- `um` alone opens the interactive shell when the interaction conditions hold, and prints help otherwise.

## Consequences

- One edge case changes: `um add | cat` with a terminal stdin no longer opens `$EDITOR`. It exits 2.
- Every wizard command gets a no-TTY test (exit 2, under 3 s).

## Revisit when

- A non-terminal frontend (web form, widget dialog) needs to collect missing input.
