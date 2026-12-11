# 0015 · Licenses for the public repos

- Status: Accepted; the `umbra-ai` clause no longer applies: umbra-ai is private, MIT kept ([0045](0045-private-monorepo-public-mirrors.md))
- Date: 2026-10-29

## Context

ADR 0001 left Umbra without a license (all rights reserved) while private. Two repos become public in this run (ADR 0014). Decision P4 sets their licenses.

## Decision

- Public repos: MIT for code and configuration; CC BY 4.0 for brand assets (wallpapers in `backgrounds/`, logos, `preview.png`).
- Each public repo states the license per path in `LICENSE` and in a "License" section of its `README.md`.
- Private repos (`umbra`, `umbra-ai`) stay all rights reserved until Phase 5.

## Consequences

- Anyone may reuse the bootstrapper and the theme configuration with attribution of the copyright notice.
- Brand assets may be shared and adapted with credit.
- Logo SVGs stay in the private root; only rendered wallpapers become public.

## Revisit when

- Phase 5 opens the root and Umbra AI.
- A contribution policy (DCO, CLA) is needed.
