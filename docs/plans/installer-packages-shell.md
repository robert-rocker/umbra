# Plan · Installer: package detail, Shell, Make default

- Status: Approved 2026-11-06 (Q1, Q2, Q4 as recommended; Q3, Q5 changed: see Decisions)
- Date: 2026-11-06
- Repos: `bootstrapper` (code), `umbra` (ADRs, docs, evidence)

**Goal.** A new user can see every package umbra-setup installs, and can edit that list. They also choose their shell and decide whether it becomes the default.

**Non-goals.**
- Package versions and pins stay as they are (ADR 0006).
- No new package managers.
- fish does not get feature parity with zsh. ADR 0004 still holds; see Q2.
- No changes to Omarchy's shell (ADR 0011).

## Requirements

The source is the user's message of 2026-11-06.

- **R1.** Each row in Components expands to show the packages it installs, one line each: `name: description`, in en and es.
- **R2.** The list is exactly what the installer installs. The screen and the scripts read the same data, and a test fails if they drift apart.
- **R3.** On a row, `e` opens the package editor. There the user can untick a package, and the run then skips it. Packages the component needs (git, curl, ca-certificates, base-devel/build-essential) are shown locked.
- **R4.** A new **Shell** section offers a choice of Fish or Zsh. On WSL it also offers **Update to PowerShell 7**, which installs the latest stable pwsh and makes it the default.
- **R5.** A new **Make default** section is the second-to-last step, between Run and Done. It sets the shell chosen in R4 as the default.
- **R6.** The new choices behave like every other choice:
  - They are stored for the next run.
  - They carry across the restart into stage 2.
  - They appear in the "Next time" command and in the Review screen.
- **R7.** Every screen keeps working at 80×24, in all 3 themes × 3 color depths, and in es.

## What exists today (read from the code)

- `components.tsv` has one row per component. For the packages row it says only `installs = "apt or pacman packages"`. The real lists are hard-coded in `packages/ubuntu.sh` and `packages/arch.sh`, and the Ubuntu one has fallbacks: eza→exa, tldr→tealdeer, GitHub release binaries.
- `install.sh --shell fish|zsh` already exists, as `UM_SHELL` (`bootstrap.sh:48`), and `stage1.sh:243` forwards it. The TUI never passes it, so it is always zsh.
- The `shell` row is currently labeled "Shell: zsh (fish theme-only)".
- `shell/zsh.sh` already sets zsh as the login shell with `usermod -s`, or `chsh` as a fallback. With `--yes` it does this without asking. `shell/fish.sh` asks first.
- The `pwsh` component writes a Starship block into each `$PROFILE` it finds, for both `powershell.exe` and `pwsh.exe`. That only covers pwsh 7 if pwsh is installed first.
- ADR 0043 says umbra-setup never writes Windows Terminal's `settings.json`. That matters for "make pwsh the default"; see Q3.

## Tasks

### T1 · Package data: one list for the screen and the scripts (R1, R2)

- **Files.**
  - New `env/wsl/install/packages.tsv`, with columns `name, component, platforms, required, source (apt|pacman|release|aur), desc_en, desc_es`.
  - `packages/ubuntu.sh` and `packages/arch.sh` read their package lists from this file instead of hard-coding them.
  - `internal/catalog` loads the file.
- **Change.** The scripts build their `apt-get install` and `pacman -S` lists from the TSV and drop any package in `UM_PACKAGES_SKIP`. The fallbacks (exa, tealdeer, release binaries) stay in code, keyed by the package name.
- **Tests.**
  - New `unit_packages.sh`: with `apt-get` and `pacman` faked, the arguments they receive equal the TSV rows for that platform minus the skips. This test fails before the change.
  - A Go catalog test: every row has both descriptions, and every `component` value exists in `components.tsv`.
- **Gate.** `verify.sh` is green. On a scratch distro, the gates install the same package set as before (G-C1).
- **Rollback.** Revert the commit. The scripts go back to their hard-coded lists.

```
Route: domain=backend size=M risk=med tests=unit mode=personal
```

### T2 · Components screen: expand and edit (R1, R3, R7)

- **Files.** `internal/screens/screens.go` and a new `packages.go`, `internal/app/app.go`, `internal/i18n`, goldens.
- **Change.**
  - The detail panel replaces the single `installs` line with the package list: `name: description`, cut to fit the width, and a "+N more" line when it overflows.
  - `e` on a row opens an editor sub-screen. It has `space` to toggle, locked rows for required packages, and `esc` to go back.
  - The left row shows `(2 skipped)` when the user unticked any packages.
  - The skips go into the selection as `--skip-packages a,b`, are stored, and are forwarded by `stage1.sh` (R6).
- **Tests.**
  - New goldens: components with the list, the editor, and es.
  - App tests: `e` → toggle → `esc` produces `--skip-packages eza`, and a required package can't be toggled.
  - `plan.Args` test.
- **Gate.** All goldens pass at 80×24 and the user approves the look (G-C2, with screenshots).
- **Rollback.** Revert. The screen goes back to the `installs` line.

```
Route: domain=frontend size=M risk=low tests=unit mode=personal
```

### T3 · Shell section (R4, R6, R7)

- **Files.** `app.go` adds a `Shell` screen between Components and Theme, and the step row becomes 8 steps. Also `screens/shell.go`, i18n, goldens, and `components.tsv`: the `shell` row loses "(fish theme-only)" from its label, and the Shell screen sets its value.
- **Change.**
  - The screen offers a radio choice between Zsh (the default) and Fish, which becomes `--shell`.
  - On WSL it adds a checkbox, **Update to PowerShell 7**, which becomes the new component `pwsh7`.
  - A new `terminal.sh --pwsh7` runs `winget install --id Microsoft.PowerShell --exact --source winget …` (`verify`: the id, against `winget show`). It runs before `pwsh`, so pwsh 7's `$PROFILE` also gets the Starship block.
  - The detail panel for Fish says what it gets: theme, Starship, fzf.fish, and no `um` integration (ADR 0004).
