# Setup integration plan: PowerShell ↔ WSL, and the terminal theme

State: **M1 plan** (2026-11-06). The operator chose M1 first ("Empecemos con M1"). The decisions are [ADR 0042](../adr/0042-windows-entry-point.md) (part A) and [ADR 0043](../adr/0043-terminal-theme-integration.md) (part B), both Accepted on 2026-11-06 ("approved: G-A1, G-B1"). The facts checked on 2026-11-06 are in those ADRs; those facts take precedence over the sketch in parts A and B below. Each part ends in gates. Every flag, path and API marked `verify` must be checked against the official docs or the tool's `--help` before it is used (GL-SAF-04).

## M1 deliverables (each one PR, at most a week)

| # | Deliverable | Gates | Depends on |
|---|---|---|---|
| M1.1 | `install.ps1` driver plus umbra-setup driver mode (`UM_DRIVER=ps1`, exit code 10) | G-A1 ✔ (`fec6bf2`) → G-A2 ✔ (`a69c055`, Arch and Ubuntu 24.04) → G-A3 (clean Windows user) | — |
| M1.2 | Scheme generator and the Windows Terminal fragment (own "Umbra · distro" profile) | G-B1 ✔ (`d5fc33c`) → G-B2 ✔ (write/remove, fake `%LOCALAPPDATA%`) | — |
| M1.3 | Nerd Font per user, plus the opt-in PowerShell prompt (starship, marked `$PROFILE` block, no policy change) | G-B2 ✔ (built with M1.2: components `terminal` and `pwsh`), then G-B3 (real Windows Terminal, light and dark; partial: `profiles.defaults` → tell the user; font in the profile, stub after remove and pwsh prompt still open) | M1.2 |
| M1.4 | Light/dark detection at boot preselects `lux` | G-B4 ✔ (bootstrapper `39968d2`: OSC 11 request, Go unit test on `BackgroundColorMsg`, pty B1 with a fake reply; setup-pty 36/36 as a non-root user) | — |
| M1.5 | Public README section and homepage with both one-liners; release download counts as the audience metric | page published (operator approves the publish) | M1.1 |

**State 2026-11-07.** Everything that can be checked without a Windows machine is done. M1 closes when the operator records the three items below. They cannot run from a Linux container.

| Gate | Operator steps | Evidence to record here |
|---|---|---|
| G-A3 | On a Windows user that has never run Umbra: run the PowerShell one-liner from `bootstrapper/README.md`, let it create the distro, accept the restart, and let stage 2 finish. | The screens of each stage (`scripts/wt-capture/`), the exit codes, and the doctor passing: P6 of stage 2 (`bootstrapper/env/wsl/tests/99_smoke.sh`), shown by `phase doctor ok` in the user's `~/.local/state/um/setup-*.events`. After a successful stage 2 the `umbra` command is gone (ADR 0005: it means `um`, an opt-in component), so `umbra doctor` is not the check |
| G-B3 (rest) | In Windows Terminal, once with a light and once with a dark default scheme: (1) the font shows in the "Umbra · distro" profile; (2) after removing the `terminal` component, only the stub is left; (3) with the `pwsh` component, the PowerShell prompt is starship in the chosen variant. | Screenshots in `docs/setup-tui/evidence/g-b3/` |
| M1.5 | Approve publishing the README section and the homepage with both one-liners (homepage plan §9). | The published URL and the download counter |

The release of 0.6.0 (G-B4) follows `docs/setup-tui/release.md`, which now tags from the monorepo (ADR 0045).

Order: M1.1 and M1.2 can run in parallel once G-A1 and G-B1 are approved. Releases follow `docs/setup-tui/release.md` (0.4.0 once M1.1 passes G-A3).

Context: the operator's UX round on 2026-11-05. "Enter on the restart screen leaves WSL" is already in bootstrapper `3bd9a44`: umbra-setup runs `wsl.exe --terminate <distro>` once its screen is closed. This plan covers what comes after that.

## A. PowerShell ↔ WSL

### Today

1. In PowerShell, the user installs a distro and opens it as root.
2. Inside the distro, they paste the one-liner, and stage 1 runs in umbra-setup.
3. The restart screen appears. Enter terminates the distro (new in `3bd9a44`) and PowerShell comes back.
4. The user types `wsl.exe -d <distro>`, which now logs in as the new user, then types `umbra bootstrap resume`.

