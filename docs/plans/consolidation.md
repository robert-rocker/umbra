# Consolidation: one `umbra`, with the Orchestrator as a natural part

Superseded by ADR 0066 for the release, mirror and site parts.

**State:** confirmed 2026-12-07 ("Confirmado, empieza M0"). M0 approved 2026-12-07 ("Aprobado, empieza M1"). M1 is in review (§2.1). Each phase ends at a gate the operator approves.
**Asked for:** "La idea es que umbra-ai sea un monorepo que contenga: bootstrapper, temas y colores, un asistente automático, el orquestador para trabajo y personal (sólo un modo por ambiente), TUI de todo lo anterior". In the session the operator chose `umbra` as the surviving repo.
**Replaces:** the [two-monorepos plan](two-monorepos.md). **Fits into:** the refocus plan in `umbra-ai` (`docs/plans/refocus.md`): M0–M3 is its Phase 1 "project to finish".
**Decisions:** [0052](../adr/0052-one-monorepo-umbra.md) one monorepo · [0053](../adr/0053-agents-run-as-headless-clis.md) Agents as headless CLIs · [0054](../adr/0054-orchestrator-python-langgraph-sqlite.md) Orchestrator in Python, LangGraph, one SQLite file · [0055](../adr/0055-one-mode-per-environment.md) one Mode · [0056](../adr/0056-atlassian-mcp-in-work-mode.md) Atlassian MCP at work · [0057](../adr/0057-adrs-in-one-place.md) ADRs in one place. The terms (Ticket, Run, Gate, Grill Session, …) are defined in `CONTEXT.md`, which moves to the root in M1.

## 1. Definition of done (the refocus project)

By **2027-01-24**, on the work machine's WSL2, all of the following happen for one real Ticket:

1. The Scout Claims a real work Ticket labelled `agent-ok`.
2. The Coder passes Identification.
3. The operator answers at least one round of Grill Session in Streamlit.
4. The operator approves the plan in Plan Approval.
5. Verification is green.
6. A local commit exists on `agent/<KEY>-<n>`, in a worktree.

## 2. Phases

| Phase | What | Done when | When |
|---|---|---|---|
| **M0** | ADRs 0052–0057, this plan, the "Current decisions" text (§6) | the operator approves them; the ADRs move from Proposed to Accepted | done 2026-12-07 |
| **M1** | Import `umbra-ai` into `ai/` with its history; leave the Hub behind; merge the ADRs (0052 §3); move `CONTEXT.md` to the root; uv workspace in `ai/`; uv stage in `verify.sh` | `scripts/verify.sh` green, the old AI-Standard checks included; `git log -- ai/standard` shows `umbra-ai`'s history; no `apps/`, `packages/`, `e2e/` or pnpm files | done 2026-12-07, in review |
| **M2** | One Mode (0055): one state file, `--profile` becomes `--mode`, `umbra mode set` re-plans and shows the diff, `um mode` is migrated, `UM_MODE` stops overriding | a Mode change on a test environment shows the diff and applies nothing without confirmation; each component refuses to run with no Mode | done 2026-12-07, in review (§2.2) |
| **M3** | Orchestrator v1 (§4), in five steps, each with its own review gate | §1 holds | Dec 21 – Jan 24 |
| **M4** | `um ai`, `um mode`, `um doctor` into `cmd/umbra`; one doctor; the A1 exception for glamour reviewed | `um --help` and `umbra --help` are the same binary | done 2026-12-08, ahead of plan by the operator's approval, in review (§2.8) |
| **M5** | `umbra-bootstrapper` becomes the filtered public mirror with releases; the one-liner points at it | a work machine installs the Orchestrator from a release, without personal credentials | code done 2026-12-08, ahead of plan by the operator's approval, in review (§2.9); the first publication is the operator's |
| M6 | Nix spike: 3 hours, WSL Ubuntu, the same subset of `manifests/mise.toml` installed with Nix (Home Manager) and with mise | the comparison table filled in (packages and disk, rootless on a corporate machine, time to a ready environment, native Windows and macOS, a clean exit), and an ADR that confirms or supersedes 0050 | done 2026-12-08, ahead of plan by the operator's approval, in review (§2.10): mise stays ([0060](../adr/0060-mise-stays-nix-not-adopted.md)) |
| M7 | Archive `umbra-ai` | nothing references it except history | done 2026-12-08 but the archive itself (§2.11): the notice is on `umbra-ai`'s `main`; archiving the repository is the operator's step |

