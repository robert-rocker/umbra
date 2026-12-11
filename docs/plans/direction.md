# Umbra direction (proposal)

**State:** Accepted with the confirmations in §9 (2026-11-06). This proposal comes from the operator's answers to the 18 direction questions (session of 2026-11-05/06). Each decision below names the answer it comes from, as Q*n*. Anything marked **confirm** is my reading of an answer and still needs a yes.

## 1. Vision

**Hook:** one command and you're done (Q2). Umbra began as the bootstrapper. It turns a new WSL into a complete developer setup with one line, and that stays the way in.

**Product:** a workspace that is always there to help (Q3). It is a polished TUI first and an app later (Q2). It brings order to the mess that comes from having many activities and workflows:

- notes;
- tasks and habits, with reminders that know what has priority;
- coordination of several agents.

**What it is not:** Umbra is not a chat assistant of its own (Q2: "reinventing the wheel with little benefit"). It coordinates the agents that already exist (Claude Code, Copilot, local models) and doesn't replace them.

**Who it's for:** the public within 12 months (Q1). The bootstrapper goes first, as the way to measure whether this vision has an audience (Q16).

**How we know it helps (Q12):**
- less daily friction;
- more focus;
- small, clear goals that actually ship, instead of giant PRs on the weekend.

## 2. Principles

1. **Small, deliverable steps.** Each milestone has deliverables that take at most a week, one PR per deliverable, and a demo (Q12). This applies to Umbra itself too.
2. **One core, extended by plugins** (Q4, Q5). Nothing lives outside the core unless it is a plugin or the installer.
3. **Contracts where there is a boundary** (Q6). The plugin contract is the core's contract. The component catalog is only the installer's contract, not everyone's.
4. **First-class means tested on a real machine** (Q8). Best effort means it is documented and has no gate.
5. **Aesthetics first, brand later** (Q15). Void, corona and lux stay the visual identity, and a full brand can grow from them.
6. **Work is provable** (Q13). Anything that touches company content has evidence that it follows each guideline.

## 3. Product map

| Piece | What it is | Today | Proposed |
|---|---|---|---|
| **Umbra Setup** | One-off installer: the first touch for new users and for anyone migrating (Q4) | `umbra-setup` (TUI) + `install.sh`, in umbra-bootstrapper | Keeps its own binary (Q5). Gains PowerShell and Windows Terminal (`docs/plans/setup-integration.md`, Q8, Q9) |
| **Umbra** (core) | The flagship: the workspace TUI, and later an app | `um` (zsh) and `um` in Go, inside umbra-ai | A single `umbra` binary in Go (Q17: learning Go) with a plugin host |
| Workspace | Notes, tasks, habits, daily view, priority reminders | the vault (Obsidian folders) plus templates | A core feature, not a separate product (Q4) |
| Agents | Coordinating several agents, the AI-Standard, skills | umbra-ai (rules, adapters, `um ai`) | A first-party plugin ("umbra ai") |
| Lifecycle | update, backup, migrate (Q11); later drift and reorganization | `umbra bootstrap status/resume` | Core commands |
| Theme | Void, corona, lux for the terminal, editor and site | omarchy-umbra-theme, tokens, brand | One generator for every target (setup-integration plan, part B) |
| Umbra Work | The work edition, with company guidelines | the work mode of the AI-Standard | A fork of personal Umbra with the guidelines plus an evidence pack (Q13). Accounts switchable later, like `gh auth switch` (Q14) |

**Vault: confirm.** Q4 says it makes no sense to separate the vault. My reading:

- the **feature** (notes, tasks, habits) belongs to the core;
- the **content** (your notes) remains user data: private and outside the product repo. The core reads and writes it at a path the user chooses.

## 4. Names (Q18)

| Before | After |
|---|---|
| umbra-bootstrapper, bootstrapper, `install.sh` | **Umbra Setup** (the binary stays `umbra-setup`; the one-liner stays) |
| `um`, `umbra` (WSL wrapper), umbra-ai CLI | **`umbra`**, a single command. `um` stays as a short alias during migration |
| Umbra AI, AI-Standard | **umbra ai** (plugin) and **the Standard** (its rules) |
| omarchy-umbra-theme | the **theme** package in the monorepo |

## 5. Repository: monorepo (Q7)

**One repo, `umbra`,** with this layout:

```
cmd/umbra  cmd/umbra-setup  internal/  plugins/ai  themes/  setup/env  docs/  brand/  site/
```

Submodules go away. The history of each repo is kept by importing it (subtree, or `git filter-repo` into a path).

**Visibility conflicts with that:**
- The one-liner needs a public repo: `raw.githubusercontent.com/…/umbra-bootstrapper/main/install.sh`.
- umbra-ai is private until its scope is defined (decision of 2026-11-06).

**Recommended sequence:**

1. **Now:** import root, bootstrapper and theme into a **public** monorepo, and keep umbra-ai separate and private.
   - The bootstrapper repo becomes the monorepo by renaming it `umbra`. GitHub redirects the old URL; `verify` the redirect for raw URLs before relying on it. The installer also moves to a stable URL of its own (the homepage).
   - Root's private material moves to the operator's private notes.
