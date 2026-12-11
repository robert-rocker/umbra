# `umbra setup` S4: from PowerShell to a ready WSL distro · Implementation Plan

Superseded by ADR 0066 for the release, mirror and site parts.

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** One PowerShell command takes a Windows machine to a ready WSL distro: `install.ps1` installs `umbra.exe` and `umbra-tui.exe` and runs `umbra setup`. That command:
- enables WSL (with elevation, a restart and a resume after login);
- installs the chosen distro (Ubuntu, Fedora or Arch) without launching it;
- installs the Nerd Font and the Windows Terminal profile in the chosen theme;
- hands over, in the same console, to flow B inside the distro, as root, carrying the theme.

**Architecture:**
- The Windows logic is plain Go behind a `Runner`, so its tests run on Linux:
  - `internal/wsl` drives `wsl.exe`;
  - `internal/winsys` does elevation, RunOnce, the font and the Windows Terminal fragment.
- `pkg/umbra` gains the Windows types and two `Engine` methods. `pkg/umbra/runtime` implements them, with a state file for resume.
- `umbra-tui` shows Windows screens when the engine reports Windows. It writes the answers and runs the Windows phases.
- The handoff into the distro runs in `umbra.exe` after the TUI exits, because only a process that owns the console can give it to `wsl.exe`.
- Unattended: `umbra setup --distro … [--manifest <linux manifest>] [--password-stdin] [--json]`.
- `full`'s e2e limit becomes 200 s (the person's decision, 2026-12-10).

**Tech Stack:**
- Go: the root module stdlib only; the TUI module on Bubble Tea v2 and lipgloss v2.
- PowerShell 5.1/7 for `install.ps1` and the operator's e2e script.
- bash and POSIX sh inside the distro.

**Spec:** `docs/plans/setup-v2-design.md` §7 (flow C), D2, D3, D5, D6, D7, D12, D22, D28, §8 (Windows/WSL suite); ADR 0042 (the Windows entry point, which this flow amends) and ADR 0043 (the terminal fragment, the font, the `profiles.defaults` hint). Signing (§3, §11.4) is not done yet. The person chose to build S4 first; the binaries stay unsigned until SignPath.

## Global Constraints

- **A1–A3.**
  - A1: the root `go.mod` gets no `require`.
  - A2: `pkg/umbra` stays pure: types and interfaces only.
  - A3: `tui/` consumes only `pkg/umbra.Engine` and `pkg/umbra/runtime.NewEngine`.
- **Secrets.** The user's password never reaches an argument, the state file, an event, a log line or an error. On the unattended path it goes from `umbra.exe`'s stdin to the distro's `umbra setup --password-stdin` on stdin.
- **No silent security changes (ADR 0042 §4, ADR 0043).**
  - Never change the execution policy, and never write Windows Terminal's `settings.json`.
  - The only elevated step is `wsl.exe --install --no-distribution`, behind a UAC prompt.
  - Every other Windows write is per user (HKCU, `%LOCALAPPDATA%`) and removable.
- **Testable off Windows.** No Windows-only build tags in the new packages. Every OS call goes through a `Runner`, and every path is computed from an injected `%LOCALAPPDATA%`. `GOOS=windows go vet ./...` and `GOOS=windows go build ./...` (also in `tui/`) must pass.
- **The clock (D7).** The Windows phases are measured and reported, never part of the clock: `wsl_enable`, `distro_install` and `terminal`. The clock is the Linux report's, as in flow B.
- **WSL facts not checkable here** (exit codes of `wsl --status`, the online names, RunOnce running a console exe) are marked `verify` and checked at gate G-C1 on the operator's machine (Task 9). Code paths must not depend on more than this plan states.
- Commit subjects carry `[skip ci]`. Commits end with the session's two trailer lines. No model identifiers in code or docs.

## Review Focus

