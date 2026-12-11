# 0042 · A Windows entry point: install.ps1 drives both stages

- Status: Accepted (G-A1, "approved: G-A1", 2026-11-06); amended by [0065](0065-windows-flow-c.md): `umbra.exe` now does the Windows side and the handoff, `install.ps1` downloads and runs `umbra setup`
- Date: 2026-11-06
- Relates to: [0037](0037-umbra-setup-tui.md), [0040](0040-phase-event-stream.md), direction M1 (`docs/plans/direction.md`), `docs/plans/setup-integration.md` part A

## Context

Direction Q8 and Q9 make PowerShell and Windows Terminal first-class: "it is part of Umbra." The hook is one command (Q2). On Windows today that one command is really five steps:

1. install a distro;
2. open it as root;
3. paste the one-liner;
4. after stage 1, `wsl.exe --terminate` (Enter on the restart screen does this since 0.3.2), then `wsl.exe -d <distro>`;
5. `umbra bootstrap resume`.

A terminate is needed, not an exit. Stage 1 writes `[boot] systemd=true` and `[user] default=<user>` to `/etc/wsl.conf`, and WSL applies `wsl.conf` only when the distro starts again (wsl-config docs: "applied on start up", "the 8 second rule").

## Facts checked (2026-11-06)

| Fact | Source |
|---|---|
| `--install [Distro] --no-launch/-n --name <Name> --location <Location> --web-download`, `--distribution/-d`, `--user/-u`, `--exec/-e`, `--cd`, `--terminate/-t`, `--manage <Distro> --set-default-user <Username>`, `--list --online` | `wsl.exe --help`, WSL 3.0.3.0 on this machine |
| Online names: `archlinux`, `Ubuntu-24.04`, `Ubuntu-26.04` | `wsl.exe --list --online`, 2026-11-06 |
| The first `wsl --install` (WSL not present yet) needs an administrator PowerShell | learn.microsoft.com/windows/wsl/install (updated 2026-06-02) |
| Windows PowerShell 5.1 here has execution policy `Restricted`; `"…" \| Invoke-Expression` still runs; PowerShell 7.6.9 has `RemoteSigned`; Pester 3.4.0 is present | `powershell.exe` and `pwsh.exe` on this machine |
| `Restricted` blocks every `.ps1` file, including `$PROFILE` | `about_Execution_Policies` (`verify`: link and quote at G-A2) |

## Decision

1. **`install.ps1`** lives at the bootstrapper root, next to `install.sh`. It runs as `irm <raw url>/install.ps1 | iex` in Windows PowerShell 5.1 or PowerShell 7. It is a thin driver: no install logic of its own, only `wsl.exe` calls.
2. **Steps:**
   - (a) **Check.** WSL and its version. If WSL is missing, say "run this in an administrator PowerShell: `wsl --install --no-distribution`" and stop, without elevating.
   - (b) **Distro.** Offer Arch or Ubuntu LTS, or an existing distro. Install with `wsl.exe --install <online-name> --no-launch --name <name>`.
   - (c) **Stage 1.** In the same terminal, run `wsl.exe -d <name> -u root --exec bash -lc '<fetch install.sh to a file>; UM_DRIVER=ps1 bash <file>'`. umbra-setup draws its screens there.
   - (d) **Restart.** On the restart exit code, `wsl.exe --terminate <name>`.
   - (e) **Stage 2.** `wsl.exe -d <name> --cd ~ --exec bash -lc 'umbra bootstrap resume'`. This runs as the new default user, on umbra-setup's run screen.
   - (f) **Optional.** The Windows Terminal part, decided in ADR 0043 (theme).
3. **Contract change in umbra-setup:**
   - With `UM_DRIVER=ps1`, the restart screen says "Enter: continue in PowerShell". umbra-setup exits with **code 10** (`restart needed`) and does not terminate the distro itself, because the driver does.
   - `q` on that screen exits 0: the driver stops and prints how to finish later.
   - Without `UM_DRIVER`, behavior stays as 0.3.2.
   - Code 10 is added to the documented exit codes.
