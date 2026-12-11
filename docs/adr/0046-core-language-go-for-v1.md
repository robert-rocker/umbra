# 0046 · The core stays in Go for v1; Rust after v1

- Status: Accepted (2026-11-07: "Continuemos con Go. Opción A")
- Partly superseded: 2026-11-30 by the [refocus plan](../../ai/docs/plans/refocus.md). The core stays in Go, but core v1 (C2–C6) is cut; what remains is `um ai` and `um doctor`.
- Date: 2026-11-07
- Confirms: [0030](0030-um-in-go-charm-elm.md) (Go, Charm stack, Elm rules) for the `umbra` core
- Relates to: `docs/plans/core.md` §8 and §11

## Context

During the C0 architecture session the operator withdrew WASM as the plugin path for v2 ("Binario nativo sigue siendo la manera de garantizar eficiencia y cohesión") and reopened the core language: "Reabrir el core en Rust". A one-week spike ported a vertical slice of `um` to Rust (`umbra-ai` `spikes/rust-core/`, removed 2026-11-30; at tag `hub-poc-final`): registry, i18n, the task event store, dates, `task add/ls/done`, `help`, and a ratatui Today view.

The spike's results (`core.md` §11):

- The output matched Go byte for byte on 170 of 170 checks, also when built for arm64 musl and run under qemu.
- Rust was faster: 1.6 ms against 19 ms on a small vault, and 21 ms against 36 ms with 5,000 tasks. Most of Go's time is Glamour/Chroma package init, which can be fixed in Go.
- The slice was a little smaller in Rust. The Elm loop has to be written by hand in Rust, but the type system checks rules E1–E3.
- The spike did not measure the operator's learning cost, the wizard and inline-shell stack, or `umbra-setup` (~7.8k lines of Go).

Three options were offered: A, a Go core for v1 and Rust after; B, a Rust core with Go setup; C, Rust everywhere. The operator chose A.

## Decision

- `umbra` (core, workspace, lifecycle, plugin host, and umbra ai compiled in) is written in Go for v1, on the stack and rules of ADR 0030.
- `umbra-setup` stays Go.
- umbra ai's user-facing Python commands (setup, init, profile, route, status) are ported to Go (`core.md` §8.12). Evals and generators stay Python dev tools.
- The plugin contract is language-neutral (JSON Schema messages, `core.md` §8.10), so a third-party or later first-party plugin may be written in Rust.
- Rust work before v1 is limited to the archived spike. The spike is not built, shipped or tested in CI.

## Consequences

- The v1 plan and estimates in `core.md` §4 do not change. C1 stays a move, not a rewrite.
- Go's start-up cost from Glamour/Chroma init is a known item for C1: load help rendering lazily.
- The spike's `compare.sh` shows how to byte-diff two implementations. It can be reused if Rust is chosen later.

## Revisit when

- v1.0.0 has shipped. Then reconsider Rust for the core or for contained pieces, with the spike as the baseline.
- A piece of the core hits a measured performance or safety limit that Go cannot meet.
