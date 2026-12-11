# 0040 · Phase event stream for front ends

- Status: Accepted (approved: G1, 2026-11-04)
- Date: 2026-11-04

## Context

`umbra-setup` (ADR 0037) shows each phase's state and log while `bootstrap.sh` runs, and the operator chose to run by phases (G0 D3). Today phases report only through `log_info`, `log_error` and `phase_gate` (`env/wsl/install/common.sh`), written for people. Parsing those lines would tie the TUI to their wording. Stage 2 phases are chezmoi `run_onchange_` scripts (ADR 0006, 0023). A script whose inputs did not change does not run, so a re-run reports fewer phases. mirador's external panel protocol solves a similar problem with JSON Lines over stdio (https://github.com/jchultarsky/mirador/blob/main/docs/plugin-protocol.md).

## Decision

- When `UM_EVENTS` names a writable file or FIFO, the phase helpers also append one event per line to it. When it is unset, output is byte-identical to today's.
- The format is TSV, like the vault's event logs (ADR 0035) and the catalog (ADR 0039), so bash writes it with `printf` and no escaping library: `v1<TAB>timestamp<TAB>kind<TAB>phase<TAB>state<TAB>message`.
  - `timestamp`: UTC, RFC 3339 with milliseconds.
  - `kind`: `phase` or `log`.
  - `state`: for `phase`, one of `start`, `ok`, `fail`, `skip`; for `log`, one of `info`, `warn`, `error`.
  - `message`: tabs and newlines replaced by spaces, at most 512 bytes.
- A new `phase_start <id>` helper writes `start`. `phase_gate` writes `ok` or `fail`. `log_*` write `log` events tagged with the current phase. The phase ids are the script names in the catalog's `scripts` column (ADR 0039), for example `run_onchange_before_30-prompt.sh`. Stage 1 phases use the ids of the `stage1.sh` runner.
- The front end lists phases in advance from the catalog. A phase that never sends `start` by the end of the run is shown as unchanged, not as failed.
- The child runs with stdin from `/dev/null`, so a prompt that would wait fails fast through `run_priv` (exit 77) instead of hanging behind the TUI.
- Added at G4 (setup-tui), because the PTY tests showed the gaps:
  - Every started phase ends with exactly one of `ok`, `fail`, `skip`. `phase_start` sets an EXIT trap: a script that leaves without a gate event ends `ok` on exit 0 and `fail` (`exit N`) otherwise. `phase_skip` (replacing `|| exit 0` after `component_enabled`) ends it as `skip`.
  - Stopping between phases is a file, not a signal. A front end creates the file `UM_STOP` names; `phase_start` then starts nothing (exit 130) and the running phase always finishes. A signal sent after reading an `ok` event raced with the next phase.
  - (2026-11-05) Stage 2's `finish.sh` reports P6 as the phase `doctor`, the id of the front end's doctor row; when that phase has passed, the front end runs no doctor of its own.
  - chezmoi scripts get their phase id from their own name: `phase_start {{ base .chezmoi.sourceFile | trimSuffix ".tmpl" | quote }}` in the `um-env.sh` template (checked with chezmoi v2.74.0 on 2026-11-05).

## Consequences

- A front end, `umbra-setup` now and any other later, depends on this contract and not on log wording.
- Each stage-2 script gains one `phase_start` line. That is a small edit to working code (ADR 0023 keeps working code as is), so each edit comes with its unit test.
- `v1` lets the format change without breaking older readers, which skip unknown versions.

## Revisit when

- Events need structured fields beyond one message (then: `v2`, or JSON Lines with a bash encoder).
- chezmoi offers its own machine-readable script progress.
