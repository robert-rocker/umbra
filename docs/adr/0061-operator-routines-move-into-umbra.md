# 0061 · Operator routines move into `umbra`; the private routines repository is archived

- Status: Accepted (setup v2 design approved: "Aprobado", 2026-12-09)
- Date: 2026-12-09
- Amended by: [0066](0066-umbra-is-public.md) (2026-12-11): the publication audit and `publish-mirror.sh` are gone; the privacy scan, the pre-commit hook and `site-assets.sh` stay
- Supersedes: [0027](0027-operator-routines-private-repo.md)
- Design: [setup-v2-design.md](../plans/setup-v2-design.md) §9 (D8)

## Context

[0027](0027-operator-routines-private-repo.md) moved the operator's routines (the migration gates, the ledger checker, the publication audit, the site assets and the census scan) into a private sibling repository, so that `umbra/scripts/` held only what CI and contributors run.

The migration those gates guarded is finished ([0052](0052-one-monorepo-umbra.md)). What is left is the publication audit, which every push to the public mirror needs ([0059](0059-public-mirror-umbra-bootstrapper.md)), the census scan and the site assets. Needing a second clone for them failed in practice: on the operator's Windows machine `scripts/publish-mirror.sh` stopped with "no publication audit at …/publication-audit.sh", and the audit then needed `python3`, which Windows' Python does not install.

## Decision

| Script | Goes |
|---|---|
| `publication-audit.sh` | `umbra/scripts/`. `publish-mirror.sh` runs it from there, or from `PUBLICATION_AUDIT`; `UMBRA_OPS` is gone. It runs `python3`, or `python` when `python3` is missing |
| `privacy-scan.py` | `umbra/scripts/` |
| `site-assets.sh` | `umbra/scripts/` |
| `migration-verify.sh`, `migration-gates.sh` | not moved: the migration is finished; Gate P lives on inside the audit |

- The scripts find the umbrella as their own repository (`scripts/..`), or through `UMBRA_ROOT`.
- None of them is in the mirror's allowlist (`mirror/public.txt`): they stay private with the rest of `scripts/`.
- The audit still reads the operator's private notes, so it runs on the operator's machine, never in CI.

## Consequences

- `publish-mirror.sh` needs no sibling clone; `scripts/test-mirror.sh` checks that the audit is in the tree.
- The operator archives that private repository; the agent's environment cannot change repository settings.
- [0027](0027-operator-routines-private-repo.md), the CHANGELOG and older plans keep the old paths as history.

## Revisit when

- A routine needs credentials or data that must not sit in this repository's tree.
