# 0056 · Atlassian's MCP server in work Mode, on the company account only

- Status: Accepted (design session 2026-12-07; M0 approved: "Aprobado, empieza M1")
- Date: 2026-12-07
- Amends: [0007](0007-work-mode-ai-tools.md), and the AI-Standard's rule that work Mode configures no MCP server
- Relates to: [0053](0053-agents-run-as-headless-clis.md), [0054](0054-orchestrator-python-langgraph-sqlite.md)

## Context

Work Mode allowed no MCP server at all. The Orchestrator works on JIRA Tickets at work, and the operator asked to try Atlassian's MCP server "mientras todo esté conectado a cuenta empresarial, de lo contrario A" (REST only).

## Decision

- In work Mode, Atlassian's MCP server is the one MCP server that may be configured, and only when it is authenticated with the company account. It is opt-in.
- The Scout always uses JIRA's REST API, whether or not the MCP server is configured. Claims stay deterministic and need no Agent.
- The MCP server is there for Agents during Identification, for reading linked Tickets and comments. If it cannot be used with the company account, the Orchestrator works from REST data injected from SQLite.

## Consequences

- The AI-Standard's work-Mode setup gains exactly one optional server. Everything else stays as before.
- The personal Mode is unchanged.

## Revisit when

- The company's AI tooling policy changes, or it forbids MCP servers.
- Atlassian's MCP server needs a personal account or a third-party relay.