4. **No policy change.** `install.ps1` never changes the execution policy. Anything that needs `$PROFILE` (the PowerShell prompt, ADR 0043) is opt-in and says why.
5. **Tests:**
   - Pester 3.4-compatible tests run through `powershell.exe` from WSL, with a fake `wsl.exe` on `PATH` that records its arguments.
   - A real gate drives a scratch distro, like `scripts/wsl-gate-setup.sh`, through `install.ps1` with `UM_PS1_DISTRO_NAME=umbra-test-…`.

## Consequences

- Windows users have one command: the PowerShell one. The bash one-liner stays for anyone already inside a distro.
- umbra-setup gains a driver mode and a new exit code (a contract test in `ux_test.go`).
- Ubuntu's first launch asks for a user (OOBE). With `--no-launch` plus `-u root --exec`, it does not run, and stage 1's account screen creates the user (G-A2, Ubuntu 24.04).
- A second public script needs signing or a checksum story. `irm | iex` cannot verify itself, so the README documents "download, check the sha256 of the release asset, run" as the careful path.

## Revisit when

- WSL changes `--install` or `--manage`.
- PowerShell is no longer first-class.

## Implementation

- Bootstrapper `fec6bf2`: `install.ps1`, umbra-setup driver mode, `test/ps1` (Pester 3.4, 9 cases), the `ps1` check in `verify.sh`.
- `install.ps1` runs wsl.exe as a statement and reads `$LASTEXITCODE`: assigning its output would capture stdout and take the console from umbra-setup.
- No double quotes in any wsl.exe argument: Windows PowerShell 5.1 drops them from a native command's arguments (seen in the G-A2 probe: `printf "\033…"` arrived without its quotes). Bootstrapper `a69c055`; a Pester case checks every call.
- It sets `WSL_UTF8=1` for `wsl.exe --list` and strips NULs as a fallback.
- `UM_PS1_STAGE1` replaces the `install.sh` fetch with another bash command (the gate's local build). `install.sh` only runs the pinned, checksum-locked release, and no release has driver mode before 0.4.0; the pin keeps no local override on purpose.

## G-A2 result (2026-11-06)

`scripts/wsl-gate-ps1.sh arch` and `… ubuntu`: 9 ok, 0 failed each. powershell.exe on a pty reads `install.ps1` and pipes it to `Invoke-Expression` (as `irm | iex` does); the scratch distro is installed by `wsl --install <name> --no-launch --name umbra-test-ps1-…`; the checks:

- (a)+(b) WSL checked; distro installed.
- (c) stage 1 draws on the same terminal through PowerShell and wsl.exe: account screen to the restart point; the restart screen says "continue in PowerShell".
- (d) exit code 10, then `wsl.exe --terminate`.
- (e) stage 2 as the new user on umbra-setup's run screen to done; `$LASTEXITCODE` 0.
- After: the default user is `umbra` and PID 1 is `systemd` (wsl.conf applied); the password never appears in the output.

Findings:
- **Ubuntu OOBE:** with `--no-launch` and `-u root --exec`, Ubuntu 24.04's first-launch user prompt never ran; the account screen created the user and `[user] default` took effect. No `--manage --set-default-user` fallback is needed.
- **ConPTY** (a Windows process started from WSL on a pty) asks for the cursor position (`ESC[6n`) at start and waits for the answer; Windows Terminal answers it. The gate's pty driver now answers too.
- Window titles arrive as OSC 0.

Not covered here (G-A3): the real `irm <url> | iex` over HTTPS, `install.sh`'s fetch of a release with driver mode, Windows Terminal as the terminal, PowerShell 7, a clean Windows user.

## Gates

- **G-A1:** this ADR and the contract change, approved: "approved: G-A1".
- **G-A2:** POC on a scratch distro, with Pester tests and evidence for steps (a)–(e). ✔ 2026-11-06 (above).
- **G-A3:** a real run on a clean Windows user, with screenshots. Unblocked by 0.4.0 (2026-11-06): `install.sh` now runs a pinned release with driver mode, so the gate can use the real `irm <url> | iex` path without `UM_PS1_STAGE1`.
