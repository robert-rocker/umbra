# 0071 · A merged pull request becomes a version

- Status: Accepted (requested by the operator, 2026-12-30)
- Date: 2026-12-30
- Relates to: [0038](0038-umbra-setup-release-verification.md), [0066](0066-umbra-is-public.md)

## Context

A release was a tag pushed by hand. Five release candidates of `v3.0.0` went out that way and no `v3.0.0`, and nothing said which version a change belongs in.

## Decision

1. **`main` releases.** Merging a pull request tags the merge `vX.Y.Z`: `release:` raises X, `feat:` raises Y, `fix:` raises Z. Any other kind (`docs:`, `chore:`, `ci:`) releases nothing.
2. **`dev` makes candidates.** Every merge tags `vX.Y.Z-rc.N`. X.Y.Z is what the merges since the last release add up to: a `feat:` after a `fix:` moves `v3.0.2-rc.1` on to `v3.1.0-rc.1`. Merging `main` back into `dev` makes none.
3. **Merging `dev` into `main`** releases at least the version its candidates were for, whatever the title says. A title that says more wins.
4. **The kind** is the prefix of the pull request's title, or else of its branch (`feat/...`). Not the commits: they differ between a merge, a squash and a rebase.
5. **The first release is `v3.0.1`.** The count starts from `3.0.0`, which had candidates only.
6. **The version lives in the tag.** No file holds it and no bot commits to `main`; the binaries get it at build time, as before.

`tag.yml` runs `scripts/release-tag.sh` and starts `release.yml` itself, because GitHub starts no workflow for a tag pushed with a workflow's own token. That needs no extra secret.

## Consequences

- `release.yml` runs the Go tests on Linux before it publishes. It does not wait for the merge's own CI: the checks required before merging are what protects a release.
- The title is part of the change: a wrong prefix is a wrong version. It can still be edited until the merge.
- `!` (a breaking change) does not raise X: only `release:` does.
- A pull request from a fork has a read-only token, so its merge is tagged by hand.

## Revisit when

- Merges from forks are common.
- Release notes need more than the list GitHub generates.
