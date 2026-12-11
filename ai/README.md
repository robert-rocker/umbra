# Umbra AI

The AI side of the `umbra` monorepo: the AI-Standard for your coding agents, which the `umbra` binary runs as `umbra ai`, and the Orchestrator. Until 2026-12-07 this was the `umbra-ai` repository; it was imported here with its history ([ADR 0052](../docs/adr/0052-one-monorepo-umbra.md), [consolidation plan](../docs/plans/consolidation.md)). Notes, tasks and capture live in AnyType since the [refocus](docs/plans/refocus.md) of 2026-11-30.

- **Umbra AI:** one set of professional coding rules for Claude Code, GitHub Copilot and Antigravity (`agy`). Named profiles pick the model, effort and settings, and plans get routed to the right agent. It runs as `umbra ai` (short: `um ai`).
- **One binary, `umbra` (`um` is a link to it):** the old `um` core's `ai`, `mode` and `doctor` are commands of the root's `cmd/umbra` since M4 ([ADR 0058](../docs/adr/0058-one-binary-umbra.md), [user docs](docs/umbra/README.md)). Its workspace commands (tasks, habits, notes) were retired in the refocus.
- **Umbra Hub** (frozen proof of concept): an event-sourced sync hub with a NestJS backend, Google Tasks, an Android and web app and an Obsidian plugin. It was not imported; it lives at tag `hub-poc-final` of `umbra-ai` (`docs/hub/README.md` there, [ADR 0049](../docs/adr/0049-umbra-hub-event-stream-poc.md)).

The environment engine, the themes and the TUI are the rest of this repository ([README](../README.md)).

## The AI-Standard

- **AI-Standard:** reject-the-PR rules, patterns and checks for frontend (framework-agnostic core, React and Next.js, Svelte and SvelteKit, Angular and Analog), backend (Node.js with NestJS or Fastify, Django, Spring Boot), ops (GitHub Actions, containers, Kubernetes, secrets) and tests (TDD, Vitest, Playwright, pytest, JUnit). Each rule is written once in [`standard/`](standard/README.md) and generated into every agent's own files.
- **Workflows:** plan with gates, review, TDD loop, write tests, ADR, handoff, resume, release, gated-run template.
- **Profiles and routing:** `um ai profile` picks agent, model, effort and permissions. `um ai route PLAN.md` recommends a profile for each plan task. Ties go to a local decision model when one runs, and nothing leaves your machine.
- **Personal and work modes:** work mode allows only the tools your company permits. It configures no MCP servers and no personal accounts.

## Install

