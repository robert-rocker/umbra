# 0044 · Package list, shell choice and Make default

- Status: Accepted; the shell choice (fish or zsh, zsh kept installed) is superseded by [0064](0064-fish-is-the-default-shell.md) (plan `docs/plans/installer-packages-shell.md`, approved 2026-11-06; Q3 and Q5 as the operator changed them)
- Date: 2026-11-06
- Amends: [0004](0004-shells-zsh-first-fish-theme-only.md), [0006](0006-chezmoi-for-dotfiles.md), [0039](0039-component-catalog.md), [0043](0043-terminal-theme-integration.md)

## Context

The operator asked for three things (2026-11-06):

- A new user should see exactly which packages each component installs, and should be able to edit that list with `e`.
- A Shell section: Fish or Zsh, and on Windows "Update to PowerShell 7", which installs the latest stable PowerShell and makes it the default.
- A "Make default" step near the end, which makes the chosen shell the default.

Before this change, the package lists were hard-coded in the install scripts. The TUI never passed `--shell`. zsh.sh set the login shell without asking when run with `--yes`. ADR 0043 forbade writing Windows Terminal's `settings.json`.

## Decision

1. **One package list.** `env/wsl/install/packages.tsv` (schema 1) has one row per package a component installs.
   - Columns: name, component, os, source (`pm`, `pm-try`, `code`), the package manager's name, the doctor's command, `skip` (`yes` = the user may leave it out), `when` (`shell=fish`), and the description in en and es.
   - These read it:
     - the package scripts (Ubuntu, Arch, Omarchy);
     - `lang`, `k8s` and the doctor (`01_packages.sh`, `06_dev.sh`);
     - umbra-setup.
   - A parity test compares Go's reading with common.sh's `pkg_rows`.
   - `--skip-packages a,b` (`UM_SKIP_PACKAGES`) leaves out only `skip=yes` rows. It goes through chezmoi's data (`skip_packages`) and the stage 2 marker.
2. **Components lists and edits.** Every item lists `name: description`. Items with optional packages (packages, lang, k8s) open an editor on `e`; needed packages stay ticked. Review names what is left out.
3. **Shell screen** (amends 0004). It is a step between Components and Theme.
   - The choices are Zsh (the default), Fish, or no shell setup.
   - fish is now a login-shell choice. It gets the theme, Starship and fzf.fish. zsh stays installed, because `um` and its completions are zsh. Fish does not get full parity with zsh; 0004's "fish is theme only" now reads "fish is theme, prompt and fzf.fish, without `um` integration".
   - On WSL, "Update to PowerShell 7" is the new opt-in component `pwsh7`.
4. **Catalog schema 2** (amends 0039). `components.tsv` gains a `screen` column:
   - `components`;
   - `shell-choice` (the shell radio);
   - `shell-extra` (a box on the Shell screen: `pwsh7`).
5. **PowerShell 7 from winget, not pinned** (amends 0006, an exception for pwsh only).
   - Command: `winget install --id Microsoft.PowerShell --exact --source winget …`, or `winget upgrade` when a 7 is already there.
   - winget verifies the installer against its manifest hash.
   - The id was checked with `winget show --id Microsoft.PowerShell` on 2026-11-06 (7.6.9).
   - Every other download stays pinned.
6. **Make default** is the second-to-last step, after Run and before Done.
   - It appears only after a passed run, and only when there is something to change.
   - The run itself no longer changes the login shell when umbra-setup drives it (`UM_LOGIN_SHELL=keep`). A plain `bootstrap.sh --yes` still sets zsh, as before.
   - The screen shows each change and what is the default now. Nothing changes until the user presses enter; esc keeps everything.
   - **Login shell:** `install/shell/default.sh --shell <name>` adds the shell to `/etc/shells` if needed, then runs `usermod -s` (or `chsh`). On Omarchy there is no Make default (ADR 0011).
   - **Windows Terminal** (amends 0043, operator: "Mend ADR. User gets prompted to confirm default profile"):
     - After the user confirms, `umbra-setup --wt-default-pwsh7 <settings.json>` copies the file to `<file>.umbra-<time>.bak` and changes only the top-level `defaultProfile`, to the guid of the visible profile with source `Windows.Terminal.PowershellCore`.
     - The guid is read from the file, not written in code.
     - Without that profile (Windows Terminal has not started since pwsh was installed), nothing is written and the screen says what to do.
     - All other parts of 0043 stand: Umbra writes nothing else in `settings.json`.

## Consequences

- Adding a package is one row. The screen, the scripts and the doctor follow it.
- The step row has nine steps. At 80 columns it shrinks: first the gap, then the marks of far steps lose their names.
- A changed shell or a left-out package re-runs the affected chezmoi phases, because their hashes include `packages.tsv` and the selection.

## Revisit when

- fish gets `um` integration (then 0004 is superseded).
- winget stops verifying hashes for `Microsoft.PowerShell`, or a pinned PowerShell release becomes practical.
- Windows Terminal offers a supported API for the default profile.
