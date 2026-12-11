# um-tui · Docs plan (checkpoint 2.1)

- Status: **Approved** (operator: "Approved, continue", 2026-11-04)
- Date: 2026-11-04
- Inputs: the operator's private notes (§7), ADR 0029 (docs structure), ADR 0033 (languages), `ai/cli/registry/commands.json` (27 paths), the transcripts and PTY tests of Track 1, the design system's voice rules (the operator's private notes, §4).
- ADR written with this plan: [0036](../adr/0036-um-docs-in-umbra-ai.md) `um` docs live in umbra-ai (Proposed; amends 0029).

## Operator decisions

Asked with `AskUserQuestion`: 1 round, 3 questions. Answers verbatim:

| # | Question | Trigger | Answer |
|---|---|---|---|
| P1 | Where the `um` user docs live | T1/T4 (ADR 0029 vs. where the registry is) | "umbra-ai/docs/, linked from the bootstrapper (Recommended)" |
| P2 | Audience | T2 | "A developer setting Umbra up for themselves (Recommended)" |
| P3 | Docs language | T1 (ADR 0033) | "English pages, show UM_LANG=es once (Recommended)" |

## What the docs are like today

| Page | Holds | Problem for a user |
|---|---|---|
| `ai/cli/README.md` | install, tests, interactive use, command table, vault layout, work mode | one page mixes install, tests and reference; written for whoever builds `um`; the command table is a fifth hand-written list (U2) |
| `ai/README.md` | the AI-Standard, `um ai` | fine for `um ai`; links `cli/README.md` for everything else |
| `bootstrapper/README.md` | Getting started, then "Umbra AI … appears in the menu only when your GitHub credentials can read its repo" | that sentence predates ADR 0026 (umbra-ai is public): **T4 finding**, see 2.2 item 6 |
| `bootstrapper/docs/philosophy.md` | modes, privacy, defaults with exits | already benefit-first; the docs link to it instead of restating |
| `um help` | generated from the registry | ends with "more: um <command> --help"; no link to pages yet |

## Outline (in `umbra-ai/docs/`)

Every page follows one order: **the benefit first** (what problem goes away), then **how to use it** (the shortest command, the wizard path, the phone path when one exists), then **what it needs**. Examples are real output from Track 1 tests, never invented.

| Page | Benefit (first line, draft) | How (shortest command · wizard · phone) | Needs |
|---|---|---|---|
| `README.md` · What Umbra does for you | "Capture a thought, a task or a habit in one command, on any of your machines, in plain files you own." | a 5-line tour: `um add`, `um task add`, `um habit log`, `um stats`, `um` | Go to build, or a release; zsh; a vault (`um init`) |
| `capture.md` · Capture anything in seconds | "A note is one command away, from the shell, a script or a keyboard shortcut; nothing to open first." | `um add "…"` · `um add` (asks) · `echo … \| um add` · `UM_SOURCE=phone` | `inbox/`, `ideas/`, `daily/` |
| `tasks.md` · Tasks across devices | "Add a task on the PC, close it on the phone: no sync conflicts, because each device writes its own file." | `um task add -d viernes "…"` · `um task` (menu) · `um task done 2` or `#id` | `UM_DEVICE`, Syncthing, one emitter for `TASKS.md` |
| `habits.md` · Habits that tell you where you slip | "See this week's gap and your weak point before the week is lost." | `um habit log piano` · `um habit` (menu) · `um stats` | `habits/habits.tsv` |
| `modes.md` · Personal vs. work | "Use the same tool at work without carrying personal notes there, or work tasks to your phone." | `um mode work`, `UM_MODE=work`; what work mode reads and writes; the phone's `.stignore` | links philosophy.md for the AI tool rules |
| `vault.md` · Your vault, your data | "Everything is Markdown and TSV in a folder you own; any editor, Obsidian or grep can read it." | `um init`, layout, `um migrate`, `UM_DEVICE`, Syncthing and `.stignore`, `um doctor` | git (optional), Syncthing |
| `terminal.md` · Working in the terminal | "Forget the flags: `um` asks for what is missing and prints the one-liner for next time." | `um` (the shell), wizards, `um completion zsh`, `um help`, themes and `NO_COLOR`, `UM_LANG=es` (the one mention, P3), `--no-input` for scripts | a terminal; zsh for completion |
| `reference.md` · Command reference | (generated) every command: summary, usage, flags, description, examples | generated from `registry/commands.json` + `i18n/en.json` | — |
| `style.md` · How these pages are written | the voice rules in five lines, named source: the Umbra Design System (private, named, not linked) | — | — |

Reminders and the phone get their own pages in Track 3, when they exist.

## Every registry command → its page

| Command | Page | Command | Page |
|---|---|---|---|
| `add` | capture | `stats` | habits |
| `idea` | capture | `search` | capture |
| `today` | capture | `mode` | modes |
| `task` | tasks | `init` | vault |
| `task add` | tasks | `migrate` | vault, tasks |
| `task ls` | tasks | `ai` | README (links `../README.md`, the AI-Standard) |
| `task done` | tasks | `doctor` | vault |
| `task undo` | tasks | `completion` | terminal |
| `task drop` | tasks | `help` | terminal |
| `task render` | tasks | `shell` (hidden) | terminal (as "`um` alone") |
| `habit` | habits | `review`, `triage` (hidden) | reference only, marked "phase 3" |
| `habit log` | habits | `__complete` (hidden) | terminal (one line: what completion calls) |
| `habit ls` | habits | | |
| `habit add` | habits | | |

All 27 paths map to a page. All 27 are also in `reference.md`; the 4 hidden ones go in a short "internal and planned" section.

## Conventions (the style guide, from the operator's private notes, §4)

- Voice: plain, exact, calm; short declaratives; sentence case headings; no exclamation marks; none of "simply", "just", "easy", "powerful", "seamless"; facts over promises; every default names its exit (`UM_THEME=lux`, `--no-input`).
- Commands in fenced `sh` blocks (CommandBar convention), never paraphrased. Output in separate fenced `text` blocks, copied from a test run.
- Private repos are named, never linked: the umbrella `umbra`, the operator's private routines, the design-system artifact. Public ones are linked: umbra-ai, umbra-bootstrapper, omarchy-umbra-theme.
- Logo: `brand/logo/` lives in the private umbrella. umbra-ai's `docs/README.md` uses a copy, `docs/assets/eclipse.svg`, generated by `themes/generate.py` like `site/assets/eclipse.svg` (one more OUTPUTS entry, drift-checked).
- English pages (P3). The CLI's Spanish output is shown once, in `terminal.md`.

## Plan for 2.2 (after `approved: 2.1`)

Each item lists its requirement and a routing line.

1. Write the 8 pages to the outline, examples from Track 1 tests. Req: 2.2.1, P1–P3. Route: domain=docs size=M risk=low tests=unit mode=personal
2. `um help --reference` (hidden flag) writes the Markdown reference from the registry. `docs/reference.md` is generated by it, and a Go test fails when the file is stale. Req: U2, 2.2.2. Route: domain=docs size=S risk=low tests=unit mode=personal
3. Registry descriptions reviewed so each summary works as a completion hint (≤ 60 chars, already tested) and each description as docs text. Every command gets at least one example; hidden ones are exempt. Req: 2.2.3. Route: domain=docs size=S risk=low tests=unit mode=personal
4. `um help` ends with a "more:" line that points at the `umbra-ai` docs, and `um <cmd> --help` with the page anchor (a new registry field `docs`). Req: 2.2.4. Route: domain=backend size=S risk=low tests=unit mode=personal
5. Checks, in `ai/scripts/verify.sh` stage `docs`, python3 stdlib: the copy lint over `docs/*.md`, `registry/commands.json` and `i18n/en.json` (exclamation marks, the five words, sentence-case headings; Spanish catalog: the same lint with "simplemente", "solo" not banned); relative links resolve; every `sh` block under `docs/` runs in a temporary vault through `um --no-input`. Lines marked `# interactive` are checked against a PTY transcript id instead. Req: Gate 2.2. Route: domain=test size=M risk=low tests=unit mode=personal
6. Bootstrapper links: README "Umbra AI" paragraph and `docs/stack/README.md` link the umbra-ai docs. The README sentence about credentials is corrected to match ADR 0026 (T4 finding; one sentence, in the bootstrapper's own commit). Req: P1, ADR 0029/0036. Route: domain=docs size=S risk=low tests=none mode=personal
7. `ai/cli/README.md` shrinks to a developer page (build, tests, layout) that links `docs/` for use. The command table is removed (U2: no second list). Req: U2, P2. Route: domain=docs size=S risk=low tests=none mode=personal

Commits: ai (pages, generator, checks), bootstrapper (links), root (logo output, STATE, ADR 0036), in that order.

## Gate 2.1 self-check

| Check | Result |
|---|---|
| Every registry command maps to a page | 27/27 (table above) |
| Questions recorded verbatim | P1–P3 |
| ADR Proposed | 0036 |
| `PLAN READY` | yes; stop |
