# 0057 · ADRs are back, in one place

- Status: Accepted (design session 2026-12-07; M0 approved: "Aprobado, empieza M1")
- Date: 2026-12-07
- Amends: the [refocus plan](../../ai/docs/plans/refocus.md) (it cut new ADRs and kept decisions on AnyType's "Current decisions" page)
- Relates to: [0029](0029-docs-structure.md), [0052](0052-one-monorepo-umbra.md)

## Context

The refocus plan (2026-11-30) cut new ADRs and kept decisions on one AnyType page. The consolidation brings decisions about code, its boundaries and its exceptions, and a reader of the code needs those next to it. Two repos also held ADRs, and one number clashed. The operator, choosing one directory: "Entre más lugares con ADR más cosas se empolvarán o perderán".

## Decision

- Architecture decisions are ADRs in `docs/adr/` of `umbra`, the only ADR directory. No sub-project keeps its own.
- AnyType's "Current decisions" page keeps one line per decision, linking to its ADR or plan. A decision that is not about code stays only there.
- New ADRs start as Proposed, as [docs/README.md](../README.md) already says.

## Consequences

- The refocus plan's "Cut: new ADRs" no longer applies. The rest of the plan stands.
- Imported ADRs follow the merge rules of [0052](0052-one-monorepo-umbra.md) §3.

## Revisit when

- "Current decisions" and the ADRs disagree more than once. That would mean one of them is not being kept up to date.
