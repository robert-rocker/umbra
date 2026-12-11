# 0065 · Flow C: one PowerShell command takes Windows to a ready WSL distro

- Status: Accepted (setup v2 design approved: "Aprobado", 2026-12-09); S4 implemented, gate G-C1 open
- Date: 2026-12-10
- Design: [setup-v2-design.md](../plans/setup-v2-design.md) §7, D7
- Plan: [setup-v2-s4-plan.md](../plans/setup-v2-s4-plan.md)
- Amends: [0042](0042-windows-entry-point.md), [0043](0043-terminal-theme-integration.md)

## Context

[0042](0042-windows-entry-point.md) made `install.ps1` drive both stages: it installed a distro, opened it as root, ran the installer and then the Windows side. All of that lived in PowerShell, which cannot be tested on Linux and was written against Windows PowerShell 5.1's quirks (it drops double quotes in native arguments). Since the consolidation there is one binary ([0058](0058-one-binary-umbra.md)) and `umbra setup` runs a manifest in stages ([0062](0062-umbra-setup-manifest-and-stages.md)). Flow C of the setup v2 design asks that one PowerShell command take a person from a Windows machine to a ready WSL distro, with the same TUI as everywhere else.

## Decision

- **The handoff lives in `umbra.exe`, not in `install.ps1`.** `install.ps1` downloads and checks `umbra.exe` and `umbra-tui.exe` and runs `umbra setup`. Everything else is Go behind a Runner (`internal/providers.Runner`), so Linux tests cover it: `internal/wsl` (the `wsl.exe` client: status, installed and online distros, install, the handoff arguments), `internal/winsys` (elevation, RunOnce, the Nerd Font, the Windows Terminal fragment) and the Windows phases in `pkg/umbra/runtime/windows.go`. No Windows-only build tags; every path comes from an injected `%LOCALAPPDATA%`. `install.ps1` no longer writes the fragment or the font: decision 5 of [0043](0043-terminal-theme-integration.md) now belongs to `umbra.exe`.
- **Windows phases.** `wsl_enable` (the only elevated step: `wsl.exe --install --no-distribution`, one UAC prompt), `distro_install` (an installed distro of the chosen family is reused, never a second one installed: plain `Ubuntu` from `wsl --install` or any `Ubuntu-NN.04`, `FedoraLinux-NN`, `archlinux`; the first that `wsl --list --quiet` lists wins over the newest online one, so a person on an older LTS stays on it) and `terminal` (the font and the fragment). They are measured and reported but **are not part of the clock** (D7): the install-time target counts the Linux setup only.
- **Restart and resume.** When WSL needs a restart, the state is saved and a RunOnce value is registered under HKCU. Its command is `"<umbra.exe>" setup --resume --pause-on-exit`. Windows runs it in a console of its own at the next sign-in, so the resume is interactive: the TUI, then the handoff. That console closes when `umbra.exe` exits, so the hidden `--pause-on-exit` waits for Enter after any non-zero exit (a failed curl, `install.sh`, the manifest copy); it is not in `umbra setup -h`. If registering RunOnce fails, the saved state is kept and the person is told to restart and then run `umbra setup --resume` by hand. The TUI goes straight to the Running screen whenever a resume is pending, even without `--resume`, so a person who reruns by hand is never asked the questions again.
- **The manifest across the restart.** The absolute `--manifest` path is saved in `windows-setup.json` (`manifest.manifest_path`; `umbra-tui` gets it as `--windows-manifest`). On a resume without `--manifest`, the saved file is copied into the distro and passed on, so the Linux setup asks nothing again; if it is gone, the handoff goes on without it and says so. The password is never saved: for a manifest that creates its user, `umbra.exe` asks for it on the console with echo off and passes it on stdin with `--password-stdin`; with no console (`--json`), it says how to give it.
- **Stopping.** Ctrl+C or `q` during the Windows phases waits for them (UAC and `wsl.exe` cannot be stopped midway), shows the outcome and exits 130, so `umbra.exe` does not hand off; the state stays ready and the next `umbra setup` continues.
- **The handoff** runs `bash`, not `sh`, on `install.sh`: it is a bash script with `set -euo pipefail`, and dash would fail on it. The script reaches `wsl.exe --exec sh -c <script>` as one argument. No argument contains a double quote (Windows PowerShell 5.1 drops them), and a value with a single or double quote embedded in the script is refused with exit 2. The password never reaches an argument, the state file, an event or a log: on the unattended path it goes from `umbra.exe`'s stdin to the distro's `umbra setup --password-stdin` on stdin.
- **`--json` never opens the TUI.** It forces the unattended path, so it needs `--distro` or `--resume`; stdout is one JSON object (`windows`, `linux_exit`), with `linux_exit` null when a restart is pending (the restart line goes to stderr), and the distro's own output goes to stderr.
- **A declined UAC prompt** is recognized by its code, not its text: the PowerShell wrapper exits 1223 (ERROR_CANCELLED) when `Start-Process -Verb RunAs` is cancelled, on any Windows language; the English message stays a second check.
- **Exit codes of `umbra-tui` on Windows:** 0 hands off to the distro, 10 means a restart is pending, 1 is fatal, 130 means the person stopped (no handoff). A failed `terminal` phase is not fatal. After exit 0, `umbra.exe` reads the saved Windows state (`Distro`, `Ready`); a state that is not ready is exit 1 ("Windows setup did not finish").
- **The wsl.exe parsers** decode UTF-16LE (NUL bytes) or UTF-8, whichever arrives, and do not depend on localized headers: installed names come from `--list --quiet`, online rows are recognized by shape.
- **The font pin** is `manifests/windows-font.json` (not under `manifests/os/`: every file there loads as an OS manifest). Its `sha256` is empty until the operator pins it (G-C1); with no pin the engine checks nothing it cannot check, installs no font and falls back to Cascadia Mono.
- **No elevation beyond UAC for WSL; no execution-policy change; no write to Windows Terminal's `settings.json`.** Every other Windows write is per user (HKCU, `%LOCALAPPDATA%`) and removable.

