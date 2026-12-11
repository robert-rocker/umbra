# 0053 · Agents run as headless CLIs behind one Agent Adapter

- Status: Accepted (design session 2026-12-07; M0 approved: "Aprobado, empieza M1")
- Date: 2026-12-07
- Relates to: [0007](0007-work-mode-ai-tools.md), [0028](0028-ai-standard-architecture.md), [0054](0054-orchestrator-python-langgraph-sqlite.md), [0055](0055-one-mode-per-environment.md), [0056](0056-atlassian-mcp-in-work-mode.md)

## Context

The Orchestrator has to drive Claude, Copilot and, in personal Mode, Gemini through Antigravity. At work the operator has company seats for Claude Code and Copilot, not API keys. As far as the session knew, Copilot offers no general-purpose chat API. The AI-Standard already names these CLIs Agents, and `profiles.toml` already describes them as Profiles (Agent, model, effort, permission mode).

## Decision

- The Orchestrator reaches every model through one **Agent Adapter** interface, with one implementation per Agent. Each implementation runs the Agent's CLI non-interactively: `claude -p`, Copilot's CLI in prompt mode, and `agy` if it has a headless mode, otherwise the `gemini` CLI. The exact flags are checked against each CLI's `--help` before implementation and pinned in the adapter.
- Agents hold no state between calls. Each call gets a prompt built from the Orchestrator's SQLite state: the Ticket, the Acceptance Criteria, the operator's answers and the plan.
- Each Gate names a Profile. Identification and Planning default to `deep`, and Verification to `build`. A Gate that names none uses the Primary Agent.
- The Mode filters the Agents. Work Mode allows only Claude and Copilot on company accounts ([0007](0007-work-mode-ai-tools.md)).

Rejected: vendor SDKs (`anthropic`, `google-genai`). They need API keys the operator does not have at work, and they leave Copilot out.

## Consequences

- The Orchestrator depends on CLI flags that change between releases. The adapter records the tested version of each CLI, and a smoke test runs each Agent once.
- Token and cost accounting is limited to what each CLI reports.
- In Verification, an Agent edits files in the Run's worktree, with the permission mode its Profile sets.

## Revisit when

- The company provides API keys, or one CLI drops its non-interactive mode.
- A Copilot API for programmatic chat becomes available under the company's plan.