- **Tests.**
  - Goldens for the Shell screen on WSL and on a native platform.
  - App test: Fish produces `--shell fish`.
  - `unit_terminal.sh`: `--pwsh7` calls winget with the right arguments, against a fake. It is skipped when pwsh.exe is already 7.x.
  - Doctor check `15_pwsh7.sh`.
- **Gate.** A real Arch gate with Fish passes (G-C3).
- **Rollback.** Revert. Without the Shell screen, `--shell` defaults to zsh as it does today.

```
Route: domain=frontend size=M risk=med tests=unit mode=personal
```

### T4 · Make default section (R5, R6)

- **Files.**
  - `app.go`: a `MakeDefault` screen between Run and Done. It appears only when the run succeeded and the chosen shell isn't already the default.
  - `screens/makedefault.go`.
  - `install/shell/default.sh`: the `set_default_shell_*` code moved out of zsh.sh and fish.sh, so the run itself no longer changes the login shell.
  - For pwsh: see Q3.
- **Change.**
  - The screen shows the current login shell and the chosen one, with **Make default** / **Keep current** buttons.
  - Make default runs `default.sh <shell>` through the existing sudo path: `usermod -s`, adding the shell to `/etc/shells` when it's missing.
  - On WSL, a second line covers PowerShell 7 if it was picked.
  - On Omarchy the screen never appears (ADR 0011).
- **Tests.**
  - `unit_default_shell.sh`, with fake `getent`, `usermod` and `/etc/shells`.
  - App tests: success → MakeDefault → Done, Keep current changes nothing, and the screen is skipped when the shell is already the default.
  - A regression test that the run with `--yes` no longer changes the login shell. It fails before the change.
- **Gate.** A real gate in which the login shell is fish after Make default (G-C4).
- **Rollback.** Revert. zsh.sh sets the login shell again.

```
Route: domain=backend size=M risk=med tests=unit mode=personal
```

### T5 · Docs, ADRs, release

- **Files.**
  - `ux-spec.md`: the new screens and flags.
  - ADR 0039: the packages.tsv amendment.
  - A new ADR for the shell choice. It amends 0004 if Q2 is approved.
  - ADR 0043: an amendment if Q3 is approved.
  - `STATE.md` evidence.
  - Then the release (0.5.0) and the pin, following `release.md`.
- **Test.** The umbrella verify passes, and the docs gate passes.
- **Gate.** The user approves the push and the tag, as two separate requests.
- **Rollback.** Revert the docs. The release isn't tagged until the user asks.

```
Route: domain=docs size=S risk=low tests=none mode=personal
```

## Gates

| Gate | Before | What must be true |
|---|---|---|
| G-C0 | T1 | This plan is approved and the open questions are answered ✔ |
| G-C1 | T2 | T1 is green in verify. A real Ubuntu and Arch gate installs the same set as 0.4.0 ✔ |
| G-C2 | T3 | The user saw screenshots of the expanded list and the editor ✔ ("Approved, go to T3") |
| G-C3 | T4 | A real gate with Fish passes, and pwsh7 works against the fake ✔ |
| G-C4 | T5 | A real gate with Make default passes ✔. On Windows, pwsh 7 is installed and checked by hand ✔ (2026-11-06) |

Each task is one commit (GL-PER-03). There is no push and no tag until you ask.

## Open questions

- **Q1.** Should `e` work on every component, or only on Packages?
  - **Recommended:** every component lists its packages. `e` is offered only where something can be skipped: Packages, Language toolchains and Kubernetes tools. The rest show their list as read-only.
- **Q2.** Should Fish become a full option, so ADR 0004 changes?
  - **Recommended:** offer it with its limits stated on the screen: theme, Starship and fzf.fish, but not the `um` CLI, which is written in zsh. A new ADR records that fish is a choice of login shell and still doesn't get feature parity. Full parity would be a separate plan.
- **Q3.** What does "make PowerShell 7 the default" mean?
  - For Windows Terminal, the only lever is `defaultProfile` in `settings.json`, and ADR 0043 says umbra-setup never writes that file.
  - **Recommended:** follow ADR 0043 as it is. Make default shows the exact steps (WT Settings → Startup → Default profile: PowerShell) and checks the result. The other choice is to amend 0043 and write only `defaultProfile`, with a backup, and only when the user presses Make default.
- **Q4.** Where does Make default go?
  - **Recommended:** after Run and before Done, because the shell has to be installed before it can be the login shell. The choice itself is made there, not before Review.
- **Q5.** What does "latest stable" PowerShell mean, given ADR 0006 (pinned downloads)?
  - **Recommended:** winget's latest `Microsoft.PowerShell`, which winget verifies itself. That's the same exception the `pwsh` component already makes for Starship. The ADR will record it.

## Decisions (2026-11-06)

- **Q1** as recommended. **Q2** as recommended. **Q4** as recommended: after Run.
- **Q3** changed: amend ADR 0043. On Make default, the user is asked to confirm, and then umbra-setup writes only `defaultProfile` in WT `settings.json` (pwsh 7's profile), after a backup. Nothing else in the file changes.
- **Q5** changed: amend ADR 0006 with an exception for pwsh only: the latest stable `Microsoft.PowerShell` from winget, verified by winget. Every other download stays pinned.

## Worktree

The work would go on a branch `feat/packages-shell` in a bootstrapper worktree: `git -C bootstrapper worktree add ../bootstrapper-pkgshell -b feat/packages-shell main`.