## The unsigned state until SignPath

`umbra.exe` and `umbra-tui.exe` are unsigned until the SignPath signing is in place. What that means in practice: files that `Invoke-WebRequest` downloads carry no Mark of the Web, so SmartScreen does not prompt for them; Windows Defender may still scan them, and an unsigned binary may be flagged. This is a `verify` item at G-C1. Once signed, nothing in the flow changes.

## Consequences

- Nothing here ran on Windows. Every fact about `wsl.exe` that the plan did not state, and both PowerShell scripts, are `verify` at the operator gate G-C1 in the [runbook](../release/runbook.md#5-gate-g-c1-flow-c-on-a-windows-machine). The code depends on no more than the plan states.
- `scripts/e2e-wsl.ps1` runs flow C unattended for one distro and appends one JSON line per run to `docs/measurements/setup.jsonl` (its `-Results` default), which the operator commits. `-Name` is the name WSL gave the distro that `umbra.exe` installed (its online name), used to read the report and to unregister it; `umbra.exe` has no install-name flag.
- The old PowerShell-driven steps of 0042 are gone; its choice of one command and its `irm | iex` shape stay. Because `iex` runs `install.ps1` in the person's own session, it never calls `exit` (that closed the window with the restart line or the error on it): a non-zero `umbra.exe` exit throws and leaves `$LASTEXITCODE` set.
- `e2e-wsl.ps1 -Name` unregisters a distro only when this run installed it (`distro_install` is `ok`). On a pending restart it removes the RunOnce value, so the measured run stays unattended when the script is run again.

## Revisit when

- G-C1 shows a `wsl.exe` behaviour the parsers or the quoting did not expect.
- The binaries are signed, or SmartScreen starts prompting.
- A person needs to choose the installed distro's name.