1. **WSL text output arrives in UTF-16LE (NUL bytes) on some builds even with `WSL_UTF8=1`.** Parsing must give the same distros either way (Task 2: `TestParseOnlineUTF16`).
2. **The person already has the chosen distro installed.** Offer it as "use existing"; never reinstall or unregister it (Task 2: `TestPickExistingDistro`; Task 4: `TestWindowsSetupUsesExistingDistro`).
3. **A restart is needed after enabling WSL, and the person logs in again.** RunOnce resumes with the saved answers, asks nothing again, and does not enable WSL twice. If WSL is still off after the restart, the person gets a clear message, not a loop (Task 4: `TestResumeAfterRestart`, `TestResumeWithWSLStillOffStops`).
4. **The UAC prompt is declined.** The run stops with "WSL was not enabled: the administrator prompt was declined", registers no RunOnce and saves the answers (Task 3: `TestElevateDeclined`; Task 4: `TestEnableDeclinedLeavesNoRunOnce`).
5. **An empty font pin, a failed font download, or a checksum mismatch.** The profile falls back to `Cascadia Mono`, the report says why, and the run goes on to the handoff (Task 3: `TestFontPinEmptyFallsBack`, `TestFontChecksumMismatch`).

---

### Task 1: full's limit is 200 s

**Files:** `cmd/umbra-e2e/main.go` (`defaultLimits`), `cmd/umbra-e2e/main_test.go` (`TestDefaultLimitsAreTheBaselines`), `docs/adr/0063-e2e-setup-suite.md`, `docs/plans/setup-v2-design.md` (§6.5 table and text; Status line), `docs/testing.md`, `CHANGELOG.md`.

- [ ] **Step 1:** In the test, change the expected full limit to `200` and the comment to: full is the person's decision (2026-12-10), not derived, because the rust and helm hosts were unreachable in the baseline's containers. Run `go test ./cmd/umbra-e2e -run DefaultLimits` and expect FAIL `full = 180, want 200`.
- [ ] **Step 2:** Set `defaultLimits` to `minimal=60,default=90,full=200`. Update the records:
  - the §6.5 row becomes `≤ 200 s (set by the person, 2026-12-10)`;
  - the design Status line becomes "S3 done; full's limit set to 200 s by the person";
  - ADR 0063 and testing.md say the same;
  - CHANGELOG gets one line.
- [ ] **Step 3:** `go test ./...` → PASS. Commit `feat(e2e): full's limit is 200 s [skip ci]`.

### Task 2: `internal/wsl`, the wsl.exe client

**Files:** Create `internal/wsl/wsl.go`, `internal/wsl/wsl_test.go`.

**Interfaces:**
- Consumes `providers.Runner` and `providers.InputRunner` (`internal/providers/providers.go:24`).
- Produces:
  ```go
  type Family string // "ubuntu", "fedora", "arch"
  type Online struct{ Name, Friendly string }           // a row of `wsl --list --online`
  type Installed struct{ Name string; Version int }     // a row of `wsl --list --verbose`
  type Client struct{ R providers.Runner }
  func (c Client) Enabled(ctx) bool                    // `wsl.exe --status` exits 0 (verify G-C1)
  func (c Client) Online(ctx) ([]Online, error)        // env WSL_UTF8=1, NULs stripped
  func (c Client) Installed(ctx) ([]Installed, error)
  func (c Client) Install(ctx, online string) error    // --install <online> --no-launch (name = online name)
  func (c Client) Terminate(ctx, name string) error
  func Pick(f Family, online []Online, installed []Installed) (online string, existing bool, ok bool)
  func HandoffArgs(name string, script string) []string // -d <name> -u root --cd ~ --exec sh -c <script>
  func ParseOnline(out string) []Online
  func ParseInstalled(out string) []Installed
  ```
  `Pick` rules:
  - ubuntu: the highest `Ubuntu-NN.04` with NN even (an LTS).
  - fedora: the highest `FedoraLinux-NN`.
  - arch: `archlinux`.
  - `existing` is true when that name is already installed.

  Online names checked 2026-11-06 (ADR 0042): `archlinux`, `Ubuntu-24.04`, `Ubuntu-26.04`. Fedora's name is `verify` G-C1.