### 2.1 M1 record (2026-12-07)

- `umbra-ai`'s 68 commits (branch `claude/ecstatic-fermi-0en43f`) were rewritten under `ai/` with `git filter-repo` and merged with `--allow-unrelated-histories`; `git log -- ai/` shows them. The Hub (`apps/`, `packages/`, `e2e/`, `deploy/`, pnpm and Turborepo files, `docker-compose.yml`, `.env.example`), its docs (`docs/hub/`, `docs/verification/`) and `umbra-ai`'s `.github/` were left out of the tree and the history; tag `hub-poc-final` in `umbra-ai` keeps them.
- ADRs merged by 0052 §3; links rewritten; Hub links point at the tag. `CONTEXT.md` is at the root. The stale root copies `docs/umbra/` and `docs/plans/core.md` were removed: the current ones are in `ai/docs/`, where the core's docs test expects them. Only ADRs are in one place; `ai/docs/` keeps the AI plans and the `um` user docs. The theme generator now writes the logo to `ai/docs/umbra/assets/`.
- `ai/` is a uv workspace (`ai/pyproject.toml`, `ai/uv.lock` committed; `context/` is its member). `ai/scripts/verify.sh` keeps the AI stages, drops the hub, docs, vault and privacy stages (the root covers the whole repository) and adds `uv` (`uv lock --check`). The root `scripts/verify.sh` runs it as a project; CI installs uv (`pipx install uv==0.11.32`). `ai/`'s own hooks and privacy test were removed: the root's cover every tracked file.
- Verified: `scripts/verify.sh` green as a normal user (15 stages, 7 of them `ai:`); the `uv` stage fails on a stale lock; `scripts/test-privacy.sh` passes. As root, `ai:core`'s install suite fails 4 checks, as it did in `umbra-ai` before the import (baseline F3).
- Left for later: the core's `DocsURL` and module path still name `umbra-ai` (M4: the core was removed); the bootstrapper and `um ai` still install from the `umbra-ai` repository, which no longer receives changes (M5).

### 2.2 M2 record (2026-12-07)

- **Where the Mode lives.** One line, `personal` or `work`, in `<state dir>/mode` (`$XDG_STATE_HOME/umbra/mode`, `%LOCALAPPDATA%\umbra\mode` on Windows), beside the ledger rather than inside it, so the zsh prompt and the Python tools read it without parsing JSON. The ledger moves to version 2 without a `profile`; uninstall removes the Mode with the ledger.
- **Engine.** "Profile" is "Mode" throughout (`manifests/modes/`, `umbra.Mode`, `--mode`); an old `--profile` exits 2 and names the new rule. The first real `apply --mode` records the Mode; later commands use it when `--mode` is left out. `diff`, `doctor` and `apply` refuse another Mode; `plan` previews any Mode. With no Mode, every command but `plan` refuses and says how to set one.
- **`umbra mode set`.** Shows what the new Mode installs, the configs it writes, removes and restores, and the packages and tools left installed (Umbra never uninstalls them); applies only after "y" (`--yes` skips the question, `--dry-run` only shows). Removal restores backups; a copy the old Mode wrote and the operator then edited stops the change before anything is applied, naming the file. `umbra mode` prints the Mode, and older records as hints; they are never adopted on their own.
- **`ai/`.** `um` reads the same file and never writes it: `um mode X` names `umbra mode set X`; `UM_MODE` and `~/.local/state/um/mode` are ignored (with a note while `UM_MODE` is set); `um doctor` exits 1 with no Mode. `um ai setup`, `init`, `route` and `evals` need a Mode, and `--mode` can no longer change it. The AnyType tools need the personal Mode, because the space is a personal account (0007).
- **Callers.** CI smoke and the matrix name the Mode once and prove the rules on Linux, macOS and Windows: another Mode refused, `mode set` answered "n" changes nothing, `--yes` changes it, uninstall forgets it. The site's Profiles page is now Modes (old URL redirects); the reference is regenerated.
- **Not changed.** The bash bootstrapper (`umbra-bootstrapper`, `env/wsl/bootstrap.sh`) keeps its own `--profile` until M5 replaces it with the `umbra` binary. `um mode` stays, read-only, until M4.
- **Watch.** The Windows capture hotkey (still open in refocus Phase 1) will need `umbra mode set personal` on the Windows user once, or it refuses; a refused capture prints its line back.
- Verified: see the commit of this record.

