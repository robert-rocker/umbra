# 0018 · Umbra AI distribution and access

- Status: Superseded by [0059](0059-public-mirror-umbra-bootstrapper.md) (2026-12-08): the AI directory comes in every release, with no access check, and `umbra-ai` is archived (M7). Before: Accepted; umbra-ai is private again and mirrored from the monorepo ([0045](0045-private-monorepo-public-mirrors.md)), so the access check applies as written; amended by C1 (2026-11-07)
- Date: 2026-10-29

## Context

"Umbra AI" is one selector item (P7): the `um` CLI, vault setup, the AI standard, AI CLIs and Ollama. It lives in the private `umbra-ai` repo (P3), while the bootstrapper that offers it is public. Question O4 chose how the public bootstrapper reaches it.

## Decision

- The item is offered only when access already works: `git ls-remote` of `umbra-ai` succeeds over HTTPS with the user's credential helper or over SSH in batch mode.
- Otherwise it is shown disabled with a message naming `gh auth login` or an SSH key; non-interactive runs print the message and continue. No login is started.
- With access, `umbra-ai` is cloned to `~/.local/share/umbra/umbra-ai`; the bootstrapper looks for the AI standard in `UM_AI_DIR`, then `<bootstrapper>/../ai` (umbrella), then that path.
- The work profile keeps ADR 0007's limits. The private vault is cloned only on request and is never a submodule of a public repo.

## Consequences

- Anonymous users get the full environment without Umbra AI and a clear reason.
- No credentials are asked for or stored by the bootstrapper.

## Revisit when

- Umbra AI becomes public (Phase 5).
- The operator wants an interactive login in the selector.

## Amendment (2026-11-07, C1)

The `um` item now installs the core from the private monorepo: `find_umbra_core` or `clone_umbra_core`, then `scripts/install-umbra.sh`. The access check and the user's own credentials work as before. The AI-Standard still comes from umbra-ai: the monorepo's `ai/`, the core clone's `ai/`, or a clone of the umbra-ai mirror.