- [ ] **Step 1: Tests**, each a table with real-shaped output:
  - `TestParseOnline`: header lines skipped; `NAME  FRIENDLY NAME` rows parsed.
  - `TestParseOnlineUTF16`: the same text as UTF-16LE bytes gives the same rows.
  - `TestParseInstalled`: the `*` default marker and the `VERSION` column.
  - `TestPick`: Ubuntu 26.04 is chosen over 24.04 and 25.10; FedoraLinux-43 over 42; an unknown family is not ok.
  - `TestPickExistingDistro`: an installed name returns `existing`.
  - `TestInstallArgs` (a fake runner records `wsl.exe --install Ubuntu-26.04 --no-launch`).
  - `TestHandoffArgsHaveNoDoubleQuotes`: no argument contains `"`, the ADR 0042 finding.
- [ ] **Step 2:** Run `go test ./internal/wsl` → FAIL (package missing). Implement. → PASS. Also run `GOOS=windows go vet ./internal/wsl`.
- [ ] **Step 3:** Commit `feat(wsl): a wsl.exe client: status, distros, install, handoff args [skip ci]`.

### Task 3: `internal/winsys`: elevation, RunOnce, the font, the terminal fragment

**Files:**
- Create `internal/winsys/{elevate,runonce,font,fragment}.go` with their tests.
- Create `manifests/os/windows-font.json`.
- Modify `manifests/embed.go` only if the new file is not already covered by an existing pattern.

**Interfaces:**
- Produces:
  ```go
  var ErrDeclined = errors.New("the administrator prompt was declined")
  func Elevate(ctx, r providers.Runner, exe string, args ...string) (exitCode int, err error)
  func RegisterRunOnce(ctx, r providers.Runner, command string) error // HKCU\Software\Microsoft\Windows\CurrentVersion\RunOnce, value "umbra"
  func ClearRunOnce(ctx, r providers.Runner) error                    // missing value is not an error
  type FontPin struct{ URL, SHA256 string; Files []string }           // manifests/os/windows-font.json
  type FontResult struct{ Face string; Installed bool; Reason string } // Face "JetBrainsMono Nerd Font" or "Cascadia Mono"
  func InstallFont(ctx, r providers.Runner, get func(url string) ([]byte, error), localAppData string, pin FontPin) FontResult
  func Fragment(distro string, variant umbra.ThemeVariant, face string) ([]byte, error)
  func WriteFragment(localAppData string, data []byte) (path string, err error) // ...\Microsoft\Windows Terminal\Fragments\Umbra\umbra.json
  func RemoveFragment(localAppData string) error
  func DefaultsHint(localAppData string) []string // names colorScheme/font set in profiles.defaults of each settings.json found (stable, Preview, unpackaged)
  ```
- `Elevate` runs `powershell.exe -NoProfile -NonInteractive -Command Start-Process -FilePath <exe> -ArgumentList <args> -Verb RunAs -Wait -PassThru | ForEach-Object { exit $_.ExitCode }`. Arguments are single-quoted PowerShell literals, with `'` doubled. A non-zero exit whose output contains `canceled by the user` maps to `ErrDeclined` (verify G-C1).
- Font, after ADR 0043 G-B2:
  - the four `Files` are copied from the zip to `%LOCALAPPDATA%\Microsoft\Windows\Fonts`;
  - each gets `reg.exe add HKCU\Software\Microsoft\Windows NT\CurrentVersion\Fonts /v "<name> (TrueType)" /t REG_SZ /d <full path> /f`, where `<name>` is the file name without `.ttf`;
  - stdlib `archive/zip`;
  - the SHA-256 is checked before anything is written.
