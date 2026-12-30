# docs

Decisions, architecture case studies, the vault guide, and test docs for Umbra. See [ADR 0050](adr/0050-universal-cross-os-architecture.md) and the [Architecture Case Study](architecture-case-study.md) for the v2 cross-OS design. The `umbra ai` user docs are in [ai/docs/umbra/](../ai/docs/umbra/README.md).

| Page | What it covers |
|---|---|
| [architecture-case-study.md](architecture-case-study.md) | Senior/Staff portfolio architecture case study: v1 → v2 cross-OS restructure, rejected alternatives, AST boundary rules A1–A5, before/after metrics, and CI proof matrix |
| [testing.md](testing.md) | test suites, the function matrix, coverage, the manual checklist |
| [setup-tui/ux-spec.md](setup-tui/ux-spec.md) | `umbra-setup`, the bootstrapper's TUI: screens, contracts, brand, release, gates ([state](setup-tui/STATE.md), [releasing](setup-tui/release.md)) |
| [plans/homepage.md](plans/homepage.md) | homepage content and build; platform Stage 9, still open |
| [release/v1.0-plan.md](release/v1.0-plan.md) | the release to v1.0 by 2026-12-28: scope, audit, milestones, the CI matrix, issues and cuts; with the [launch kit](release/launch.md), [announcement drafts](release/announcements.md) and [release notes as published](release/release-notes-v1.0.md) |
| [release/runbook.md](release/runbook.md) | the operator's refresher: publishing the site, the Omarchy mirror and its token, the first run on the work machine, and the person's going-public steps |
| [plans/site.md](plans/site.md) | the v1.0 site in `web/`: design direction, stack, pages, checks, what is left before publishing |
| [ai/docs/plans/core.md](../ai/docs/plans/core.md) | Umbra Core: phases C0–C6 to `v1.0.0` (cut to `um ai`, `mode` and `doctor` by the refocus) |
| [ai/docs/plans/refocus.md](../ai/docs/plans/refocus.md) | Refocus: AnyType as the workspace, the Reminder Bridge, the project to finish |
| [plans/consolidation.md](plans/consolidation.md) | One `umbra` with the former `umbra-ai` in `ai/`: phases M0–M7 with gates, the Orchestrator v1 design and its definition of done, the "Current decisions" text |
| [plans/two-monorepos.md](plans/two-monorepos.md) | Split into Umbra-AI and Umbra-UI (superseded by consolidation.md and 0052) |
| [verification/baseline-2026-11.md](verification/baseline-2026-11.md) | Stage 0 baseline before the split: CI state, test counts per suite, findings F1–F4 and what Gate 0 still needs |
| [plans/powerhouse-design.md](plans/powerhouse-design.md) | Umbra Powerhouse (Accepted): `mise`-first toolchain, minimal OS Layer B, Fish/Antidote Zsh intelligence, 4 prompt styles + preview, Spotlight cheatsheet, and lifecycle CLI (P1–P5) |
| [../brand/README.md](../brand/README.md) | the color map, variants, contrast, generated themes, the homepage source |

## Mode

Each environment has one Mode, `personal` or `work`. The first `umbra apply --mode personal|work` records it; every component reads that record, and only `umbra mode set <mode>` changes it, after showing what would change ([ADR 0055](adr/0055-one-mode-per-environment.md)). `UM_MODE` no longer overrides it.

| Mode | AI allowed |
|---|---|
| personal | your Claude Code plan and local models |
| work | company Copilot, company Claude Code, local Ollama without network ([ADR 0007](adr/0007-work-mode-ai-tools.md)), Atlassian's MCP server on the company account ([ADR 0056](adr/0056-atlassian-mcp-in-work-mode.md)); never the personal Claude account |