### 2.3 M3.1 record (2026-12-07)

- `ai/orchestrator/` is a uv project in the `ai/` workspace (package `umbra_orchestrator`, `src/` layout, `uv_build`). Dependencies: langgraph, langgraph-checkpoint-sqlite, pydantic, httpx; Streamlit is the `ui` extra, because only the ui service needs it (with pandas and pyarrow). Python 3.11+ for the whole workspace now, as ADR 0054 says; `context/`'s locked versions are unchanged.
- `settings`: the Mode from Umbra's state directory (refused when missing or garbled; `UM_MODE` ignored); `~/.config/umbra/orchestrator.toml` checked strictly (an unknown key is an error, so a typo is not silently ignored; duplicate Active Projects refused; `~` expanded); `~/.config/umbra/secrets.env` refused unless only its owner can read it, with the token held as a secret that is never printed; the database at `$XDG_STATE_HOME/umbra/orchestrator.sqlite3`.
- `umbra-orchestrator check [--json]` lists the Mode, the settings and every problem, and exits 1 when there is one. It is what `umbra` will call to report on the Orchestrator.
- Empty packages, each naming its step: `agents/`, `state/` (M3.2), `coder/` (M3.3), `ui/` (M3.4), `scout/` (M3.5). `orchestrator.example.toml` documents the settings and is loaded by a test.
- `ai/scripts/verify.sh` has an `orchestrator` stage (pytest in the locked environment, without the `ui` extra). 22 tests.

### 2.4 M3.2 record (2026-12-07)