- The pin file: `{"url": "https://github.com/ryanoasis/nerd-fonts/releases/download/v3.5.1/JetBrainsMono.zip", "sha256": "", "files": ["JetBrainsMonoNerdFont-Regular.ttf", "JetBrainsMonoNerdFont-Bold.ttf", "JetBrainsMonoNerdFont-Italic.ttf", "JetBrainsMonoNerdFont-BoldItalic.ttf"]}`. The sha256 stays empty: the agent environment cannot reach that release, so the operator pins it (Task 9). With it empty, `InstallFont` returns the fallback with `Reason: "the font is not pinned yet"`.
- `Fragment`:
  - The schemes come from `tokens.RenderWindowsTerminal` for all three variants.
  - One profile: `name` "Umbra · <distro>", `commandline` `wsl.exe -d <distro> --cd ~`, `colorScheme` the variant's scheme name, and `font.face` the face given.

- [ ] **Step 1: Tests**
  - `TestElevateArgs`: the exact `powershell.exe` argv, with a `'` in an argument doubled.
  - `TestElevateDeclined`: a fake runner returns an error whose output holds `canceled by the user` → `ErrDeclined`.
  - `TestRunOnceArgs` and `TestClearRunOnceMissingIsNotAnError`.
  - `TestFontInstallsFourFiles`: a fake `get` serves a zip built in the test; four files land in a temp dir; four `reg.exe add` calls.
  - `TestFontPinEmptyFallsBack`.
  - `TestFontChecksumMismatch`: Cascadia Mono, nothing written.
  - `TestFontDownloadFails`.
  - `TestFragmentGolden`, against `internal/winsys/testdata/wt-fragment.json`: three schemes equal to `themes/terminals/windows-terminal/*.json`, one profile.
  - `TestWriteAndRemoveFragment`.
  - `TestDefaultsHint`: a settings.json whose `profiles.defaults` has `colorScheme` and `font.face` gives two named lines; a settings.json with comments or a trailing comma (WT allows them) does not crash and gives no line.
- [ ] **Step 2:** FAIL → implement → PASS; `GOOS=windows go vet ./internal/winsys`.
- [ ] **Step 3:** Commit `feat(winsys): elevation, RunOnce, the Nerd Font and the Windows Terminal fragment [skip ci]`.

### Task 4: the engine's Windows phases, with state and resume

**Files:**
- Modify `pkg/umbra/types.go` (types and two `Engine` methods).
- Create `pkg/umbra/runtime/windows.go` and `windows_test.go`.
- Update every `Engine` fake in `tui/` and `cmd/` so they still compile.

**Interfaces:**
- Consumes Tasks 2 and 3.
- Produces, in `pkg/umbra`:
  ```go
  type DistroOption struct{ Family, Online string; Existing bool; Label string }
  type WindowsState struct{ WSLEnabled bool; Distros []DistroOption; Theme ThemeVariant; Resuming bool }
  type WindowsManifest struct{ Family string; Theme ThemeVariant; Terminal bool }      // Terminal: font + fragment, default true
  type WindowsPhase struct{ Name string; Status string; Seconds float64; Message string } // wsl_enable, distro_install, terminal
  type WindowsReport struct{ Phases []WindowsPhase; RestartNeeded bool; Distro string; Font string; Hints []string }
  // Engine:
  WindowsState() (WindowsState, error)
  WindowsSetup(m WindowsManifest, emit EventHandler) (WindowsReport, error)
  ```
