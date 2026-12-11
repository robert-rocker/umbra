# 0036 · `um` docs live in umbra-ai

- Status: Superseded by [0052](0052-one-monorepo-umbra.md) (2026-12-07): the `um` docs are in `ai/docs/` of `umbra`, and `umbra-ai` is archived (M7). Before: Accepted (approved: 2.1, 2026-11-04); amended by C1 (2026-11-07)
- Date: 2026-11-04
- Amends: 0029 (public docs live in umbra-bootstrapper)

## Context

ADR 0029 put every user-facing page in umbra-bootstrapper. Since then umbra-ai became public (ADR 0026) and `um` grew a command registry that generates its reference (ADR 0031). A reference generated in one repo and published in another needs a cross-repo copy and staleness check. The operator chose "umbra-ai/docs/, linked from the bootstrapper" (um-tui docs plan, P1).

## Decision

- The user docs of `um` (capture, tasks, habits, modes, vault, terminal, the generated command reference, the style note) live in `umbra-ai/docs/`.
- umbra-bootstrapper keeps Getting started, philosophy and the stack pages, and links the umbra-ai docs where `um` comes up.
- The rest of ADR 0029 stands: one place per fact, run records out of the repos, short pages.

## Consequences

- The reference and its staleness check live next to the registry.
- A reader who arrives at the bootstrapper follows one link to the `um` pages.

## Revisit when

- The homepage (`site/`) needs the same pages rendered in one place.

## Amendment (2026-11-07, C1)

The user docs moved from umbra-ai's `docs/` to `docs/umbra/` in the monorepo, because the core left `ai/` and the umbra-ai mirror no longer has it. They are private until v1, like the core. Public pages (the bootstrapper) do not link to them (ADR 0045).