- **Agent Adapter** (`agents/`): `Request` (prompt, working directory, read or edit, optional JSON Schema, other Active Projects as context, timeout) → `Reply` (text, structured data, cost when the CLI reports it, seconds, the command line). One class per CLI, each recording the version whose `--help` its flags were checked against: Claude Code 2.1.339, Copilot CLI 1.0.122, Gemini CLI 0.72.1.
- **The Gate decides read or edit, not the Profile.** Read: Claude in plan mode, Copilot with writes denied, Gemini in plan mode. Edit: file edits only (Copilot also has the shell denied); never `bypassPermissions` or `--yolo`, whatever a Profile says. No Agent gets an MCP server.
- **Profiles** come from the user's `~/.config/umbra/profiles.toml` (written by `um ai`) or the AI-Standard's; **the Mode filters Agents** with `routing/rules.toml`'s `[modes.work]`, the same source as `um ai`. `agy` had no headless mode this session could verify (it does not install here), so the `agy` Profiles run the Gemini CLI, as ADR 0053 allows.
- **Structured output**: Claude validates with `--json-schema`; Copilot and Gemini are asked in words, and the last ` ```json ` block is read and its required keys checked. M3.3's Gate models validate the rest. Copilot takes the prompt as one argument, so a prompt over 120 KB is refused rather than cut.
- **Database** (`state/db.py`): schema version 1, WAL, foreign keys, a busy timeout; tables `tickets`, `runs`, `questions`, `plans`, `attention_events`, `schema_version`. Partial unique indexes enforce one active Run per Ticket and one running Run at a time; CHECK constraints close the lists of states, Gates, decisions and Attention kinds. A database from a newer Orchestrator is refused. A test puts LangGraph's `SqliteSaver` tables in the same file.
- **CLI**: `check` also resolves each Gate's Profile against the Mode and reports the schema version; `smoke` runs each Gate's Agent once, read-only, in an empty directory, and flags a CLI version other than the tested one. Not run here: it needs the operator's accounts. It is the first thing to run on the work machine.
- 56 tests; mutating the one-running-Run index or Claude's read mode makes them fail.

### 2.5 M3.3 record (2026-12-07)

- **Graph** (`coder/graph.py`): `start → identify ⇄ grill_session → plan ⇄ plan_approval → setup → implement → check ⇄ fix → commit → done`, plus `blocked` and `rejected`. Verification is split into nodes so a checkpoint follows each Agent call: a worker that stops mid-Run, or a retry, repeats one node, never Identification or Planning.
- **Interrupts**: `grill_session` and `plan_approval`. A UI writes answers and decisions to our tables; the worker resumes a waiting Run only once every question of the round is answered, or the plan is decided, and the node reads them back from there. LangGraph re-runs an interrupted node from its first line, so its writes (questions, plan, Attention Event) are guarded by round and plan version and made in one transaction.
- **Limits**: a 4th round of questions, or a check still failing after 2 fix attempts, ends the graph in `blocked`. Also Blocked: the Agent changed nothing, or committed itself. Missing or conflicting Acceptance Criteria are always asked in the first round, whatever the Agent says.
- **Errors**: an Agent, git or setup failure, or an Active Project without `verify` commands, Blocks the Run with the error and leaves the graph where it was; `umbra-orchestrator retry <run>` queues it again. A Run Blocked by a limit cannot be retried.
- **Worktree** (`coder/worktree.py`): `git fetch`, then a worktree of the operator's clone on `agent/<KEY>` from origin's default branch, under `<state dir>/worktrees/`. A failed fetch, or a branch left by an earlier Run, stops the Run rather than plan on stale code or reuse old commits. The commit uses the operator's git identity and runs the repo's hooks. Done or rejected: the worktree is removed and the branch kept. Blocked: the worktree is kept to look at.
- **Checks** (`coder/checks.py`): `setup` (default: install from the lockfile, e.g. `npm ci`) runs once per worktree, since a new worktree has no `node_modules`; `verify` defaults to the `lint`, `typecheck` and `test` scripts of `package.json`. Both run with bash and `CI=true`. `setup` is a new, optional field of `[[projects]]`.
- **Worker** (`coder/worker.py`): one per database (a lock file); it takes answered Runs first, then the oldest queued one, and sets `running` and `waiting`. CLI: `enqueue` (queues a Ticket by hand until the Scout does), `worker [--once]`, `runs`, `retry`.
- 87 tests; 20 drive real git clones and LangGraph checkpoints in the SQLite file, with fake Agents: every Gate, both pauses, every limit, a retry, and a worker stopped mid-Run picked up by a new one. Breaking the resume guards, the limits, the Acceptance Criteria rule or Verification's edit access makes them fail.
- Not done here: no real Agent ran (that is `smoke` and the first Ticket on the work machine); notifications for Attention Events come with M3.5.

### 2.6 M3.4 record (2026-12-07)

- **`ui/actions.py`**: what any front end may read (Runs waiting for the operator, the inbox, one Run with its rounds, plans and events) and write (a round's answers, a plan decision, events seen). Answers are taken for the open round only, all at once, none empty; a decision only for the latest undecided plan, and "changes" needs a comment. A form for a Run that is no longer waiting at that Gate is refused.
- **Writes answers only, enforced**: the UI's SQLite connection has an authorizer that denies every write except updates to `questions.answer`, `plans.decision`/`feedback` and `attention_events.seen_at` (and their timestamps). The UI cannot create or migrate the database either. A test tries the forbidden writes.
- **`ui/app.py`** (Streamlit 1.68): Needs you, Inbox and Runs on the overview, refreshed every 15 s; one page per Run at `?run=<id>`, for M3.5's notifications to link to. No decision is preselected on Plan Approval. `umbra-orchestrator ui` serves it on `127.0.0.1:8501` only.
- **Tests**: 14 more (101 in all). AppTest drives the real app against the worker's database: answering a round and approving a plan from the forms, then the worker resuming to a commit. The verify stage now installs the `ui` extra. Checked by hand in Chromium with sample Runs.
- The UI never resumes a Run and has no retry button: `retry` stays a CLI command, because only the operator at the machine should restart Agent work.

### 2.7 M3.5 record (2026-12-08)

- **Scout** (`scout/`): the plan's JQL (status and label configurable), a Claim (assign to the operator, queue the Run, comment "Claimed by <display name> with Umbra"), and each cycle a re-read of the Tickets of active Runs: reassigned, closed or gone cancels the Run (worktree removed, branch kept); an edited description or Acceptance Criteria flags it once. `scout --dry-run` shows the JQL, the JIRA user and what would be Claimed, writing nothing.
- **Cloud or Server, without asking**: the open question of which JIRA the company runs is answered by its URL. `*.atlassian.net` uses email and API token over REST v3 with the enhanced `search/jql` (the old `search` is being removed) and reads ADF; any other URL uses a personal access token over REST v2. `check` asks for `JIRA_EMAIL` on Cloud.
- **Matching**: name and aliases count 2, keywords 1, whole words, ties to the first Active Project listed. **Acceptance Criteria**: a new optional `jira.ac_field`; else the description's section in wiki markup, Markdown or a bold line; `conflict` when both differ beyond case and punctuation.
- **Races**: `db.transition` moves a Run only from the states it expects. The worker takes a Run that way, and the Scout cancels only queued or waiting Runs, so neither undoes the other; a test cancels a Run between the worker choosing it and starting it.
- **Notifications** (`notify.py`): after each step the worker sends each new Attention Event once. Work Mode: a Windows toast through `powershell.exe` (WSL interop, PowerShell's app id, the script base64-encoded, the XML escaped) that opens `http://localhost:8501/?run=<id>`; a Linux desktop gets `notify-send`. Personal Mode: `ai/tools/anytype_capture.py`, so the Task reaches the Reminder Bridge and survives AnyType being closed.
- **Services**: `units` writes `umbra-orchestrator-{worker,scout,ui}.service` for `systemd --user`, running `uv run --frozen` in this checkout with this shell's PATH. One worker and one Scout per environment (lock files).
- 136 tests: a fake JIRA for each flavour (auth, paths, bodies, paging), real Runs and worktrees for the watch, the toast script decoded, the units read back.
- **Not done here, and the definition of done**: a real toast, a real JIRA and the systemd units on WSL2 cannot run in this container. The README's "First run on the work machine" is the checklist; the company AI policy (§5.3) comes before step 5.

