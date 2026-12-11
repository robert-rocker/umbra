# 0054 · The Orchestrator: Python and LangGraph, one SQLite file as the contract

- Status: Accepted (design session 2026-12-07; M0 approved: "Aprobado, empieza M1")
- Date: 2026-12-07
- Relates to: [0046](0046-core-language-go-for-v1.md), [0052](0052-one-monorepo-umbra.md), [0053](0053-agents-run-as-headless-clis.md)
- Plan: [consolidation.md](../plans/consolidation.md) §4

## Context

The Orchestrator takes a JIRA Ticket to a local commit through four Gates, and pauses for the operator twice. Without a durable pause and resume, it cannot work. LangGraph provides interrupts and checkpointers, and it is Python-first. The rest of Umbra is Go ([0046](0046-core-language-go-for-v1.md)). The operator wants a Streamlit UI first and the Go TUI later. Everything runs natively under WSL2, without Docker.

## Decision

- **Python, in the monorepo.** The Orchestrator is the uv project `ai/orchestrator/`, a member of the `ai/` uv workspace. `cmd/umbra` only starts, stops and reports on it.
- **The graph:** Identification → Grill Session → Planning → Plan Approval → Verification.
  - Grill Session and Plan Approval are LangGraph `interrupt()`s.
  - After a Grill Session, the Run goes back to Identification, for at most 3 rounds.
  - Verification makes at most 2 fix attempts.
  - When a limit is reached, the Run is Blocked.
  - A Run is one LangGraph thread. A Ticket may have several Runs, but at most one active.
- **One SQLite file** in WAL mode, under the Umbra state directory. It holds two sets of tables: ours (Tickets, Runs, answers, plans, Attention Events) and LangGraph's checkpoint tables. No one reads LangGraph's checkpoint tables directly. A UI uses the graph's state API or our tables.
- **Only the worker resumes a Run.** Three processes, run as `systemd --user` services on WSL2: `scout`, `coder-worker` and `ui`. The UIs (Streamlit now, the TUI later) only write the operator's answers and decisions. The worker finds Runs that have them and resumes them.
- **Our tables and the Attention Events are the contract** that any front end reads, Streamlit and the Go TUI included.

Rejected:

- LangGraph.js, which would keep Node in a Go and Python repo.
- Resuming from Streamlit, which would run minutes of Agent work inside the UI process.
- Two database files, which would mean two backups and two migrations.

## Consequences

- Python 3.11+ and uv are runtime needs on any machine that runs the Orchestrator, work machines included.
- The Go TUI reads a schema that Python owns. Schema changes need a version table and a migration in both languages.
- Only one Run is executing Agent work at a time. A Run waiting for the operator does not hold that place.

## Revisit when

- LangGraph's checkpoint format or interrupt API breaks between minor versions.
- A second machine needs to share Runs, because SQLite is local.