That is two windows' worth of steps for the user, and the steps can't continue on their own because the user has to type the commands to go on.

### Proposed: one entry point on the Windows side

`install.ps1`, run as `irm …/install.ps1 | iex`. It is a thin driver and never duplicates the bash logic.

| Step | What it does | Open point |
|---|---|---|
| A1 Check | WSL present and version 2 (`wsl.exe --status`, `wsl.exe --version`), Windows Terminal present, no admin unless WSL itself is missing | flags `verify` |
| A2 Distro | It offers Arch or Ubuntu, then runs `wsl.exe --install -d <name> --no-launch` (or reuses an existing distro) | `--no-launch` and the Arch distro name: `verify` |
| A3 Stage 1 | It runs `wsl.exe -d <name> -u root -- bash -lc "<one-liner>"` in the same terminal, so umbra-setup draws its screens there | the TTY passes through `wsl.exe` (to check on a real machine) |
| A4 Restart | When stage 1 ends with a "restart" code, it runs `wsl.exe --terminate <name>`. The restart screen's Enter is not needed on this path | a new umbra-setup exit code (contract) |
| A5 Stage 2 | It runs `wsl.exe -d <name> -- umbra bootstrap resume`, which logs in as the new user and opens the run screen | — |
| A6 Terminal | It writes the Windows Terminal fragment from part B, then runs `wt.exe -p "Umbra · <name>"` | B decides what goes in it |

A contract change comes with this: umbra-setup has to tell its caller "stage 1 done, restart needed" through an exit code or a status file. When `UM_DRIVER=ps1` is set, it skips its own terminate, because the driver does it.

### Gates

- **G-A1:** an ADR (WSL entry point on Windows) plus the contract change, approved by the operator.
- **G-A2:** a POC of `install.ps1` against a scratch distro, with the evidence from A1–A5.
- **G-A3:** a real run on a clean Windows user, with the screens captured.

## B. The terminal theme

### Problem

umbra-setup now paints its own background in every cell (`3bd9a44`). The terminal around it, and the shell after the install, keep the user's own color scheme. Two things follow:

- On a light Windows Terminal scheme, the shell's prompt and tools, all drawn in Umbra's dark-tuned colors, are hard to read.
- Nothing ever switches the terminal to Umbra.

### Proposed

1. **Schemes from tokens.** Generate the Windows Terminal color schemes "Umbra Void", "Umbra" and "Umbra Lux" from the token source that already feeds `internal/theme/tokens_gen.go`. The 16 ANSI slots come from ux-spec §5.2's slot map. This is a generated file and is never edited by hand.
2. **Windows Terminal fragment.** From inside WSL, write `%LOCALAPPDATA%\Microsoft\Windows Terminal\Fragments\Umbra\umbra.json`. The path is found through `cmd.exe /c echo %LOCALAPPDATA%` and `wslpath`. The fragment holds:
   - the schemes;
   - an "Umbra · <distro>" profile with the chosen variant and the font from `brand/README.md`.

   It is written only when the theme component is selected, and it is removed on uninstall. Whether a fragment can change the auto-generated WSL profile in place or has to add its own profile: `verify` in the Windows Terminal fragment docs.
3. **Detect light and dark at boot.** Query the terminal's background with OSC 11; Bubble Tea v2 has a background-color request and message (exact API: `verify`). On a light background the theme screen preselects `lux` and says why. An explicit `UM_THEME` always wins.
4. **Other terminals, one generator.** The same generator writes a Ghostty theme file and Termux's `colors.properties`. Omarchy already has `themes/omarchy/umbra`.
5. **Doctor.** Add a check that the fragment exists and names a scheme that exists.

### Gates

- **G-B1:** the generator and the scheme files, with a golden test on the generated JSON.
- **G-B2:** the fragment write and remove from WSL, tested against a fake `%LOCALAPPDATA%`.
- **G-B3:** a real Windows Terminal run on both a light and a dark default scheme, with screenshots.
- **G-B4:** light/dark detection, with a unit test on the message and a pty test with a fake OSC 11 reply.

## Decisions for the operator

These overlap with the direction questions:

1. Should a Windows-side script exist at all? PowerShell execution policy and signing come with it.
2. Should Umbra add its own Windows Terminal profile, or restyle the existing distro profile?
3. Should switching the terminal to Umbra be a component that is off by default, or part of the theme component?