The [`umbra-bootstrapper`](https://github.com/robert-rocker/umbra-bootstrapper) one-liner (it hands over to this repo's installer) installs the latest release: the `umbra` binary (and `um`) and this directory, in `~/.local/share/umbra/ai`, where `umbra ai` and `umbra orchestrator` find it. No GitHub account is needed:

```sh
curl -fsSL https://raw.githubusercontent.com/robert-rocker/umbra-bootstrapper/main/install.sh | bash
um ai setup                          # runs python3 -I ~/.local/share/umbra/ai/tools/umbra_ai.py setup
```

In a clone of the `umbra` repository, a binary built there (`go build -o build/umbra ./cmd/umbra`) uses the clone's `ai/` instead; `UM_AI_DIR` overrides both.

Needs python3 (3.11+) and zsh. `um ai setup` links the global layer of each chosen agent, under `umbra-` names. It never replaces a file you wrote. `um ai uninstall` removes the links.

## Use it with each agent

| | Always loaded | Loaded for matching files | On demand |
|---|---|---|---|
| **Claude Code** | `~/.claude/rules/umbra-global.md` | `~/.claude/rules/umbra-<topic>.md` (`paths:`) | skills `/umbra-plan`, `/umbra-review`, …; agents `umbra-planner`, `umbra-reviewer`, `umbra-test-writer` |
| **GitHub Copilot** | `.github/instructions/umbra-global.instructions.md` (`applyTo: "**"`) | `.github/instructions/umbra-<topic>.instructions.md` | prompt files `/umbra-plan`, …; custom agents `umbra-*.agent.md` |
| **Antigravity** | `~/.gemini/config/rules/umbra-global.md` (`always_on`) | `~/.gemini/config/rules/umbra-<topic>.md` (`glob`) | skills `umbra-plan`, … |

Copilot reads instructions from the repository, so run `um ai init` in each repo to write its files. For Claude Code and Antigravity, `um ai init` adds a short stack note. Project instructions always win over the standard.

```sh
um ai init ~/src/my-app              # detect the stack, write the repo layer
um ai profile ls                     # deep, build, quick, copilot, agy-deep, agy-quick
um ai profile run deep               # claude --model opus --effort high --permission-mode plan
um ai profile edit build             # menu: agent, model, effort, permission mode
um ai route PLAN.md                  # one recommendation per `Route:` line, with the reason
um ai status
```

The plan workflow writes one routing line per task:

```
Route: domain=backend size=L risk=high tests=e2e mode=personal
```

[`routing/rules.toml`](routing/rules.toml) scores the profiles of your agents. A tie goes to a local [Ollaya](https://ollaya.dev/) decision model at `TYPESAFE_BASE_URL` (default `http://localhost:11435`) if one runs, otherwise you pick. Work mode never calls it.

## At work

In an environment in work Mode (`umbra mode set work`; ADR 0055), `um ai setup` works like this:
- Only Claude Code and Copilot can be chosen, with your company's accounts and under its policy. A personal AI account is never used.
- No MCP server is configured, routing never calls a decision model, and ties are shown to you.
- Setup can record your company email, locally, and set it as `git user.email`.

The standard itself is generic, so `um ai init` in a company repo writes only Umbra's rule files (`.github/instructions/umbra-*`, `.claude/rules/umbra-stack.md`). Nothing from your personal vault is copied: work mode reads only `work-readable/`. Check that your company allows these files in its repos before you commit them.

## Repository

| Path | What it holds |
|---|---|
| [`standard/`](standard/README.md) | the canonical rules and workflows, and `manifest.toml` (layers, globs, budgets) |
| `adapters/` | generated files per agent; never edited by hand |
| `profiles/`, `routing/` | default profiles and routing rules |
| `tools/` | `generate.py`, `check.py` (conflicts, duplicates, token budgets, links, sources), `umbra_ai.py` (`um ai`), `evals.py`, `smoke.sh`, `anytype_setup.py` (the AnyType space of the [refocus](docs/plans/refocus.md)), `anytype_capture.py` (quick capture) |
| `evals/` | fixtures and results of the before/after evaluations |
| [`context/`](context/README.md) | an optional local vector context DB with an MCP server (personal mode) |
| `share/zsh/umbra.zsh` | `um_prompt_tag`, a `[work] ` tag for the zsh prompt that starts no process |
| `docs/` | plans (the [refocus](docs/plans/refocus.md), the core plan) and the user docs of `umbra ai` (`umbra/`); ADRs are in the root's [docs/adr/](../docs/adr/) |
| `scripts/` | `verify.sh`: the checks of `ai/`; the root's hooks and privacy test cover the whole repository |
| `pyproject.toml`, `uv.lock` | the uv workspace: `context/` and `orchestrator/` |
| [`orchestrator/`](orchestrator/README.md) | the Orchestrator (ADR 0054): JIRA Tickets to a local commit through Gates; built in steps M3.1–M3.5 |

`umbra ai` finds the AI-Standard through `UM_AI_DIR`, or else in the clone the binary was built in (the `ai/` directory beside `cmd/`). An install from a release (`install.sh`) puts it in `~/.local/share/umbra/ai`, where `umbra ai` also looks ([ADR 0059](../docs/adr/0059-public-mirror-umbra-bootstrapper.md)).

`scripts/verify.sh` runs the checks of `ai/`: syntax, the AI-Standard (adapter drift, the standard checks, the `um ai` smoke test, through a `um` link to a binary built from this clone), the AnyType setup test, the uv lock and the Orchestrator's tests. The root's `scripts/verify.sh` runs it with the rest (lines prefixed `ai:`); docs links, the vault guard and privacy are checked there for the whole repository. Run it as a normal user.

## License

MIT; see [LICENSE](LICENSE). Security reports: see [SECURITY.md](SECURITY.md).
