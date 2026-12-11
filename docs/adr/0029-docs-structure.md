# 0029 · Docs structure

- Status: Accepted
- Date: 2026-11-03

## Context

Before the housecleaning run the docs were 791 files. 701 were tracked logs. Of the other 90, many were run records, duplicates or stale pages. User-facing facts were spread over the root README, the bootstrapper README, the WSL README, fourteen installer section pages and several per-directory READMEs.

## Decision

- Public docs live in `umbra-bootstrapper`:
  - `README.md` is Getting started;
  - `docs/philosophy.md`;
  - `docs/stack/`: an overview, then Omarchy, Arch and Ubuntu, WSL, and Planned.
- The root keeps ADRs, ROADMAP, CHANGELOG, `brand/README.md` (color map, themes, homepage source), `docs/testing.md` (suites, coverage, the manual checklist) and active plans.
- One index instead of a README per directory: `scripts/verify.sh` requires every top-level directory in the root README's repo map.
- Run records (executed prompts, STATE files, handoffs, finished plans) move to the operator's private notes when a run ends. Logs are never tracked; test logs go to `$XDG_STATE_HOME/umbra/`.
- `site/` takes its facts from the docs.
- Accepted and superseded ADRs are never deleted.

## Consequences

- There is one place for each user-facing fact, and it is public.
- Each future run archives its records at close.
- Pages are short: a stack page has what is installed, how themes apply, known limits, and the tests that prove it.

## Revisit when

- A second public audience (contributors) needs its own pages.
