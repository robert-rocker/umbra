# 0028 · AI-Standard architecture

- Status: Accepted
- Date: 2026-11-03

## Context

The old standard in `umbra-ai/toolkit/ai-standard/` covered Angular only, came from a workplace, and was deployed only to Claude Code. The operator wants:
- the same rules for Claude Code, GitHub Copilot and Antigravity (`agy`), delivered through each tool's own loading classes;
- profiles for model, effort and settings;
- guidance from plans on which agent and profile to use;
- a local tie-breaker (housecleaning decisions 9–29, 49–53).

## Decision

- `umbra-ai/standard/` is the only hand-edited source:
  - global: persona, safety, work mode;
  - frontend, backend, ops and test files, one per framework, each with scope, sources and checkable reject-the-PR rules with IDs and keys;
  - nine on-demand workflows;
  - `manifest.toml` with layers, globs and budgets.
- `tools/generate.py` writes `adapters/` for each agent:
  - Claude Code: rules with and without `paths:`, skills, agents.
  - Copilot: instructions with `applyTo`, prompt files, custom agents.
  - Antigravity: rules with `trigger: always_on|glob`, skills.
  - `--check` fails on drift.
- `tools/check.py` fails on:
  - a shared rule key in files that load for the same path, unless a rule says `overrides <ID>`;
  - a repeated rule text;
  - a budget overrun (estimate chars ÷ 4: 2,500 always-loaded per agent, 1,200 per path-scoped file, 3,000 per workflow);
  - a broken link, or a file without versioned sources.
- Precedence: project > AI-Standard > global persona > user defaults. Safety and work-mode rules can't be overridden.
- `um ai`:
  - `setup`: an agents menu and a work-environment question, then `umbra-` links for the global layer. It never replaces a user's file.
  - `init`: detects the repo's stack and writes the repo layer.
  - `profile`: agent, model, effort, permission mode, with commands and a menu.
  - `route`: reads the `Route:` line of each plan task and scores profiles with `routing/rules.toml`. Ties go to a local Ollaya at `TYPESAFE_BASE_URL`, otherwise the user picks.
- Work mode follows ADR 0007:
  - only Claude Code and Copilot under company accounts;
  - no MCP server, no Ollaya call;
  - vault writes limited to tasks and habits;
  - the company email kept in local config only.
- Evals (`tools/evals.py`) run fixtures before and after the standard, on personal accounts only, capped at 1M tokens or US$5 per run.

## Consequences

- Adding an agent means one more adapter section in `generate.py`.
- Each rule is written once.
- Formats, model names and CLI flags must be re-checked against the tools' docs when they change. The open `verify` items are listed in `standard/README.md`.
- The work profile now installs the generic standard, which before was personal-only.

## Revisit when

- A tool documents a user-level instruction file (Copilot), or changes a loading class.
- The routing rules disagree with what the operator picks, more than occasionally.
