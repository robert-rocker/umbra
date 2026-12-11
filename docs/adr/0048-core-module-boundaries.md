# 0048 · Core module boundaries

- Status: Accepted (approved: C0, 2026-11-07: "Aprobado!")
- Superseded: 2026-11-30 by the [refocus plan](../../ai/docs/plans/refocus.md). The plugin host and workspace modules it lays out are cut.
- Date: 2026-11-07
- Extends: [0030](0030-um-in-go-charm-elm.md) (Elm rules E1–E6, `arch_test.go`)

## Context

C1 moves `um` (`umbra-ai/cli`) into the private monorepo as `umbra` (ADR 0045, 0046). umbra ai is compiled in (`core.md` §8.11). The layout has to keep the Elm rules and keep first-party plugins honest about the contract (ADR 0047).

## Decision

The layout in `core.md` §9. The rules, each enforced by `arch_test.go`:

| Rule | Packages | Test |
|---|---|---|
| B1 Only `internal/effects` does I/O | everything except `internal/effects`, `internal/plugin/exec`, `cmd/*` | no import of `os`, `os/exec`, `io/fs`, `net`, `syscall`; no call to `time.Now` (E4, AST scan, as today) |
| B2 Plugins see only the contract | `internal/plugins/*` | may import only `internal/plugin`, `internal/plugin/protocol`, `pkg/pluginsdk`, and the standard library within B1 |
| B3 The contract does not depend on the core | `internal/plugin/protocol`, `pkg/pluginsdk` | no import of other `internal/*` packages |
| B4 Workspace is pure | `internal/workspace/*` | no import of `internal/tui`, `internal/plugin`, `internal/effects` |
| B5 One way into plugins | `internal/tui`, `internal/core` | reach plugins only through `internal/plugin` |
| B6 Generated types match the schema | `internal/plugin/protocol` | a test regenerates the types from `schema/*.json` and fails on a diff |

C1 moves code under these names without changing behavior. The existing tests, the parity harness and the byte-diff against the zsh dispatcher must pass unchanged.

## Consequences

- The `um` packages map one to one:
  - `store`, `dates`, `stats` and `vault` go to `internal/workspace`;
  - `cli` goes to `internal/core`;
  - `tui` and `effects` keep their names.
- umbra ai's Go port starts inside B2, so it cannot reach the file system except through host calls.

## Revisit when

- A rule blocks a real feature, and an exception is cheaper than a new seam. Record the exception here.
