# 0058 · One binary, `umbra`; `um` is a link to it

- Status: Accepted (M4 approved: "Aprobado, empieza M4", 2026-12-08)
- Date: 2026-12-08
- Supersedes: [0030](0030-um-in-go-charm-elm.md) (the `um` core on the Charm stack), [0033](0033-cli-languages.md) (its English and Spanish messages), [0034](0034-um-release-and-install.md) (its own installer and release pin)
- Amends: [0005](0005-single-cli-um.md) (the single CLI is `umbra`, and `um` its short name); [0052](0052-one-monorepo-umbra.md) §5 (closes the A1 exception for glamour)
- Relates to: [0050](0050-universal-cross-os-architecture.md) (rules A1–A3), [0053](0053-agents-run-as-headless-clis.md), [0055](0055-one-mode-per-environment.md)
- Plan: [consolidation.md](../plans/consolidation.md) M4

## Context

After M1 the repository built two binaries called `umbra`: the environment engine (`cmd/umbra`, zero dependencies) and the `um` core (`ai/core`, its own Go module with glamour, lipgloss and x/term). The refocus had cut the core down to `ai`, `mode`, `doctor`, `help` and `completion`; M2 made its `mode` read-only. Two doctors checked overlapping things. ADR 0052 let glamour into the core as a time-boxed exception to A1, to be reviewed when M4 closed.

## Decision

1. **One binary.** The root's `cmd/umbra` is the only CLI. `install.sh` links `um` to it when the name is free or already a link to an `umbra`; any other `um` is left alone. On Windows there is only `umbra.exe`. `um --help` and `umbra --help` are the same program.
2. **`umbra ai`** hands every argument to `python3 -I <ai dir>/tools/umbra_ai.py` (`python` when there is no `python3`), replacing the process on Unix and running it as a child on Windows. The AI directory is `UM_AI_DIR`, else the `ai/` directory around the binary's real path, so a binary built in a clone, or reached through a `um` link, finds it. The tool checks the Mode itself.
3. **`umbra mode --prompt`** prints `[work] ` in work Mode and nothing otherwise, and never fails. The zsh helper that does it without a process moves to `ai/share/zsh/umbra.zsh`.
4. **One doctor.** `umbra doctor` adds the `ai` checks to the engine's: python (for `umbra ai`), uv (for the Orchestrator) and the Agent CLIs on PATH for the Mode (only Claude Code and Copilot in work Mode). They warn and never fail: the engine works without them.
5. **Help and completion are plain text.** `umbra help <command>` prints a command's flags; `umbra completion zsh|fish` completes `umbra` and `um`, with the flags read from each command's own flag set, so they cannot drift.
6. **Glamour leaves.** The core's registry, theme, i18n catalogs and the Charm modules are deleted with `ai/core`. A1 holds for the whole root module with no exception; the Charm stack stays only in `tui/` (A3).

## Consequences

- Lost on purpose: Markdown-rendered and colored help, Spanish messages (`UM_LANG`), `UM_THEME`, `--no-input`, and the core's own suites (the parity goldens of the retired zsh `um`, the install and docs tests). The TUI keeps English and Spanish.
- The `um ai` smoke test now runs through a `um` link to a binary built from the clone, so the hand-off is tested end to end.
- Until M5 the bootstrapper's "Umbra AI" item still clones `umbra-ai` and runs its `core/scripts/install-umbra.sh`; M5 replaces it with the release of this binary.
- The doctor does not run `umbra-orchestrator check` yet: that needs the workspace's Python environment, which the release binary does not carry.

## Revisit when

- Help needs rich rendering again: it belongs in `tui/`, not the root module.
- The doctor should report on the Orchestrator's settings (after M5, when a release carries the Orchestrator).