The Markdown vault is retired: tasks, habits and notes moved to AnyType in refocus Phase 1 ([refocus.md](../ai/docs/plans/refocus.md)). The umbrella `.gitignore` still ignores `/vault/`, and the pre-commit hook still blocks anything under `vault/` and files ending in `.env`, `.pem` or `.key`; run `scripts/install-hooks.sh` in each clone ([testing.md](testing.md#scripts)).

## Decisions (ADRs)

Grouped by area; numbers stay stable and are never reused. New ADRs start as Proposed. An ADR that no longer applies (superseded, or the record of a finished one-off migration) is removed; git history keeps it (`git log --diff-filter=D -- docs/adr/`), and the table below says what replaced it.

### Product, repo and core

- [0052 One monorepo: `umbra` absorbs `umbra-ai`](adr/0052-one-monorepo-umbra.md) · Accepted
- [0057 ADRs are back, in one place](adr/0057-adrs-in-one-place.md) · Accepted
- [0058 One binary, `umbra`; `um` is a link to it](adr/0058-one-binary-umbra.md) · Accepted
- [0066 umbra is public: one source repo, a fresh history](adr/0066-umbra-is-public.md) · Accepted · supersedes 0059
- [0059 `umbra-bootstrapper` is the public mirror: an allowlist, one commit per publication](adr/0059-public-mirror-umbra-bootstrapper.md) · Superseded by 0066
- [0060 mise stays; Nix and Home Manager are not adopted](adr/0060-mise-stays-nix-not-adopted.md) · Accepted
- [0050 Universal cross-OS architecture: zero-dep Go core, localized /tui module, and mise](adr/0050-universal-cross-os-architecture.md) · Accepted · amended by 0052, confirmed by 0060
- [0045 A private monorepo with public mirrors until v1](adr/0045-private-monorepo-public-mirrors.md) · Superseded in part by 0050 and 0066
- [0046 The core stays in Go for v1; Rust after v1](adr/0046-core-language-go-for-v1.md) · Accepted · partly superseded by the refocus
- [0047 Plugin contract v1](adr/0047-plugin-contract-v1.md) · Superseded by the refocus
- [0048 Core module boundaries](adr/0048-core-module-boundaries.md) · Superseded by the refocus
- [0049 Umbra Hub: an event-sourced sync hub (POC)](adr/0049-umbra-hub-event-stream-poc.md) · Accepted as a POC · frozen at tag `hub-poc-final`
- [0051 Google Tasks connection, device pairing, two-way Tasks](adr/0051-google-auth-and-device-pairing.md) · Accepted · frozen with the hub (was 0050 in `umbra-ai`)
- [0015 Licenses for the public repos](adr/0015-licenses-for-public-repos.md) · Accepted
- [0061 Operator routines move into `umbra`; the private routines repository is archived](adr/0061-operator-routines-move-into-umbra.md) · Accepted
- [0027 Operator routines in a private repository](adr/0027-operator-routines-private-repo.md) · Superseded by 0061
- [0029 Docs structure](adr/0029-docs-structure.md) · Accepted
- [0020 Homepage: plain static HTML, published in a later stage](adr/0020-homepage.md) · Superseded by site.md and 0050

### Setup: the one command (umbra-setup, bootstrapper)

- [0062 `umbra setup`: one manifest, run in stages](adr/0062-umbra-setup-manifest-and-stages.md) · Accepted
- [0063 The setup suite: fresh containers, three profiles, timed](adr/0063-e2e-setup-suite.md) · Accepted
- [0064 fish is the default shell; zsh is optional](adr/0064-fish-is-the-default-shell.md) · Accepted
- [0065 Flow C: one PowerShell command takes Windows to a ready WSL distro](adr/0065-windows-flow-c.md) · Accepted
- [0067 `mise`-first toolchain expansion and minimal OS Layer B](adr/0067-mise-first-layer-b-minimal.md) · Accepted
- [0068 Shell intelligence: expanded Fish pins, Antidote for Zsh, and `<1 ms` command hints](adr/0068-shell-intelligence-fish-and-antidote-zsh.md) · Accepted
- [0037 umbra-setup: the bootstrapper's TUI and Umbra's entry point](adr/0037-umbra-setup-tui.md) · Accepted
- [0038 Release and verification of umbra-setup](adr/0038-umbra-setup-release-verification.md) · Accepted
- [0039 One component catalog, language-neutral](adr/0039-component-catalog.md) · Accepted
- [0040 Phase event stream for front ends](adr/0040-phase-event-stream.md) · Accepted
- [0042 A Windows entry point: install.ps1 drives both stages](adr/0042-windows-entry-point.md) · Accepted · amended by 0065
- [0044 Package list, shell choice and Make default](adr/0044-packages-shell-make-default.md) · Accepted · shell part superseded by 0064
- [0021 Privilege model of the bootstrapper](adr/0021-privilege-model.md) · Accepted
- [0022 Two-stage bootstrap with an explicit resume](adr/0022-two-stage-bootstrap.md) · Accepted
- [0023 Phase contract, hybrid with chezmoi](adr/0023-phase-contract.md) · Accepted
- [0024 Real WSL test tier and opt-in .wslconfig](adr/0024-real-wsl-test-tier.md) · Accepted
- [0006 chezmoi manages the dotfiles](adr/0006-chezmoi-for-dotfiles.md) · Accepted
- [0004 Shells: zsh first, fish theme only](adr/0004-shells-zsh-first-fish-theme-only.md) · Superseded by 0064
- [0017 Native Linux desktop pieces](adr/0017-native-linux-desktop.md) · Accepted
- [0011 On Omarchy, Omarchy owns its defaults](adr/0011-omarchy-owns-its-defaults.md) · Accepted

### Theme and brand

- [0013 One generator for every theme target](adr/0013-theme-generator.md) · Accepted
- [0025 Single color map with three variants](adr/0025-color-map-variants.md) · Accepted
- [0043 The terminal follows the theme: Windows Terminal fragment, PowerShell prompt](adr/0043-terminal-theme-integration.md) · Accepted · amended by 0065
- [0012 Delivering the Umbra Omarchy theme](adr/0012-umbra-omarchy-theme-delivery.md) · Accepted
- [0019 On Omarchy, the theme arrives by `omarchy theme install`](adr/0019-omarchy-theme-via-theme-install.md) · Accepted
- [0069 Orthogonal Starship prompt styles, multi-palette compilation, and TUI preview](adr/0069-prompt-styles-and-preview.md) · Accepted

### The `um` CLI and the workspace

- [0070 Spotlight cheatsheet launcher and powerhouse lifecycle CLI](adr/0070-spotlight-cheatsheet-and-lifecycle-cli.md) · Accepted
- [0071 A merged pull request becomes a version](adr/0071-merges-become-versions.md) · Accepted
- [0005 Single CLI: um](adr/0005-single-cli-um.md) · Accepted
- [0030 um in Go on the Charm stack, with the Elm architecture](adr/0030-um-in-go-charm-elm.md) · Accepted
- [0031 One command registry](adr/0031-command-registry.md) · Accepted
- [0032 Interaction contract](adr/0032-interaction-contract.md) · Accepted
- [0033 English and Spanish for um](adr/0033-cli-languages.md) · Accepted
- [0034 Release and install of the um binary](adr/0034-um-release-and-install.md) · Accepted
- [0035 Per-device event logs](adr/0035-per-device-event-logs.md) · Superseded by the refocus
- [0036 `um` docs live in umbra-ai](adr/0036-um-docs-in-umbra-ai.md) · Superseded by 0052 (the docs are in `ai/docs/`)
- [0002 Vault in a private, separate repo](adr/0002-vault-private-separate-repo.md) · Accepted · the vault stays a separate private backup; its redesign is deferred (0066)

### AI and work mode

- [0053 Agents run as headless CLIs behind one Agent Adapter](adr/0053-agents-run-as-headless-clis.md) · Accepted
- [0054 The Orchestrator: Python and LangGraph, one SQLite file as the contract](adr/0054-orchestrator-python-langgraph-sqlite.md) · Accepted
- [0055 One Mode per environment, changed only by an explicit re-plan](adr/0055-one-mode-per-environment.md) · Accepted
- [0056 Atlassian's MCP server in work Mode, on the company account only](adr/0056-atlassian-mcp-in-work-mode.md) · Accepted
- [0028 AI-Standard architecture](adr/0028-ai-standard-architecture.md) · Accepted
- [0018 Umbra AI distribution and access](adr/0018-umbra-ai-distribution.md) · Superseded by 0059 (the AI directory comes in the release)
- [0007 Work-mode AI tools](adr/0007-work-mode-ai-tools.md) · Accepted · amended by 0056

### Removed (2026-11-07)

| ADR | Was | Why it no longer applies |
|---|---|---|
| 0001 | Umbrella monorepo | Superseded by 0014, then by 0045 |
| 0003 | Dotfiles engine: plain files, chezmoi deferred | Superseded by 0006 |
| 0008 | WSL bootstrapper and AI standard come from lux-dotfiles | Record of a finished migration; its paths (`env/wsl/`, `toolkit/`) no longer exist in the root |
| 0009 | Migration tooling and container tests | Migration gates are gone; container tests stay as documented in [testing](testing.md) and 0024 |
| 0010 | First vault moves into the operator's private notes | Record of a finished migration; the operator's private notes keep its record |
| 0014 | Umbrella repo with submodules | Replaced by 0045 at M2; its live rule (the bootstrapper's generated theme copies) moved into 0045 |
| 0016 | gum selector for the single command | Superseded by 0038; gum was removed |
| 0026 | umbra-ai public, MIT, fresh history | Superseded by 0041, then 0045 (MIT and the fresh history are kept) |
| 0041 | umbra-ai private until its scope is defined | Replaced by 0045: umbra-ai is a private project of the monorepo |
