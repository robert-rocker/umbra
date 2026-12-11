# 0035 · Per-device event logs

- Status: Accepted (2026-11-07: "Aprobado!"; already implemented in `um`); amended by C1 (2026-11-07)
- Superseded: 2026-11-30 by the [refocus plan](../../ai/docs/plans/refocus.md). Tasks and habits leave `um` for AnyType; the per-device logs and Syncthing are cut.
- Date: 2026-11-04
- Supersedes: the D6 file list (work mode writes only `habits/log.tsv` and `tasks/tasks.md`), as restated in ADR 0007

## Context

The vault syncs between the PC, Omarchy and an Android phone through Syncthing (A2). Two devices that change the same file produce `*.sync-conflict-*` copies, and `tasks/tasks.md` is rewritten in place on every `done`. Work-mode tasks must never reach the phone (A6), but today they share files with personal data. The per-device design was proposed earlier and accepted as direction (PROMPT §1).

## Decision

- Every device writes only its own append-only files, named by `UM_DEVICE` (default: the hostname as a slug; never starting with `work-`):
  - habits: `habits/log/<device>.tsv`, rows `date<TAB>habit<TAB>value<TAB>mode=…`;
  - tasks: `tasks/events/<device>.tsv`, rows `timestamp<TAB>id<TAB>op<TAB>field=value…`, ops `add`, `edit`, `due`, `done`, `undo`, `drop`.
- Work mode writes `habits/log/work-<device>.tsv` and `tasks/events/work-<device>.tsv`. Events about a work task go to the work file in either mode. These two patterns are all work mode may write (the guard in Go and in zsh).
- Task state is the fold of every event file, ordered by timestamp (UTC, milliseconds), then device, then line. Add events are matched before the others, so a skewed clock never loses a task. Ids are 4–6 Crockford base32 characters derived from time, device and random bytes, checked against every file present. Two devices that pick the same id offline are told apart as `id@device`.
- `tasks/TASKS.md` is a generated view in the old checklist format, personal tasks only. Only the emitter (`UM_EMITTER=1`, one machine, A5) writes it.
- The phone's `.stignore` (`ai/cli/templates/stignore-phone`) holds `/habits/log/work-*` and `/tasks/events/work-*`. Source: https://docs.syncthing.net/users/ignoring.html (fetched 2026-11-04): `.stignore` lives at the folder root and is never synced; a leading `/` anchors to the root; `*` does not cross `/`; content inside an ignored directory is ignored too; `//` starts a comment.
- `um migrate` moves the old files once into the current device's files in the current mode, and keeps them as `*.migrated`. Running it again finds nothing to do. Until a vault is migrated, `task`, `habit log` and `stats` stop and say to run it.

## Consequences

- No file is written by two devices, except `habits/habits.tsv` (`habit add`, rare; accepted) and inbox notes, whose names carry a timestamp.
- The legacy rows of `habits/log.tsv` and `tasks/tasks.md` carry no mode. `um migrate` gives them the mode it runs in, so a work machine migrates in work mode.
- `um task ls` shows each task's `#id`; `done`, `undo` and `drop` accept it.

## Revisit when

- Clock skew between devices causes a visibly wrong order (then: hybrid logical clocks).
- A device needs to rewrite history (compaction of event files).

## Amendment (2026-11-07, C1)

The phone's `.stignore` lines are now in `internal/core/templates/stignore-phone`, and the store is `internal/workspace/store`.
