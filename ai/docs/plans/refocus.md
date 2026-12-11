# Refocus: AnyType as the workspace

**State:** approved 2026-11-30. This page was the one current plan for Umbra-AI. It replaces the core plan (C2–C6) and Phase 3 of the hub. Its personal goals, time budget and progress log are kept in the operator's private notes.

## Keep, defer, cut

| | What |
|---|---|
| **Keep** | AnyType space (Task, Project, Idea; daily template with the morning anchor, Rule 1-2-3; projects view) · offline phone capture (AnyType Android) and a PC capture hotkey · the reminder bridge (AnyType ⇄ Google Tasks) · reserved time blocks as recurring Google Calendar events, instead of habits · agent access through the official AnyType MCP server on the desktop, plus an "Agent instructions" page · the drift guard: "Parked ideas" with a priority per entry, a monthly review, a new project only when none is active · the AI-Standard (rules, adapters, profiles, `um ai`, evals) · one "Current decisions" page |
| **Defer** | `um` as a terminal client over AnyType · the hub's write-up, its Phase 3 sync tuning, real Android and Obsidian checks · an always-on bridge with headless `anytype-cli` · phone agents writing AnyType through a remote MCP server · AI suggestions beyond the drift guard · routing ties to a local decision model; the ChromaDB `context/` server · a folder allowlist for the AI-Standard in work mode |
| **Cut** | `um` workspace commands (add, idea, today, task, habit, stats, search, init, migrate, shell, review, triage), the per-device TSV logs (ADR 0035) and Syncthing · the plugin contract and phases C2–C6 · `spikes/rust-core`, `um-ai/` · `vault-template/` and `umbra init` · the Git vault · ~~new ADRs~~ (back since 2026-12-07, only in `umbra`'s `docs/adr/`: umbra ADR 0057) · Obsidian as the daily editor |

## Progress

- **Phase 0 (2026-11-30):** tag `hub-poc-final` on `e56e44d`; the hub's CI runs only by hand; the plugin contract, `spikes/rust-core`, `um-ai/`, `vault-template/` and the workspace commands are cut; `um --help` lists mode, ai, doctor, completion and help; `scripts/verify.sh` green. **Spike (2026-11-30):** the AnyType desktop app's local API answers on `localhost:31009`; `/v1` refuses a key scoped to one space (`v1_not_available_for_scoped_keys`) and points to `/v2`. The bridge uses `/v2`.
- **Phase 1:** `tools/anytype_setup.py` builds the space (types Task, Project, Idea, Daily; the Daily template; views Today, Open tasks, Projects board, Parked ideas, Daily log; pages Agent instructions and Current decisions). Dry run by default, idempotent, tested against a fake API (`tools/test_anytype_setup.py`, in `verify.sh`). Quick capture (`tools/anytype_capture.py`): one line becomes an untriaged Task (shown in the Inbox view until it has a Task size), or a parked Idea when it starts with `idea:`; when AnyType is not running the line waits in an outbox and goes with the next capture. `@Tag` links the capture to a Project (its Capture tag, or its name without spaces); an unknown tag stays in the title, and no project is created. A hotkey opens `~/.local/bin/anytype-capture` (a link into the clone) in a small terminal. The Task layout is condensed by `setup`: Task size, Due date and Linked projects on top; Anchor date, Done, Tags and Description below; no Assignee. **Project to finish (chosen 2026-12-07):** Orchestrator v1, with the consolidation of `umbra-ai` into `umbra` cut to what it needs (umbra `docs/plans/consolidation.md`, M0–M3).

## Bridge design decisions

- **No local state.** Each link lives on the two tasks: the AnyType task carries its Google task id, and the Google task's notes carry the AnyType object id. Any machine can run after another without creating duplicates, and nothing is copied between them.
- **A scoped key per system**: read and write on the tasks space only, through AnyType's `/v2` API (pre-release: pin the version tested). Google consent is given once on each system; each keeps its own refresh token.

## Risks

1. **Building before using.** Daily use starts in Phase 1, before bridge code. The bridge is capped; past the cap, fall back to agents setting reminders in Google Tasks. New ideas go to Parked ideas.
2. **AnyType moving under us.** API v2 is pre-release, its `/v1` refuses space-scoped keys, so the bridge depends on the pre-release `/v2`, and the data lives in AnyType's store. The bridge pins the AnyType version it was tested with and keeps AnyType behind one adapter, so official reminders can replace it by deleting code; a monthly Markdown export is the way out.

## For Umbra-UI (Stage B, after Dec 28)

The bootstrapper's `um` and `vault` items still run `um init` and expect `vault-template/`. They clone the frozen copy of the core in `robert-rocker/umbra`, so the Dec 28 tags are not affected. In Stage B, drop the `vault` item and keep `um` only for `um ai`; do not pin a core release from this repo before then.