2. **When the Agents plugin's scope is defined:** bring umbra-ai into `plugins/ai`. Work-only content stays in the Umbra Work fork.

**Decision needed:** a public monorepo now (recommended), or a private monorepo that publishes only the installer.

**Amended 2026-11-07:** the monorepo is private until v1, with umbra-ai imported at M2 and `umbra-bootstrapper` / `omarchy-umbra-theme` kept as public mirrors written by a release job (`core.md` §8–§9, [ADR 0045](../adr/0045-private-monorepo-public-mirrors.md), accepted). §9.2 below is superseded on visibility. **M2 done 2026-11-07**: the three projects imported with history, no submodules, mirror workflow (see §7).

## 6. Platforms (Q8, Q9)

- **First-class:**
  - WSL Ubuntu (LTS) and WSL Arch;
  - PowerShell 7 with Windows Terminal, as an option: the same prompt (starship) and the theme.
- **Best effort:** native Linux, Omarchy, Termux, macOS.

## 7. Roadmap

Each line is a deliverable of at most a week. Its gate is the demo or the evidence named.

| Milestone | Deliverable | Gate |
|---|---|---|
| **M0 Focus** (now) | This direction approved; names and repo decision recorded as ADRs | operator: "approved: direction" |
| | umbra-ai private (done 2026-11-06); root CI green with a token (pending: the PAT) | CI run |
| **M1 One command, public** | `install.ps1`: Windows → WSL distro → stage 1 → automatic restart → stage 2 | real run on a clean Windows user |
| | Windows Terminal fragment plus PowerShell prompt and theme (optional) | screenshots, light and dark |
| | Public README and homepage with the one-liner; download counters as the audience metric (Q16) | page published; metric visible |
| **M2 Monorepo** | Import with history; the one-liner still works; CI with no submodules | the old one-liner and the new URL both install. **Done 2026-11-07** (private monorepo + mirrors, ADR 0045): `git subtree split` reproduces each repo's commit ids, so the mirror push is a fast-forward and `install.sh` is byte-identical; `verify.sh` all PASS as a non-root user. Live once merged to `main` with `MIRROR_TOKEN` set |
| **M3 Core skeleton** | `umbra` in Go: plugin host, plugin contract (manifest, commands, data) | contract tests; a sample plugin |
| | `umbra update`, `umbra backup`, `umbra migrate` (Q11) | restore onto a new distro, by the real gate |
| **M4 Workspace v0** | "Today" view: three small goals for the day, open tasks, habits (Q12) | a week of use by the operator, with a log |
| | Reminders with priority: only P1 interrupts; the rest goes into a digest (Q10) | count of reminders dismissed vs. acted on |
| **M5 Agents** | umbra ai as a plugin; multi-agent flows for prompt design, architecture and UX analysis (Q10) | three real flows run end to end |
| **M6 Umbra Work** | Fork with company guidelines, evidence pack per guideline, company AI account (Q13) | the work session prompt (in the operator's private notes) answered with real cases |
| **Later** | Drift detection, reorganization (Q11); personal/work account switch (Q14); app (Q2) | — |

## 8. Metrics (Q12, Q16)

| Metric | Source |
|---|---|
| Time from command to a ready environment | setup's run log |
| Deliverables shipped per week, and median PR size | git and GitHub |
| Reminders acted on vs. dismissed | the workspace |
| Installs from outside the operator | release downloads, homepage counter |

## 9. Confirmed (2026-11-06)

The operator's answers, verbatim:

1. Vault (§3): "Es correcto." The feature belongs to the core, and the content stays private user data.
2. A public monorepo built from the bootstrapper repo (§5): "Hagamoslo." It is done at M2, after M1.
3. Command names (§4): "Evaluemos um como un alias corto de umbra." See §10.
4. Order: "Empecemos con M1." The M1 plan is in `docs/plans/setup-integration.md`, with ADRs 0042 and 0043.

## 10. Evaluation: `um` as a short alias of `umbra`

| Point | Finding |
|---|---|
| Collisions | No package named `um` in Ubuntu (`apt-cache search --names-only '^um$'`: none) or Arch (`pacman -Ss '^um$'`: none), checked 2026-11-06. Third-party tools named `um` exist outside the distros (`verify`) |
| Today | `um` is the umbra-ai CLI (`~/.local/bin/um`); `umbra` is the WSL wrapper (`bootstrap status/resume`). Two names for two things that should be one |
| Proposal | `umbra` is the only real binary (M3). `um` is a symlink installed only when `um` is free, or already ours (the same "is it ours" check as `umbra-setup --version`). Docs and help always say `umbra`; `um` is mentioned once, as the shortcut |
| Migration | Until M3, `um` keeps working as it is. At M3, `um <cmd>` and `umbra <cmd>` run the same code; the old zsh `um` is retired with a release note |
| Cost | One symlink, one doctor check ("`um` points at umbra"), one line in the docs |
| Recommendation | Keep `um` as the alias. It is short, the muscle memory exists, and it costs almost nothing while `umbra` stays canonical. Decided for good at M3 |
