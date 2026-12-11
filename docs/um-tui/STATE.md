# um-tui · STATE

Run state for the interactive `um` work (the brief is in the operator's private notes; Tracks 1–4). Checkpoints are numbered `1.0, 1.1, …`.

| Checkpoint | Status | Date | Commit |
|---|---|---|---|
| 1.0 Preflight | PASS | 2026-11-04 | `ff55579 chore(um-tui): preflight` |
| 1.1 UX spec and engine (plan) | APPROVED | 2026-11-04 | `32591b0 docs(um-tui): ux spec and engine plan` |
| 1.2 Data model for multiple devices | PASS | 2026-11-04 | ai `e8b43bf feat(cli): per-device event logs in a Go um (strangler start)`; root `feat(um-tui): per-device data model` |
| 1.3 Registry, completion, wizards, shell | PASS | 2026-11-04 | ai `feat(cli): interactive um in Go with registry, wizards and shell`; root `feat(um-tui): interactive um` |
| 2.1 Docs plan (plan) | APPROVED | 2026-11-04 | `d0e2803 docs(um-tui): docs plan` |
| 2.2 Docs and help | PASS | 2026-11-04 | ai `docs: um user docs and generated reference`; bootstrapper `docs: link the um docs`; root `docs(um-tui): user docs` |

## Approvals

| Checkpoint | Words | Date | Effect |
|---|---|---|---|
| 1.1 | "Approved" | 2026-11-04 | ADRs 0030–0034 Accepted; ux-spec status Approved |
| 1.3 (startup) | "Lazy local replacement (Recommended)" | 2026-11-04 | `third_party/clipboard` replaces github.com/atotto/clipboard |
| 1.3/8 (legacy zsh) | "Keep as test oracle until Track 2 (Recommended)" | 2026-11-04 | `lib/*.zsh`, `libexec/um-legacy` stay as the parity oracle; removal asked again after Track 2 |
| 2.1 | "Approved, continue" | 2026-11-04 | ADR 0036 Accepted; docs plan Approved |

1.1 operator answers (12, 3 rounds) are in `ux-spec.md` §0. ADR 0035 (1.2) is Proposed and waits for acceptance.

## Tools after 1.1

| Tool | State | Source |
|---|---|---|
| Go | `go1.27.3-X:nodwarf5 linux/amd64` (`pacman -Q go` → `2:1.27.3-1`), installed by the operator during 1.1 | `go version` |
| goreleaser | not installed (release machine only, ADR 0034) | `command -v` |

## 1.0 · Preflight record

All facts below were read from code or measured in this session (2026-11-04), not from docs.

### Locations

| Item | Path |
|---|---|
| `um` source (submodule `ai`, umbra-ai `ec34bd0`) | `ai/cli/bin/um` → sources `ai/cli/lib/*.zsh` |
| Installed `um` on this machine | `~/.local/bin/um` → `~/.local/share/umbra/umbra-ai/cli/bin/um` (separate clone, same commit `ec34bd0`) |
| Tests | `ai/cli/test/smoke.zsh` (41), `ai/cli/test/extra.zsh` (14) |
| `stats.awk` | `ai/cli/lib/stats.awk` (POSIX awk; dedupes habit per day with `seen[habit, date]`, so several input files already merge correctly) |
| Shell integration | `ai/cli/shell/um.zsh` (only `um_prompt_tag`; no completion exists today) |
| Bootstrapper install of `um` | `bootstrapper/env/wsl/install/umbra-ai.sh:22` runs `cli/install.sh --no-init`, then `um init` (line 41) or clones `UM_VAULT_REPO` |
| Vault layout | `ai/vault-template/` (= `um init` personal); the operator's own vault at `~/vault` |
| Earlier STATE files | none found in the repo or under `~` (depth 4). D1–D9 are referenced by `docs/adr/0007`, `0010`, `docs/testing.md`, but not defined in any repo file |
| Language of messages | Spanish (all `um::die` text, help, stats output) |

### Commands and flags today (from `lib/cli.zsh::um::main` and each `cmd_*`)

| Command | Aliases | Arguments and flags | Without args | Mode |
|---|---|---|---|---|
| `um` | | | prints `um::usage` (same as `help`) | both |
| `help` | `-h`, `--help` | | usage | both |
| `add` | `a` | `-t\|--tag TAG` (repeatable), `-h\|--help`, `--`, `TEXT…` | stdin if not a TTY; `$EDITOR` if stdin is a TTY; empty → `nada que capturar` (exit 1) | personal (guard blocks in work) |
| `idea` | | `-e` (only as first arg), `TITLE…` | `uso: um idea [-e] <título>` (exit 1) | personal |
| `today` | | `-e` | creates/prints today's note | personal |
| `task` | | sub `add\|a`, `ls\|list`, `done\|d`; default `ls` | `ls` | both |
| `task add` | | `-d\|--due DATE` (GNU `date -d`), `-p\|--project NAME`, `--`, `TEXT…` | usage (exit 1) | both |
| `task ls` | | | | both |
| `task done` | | `N` (number from `ls`) | usage (exit 1) | both |
| `habit` | | sub `log\|l`, `ls\|list`, `add`; default `ls` | `ls` | both (`add` personal) |
| `habit log` | | `HABIT [VALUE=1]`, `-d\|--date DATE` | usage (exit 1) | both |
| `habit ls` | | | | both |
| `habit add` | | `NAME GOAL(1–7)` | usage (exit 1) | personal |
| `stats` | | `-w\|--weeks 1..52`, `--tsv` | table, 4 weeks | both |
| `search` | | `-p\|--plain` (first arg only), `TEXT…` | fzf file picker on a TTY; usage without TTY | both (work: `work-readable/` only) |
| `mode` | | `personal\|work\|--prompt` | prints mode | both |
| `init` | | | | both (work: minimal) |
| `doctor` | | | | both |
| `ai` | | `setup [--agents A,B] [--mode M] [--profile P] [--work-email ADDR [--set-git-email]] [--yes]`, `init [REPO] [--agents …]`, `status`, `profile ls\|show\|use\|edit\|cmd\|run`, `route PLAN.md`, `uninstall` (python3 `ai/tools/umbra_ai.py`) | its own help | both |
| `review`, `triage` | | | stub: personal → "llega en la fase 3", work → blocked; exit 1 | |

Exit codes: every error goes through `um::die` → **exit 1** (unknown command included). U1 asks exit 2 for incomplete input without a TTY: a deliberate change for that path only (1.1 spec).

Dead code found (not changed, GL-PER-02): `ai` appears in two `case` arms of `um::main`; the second (`review|triage|ai`) is unreachable for `ai`.

### Every reader and writer of `habits/log.tsv` and `tasks/tasks.md`

| File:line | Reads/writes |
|---|---|
| `ai/cli/lib/habits.zsh:7` | `UM_HABITS_LOG_REL=habits/log.tsv` |
| `ai/cli/lib/habits.zsh:70-72` | `habit log` appends a row (guarded) |
| `ai/cli/lib/habits.zsh:96-100` | `stats_run` reads the log (one file) into `stats.awk` |
| `ai/cli/lib/tasks.zsh:5` | `UM_TASKS_REL=tasks/tasks.md` |
| `ai/cli/lib/tasks.zsh:38-46` | `task add` appends a line |
| `ai/cli/lib/tasks.zsh:52-64` | `task ls` reads |
| `ai/cli/lib/tasks.zsh:71-80` | `task done` rewrites the file (tmp + mv) |
| `ai/cli/lib/init.zsh:28-34` | `init` seeds both |
| `ai/cli/lib/core.zsh:45-47` | `um::guard` work-mode allow list (D6) |
| `ai/cli/test/smoke.zsh:51,60,69,99,100` | test assertions on both paths |
| `ai/vault-template/habits/log.tsv`, `tasks/tasks.md` | template files |
| `ai/cli/README.md:24,25,37,38,49`, `docs/README.md:27`, `docs/adr/0007:15` | docs |

No other repo (bootstrapper, scripts, themes) references either file.

### Environment

| Fact | Value | How |
|---|---|---|
| Shell of this session | zsh (not PowerShell; bootstrapper-fix Step E not needed) | session env |
| OS | WSL2 Arch Linux, kernel 6.18 | `/etc/os-release`, `uname` |
| systemd in WSL | **yes**, PID 1 `systemd`, `systemctl is-system-running` → `running` | `ps -p 1 -o comm=` |
| `um ai status` | mode `personal`, agents claude, copilot, agy | ran it |
| zsh | 5.9.2 | `zsh --version` |
| fzf | 0.74.5 | `fzf --version` |
| python3 | 3.14.9 | `python3 --version` |
| Rust | cargo 1.99.1, rustc 1.99.1 | `--version` |
| gum | **not installed** (bootstrapper pins v2.0.2 per ADR 0016, temp use only) | `command -v` |
| shellcheck | **not installed** (needed by `scripts/verify.sh` and Gate 3.2) | `command -v` |

### Baseline

| Measure | Value |
|---|---|
| `zsh ai/cli/test/smoke.zsh` | 41 ok, 0 fail |
| `zsh ai/cli/test/extra.zsh` | 14 ok, 0 fail |
| Total `um` tests | **55** |
| `um` (no args, non-TTY), avg of 20 | 8 ms |
| `um stats` (fresh vault, non-TTY), avg of 20 | 9 ms |

Gate 1.0: existing tests pass unchanged (55/55); inventory complete.

## 1.2 · Data model record

What runs where after 1.2. The Go build owns `task`, `habit`, `stats` and `migrate`. Every other command goes through `libexec/um-legacy` (zsh). `bin/um` is the shim: it builds `build/um` on first use when Go exists.

Gate 1.2 evidence (2026-11-04, every suite run twice in a row, both runs green):

| Suite | Result |
|---|---|
| `zsh ai/cli/test/smoke.zsh` | 41 ok, 0 fail |
| `zsh ai/cli/test/extra.zsh` | 14 ok, 0 fail |
| `zsh ai/cli/test/devices.zsh` (new) | 31 ok, 0 fail |
| `go test ./...` in `ai/cli` | 6 packages ok: dates, store, vault, i18n (parity, unused keys, locale), archtest (E4 imports, `time.Now`), stats (oracle: smoke fixture × 3 days × 3 formats, 200 generated vaults × 3 formats, byte-equal to `lib/stats.awk`) |
| `bash ai/scripts/verify.sh` | PASS um-smoke, vault-template, no-vault-tracked, adapters, standard, um-ai; FAIL syntax only because `shellcheck` is not installed (S2: `sudo pacman -S shellcheck`); its zsh -n / bash -n parts pass by hand |

Legacy test edits (assertions unchanged except paths):

| File | Line | Change |
|---|---|---|
| smoke.zsh | header | `export UM_LANG=es UM_DEVICE=pc UM_EMITTER=1` |
| smoke.zsh | 52 | `tasks/tasks.md` → `tasks/TASKS.md` (generated view, same checklist format) |
| smoke.zsh | 61, 70 | `habits/log.tsv` → `habits/log/pc.tsv` |
| smoke.zsh | 100 | `tasks/tasks.md` → `tasks/events/work-pc.tsv` (work tasks are never in TASKS.md, A6) |
| smoke.zsh | 101 | `habits/log.tsv` → `habits/log/work-pc.tsv` |
| extra.zsh | header | `export UM_LANG=es UM_DEVICE=pc` |

Metrics (20 runs each, non-TTY): `um` 8 → 15 ms (Go → zsh hop for help, removed when help moves to Go in 1.3); `um stats` 9 → 8 ms.

Deviations from today's behavior, all from the data model:

- `um task ls` appends `  #<id>` to each line.
- `task done` also takes `#id`; `undo`, `drop` and `render` are new subcommands.
- On a vault that is not migrated, `task`, `habit log` and `stats` stop with "run: um migrate" (exit 1).
- Without Go, `task`, `habit`, `stats` and `migrate` print the build command (exit 1). Every other command keeps working.
- In 1.2 the Go handlers still call `internal/effects` directly. The pure parse → Command → plan split (E6) comes in 1.3 with the registry. E4 is enforced now for stats, store, dates, vault and i18n.

Not verified here: the container scenarios (`scripts/test-all.sh`, no Docker on this machine); CI has no Go setup yet (open item for 1.3, together with install.sh). The operator's vault `~/vault` has not been migrated (that needs your approval: `um migrate` renames `habits/log.tsv` and `tasks/tasks.md` there).

## 1.3 · Registry, completion, wizards, shell

Every command runs in Go (`ai/cli/cmd/um`). `bin/um` is the shim that builds or installs `build/um`. The zsh version is kept as the oracle of `test/parity.zsh` (operator decision above).

Gate 1.3 evidence (2026-11-04; all suites run twice in a row, green both times):

| Gate item | Result |
|---|---|
| Registry parity | `TestRegistryParity`: 27 registry paths = 27 handlers |
| zsh completion | golden `_um.en.zsh`, `_um.es.zsh` (+ fish); every visible command and flag present with its description; PTY: `um ta<Tab>` then `<Tab><Tab>` in `zsh -f` lists subcommands with descriptions |
| Transcripts T1–T7 | `test/pty/test_tui.py`: 47 checks pass (T1 add + editor + cancel, T2 idea, T3 habit log with both validations, T4 habit add + work refusal, T5 task add with `viernes` and a new project, T6 task done, T7 shell: command, menu, unknown command, history recall, exit) |
| U1 no-TTY | T8: 9 commands exit 2 with the missing argument named, each in < 0.2 s; `--no-input` and `UM_NO_INPUT=1` fail fast on a terminal |
| Full args unchanged | 55 legacy tests + `test/parity.zsh` 32/32 byte-identical (stdout, stderr, exit, files) against the zsh version |
| Themes | T7 in umbra, void, lux: the invalid command carries `38;2;R;G;B` of that variant's `error` + underline, and every truecolor code on screen is a token of the variant; ANSI-16: `31` + underline, no truecolor; `NO_COLOR=1`: no color codes |
| No hex outside generated files | `TestNoHexOutsideGeneratedTokens`; `themes/generate.py --drift` 0 values outside the map (153 files) |
| Elm rules | `TestPurePackagesDoNotImportIO` (stats, store, dates, vault, i18n, registry, tui, theme), `TestPurePackagesDoNotReadTheClock`, `TestTUIHasNoPackageState` |
| Startup (20 runs, non-TTY, full WSL PATH) | `um`: 8 ms → 22 ms; `um stats`: 9 ms → 22 ms. Before the clipboard fix: ~150 ms. What remains is mostly chroma's lexer registry init (Glamour), ~13 ms |
| Installer | `test/install.zsh` 8/8 |
| `ai/scripts/verify.sh` | PASS um-smoke, vault-template, um-go, no-vault-tracked, adapters, standard, um-ai; FAIL syntax only: `shellcheck` not installed (`sudo pacman -S shellcheck`) |

Pinned modules (`go.mod`, from `go get … @latest` on 2026-11-04): bubbletea v2.1.1, lipgloss v2.0.6, bubbles v2.2.1, huh v2.0.3, glamour v2.0.1.

Not verified here (manual checklist in `docs/testing.md`): real terminals and Windows Terminal truecolor via `WT_SESSION`; ANSI-16 look; completion in the user's real zsh; Termux; interactive `um search` (fzf); container scenarios (no Docker); CI (it does not install Go yet). GoReleaser config is not checked (goreleaser is not installed); `version: 2` and `formats` are marked verify.

Open items: CI needs Go (pinned setup action or runner image: verify); first release and `release.env` pins (operator); shellcheck; `onAccent` role in the token map (T4); Termux build target; legacy zsh removal after Track 2; ADR 0035 acceptance.

## Between Track 1 and Track 2 (2026-11-04)

- Operator: "Let's push the changes, and update. vault is removed to init a fresh one (it was empty anyways), and continue to Track 2".
- Pushed (fast-forward): umbra-ai `ec34bd0..d04fc04` (main), umbra `2aa6f40..df7b8df` (main).
- Installed clone `~/.local/share/umbra/umbra-ai` pulled to `d04fc04`; `cli/install.sh` built `build/um`, linked `um`/`umbra`, installed `~/.local/share/zsh/site-functions/_um` and ran `um init`.
- `~/vault` (seed files only, no commits, no remote) was moved to `~/vault.old-2026-11-04` instead of deleted; the operator may delete it. A fresh `~/vault` was created by `um init`.
- A post-install check wrote one task and one habit row into the new vault; both files (`tasks/events/<device>.tsv`, `habits/log/<device>.tsv`, only those rows) were removed again. The vault is as `um init` left it.
- Finding: `install.sh` prints Spanish text regardless of the language (not i18n'd); listed for Track 2.

## 2.2 · Docs and help

Pages in `ai/docs/`: README (what Umbra does for you), capture, tasks, habits, modes, vault, terminal, style, reference (generated). The bootstrapper README and stack overview link them. `ai/cli/README.md` is now a developer page; its command table is gone (U2).

Gate 2.2 evidence (2026-11-04):

| Gate item | Result |
|---|---|
| Reference regenerates with no diff | `um help --reference \| diff - docs/reference.md` empty; `TestReferenceIsCurrent` |
| Copy lint (docs, registry text, en and es catalogs) | `test/docs.py`: 0 findings; a self-test proves it flags a planted `!`, "simply", "fácil" and a Title Case heading, and passes `(! = overdue)` |
| Every relative link resolves | `test/docs.py` (files and `#anchors`); `TestDocsAnchorsResolve` for the 27 registry `docs` anchors |
| Every example command executed by a test | 48 lines on the pages: run in a fresh vault (shown ```text output compared with the real one) or matched to a PTY transcript (`# interactive: T…`); 3 lines not run and listed (git clone: network; install.sh: covered by test/install.zsh; um doctor: machine-dependent); 24 reference examples each name the test that runs them |
| Completion summaries ≤ 60 chars | `TestSummariesFitCompletion` (en and es) |
| `um help` links the docs | footer points at the `umbra-ai` docs; `um <cmd> --help` ends with its page anchor |
| Root `scripts/verify.sh` | every stage PASS (shellcheck now installed): bootstrapper 4, ai 9 (incl. `um-go`, `docs`), theme 1, root 7 |

Other: the bootstrapper README said Umbra AI needs GitHub credentials; the code (`selector.sh umbra_ai_access`) offers it when an anonymous `git ls-remote` reaches the public repo, so the sentence now says that and names `UM_AI_ACCESS=0`. The docs logo `ai/docs/assets/eclipse.svg` is a `themes/generate.py` output.

Open: `install.sh` messages are still Spanish only; Track 3 adds the reminders and phone pages.
