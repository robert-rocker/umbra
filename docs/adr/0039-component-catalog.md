# 0039 · One component catalog, language-neutral

- Status: Accepted (approved: G1, 2026-11-04); amended by [0044](0044-packages-shell-make-default.md)
- Date: 2026-11-04

## Context

The components offered by `install.sh` are hard-coded in `selector_items` (`env/wsl/install/selector.sh`): an id, a label and the `--components` they expand to, per platform. `umbra-setup` (ADR 0037) also needs, for each component, a summary, what it installs and deploys, its phase, its check and how work mode treats it. The operator wants the ecosystem to grow to many more tools, and the data to make a later move to Rust easy (G0 D5, ROADMAP Phase 5 "Rust pieces"). A second hand-written list in Go would drift.

## Decision

- One file, `env/wsl/install/components.tsv`, is the only list of components. bash, Go and any later Rust program read it. It is TSV because bash reads it with `IFS=$'\t' read` and no new tool, Go with `encoding/csv` and `Comma = '\t'`, and Rust with the `csv` crate and a tab delimiter (Rust reader: `verify` when written).
- Format: UTF-8, one header row, one row per component per platform set. There are no quotes, no tabs or newlines inside a field, `-` marks an empty field, and lines starting with `#` are comments. A `schema` comment on line 1 carries the version (`# schema 1`).
- Columns (schema 1): `id`, `platforms` (`all`, a list such as `wsl-arch,wsl-ubuntu`, or `!omarchy`), `components` (the `--components` expansion), `default` (`yes`, `no`, `desktop-session`, `ai-access`; named so at G2, where `desktop` clashed with the component id), `label_en`, `label_es`, `summary_en`, `summary_es`, `installs`, `deploys`, `scripts` (its phases: the chezmoi scripts under `env/.chezmoiscripts/`, comma-separated, without `.tmpl`; `umbra-ai`, for example, has three), `check` (its test under `env/wsl/tests/`), `work` (`same`, `limited`, `off`).
- `selector_items`, `selector_defaults` and `items_to_components` read the file. Their output for every platform stays byte-identical to today's, and a golden captured before the change proves it.
- Labels keep today's limits (no `,` and no `=`). gum needed them; it is gone since 2026-11-05, and the limits stay because the catalog is also read as comma lists.
- A test fails on a duplicate `(id, platform)`, an unknown column value, a script in `scripts` that does not exist, or a missing label in either language.

## Consequences

- Adding a tool to the ecosystem is one row, plus its phase and check.
- The TUI reads the catalog through a bash effect, so platform rules are evaluated in one place.
- TSV cannot nest data. If a component ever needs nested data, that is a schema change.

## Revisit when

- A component needs data TSV cannot express (then: TOML, with a reader for bash).
- The catalog grows beyond what one file keeps readable (then: one file per group, same schema).

## Amendment (2026-11-06, ADR 0044)

- **Schema 2** adds a last column, `screen`: `components`, `shell-choice` (the Shell screen's choice of shell) or `shell-extra` (a box on that screen, `pwsh7`). bash reads columns by position and ignores it.
- **`packages.tsv`** (its own schema 1) lists what each component installs, and the scripts install from it. Same TSV rules.
