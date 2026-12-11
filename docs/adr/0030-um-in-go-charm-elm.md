# 0030 · um in Go on the Charm stack, with the Elm architecture

- Status: Accepted (approved: 1.1, 2026-11-04); confirmed for the `umbra` core in v1 by [0046](0046-core-language-go-for-v1.md); amended by C1 (2026-11-07); superseded by [0058](0058-one-binary-umbra.md) (2026-12-08: the core and its Charm modules were removed; the Charm stack stays in `tui/`)
- Date: 2026-11-04
- Amends: 0004 (the CLI is no longer written in zsh), 0005 (`cli/` holds a Go module)

## Context

`um` is 917 lines of zsh and awk (`ai/cli`). Track 1 of the um-tui run makes it interactive: wizards, an inline shell with highlighting, ghost text and a completion menu. Engine options were compared with cited sources in `docs/um-tui/ux-spec.md` §4: zsh + ZLE + fzf, zsh + gum, Rust + reedline, and Go + Charm. The operator chose "the Charmbracelet Stack, with bubble tea, lip gloss and bubbles/glamour", asked to "start enforcing the ELM architecture", and chose a full rewrite in Go landed as a strangler (decisions O1, O5, O6, O9, O10).

## Decision

- `um` becomes one Go binary in `ai/cli`, using Bubble Tea v2, Lip Gloss v2, Bubbles v2, huh v2 (wizards) and Glamour v2 (help). Versions are pinned in `go.mod`.
- The Elm architecture is a rule for every package with behavior: pure `Update` and `View`, typed messages, and every side effect in `internal/effects`, reached through `tea.Cmd` (rules E1–E6 in the spec). An import-boundary test enforces E4.
- The non-interactive CLI uses the same shape (`parse → Command → plan → effects`), so wizards and the shell run the same code path as argv.
- Migration is a strangler. A `bin/um` shim runs the Go binary when it is built, and the Go binary hands commands it does not implement yet to the legacy zsh dispatcher. Parity is reached at Gate 1.3. `lib/*.zsh` is removed only after parity, with the operator's approval at that moment.
- `stats.awk` stays as the test oracle for the Go stats port, and Go and awk must give byte-equal output.
- `um ai` stays Python. Go `exec`s it.

## Consequences

- Go is needed at build time on every device without a release binary (Termux: `pkg install golang`). There is no runtime dependency, and awk stops being one.
- The 55 legacy tests guard the rewrite, and a byte-diff harness compares legacy and Go output for every command.
- One more language in the umbrella; Rust (the operator's longer-term goal) is not used here.

## Revisit when

- Termux cannot run the release binary and building there is too slow.
- Bubble Tea v2 or huh v2 changes its API in a breaking way.

## Amendment (2026-11-07, C1)

The zsh dispatcher (`lib/*.zsh`, `libexec/um-legacy`, the `bin/um` shim) was retired with the operator's approval. Its output for each parity case is frozen in `test/umbra/golden/parity/`, and `stats.awk` stays as the oracle in `internal/workspace/stats/testdata/`. The Go code moved from `ai/cli` to the monorepo root under ADR 0048's layout (`cmd/umbra`, `internal/…`).