### 2.8 M4 record (2026-12-08)

Planned for after Jan 24; started early on the operator's approval. Recorded in [0058](../adr/0058-one-binary-umbra.md).

- **One binary.** `ai/core` (its Go module, registry, i18n, theme, scripts and suites) is gone. The root's `cmd/umbra` gains `ai`, `completion`, `help <command>` and `mode --prompt`; `install.sh` links `um` to `umbra` when the name is free or already a link to an `umbra`. `um --help` is `umbra --help`.
- **`umbra ai`** passes every argument through (its own `--profile` too, which the engine's rename check used to catch: the smoke test found it), to `python3 -I <ai>/tools/umbra_ai.py`, by exec on Unix and as a child on Windows. It finds `ai/` through `UM_AI_DIR` or around the binary's real path.
- **One doctor.** The engine's doctor adds python, uv and the Agent CLIs for the Mode, as warnings. The `um` doctor's WSL note and Arch hint are dropped: the engine's platform check names the target.
- **Glamour.** It left with the core, so A1 has no exception and `go.mod` still requires nothing. The price: plain help, English only.
- **Tests.** Go tests for the hand-off (arguments, exit code, discovery through a `um` link, refusals), `mode --prompt`, help, both completions (every command and flag, `zsh -n`) and the doctor's AI checks; the `um ai` smoke (20 checks) runs through a `um` link to a binary built from the clone. The zsh completion was also driven by hand with stubbed `compadd`.
- **Not done**: the bootstrapper's "Umbra AI" item still installs from `umbra-ai` (M5); the doctor does not run `umbra-orchestrator check` (0058, Revisit).

### 2.9 M5 record (2026-12-08)

Planned for after Jan 24; started early on the operator's approval. Recorded in [0059](../adr/0059-public-mirror-umbra-bootstrapper.md).

- **Publication.** `mirror/public.txt` is an allowlist; `mirror/overlay/` is the mirror's own README, LICENSE, SECURITY.md and workflows. `scripts/publish-mirror.sh` makes HEAD's public tree one commit on the mirror's `main` (no private history; the mirror's history, `v1.0.0` and its releases stay). It refuses: a dirty tree, no audit, a failing audit, an existing tag, a private path, a missing required file; `--push` asks unless `--yes`.
- **Releases.** `scripts/release-dist.sh` (shared by both release workflows): `umbra` and `umbra-tui` per platform, `umbra-ai.tar.gz`, `checksums.txt`. The mirror's `release.yml` adds build provenance.
- **Install.** `install.sh` and `install.ps1` default to `umbra-bootstrapper`; `install.sh` checks every asset before installing anything, links `um`, and unpacks `ai/` to `~/.local/share/umbra/ai`, keeping uv's `.venv`. `umbra ai` finds it there; `umbra orchestrator <command>` runs the Orchestrator from it with uv.
- **Company detail.** The JIRA project key has no default; the example and the tests use `PROJ`.
- **The audit, here.** `publication-audit.sh` on the publication found 6 things, all false positives: a variable `token = secrets…`, a test email at `acme.com`, a home path under `/home` for a test user and `$T/home/.config` in tests, and the word "VM", which is this container's hostname. The first four were renamed in the code; the last stays (it is the container's, and the operator's run uses the operator's hostname). Here the audit has no access to the operator's private notes, so no Gate P and no work markers: only the operator's run counts.
- **Tests.** `scripts/test-mirror.sh` (root verify stage `mirror`, 23 checks, the overlay's links included): every refusal, one fast-forward commit with only allowlisted paths and an audit that saw only that commit, a no-op, a tag; the published tree's Go tests and a release built from it; then a work machine: `install.sh` from that release into an empty HOME with no git identity and no GitHub credentials, `um ai status`, and `umbra orchestrator check` passing. Go tests for the new discovery and `umbra orchestrator`.
- **Not done here** (needs the operator): the first `scripts/publish-mirror.sh --push --tag v2.0.0` from the operator's machine, with the operator's private notes for the audit; then the one-liner on the work machine (the README's "First run on the work machine").

### 2.10 M6 record (2026-12-08)

Planned for after Jan 24; run early on the operator's approval, with no CI runs. Recorded in [0060](../adr/0060-mise-stays-nix-not-adopted.md), which has the full table.

- **Setup.** Ubuntu 24.04 container as the WSL stand-in, on a filtered network (`api.github.com`, `mise-versions.jdx.dev` and `nixos.org` blocked; the Nix cache, the channel and GitHub release downloads reachable). 14 of `manifests/mise.toml`'s 19 tools, at the same versions on both sides. Nix 2.34.6 multi-user with Home Manager standalone (nixos-26.11); mise 2026.12.5 as a normal user.
- **Numbers.** Time to a ready environment: Nix 43 s (channel 20.8, build and download 21.5, activation 0.7), mise 9.1 s. Disk: the Home Manager generation 1,000 MiB (the packages alone 627), mise 455 MiB of installs plus a 185 MiB cache it can drop.
- **Rootless.** mise: yes, nothing outside `$HOME`. Nix: the installer needs root; a store in `$HOME` worked through user namespaces, but its programs run only inside `nix shell`, and Ubuntu restricts unprivileged user namespaces since 23.10.
- **Found.** mise's registry tools need `api.github.com` even with pinned versions; a `mise.lock` with URLs and checksums installed with `--locked` needs only the download hosts (checked). 0050 promised that lockfile and it is not in the tree: a follow-up after M7. Home Manager with a test `HOME` still wrote into the real user's Nix profile.
- **Clean exit.** `mise implode` left nothing (checked). Nix's multi-user install is undone as root in 7 steps; the spike did not remove `/nix`, because the session's safety check stops that removal, and the container is discarded.
- **Windows and macOS** were not run here (no such machine); from each project's documented platform support, Nix has no native Windows (WSL only) and needs root on macOS; mise installs on both with the same `mise.toml`.

### 2.11 M7 record (2026-12-08)

- **Nothing left behind.** `umbra-ai`'s `main` is in the history imported in M1; `claude/exciting-gauss-i0p8o6` has the same tree as `main` (squash-merged); `claude/blissful-euler-edwcpe`, the Hub's unmerged Phase 3 (72 files), is in neither `main` nor `hub-poc-final`: archiving keeps it readable, and the archive notice names it. No open pull requests or issues.
- **References removed.** The 102 generated adapters said "from standard/ (umbra-ai)": `ai/tools/generate.py` now writes "(umbra/ai)", and they were regenerated; `um ai`'s own marks too (its checks match on "Generated by tools/generate.py" and "um ai init", which did not change). `ai/README.md`, `ai/context/server.py`, `ROADMAP.md` and the docs index were updated; the index's vault section, which sent readers to a `vault-template/` that no longer exists, became a Mode section. ADRs 0018 (access to the private `umbra-ai`) and 0036 (`um` docs in `umbra-ai`) are marked superseded by 0059 and 0052; they stay because the changelog and other ADRs link them.
- **What still names `umbra-ai`, on purpose.** The release asset `umbra-ai.tar.gz` (a file name in the M5 contract, not the repository); `web/scripts/links.mjs`, which refuses links to private repositories; ADRs, plans, the changelog, `STATUS.md` and the case study, as history; `docs/testing.md`'s v1 sections, which describe the Bash bootstrapper's suites (`test-all.sh`, `scripts/scenarios/`) that are no longer in the tree, a cleanup of their own.
- **In `umbra-ai`**: the README opens with the archive notice, on `main` since 2026-12-08 (`4a37753`, a fast-forward approved by the operator, no CI run). Archiving the repository is the operator's: this session's GitHub proxy refuses settings writes. Settings → General → Archive this repository, or `gh api -X PATCH repos/robert-rocker/umbra-ai -F archived=true`; an archived repository is read-only and can be unarchived.

### M3 steps (the original request, renamed to the glossary)

| Step | Deliverable | Gate |
|---|---|---|
| M3.1 | `ai/orchestrator/` structure and `pyproject.toml` for uv (langgraph, langgraph-checkpoint-sqlite, streamlit, pydantic, httpx) | review; done 2026-12-07 (§2.3) |
| M3.2 | Agent Adapter (`umbra_orchestrator/agents/`: one interface, Claude and Copilot first, `agy` or `gemini` in personal Mode) and `state/db.py` (our schema, WAL, version table) | review; done 2026-12-07 (§2.4) |
| M3.3 | `coder/graph.py`: nodes `identify`, `grill_session`, `plan`, `plan_approval`, `verify`; the two interrupts; the limits; the worker that resumes Runs | review; done 2026-12-07 (§2.5) |
| M3.4 | `ui/app.py` (Streamlit): the inbox of Attention Events, the Grill Session form, the plan with approve, reject or change; writes answers only | review; done 2026-12-07 (§2.6) |
| M3.5 | The Scout, the `systemd --user` units, the work-Mode toast, and the end-to-end run on the work machine | §1; code done 2026-12-08 (§2.7), the run on the work machine is next |

The original request's paths map as follows: `adapters/llm_adapter.py` → `agents/` (the root `adapters/` already holds the AI-Standard's per-Agent file generators), and `coder_agent/` → `coder/`.

## 3. Repo layout after M1

See [0052](../adr/0052-one-monorepo-umbra.md) §1. The AI-Standard keeps its relative paths under `ai/`, so `um ai` and the bootstrapper's `UM_AI_DIR` need only a new root.

## 4. Orchestrator v1

**Mode.** The Orchestrator reads the Mode from the engine's state and refuses to start without one. In work Mode, it uses only company Claude Code and company Copilot.

**Scout.**
- It polls every 5 minutes, over REST, with the operator's own JIRA token: `project = <KEY> AND status = Open AND assignee is EMPTY AND labels = agent-ok`.
- It Claims every match whose title, description or components match at least one Active Project by its aliases and keywords. A Ticket that matches none is left for the team.
- A Claim assigns the Ticket to the operator and adds the comment "Claimed by <the operator's JIRA display name> with Umbra". In v1 there is no other write to JIRA: no transitions, not even after a rejection or a cancellation.
- On every cycle it re-reads the Tickets it has Claimed:
  - reassigned to someone else or closed: the Run is cancelled, its worktree is removed, and the branch is kept;
  - description or Acceptance Criteria edited: the inbox flags the Run, which does not restart on its own.

**Acceptance Criteria.** They come from the dedicated field if it is filled, and otherwise from the description's "Acceptance Criteria" or "Criterios de aceptación" section. If both are filled and they disagree, or neither is, the Grill Session asks.

**Coder.**
- **Runs.** One Run executes Agent work at a time. Runs waiting for the operator do not block the queue.
- **Worktree.** Each Run works in its own `git worktree` of the Active Project's local clone, on the branch `agent/<KEY>`.
- **One repo per Ticket.** A Ticket changes one Active Project. The others are read as context, for example micro-frontend contracts. If a change needs two repos, the Grill Session asks whether to split the Ticket.
- **Gates.**
  - Identification checks whether the context is enough: dependencies, micro-frontend contracts, Web APIs and the Active Project match.
  - Grill Session loops back to Identification, for at most 3 rounds.
  - Planning writes the plan.
  - Plan Approval: the operator approves it, rejects it, or asks for changes.
  - Verification makes the change, runs the Active Project's `verify` commands (default: the `lint`, `typecheck` and `test` scripts of `package.json`), makes at most 2 fix attempts, and ends with a local commit.
- **Blocked.** When a limit is reached, the Run is Blocked, with the reason shown in the inbox. It makes no commit and writes nothing to JIRA.

**Profiles per Gate.** Identification and Planning use `deep`, and Verification uses `build`. Each is configurable.

**Attention.**
- Every pause writes an Attention Event.
- In work Mode, the operator gets a Windows toast from WSL and the Streamlit inbox.
- In personal Mode, the Attention Event also becomes an AnyType Task, which the Reminder Bridge carries to phone and PC.

**Files.**
- `~/.config/umbra/orchestrator.toml`: JIRA URL, label, poll interval, Active Projects (path, aliases, `verify`), and the Profile per Gate.
- `~/.config/umbra/secrets.env` (mode `600`): the JIRA token. A keyring is usually missing on a desktop-less WSL2.
- The SQLite file in WAL mode, under the Umbra state directory.

**Later (v2).** The end of a Run moves to option C: push, a draft PR, the Ticket moved to "In Review" with a comment. The Go TUI gets an inbox over the same tables.

## 5. Risks

1. **Building instead of using.** This competes with AnyType's daily use in refocus Phase 1. M1 and M2 are capped at one week each; past that, M2 is cut down to "the Orchestrator reads the existing `um mode` file" and the rest moves after Jan 24.
2. **CLI flags move** ([0053](../adr/0053-agents-run-as-headless-clis.md)). Each Agent's tested version is pinned, and one smoke test runs per Agent.
3. **Company policy.** Running Agents unattended on company code, and the Atlassian MCP server, depend on the company's AI policy. Check it before M3.5.
4. **Schedule.** M3 spans Dec 21 – Jan 24, and M3.5 needs the work machine, so a slip moves the definition of done past Jan 24.

## 6. Text for AnyType "Current decisions"

Paste as it is. The links point at `umbra`'s `main` once M0 is merged.

```
2026-12-07 · One monorepo: umbra absorbs umbra-ai (history kept, Hub left behind). ADR 0052
2026-12-07 · Agents run as headless CLIs behind one Agent Adapter; no SDKs. ADR 0053
2026-12-07 · Orchestrator: Python + LangGraph in ai/orchestrator, one SQLite file; only the worker resumes Runs. ADR 0054
2026-12-07 · One Mode per environment, stored once; changed only by `umbra mode set` with a diff. ADR 0055
2026-12-07 · Work Mode may use Atlassian's MCP server, on the company account only. ADR 0056
2026-12-07 · ADRs are back, only in umbra/docs/adr; this page keeps one line per decision. ADR 0057
2026-12-07 · Project to finish (refocus Phase 1): Orchestrator v1, a real work Ticket to a local commit by 2027-01-24. Plan: docs/plans/consolidation.md
2026-12-07 · Nix vs mise: a 3-hour spike after Jan 24; ADR 0050 stands until then.
2026-12-08 · Nix spike done: mise stays, Nix and Home Manager are not adopted; next, a mise.lock installed with --locked. ADR 0060
2026-12-08 · umbra-ai is archived; its code is ai/ in umbra.
```
