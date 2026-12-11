# 0002 · Vault in a private, separate repo

- Status: Accepted; the vault stays a separate private backup, and its redesign is deferred ([0066](0066-umbra-is-public.md): the final audit with the vault is replaced by the check that nothing of the vault is in public `umbra`)
- Date: 2026-10-28

## Context

The vault holds personal notes, tasks and habits. The umbrella repo will open in Phase 5. Private data must never enter it.

## Decision

- The vault is a separate private repo, cloned at `umbra/vault/`.
- The umbrella `.gitignore` ignores `/vault/`.
- The umbrella ships only the engine (`cli/`) and `vault-template/`.

## Consequences

- Opening the umbrella does not expose notes.
- Two repos to clone on each machine.
- `scripts/hooks/pre-commit` and `scripts/verify.sh` check that nothing under `vault/` is staged or tracked.
- `vault-template/` must match what `um init` creates; `verify.sh` checks it.

## Revisit when

- The vault needs to be shared with another person or tool.
- The clone location `umbra/vault/` causes problems on a machine.
