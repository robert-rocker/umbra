# 0049 · Umbra Hub: an event-sourced sync hub (POC)

- Status: Accepted as a proof of concept (2026-11-28: "Vayamos full con el stack. Recordemos que sigue siendo un POC")
- Frozen: 2026-11-30, tag `hub-poc-final`, by the [refocus plan](../../ai/docs/plans/refocus.md). Kept as a showcase; the "revisit when" items no longer apply.
- Date: 2026-11-28
- Relates to: [0035](0035-per-device-event-logs.md) (per-device event logs; stays in force for `umbra`), [0045](0045-private-monorepo-public-mirrors.md) (lives in the monorepo as `hub/`), [0046](0046-core-language-go-for-v1.md) (the Go core is untouched)

## Context

The operator proposed "Ruta 4": drop Syncthing, sync the vault through an event stream, and give it a phone and web client, an Obsidian plugin and AI read models, all in TypeScript on PNPM Workspaces and Turborepo. A review of the proposal against the accepted ADRs found five gaps:

1. Two writers of the same Markdown file (a server projector and Obsidian), with Yjs named but not used.
2. An echo loop: the plugin writes remote events to disk, and `vault.on('modify')` would send them back.
3. Side effects in a projector: replaying the log would create every Google Tasks reminder again.
4. A broker that broadcasts every event to every node, which would carry work data to the phone (ADR 0035, A6).
5. Fixed node ids (`'android-capacitor'`), so a second phone could not join.

The operator chose to build the full stack as a portfolio POC.

## Decision

- `hub/` is a PNPM workspace with a Turborepo pipeline: `packages/shared-contracts`, `packages/markdown-ast-engine`, `packages/hub-client`, `apps/umbra-core-be` (NestJS 12, PostgreSQL 16 + pgvector), `apps/obsidian-umbra-bridge`, `apps/umbra-web-android` (Angular 22, NgRx SignalStore events, Signal Forms, Capacitor 8), and `e2e/`.
- The append-only `umbra_event_log` in PostgreSQL is the source of truth. A trigger refuses `UPDATE`, `DELETE` and `TRUNCATE`. Ingest is idempotent by `event_id` and serialized by an advisory lock, so `seq` is a gap-free delivery cursor.
- Two orders: the hybrid logical clock orders events semantically (last writer wins per task and per section); `seq` orders delivery. ADR 0035's "revisit when: clock skew" names HLC as the next step; the hub takes it.
- One stream per Markdown file. Every node renders a file with the same pure function (`materialize = fold ∘ reconcile`) from the same events, so the server's vault and Obsidian's converge byte for byte. Property tests check order independence, idempotence, and that a file built one event at a time equals one rendered from scratch. This replaces Yjs: ownership is per section, not per character.
- Section-level ownership: `## Anclaje Matutino (Regla 1-2-3)`, `## Tareas Activas` and `## Registro Pomodoro` belong to the stream; every other section and the frontmatter belong to the editor and travel as `OBSIDIAN_NOTE_SECTION_MUTATED`, only when their hash changed.
- The plugin drops its own echoes by the hash of what it last wrote, and turns ticked boxes and new lines in `Tareas Activas` into events. Task lines carry Obsidian block ids (`^t-<taskId>`).
- Side effects go through `effects_outbox` under an idempotency key; a worker runs them with backoff and feeds the result back as an event (`GOOGLE_TASK_LINKED`). Projectors never call external services.
- Device ids are free slugs. The hub refuses `work-*` devices at ingest: it is personal-only.
- Transport: HTTP for commits and reads, one reconnecting WebSocket for the live feed. The proposal's SSE endpoint is left out: one push channel is enough.
- Network: the hub publishes no host port; it shares a Tailscale container's namespace and Tailscale Serve terminates HTTPS. A bearer token is the second lock.

## Consequences

- Two sync paths exist side by side: `umbra` keeps Syncthing and ADR 0035's TSV logs; the hub is a separate experiment and touches neither. Migrating `um` onto the hub is a later decision, not part of this POC.
- The hub vault uses the PARA layout of the proposal (`00_Daily/`, `01_Projects/`…).
- The stack adds Node, PostgreSQL, Angular and Capacitor to the monorepo. They stay inside `hub/` and its own CI workflow; `scripts/verify.sh` does not build them.
- Verified here: unit, property and integration tests against real PostgreSQL + pgvector, and an end-to-end run of hub, web app in Chromium and the plugin engine on a real WebSocket. Not verified: an Android build (no Android SDK in the build environment), the plugin inside a running Obsidian, Google Tasks against the real API, Ollama embeddings, the Hyprland binding, Tailscale Serve.
- Google Tasks effects are at-least-once: a crash between creating the reminder and recording it can create a duplicate.
- Each client keeps the whole log in IndexedDB. Fine for one person; compaction or snapshots are needed before it grows large.

## Revisit when

- The POC has run daily for a month: then decide whether `um` writes to the hub instead of TSV files and Syncthing.
- The `umbra-hub` mirror is wanted public: add it to `projects.tsv` after creating the repository.
- A client's local log passes a few tens of thousands of events: add stream snapshots.
