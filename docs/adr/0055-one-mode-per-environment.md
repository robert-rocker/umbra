# 0055 · One Mode per environment, changed only by an explicit re-plan

- Status: Accepted (design session 2026-12-07; M0 approved: "Aprobado, empieza M1")
- Date: 2026-12-07
- Implemented: 2026-12-07 (M2). The Mode is the one-line file `mode` in that directory. Older records (a version 1 ledger's `profile`, `um`'s file) are only shown by `umbra mode`; `umbra mode set` adopts one and removes `um`'s file. `um mode` stays, read-only, until M4 moves it into `umbra` (done 2026-12-08, [0058](0058-one-binary-umbra.md)).
- Relates to: [0007](0007-work-mode-ai-tools.md), [0050](0050-universal-cross-os-architecture.md) (rule A5), [0052](0052-one-monorepo-umbra.md)

## Context

The personal-or-work choice lived in three places under two names:

- `um mode` writes `$XDG_STATE_HOME/um/mode`, and `UM_MODE` overrides it;
- the engine takes `--profile personal|work` on every command;
- the AI-Standard takes `--mode work` at setup.

"Profile" also names an Agent configuration in the AI-Standard. In R-07 a `--yes` without `--profile` installed personal settings over a work machine. The operator's rule: "Sólo se puede tener un modo por entorno".

## Decision

- The **Mode** is set at the first bootstrap and stored once, in the engine's state directory: `$XDG_STATE_HOME/umbra/`, or `%LOCALAPPDATA%\umbra\` on Windows.
- The engine, the AI-Standard, the Reminder Bridge and the Orchestrator all read it from there. A component that finds no Mode refuses to run.
- The engine's `--profile` flag becomes `--mode`, and "profile" means only an Agent Profile.
- The Mode changes only through `umbra mode set <mode>`. That command re-plans every layer and shows what would be installed and removed before it applies anything.
- `UM_MODE` no longer overrides the state. Tests set `XDG_STATE_HOME` instead.

## Consequences

- `um mode` and `$XDG_STATE_HOME/um/mode` are migrated once and then removed (M2).
- No command takes the Mode as an implicit default any more, which closes the class of bug R-07 belonged to.
- Rule A5 (`internal/domain/policy`) stays the one place that decides what each Mode allows.

## Revisit when

- One machine genuinely needs both Modes at once, for example separate WSL distributions for work and personal use. In that case "environment" means the distribution, and this ADR should say so.