- Runtime behaviour, in order. The state file `<state dir>/windows-setup.json` holds the manifest, the phases done, and `pending_restart`; never a secret.
  1. WSL off:
     - `Elevate(wsl.exe --install --no-distribution)`;
     - on success, `RegisterRunOnce("<umbra.exe> setup --resume")`, save the state, and return `RestartNeeded: true`;
     - on `ErrDeclined`, return the error `WSL was not enabled: the administrator prompt was declined`, save the answers, and register nothing.
  2. On a resume (the state has `pending_restart`):
     - `ClearRunOnce` first;
     - if WSL is still off, the error is `WSL is still off after the restart: run "wsl --install --no-distribution" in an administrator PowerShell, then "umbra setup --resume"`, and nothing is retried.
  3. Distro: `Pick`; when `existing`, skip the install (phase `skipped`, "already installed"), else `Install`.
  4. Terminal (when `m.Terminal`):
     - `InstallFont`, then `WriteFragment` with the font's face;
     - the `DefaultsHint` lines go to `Hints`;
     - a failure here is reported, not fatal.
  - Each phase is timed and emitted as an `Event` (`Phase: "windows"`).
  - `WindowsState` on a non-Windows host returns an error `not Windows`, through the same `isWindows` seam the tests set.

- [ ] **Step 1: Tests**, with a fake runner and a temp `%LOCALAPPDATA%` and state dir:
  - `TestWindowsSetupFreshMachine`: WSL off → elevate → RunOnce → `RestartNeeded`; no distro install.
  - `TestResumeAfterRestart`: RunOnce cleared, no second elevate, the distro installed, the fragment written.
  - `TestResumeWithWSLStillOffStops`.
  - `TestEnableDeclinedLeavesNoRunOnce`.
  - `TestWindowsSetupUsesExistingDistro`.
  - `TestTerminalFailureIsNotFatal`.
  - `TestStateFileHasNoSecret`: the saved file has only the manifest's fields and the phases.
- [ ] **Step 2:** FAIL → implement → PASS; also `cd tui && go build ./... && go test ./...`.
- [ ] **Step 3:** Commit `feat(setup): the Windows phases: WSL, the distro, the terminal, with resume [skip ci]`.

### Task 5: the Linux side takes the carried theme

**Files:** `cmd/umbra/setup.go` (a `--theme` flag; add `theme` to `tuiPassthrough`), `cmd/umbra/setup_test.go`, `tui/cmd/umbra-tui/main.go`, `tui/internal/wizard/wizard.go`, and its test.

- `umbra setup --theme <variant>`:
  - unattended, it overrides the manifest's theme;
  - with the TUI, it is passed through, and the Theme screen opens with it selected (still shown, so the person can change it).
- An invalid variant exits 2 with `umbra setup: --theme: …`.
- [ ] **Step 1: Tests**
  - `TestSetupPassesThemeToTUI`.
  - `TestSetupThemeOverridesManifest`.
  - `TestSetupThemeInvalid`.
  - In `tui`: `TestThemePreselectedFromFlag`.
- [ ] **Step 2:** FAIL → implement → PASS (root and `tui/`).
- [ ] **Step 3:** Commit `feat(setup): --theme carries the theme into the Linux setup [skip ci]`.

### Task 6: `umbra setup` on Windows: the TUI, the handoff, the unattended path

**Files:** Create `cmd/umbra/setup_windows_flow.go` and `setup_windows_flow_test.go` (OS-agnostic code, behind an `isWindows` seam); modify `cmd/umbra/setup.go` to branch to it.

