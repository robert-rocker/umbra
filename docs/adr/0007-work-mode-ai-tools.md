# 0007 · Work-mode AI tools

- Status: Accepted
- Date: 2026-10-28
- Amended: 2026-12-07 by [0056](0056-atlassian-mcp-in-work-mode.md) (Atlassian's MCP server on the company account)

## Context

`docs/modes.md` allows only the company's Copilot in work mode. The first vault, which Umbra replaces, allowed three tools at work: company Copilot, company Claude Code, and a local Ollama model without network access. During the migration (Stage 1, decision 4) the operator chose to keep that list. The personal Claude account stays out of work mode in both versions.

## Decision

- In work mode, the allowed AI tools are: company Copilot, company Claude Code, and local Ollama models running without network access.
- The personal Claude account is never used in work mode.
- `docs/modes.md` is updated to this list when this ADR is accepted.
- What work mode may read and write does not change (D6): it reads only `work-readable/` and writes only `habits/log.tsv` and `tasks/tasks.md`.

## Consequences

- Work machines may have the Claude Code CLI installed. The migrated installer keeps it in the work profile and skips only the AI standard and opencode there.
- `um::guard` still limits only `um`. Which company accounts and models are allowed remains the company's policy, not Umbra's.
- An offline-only Ollama setup is a Phase 4 toolkit task; this ADR only allows it.

## Revisit when

- The company revises its AI tooling policy.
- A tool on the list needs network access to be useful in work mode.
