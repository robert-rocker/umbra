# 0027 · Operator routines in a private repository

- Status: Superseded by [0061](0061-operator-routines-move-into-umbra.md) (2026-12-09; the publication audit it names was later removed, [0066](0066-umbra-is-public.md)): the routines that are left live in `umbra/scripts/`, and the private repository is archived. Before: Accepted
- Date: 2026-11-03
- Amends: 0009, removed 2026-11-07 (where the migration tooling lives)

## Context

The root's `scripts/` mixed CI, guard and test-harness scripts with the operator's own routines: the migration gates, the ledger checker, the publication audit and the site assets. The housecleaning run (decisions 38, 39) separates them.

## Decision

- `migration-gates.sh`, `migration-verify.sh`, `publication-audit.sh`, `site-assets.sh` and the census `privacy-scan.py` live in a private repository of the operator's. It is a sibling clone, never a submodule.
- They find the umbrella at `../umbra`, or through `UMBRA_ROOT`.
- `verify.sh`, `site-check.sh`, `install-hooks.sh`, `hooks/pre-commit`, the container and WSL test harness and `scenarios/` stay in `umbra/scripts/`.
- The operator creates the remote. Public repos never name it.

## Consequences

- CI depends only on files inside each repo.
- Running a routine needs the sibling clone.
- ADR 0009 and the CHANGELOG keep the old paths as history.

## Revisit when

- A routine is needed by CI or by contributors; it then moves back into the repo that needs it.