**Interfaces:**
- Consumes `Engine.WindowsState/WindowsSetup` (Task 4) and `wsl.HandoffArgs` (Task 2).
- Produces the flags `--distro ubuntu|fedora|arch`, `--no-terminal` and `--resume` (reusing the existing flag).
- On Windows, `--manifest` names the Linux manifest file, and `--password-stdin` and `--json` keep their meaning.
- Flow:
  1. **With a TTY and no `--distro`:**
     - exec `umbra-tui setup [--resume]` (Task 7);
     - exit code 10 means a restart is pending: print `Restart Windows; Umbra continues after you log in.` and exit 0;
     - exit 0 means continue to the handoff, reading the saved state.
  2. **Unattended:** `WindowsSetup` with the flags; `RestartNeeded` prints the same line and exits 0.
  3. **Handoff:** `wsl.exe` with `HandoffArgs(distro, script)`, stdio inherited, exit code propagated. The script, for a POSIX sh with no double quotes:
     ```
     set -e; f=$(mktemp); curl -fsSL '<install.sh url>' -o $f; UMBRA_VERSION='<umbra.exe version>' sh $f setup --theme '<variant>' [--manifest /root/umbra-manifest.json --password-stdin]
     ```
     - The `install.sh` URL is the README's raw URL. `UMBRA_REPO` and `UMBRA_RELEASE_URL` from the Windows environment are passed through as `env` assignments.
     - A dev build's version (`dev`) omits `UMBRA_VERSION`.
     - With `--manifest`, the file is first written to `/root/umbra-manifest.json` with a `wsl.exe … --exec sh -c 'cat > /root/umbra-manifest.json'` call, the file on its stdin. The password line then goes on the handoff's stdin.
  4. **`--json`:** print one object, `{"windows": <WindowsReport>, "linux_exit": <code>}`. The Linux report stays in the distro, where `e2e-wsl.ps1` reads it (Task 8).
- [ ] **Step 1: Tests**, with fakes for exec, the engine and the runner:
  - `TestWindowsSetupOpensTUIThenHandsOff`.
  - `TestTUIRestartPendingExitsZeroWithMessage`.
  - `TestUnattendedHandoffScript`: the exact script; no `"` in any argument; the version pinned.
  - `TestManifestCopiedBeforeHandoff`.
  - `TestPasswordOnlyOnStdin`: the password appears in no recorded argument, only in the handoff's stdin.
  - `TestDevBuildOmitsVersion`.
  - `TestLinuxExitCodePropagates`.
- [ ] **Step 2:** FAIL → implement → PASS; `GOOS=windows go build ./cmd/umbra`.
- [ ] **Step 3:** Commit `feat(setup): umbra setup on Windows hands over to the distro [skip ci]`.

### Task 7: the TUI's Windows screens

**Files:**
- Modify `tui/internal/wizard/{wizard.go,screens.go,run.go}` and the tests.
- Create `tui/internal/wizard/logos/{ubuntu,fedora,arch}.txt` and `tui/internal/wizard/logos/LICENSE-fastfetch`.

- **Screens when `Detect()` reports Windows:** WSL → Distro → Theme → Terminal → Review → Running → Done. On `--resume` with a saved state, they go straight to Running.
  - **WSL:** shown only when WSL is off. It says that enabling WSL asks for administrator rights and a restart, and that Umbra continues after login.
  - **Distro:** three cards, each with its fastfetch logo in the distro's colour and one line ("Ubuntu LTS: the most common", "Fedora: recent and upstream", "Arch: rolling, minimal"). An existing distro is marked "installed: use it".
  - **Terminal:** the font and Windows Terminal profile, on by default.
  - **Done:**
    - exits 0 to hand off;
    - exits 10 when `RestartNeeded`;
    - shows the font result and `Hints`, with the ADR 0043 "Tell the user only" wording.
- **Logos:**
  - copy `$SCRATCH/s4/logo-{ubuntu,fedora,arch}.txt` (fastfetch 2.72.0 output, ANSI escapes stripped, trailing spaces trimmed) and `…/s4/fastfetch-LICENSE` (MIT);
  - embed them with `embed`;
  - colours: ubuntu `#E95420`, fedora `#51A2DA`, arch `#1793D1`.
