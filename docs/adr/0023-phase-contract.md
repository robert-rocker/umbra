# 0023 · Phase contract, hybrid with chezmoi

- Status: Accepted
- Date: 2026-10-30

## Context

The bootstrap needs testable gates: each phase with a precondition, an apply action, a postcondition and a failure message that names the cause. ADR 0006 has chezmoi run the install phases as `run_onchange_` scripts, and with working sudo all of them passed on real WSL (`docs/bootstrap-fix/arch-failure-report.md`). Every confirmed failure is in stage 1, the resume, or sudo.

## Decision

- Every installation phase has an id, a `runs-as`, a precondition, an apply action, a postcondition that runs without side effects, an idempotency rule (apply is skipped when the postcondition holds) and a failure message naming the cause and the fix.
- Stage 1 phases run in a small runner, `env/wsl/install/stage1.sh`: precondition, apply if needed, postcondition. A failure stops the run.
- Stage 2 phases stay chezmoi scripts, as ADR 0006 says. Each ends in a gate through one helper, `phase_gate`. A failing gate stops chezmoi.
- New files are shellchecked in the submodule's `verify.sh`. Migrated scripts stay as ADR 0008 and 0009 say.
- The phase list and gates live in `docs/bootstrap-fix/fix-plan.md`.

## Consequences

- Two mechanisms, one contract. Stage 1 is fully under the runner; in stage 2, chezmoi decides when a script re-runs.
- A phase can be tested alone only through its gate, not by re-running one chezmoi script.
- Working code in stage 2 is not rewritten.

## Revisit when

- Stage 2 needs ordering that chezmoi scripts cannot express.
- The chezmoi plan changes (ADR 0006).
