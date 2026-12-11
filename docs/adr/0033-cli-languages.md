# 0033 · English and Spanish for um

- Status: Accepted (approved: 1.1, 2026-11-04); amended by C1 (2026-11-07); superseded by [0058](0058-one-binary-umbra.md) for the CLI (2026-12-08: `umbra` speaks English; the TUI keeps both)
- Date: 2026-11-04
- Changes: D7 (the CLI speaks Spanish)

## Context

Every `um` message is Spanish today (D7). The operator chose to "create english/spanish, and default to english unless system has spanish language", for all output, with `UM_LANG` overriding (decisions O3, O8).

## Decision

- One message catalog, `ai/cli/i18n/en.json` and `es.json`, used by the Go binary and by generated docs.
- Language: `UM_LANG` (`en`|`es`), then `LC_ALL`, `LC_MESSAGES`, `LANG`. Any of them starting with `es` gives Spanish. Anything else gives English.
- The es catalog holds today's exact strings, so "byte-identical" (ADR 0032) holds under `UM_LANG=es`. The legacy suites pin it.
- Machine formats (`--tsv`, file contents, frontmatter, logs) do not depend on the language.
- A test fails on a key missing in either language, or on an unused key.

## Consequences

- On an English or `C` locale (this WSL machine: `LANG=C.UTF-8`) `um` answers in English after the switch.
- Every new string needs both translations.

## Revisit when

- A third language is wanted.

## Amendment (2026-11-07, C1)

The catalogs are now at `internal/core/i18n/en.json` and `es.json`.