- [ ] **Step 1: Tests** (the wizard's existing screen-driving style):
  - `TestWindowsScreensOrder`.
  - `TestWSLScreenOnlyWhenOff`.
  - `TestDistroScreenMarksExisting`.
  - `TestDoneExitCodeRestart`.
  - `TestResumeSkipsQuestions`.
  - `TestLogosEmbedded` (three non-empty logos and the license).
- [ ] **Step 2:** FAIL → implement → PASS (`cd tui && go test ./...`); `GOOS=windows go build ./...` in `tui/`.
- [ ] **Step 3:** Commit `feat(tui): the Windows screens: WSL, the distro picker, the terminal [skip ci]`.

### Task 8: `install.ps1` and the operator's WSL e2e script

**Files:** `install.ps1`; create `scripts/e2e-wsl.ps1`; `mirror/public.txt` (add `scripts/e2e-wsl.ps1` only if `scripts/` files are listed one by one there; read the file); `scripts/test-mirror.sh` (the ASCII and no-BOM check also covers the new script).

- **`install.ps1`:**
  - Also fetches and verifies `umbra-tui_windows_<arch>.zip` (the same checksum loop), unless `UMBRA_NO_TUI=1`, and copies `umbra-tui.exe` next to `umbra.exe`.
  - With no arguments it runs `umbra setup`, not `plan`.
  - It stays ASCII with no BOM, never changes the execution policy, and gets a comment naming the flow.
- **`scripts/e2e-wsl.ps1 -Dist <dir> -Distro <family> -Manifest <file> [-Name <scratch distro name>]`:**
  - it is for the operator's machine;
  - it runs `umbra.exe setup --distro … --manifest … --password-stdin --json` with a generated password on stdin;
  - it reads the Linux report with `wsl.exe -d <name> -u <user> --exec cat <report path>`;
  - it appends one JSON line in `setup.jsonl`'s format with `"runtime": "wsl"` and the Windows phases under `"windows"`;
  - it unregisters the scratch distro only when `-Name` was given, and it prints the command before running it.
- [ ] **Step 1:** Extend `scripts/test-mirror.sh` and its tests so that both `.ps1` files are checked for ASCII and no BOM. In bash, add a static check that `install.ps1` contains `umbra-tui_windows_` and `setup`, and no longer runs `plan` by default. FAIL → change → PASS.
- [ ] **Step 2:** Commit `feat(install): install.ps1 installs umbra-tui and runs setup; the WSL e2e script [skip ci]`.

### Task 9: records and the operator gate

**Files:**
- Create `docs/adr/0065-windows-flow-c.md`.
- Modify `docs/adr/0042-windows-entry-point.md` (Status: amended by 0065) and `docs/adr/0043-terminal-theme-integration.md` (decision 5 is now done by `umbra.exe`; amended by 0065).
- Modify `docs/plans/setup-v2-design.md` (Status: S4 implemented, gate G-C1 open), `docs/testing.md` (the WSL suite), `docs/release/runbook.md` (the operator gate and the font pin), `README.md` (the Windows one-liner now ends in setup), `CHANGELOG.md`.

- **ADR 0065:**
  - The decisions of Tasks 2–8 and why the handoff lives in `umbra.exe`.
  - The unsigned state until SignPath, and what it means. Files that `Invoke-WebRequest` downloads carry no Mark of the Web, so SmartScreen does not prompt; Defender may still scan. This is `verify` at G-C1.
- **Runbook "G-C1", the operator's machine:**
  1. Pin the font: download the zip, `Get-FileHash`, fill `manifests/os/windows-font.json`, commit.
  2. Check the `verify` facts:
     - `wsl --status` exit codes with WSL on and off;
     - Fedora's online name;
     - the UAC-declined output;
     - RunOnce opening a console for `umbra.exe`.
  3. Run `scripts/e2e-wsl.ps1` for each distro on a scratch name; commit the JSON lines.
  4. Screenshot the distro picker and the Windows Terminal profile.
- [ ] **Step 1:** Write the records. Run `scripts/verify.sh` → PASS.
- [ ] **Step 2:** Commit `docs(setup): flow C recorded: ADR 0065, the operator gate G-C1 [skip ci]`.
