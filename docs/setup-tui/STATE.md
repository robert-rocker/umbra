# setup-tui · STATE

Run state for `umbra-setup`, the bootstrapper's TUI ([ux-spec](ux-spec.md), ADRs [0037](../adr/0037-umbra-setup-tui.md)–[0040](../adr/0040-phase-event-stream.md)). Gates are `G0, G1, …`.

| Gate | Status | Date | Commit |
|---|---|---|---|
| G0 Direction (mockup, decisions D1–D6) | ANSWERED | 2026-11-04 | — |
| G1 Spec and ADRs (plan) | APPROVED | 2026-11-04 | `docs(setup-tui): ux spec and ADRs 0037-0040` |
| G2 Contracts without UI | PASS | 2026-11-04 | bootstrapper `1464427 feat(setup): component catalog, phase events and Go contracts`; root `feat(setup-tui): contracts without UI` |
| G3 TUI skeleton | PASS | 2026-11-05 | bootstrapper `d4db2ca feat(setup): umbra-setup TUI skeleton` (+ `chore(setup): drop a committed pyc`); root `7ea9826 feat(setup-tui): TUI skeleton` |
| G4 Run and Done | PASS; real-install tier done in G5 | 2026-11-05 | bootstrapper `fe314b4 feat(setup): run, done, restart and failed`; root `d5efdee feat(setup-tui): run and done` |
| G5 Release | PASS; the release itself is the operator's ([release.md](release.md)) | 2026-11-05 | bootstrapper `8e58a17 feat(setup): release, verified fetch, account, real WSL gate`; root `feat(setup-tui): release and real WSL gates` |

## G0 · Operator answers (verbatim)

The direction was shown as a mockup (in the operator's private notes), with a recommendation for each decision.

| # | Question (short) | Answer (verbatim) |
|---|---|---|
| D1 | Where the code lives | "Correcto. Convirtamos Umbra en un ecosistema completo, similar a [mirador](https://github.com/jchultarsky/mirador), integrando muchas más herramientas, pero umbra-setup se convierte en nuestro punto de inicio para nuevos usuarios" |
| D2 | How the binary reaches a new machine | "Si, un release fijo con sha256. Sigamos estándares de seguridad que otras TUI profesionales utilizan" |
| D3 | Scope: selector only, or also phases and doctor | "Es correcto, ejecutemos por fases" |
| D4 | Cyberpunk intensity vs. brand rules | "Apeguemonos a branding" |
| D5 | Per-component detail data | "Es correcto. Esto nos permitirá facilitar migraciones a Rust" |
| D6 | Name and languages | "umbra-setup, idiomas inglés español" |

Follow-up, asked with `AskUserQuestion` (1 round, 4 questions):

| # | Question (short) | Answer (verbatim) |
|---|---|---|
| E1 | What of mirador the ecosystem takes | "Catálogo ahora, dashboard después (Recommended)" |
| E2 | Verification level in `install.sh` | "sha256 fijado + firma si hay tool (Recommended)" |
| E3 | Role of `umbra-setup` after the first install | "Gestor re-ejecutable (Recommended)" |
| E4 | gum when `umbra-setup` arrives | "Respaldo durante una versión (Recommended)" |

## G2 · Evidence (2026-11-04)

| Check | Before | After | Command |
|---|---|---|---|
| Selector output vs. the hard-coded selector | golden captured from unchanged code (152 lines, 5 platforms) | byte-identical | `bash env/wsl/tests/selector_dump.sh \| diff env/wsl/tests/golden/selector.txt -` |
| Golden catches a change | — | a changed label fails | `unit_catalog.sh` |
| Catalog rows valid | — | ok; a wrong script name fails | `unit_catalog.sh`: 3 ok, 0 failed |
| Event stream (ADR 0040) | 2 ok, 9 failed (helpers missing) | 11 ok, 0 failed | `bash env/wsl/tests/unit_events.sh` |
| Existing suites | unit_install 20 ok | unchanged: unit_install 20 ok; guards, phase, wsl_detect, flags pass | `bash env/wsl/tests/unit_*.sh` |
| C1, C2 in Go against bash | — | items, defaults (5 platforms × desktop × access) and expansions equal | `go test ./internal/catalog ./internal/plan` |
| C3 across languages | — | every line bash writes parses, fields equal | `go test ./internal/events` |
| C2 literal test | flagged `desktop` (catalog.go) and `k8s` (plan.go) | pass after the rename and one named exception | `go test ./internal/archtest` |
| C4 | — | `--check` exit 0; a tampered stop is caught by `--drift` and `--check` (exit 1); `um`'s file unchanged | `python3 -I themes/generate.py --check / --drift` |
| Whole repo | 21 stages PASS | 22 stages PASS (new `bootstrapper:go`) | `scripts/verify.sh` |

Not verified: the CI run with `actions/setup-go@v5` (nothing pushed; the action and its `go-version-file` input are from memory: `verify`).

## G3 · Evidence (2026-11-05)

| Check | Result | Command |
|---|---|---|
| Charm versions equal `um`'s | bubbletea v2.1.1, lipgloss v2.0.6, x/ansi v0.11.9 | `go list -m …` |
| Theme, i18n, sys | pass (profiles, variants, NO_COLOR, ANSI-16 SGR 31, gradient corners, en/es keys equal, every key used and known) | `go test ./internal/theme ./internal/i18n ./internal/sys` |
| Flow and contract C5/C6 | keys through every screen give exactly `plan.Args` of the same picks; back, cancel, empty selection, live re-theme, too small and resize, unsupported platform | `go test ./internal/app` |
| Every view is W×H | 80×24 and 120×32, every screen | `TestEveryViewIsExactlyTheTerminalSize` |
| Goldens | 55 files: 5 screens × 3 variants × 3 profiles, es, 120×32 | `go test ./internal/app` (`-update` rewrites) |
| Proportion §6.4 | first measure failed (12–29% of drawn cells); after the lone-panel change 0.2–5.1% of the screen | `go test ./internal/app -run TestAccentShare -v` |
| Elm rules E2–E4 | 10 packages without I/O imports or clock reads; no package state but literal tables | `go test ./internal/archtest` |
| PTY, real binary | 15 ok, 0 failed: defaults, work + untick + void, `install.sh --dry-run` agrees with the printed command, OSC 11 set and reset, cancel 130, 70×20, no TTY 2, NO_COLOR, es, ANSI-16 | `python3 -I test/pty/test_setup.py` |
| Whole repo | 22 stages PASS (`bootstrapper:go` now also builds and runs the PTY flows) | `scripts/verify.sh` |

Not verified: how it looks in Windows Terminal, Ghostty and Termux (manual checklist); CI.

## G4 · Evidence (2026-11-05)

| Check | Result | Command |
|---|---|---|
| Phase end and stop in bash | written first: 4 then 1 failing; now 19 ok (start/ok, start/skip, exit N → fail, one event per gate, stop file → exit 130 with no start) | `bash env/wsl/tests/unit_events.sh` |
| Stage 1 runner events | written first, failing; now PA start/ok, PB start/fail, PC never starts | `bash env/wsl/tests/unit_phase.sh` |
| chezmoi gives each script its id | `base .chezmoi.sourceFile` in an included template = `run_onchange_before_30-demo.sh` (chezmoi v2.74.0), then the 14 real scripts render the 14 catalog ids | `chezmoi apply --dry-run --verbose --include=scripts` (sandbox config) |
| Real chezmoi, nothing selected | 14 phases start → skip, summary start → ok; sandbox HOME and destination | `chezmoi apply --no-tty --force` with `UM_EVENTS` |
| Real chezmoi, stop file present | "Stopped before run_onchange_before_10-packages.sh", chezmoi exit 1, 0 phase events | same, with `UM_STOP` |
| Model lifecycle | success through the doctor, failure with message and log tail, stop (ask, cancel, confirm, stop file, 130), sudo once (fail stays on review), root → restart point, re-run from stored chezmoi data (installed cannot be unticked, UM_THEME wins), boot waits for pending facts | `go test ./internal/app` |
| Goldens | 55 + 5 run screens (run, stop question, done, failed, restart); accent ≤ 10% on each | `go test ./internal/app` |
| PTY with a fake install.sh, doctor and sudo | 19 ok, 0 failed: sudo `-n true` then `-v` once with the password typed on the terminal; install.sh got exactly the Review flags; log has install.sh's and the doctor's output; events file; failing gate → failed screen, exit 1; ctrl+c, y → the running phase ends, the next never starts, exit 130; re-run shows installed; stdin is not a TTY and `GIT_TERMINAL_PROMPT=0` in the child | `python3 -I test/pty/test_setup.py` |
| Whole repo | 22 stages PASS | `scripts/verify.sh` |

Found by the tests and fixed: a SIGINT stop raced with the next phase (now the stop file); the PTY flows read the operator's real chezmoi data (now isolated); scripts without a gate left phases open (now the EXIT trap and `phase_skip`).

Not verified: a real install through `umbra-setup` (packages, sudo, network). There is no Docker on this machine, and the real-WSL tier (`scripts/wsl-test-distro.sh`, ADR 0024) creates distros on the Windows host, which needs the operator's go-ahead. Also not verified: `sudo -n -v` every 60 s on a run longer than the sudo timeout, and how it looks in real terminals.

## G5 · Evidence (2026-11-05)

| Check | Result | Command |
|---|---|---|
| Action pins | every action in `release.yml` and `setup-go` in `ci.yml` pinned by commit SHA, resolved from its tag; `attest-build-provenance` v4.2.2 matches the SHA in GoReleaser's supply-chain example | `git ls-remote https://github.com/<action> refs/tags/<tag>^{}` |
| Verified fetch (bash) | written first: 0 of 14; now 14 ok: no pin or no line → gum (1); pinned and matching → path; tampered archive, cosign failure, signed checksums disagreeing, attestation failure → stop (2); missing cosign and gh said; installed to `~/.local/bin`, a foreign one kept | `bash env/wsl/tests/unit_setup_fetch.sh` (fake release built from the real binary, file://) |
| install.sh end to end | PTY 25 ok: a pinned release is fetched, checked, installed and opened (H1); a tampered one stops with exit 1, no TUI, no gum (H2); no release → "using the gum menu" (H3); a bare `umbra-setup` finds `~/.local/share/umbra/bootstrapper` (H4); a flow driven only by window titles (H5) | `python3 -I test/pty/test_setup.py` |
| Account (root) | name and password validated, password masked and never drawn, `--user` in the args and on Review, the password reaches the child only as a 0600 file in a 0700 dir that is gone after the run | `go test ./internal/app ./internal/effects` |
| Real WSL, Ubuntu 26.04 | 4 ok: a real install of packages, shell and prompt through umbra-setup, the sudo-rs password typed on its terminal, the doctor, exit 0; a re-run opens with the stored selection (3/9) and passes | `scripts/wsl-gate-setup.sh ubuntu` (distro `umbra-test-ubuntu-52a3`, dropped) |
| Real WSL, Arch | root: the account screen, stage 1 through umbra-setup, the restart point, exit 0, no password in the output; then `umbra bootstrap resume` passes; then a re-run as the new user (sudo password, doctor) passes | `scripts/wsl-gate-setup.sh arch` (distro `umbra-test-arch-38e1`, dropped) |
| Whole repo | 23 stages PASS (new `bootstrapper:setup-fetch`) | `scripts/verify.sh` |

Found by the real gates and fixed (each with a test that failed first where it is code):
- The doctor ran without the selection and checked components nobody chose ("kubectl not installed"). Now it gets `plan.DoctorEnv`; the fake doctor asserts it.
- As root, stage 1 had no terminal to ask for the user and password. Now the account screen.
- After the push (operator's run of `verify.sh`): `unit_setup_fetch.sh` 9 ok, 5 failed and PTY 23 ok, 2 failed on a machine with `cosign` in `/usr/bin`. The tests put their fakes first on PATH but kept `/usr/bin`, so the real cosign rejected the fake release's bundle and `fetch_setup` stopped (2), which is the intended behavior. The tests now run with a PATH of every command except cosign and gh; 14 ok and 25 ok with the real cosign present. CI had passed (no cosign on the runner).
- In the test harness only: the screen emulator ignored CSI d; sudo-rs prompts `[sudo: authenticate] Password:`; text arrives in pieces. Now the driver follows CSI d, matches "assword" and waits on window titles.

Not verified: the release workflow and `.goreleaser.yaml` (nothing was tagged or pushed; GoReleaser is not installed here), `cosign verify-blob` and `gh attestation verify` against a real release (faked in tests), how it looks in Windows Terminal, Ghostty and Termux, and the 60 s sudo refresh on a run longer than the sudo timeout.

## Release 0.3.0 and gum removal · Evidence (2026-11-05)

Operator: "Hagamos el relese y Pin a la v0.3.0, y removamos el gum menu." The tag `v0.3.0` (bootstrapper `8de69a0`) and its release run were already there.

| Check | Result | Command |
|---|---|---|
| Release run | `release` workflow on `v0.3.0`: success; assets: two archives, source, `checksums.txt`, `checksums.txt.sigstore.json`, three SBOMs | `gh run list`, `gh release view v0.3.0` |
| Release by hand | `sha256sum --check`: both archives OK; `cosign verify-blob` (identity: release.yml at `refs/tags/v0.3.0`): Verified OK; `gh attestation verify`: rc 0 for both archives; the binary prints `umbra-setup 0.3.0 (Umbra bootstrapper)` | README "Verify umbra-setup" |
| Pin | `UM_SETUP_VERSION` defaults to 0.3.0; both archives' sha256 from the verified `checksums.txt` in `checksums.sha256`; a real `fetch_setup` from GitHub with cosign and gh present returns the 0.3.0 binary | `unit_setup_fetch.sh` "the default pin is 0.3.0"; `fetch_setup` by hand |
| gum removed | `fetch_gum`, `select_with_gum`, `UM_GUM_VERSION`, `--fetch-gum` and the gum sha256 lines gone; `UM_GUM_DIR` is now `UM_SETUP_DIR`; without a verified umbra-setup in a terminal, `install.sh` stops (exit 1) and names `--yes --profile --components`; `--dry-run` in a terminal uses the defaults | tests written first: fetch 3 ok / 13 failed, install 19 ok / 1 failed; now fetch 16 ok, install 20 ok, PTY 25 ok (H3 rewritten) |
| Whole repo | 23 stages PASS | `scripts/verify.sh` |

Not verified: the container `selector` scenario (no Docker here; its gum steps were removed), the one-liner piped from `main` on a fresh distro after the push.

## Logo motion and stage 2 in umbra-setup · Evidence (2026-11-05)

Operator: "el logo de Umbra se queda estático. No hay animaciones" and "Umbra bootstrap resume muestra logs e instalaciones de pacman como la versión anterior. No retornas al menú dinámico". Choices: "Corona sweep (Recommended)", "Stage 1 copies it (Recommended)".

| Check | Result | Command |
|---|---|---|
| Tests first | Go: `motion_test.go` did not build (no Shine, ShineTick, Resuming, ResumeFrom); bash: `unit_resume.sh` 6 ok, 3 failed | `go test ./internal/app`, `bash env/wsl/tests/unit_resume.sh` |
| Corona sweep | sweep moves on boot and on Run's header, the text stays the same, rest frame = the still goldens (61 unchanged), off off-screen and with NoMotion; PTY M1: `38;2;255;200;87` reaches the terminal with motion on, never with `UM_REDUCED_MOTION=1` | `go test ./...`, `python3 -I test/pty/test_setup.py` |
| Resume in the TUI | the staged selection runs without Profile…Review, sudo at most once, finish.sh's `doctor` phase is the doctor row (no second doctor), Failed names `umbra bootstrap resume`; PTY R1 with the fake stage 2; wrapper: terminal → `umbra-setup --resume --env-dir <staged>`, `--plain`/no terminal/foreign or no binary → bootstrap.sh; stage 1 copies only our binary, never over a foreign one | `unit_resume.sh` 11 ok; PTY 30 ok |
| Whole repo | 23 stages PASS | `scripts/verify.sh` |
| Real WSL, Arch | after the fix below: 7 ok, 0 failed. Root: account, stage 1 through umbra-setup, restart point, password never drawn; resume: stage 1 left the verified umbra-setup in `~/.local/bin`, `umbra bootstrap resume` in a pty ran stage 2 on the run screen to Done with finish.sh's doctor row, exit 0; re-run: stored selection (3/9), passes | `scripts/wsl-gate-setup.sh arch` (distro `umbra-test-arch-5e4d`, dropped) |

Found by the real Arch gate (first run, distro `umbra-test-arch-48a0`, dropped): stage 2 reached Done (15 of 15 phases, doctor passed), then umbra-setup died on the Enter with `read /dev/stdin: input/output error`. The doctor in `finish.sh` runs `zsh -lic` (03_shell, 12_fastfetch); in the child's own process group it took the terminal's foreground, and umbra-setup, the session leader, was left in an orphaned background group. In a normal install the doctor runs in umbra-setup's group, so earlier gates passed. `finish.sh` now runs the doctor with `setsid -w` (no controlling terminal); `unit_resume.sh` checks it under a real pty (failed first, 10 ok / 1 failed; now 11 ok).

Found on the way: `script(1)` in the new test read stdin and swallowed the submodule list of the umbrella's `verify.sh` loop (ai and the theme were skipped, still exit 0). The test now gives it `/dev/null`; hardening the loop itself is a separate, proposed task.

Not verified: how the sweep looks in Windows Terminal, Ghostty and Termux.

## Release 0.3.1 · Evidence (2026-11-05)

Operator: "Haz push y publica/fija el nuevo tag". Tag `v0.3.1` (annotated, "Release version 0.3.1") on bootstrapper `de6117d`.

| Check | Result | Command |
|---|---|---|
| Release run | `release` on `v0.3.1`: success (1m31s); `ci` on the tag and on main: success; same assets as 0.3.0 | `gh run list`, `gh release view v0.3.1` |
| Release by hand | `sha256sum --check`: both archives OK; `cosign verify-blob` (release.yml at `refs/tags/v0.3.1`): Verified OK; `gh attestation verify`: rc 0 for amd64 and arm64; the binary prints `umbra-setup 0.3.1 (Umbra bootstrapper)` and knows `--resume` | README "Verify umbra-setup" |
| Pin | `UM_SETUP_VERSION` defaults to 0.3.1; the 0.3.0 lines in `checksums.sha256` replaced by 0.3.1's; the test was moved to 0.3.1 first (14 ok, 2 failed), now 16 ok; a real `fetch_setup` from GitHub returns the 0.3.1 binary | `unit_setup_fetch.sh`, `fetch_setup` by hand |

## UX round · Evidence (2026-11-05)

Operator: account cursor, the ADR 0007 note, run order, leaving WSL, void on a light terminal. Bootstrapper `3bd9a44`, released as 0.3.2 (below).

| Check | Result | Command |
|---|---|---|
| Tests first | `ux_test.go` (6 tests) and `TestLeaveWSLTerminatesTheDistro` failed before the change (no symbols, then 4 failures: bar drawn, stage 1 listed chezmoi scripts, retire-links at the end, no leave key) | `go test ./internal/...` |
| After | all Go packages pass; goldens `run_account` (no bar) and `run_restart` (footer "enter leave WSL · q stay in the distro") reviewed and updated; bootstrapper `verify.sh` 6/6 with the pty flows | `scripts/verify.sh` |

Not verified: the real cursor and the painted background in Windows Terminal (light and dark schemes); the Account cursor in a pty (needs root).

## Release 0.3.2 · Evidence (2026-11-05)

Operator: "Push and release". Tag `v0.3.2` (annotated) on bootstrapper `e709397`.

| Check | Result | Command |
|---|---|---|
| Real WSL, Arch | 0 failed. The root run now presses enter on the restart screen: the distro was `Stopped` right after (umbra-setup's `wsl.exe --terminate`), the saved output shows the account and restart screens and never the password; resume as the new user ran stage 2 to Done; re-run passes | `scripts/wsl-gate-setup.sh arch` (distro `umbra-test-arch-6676`, dropped; the gate was changed for this in `e709397`) |
| Real WSL, Ubuntu | 4 ok, 0 failed: real install through umbra-setup, doctor passes, re-run from the stored selection | `scripts/wsl-gate-setup.sh ubuntu` (`umbra-test-ubuntu-0e67`, dropped) |
| Release run | `release` and `ci` on `v0.3.2`: success; `ci` on main: success | `gh run list` |
| Release by hand | `sha256sum --check`: all OK; `cosign verify-blob` (release.yml at `refs/tags/v0.3.2`): Verified OK; `gh attestation verify`: rc 0 for amd64 and arm64; the binary prints `umbra-setup 0.3.2 (Umbra bootstrapper)` | README "Verify umbra-setup" |
| Pin | test moved to 0.3.2 first (14 ok, 2 failed), then `UM_SETUP_VERSION` 0.3.2 and its two sha256 lines: 16 ok; a real `fetch_setup` from GitHub returns 0.3.2; bootstrapper `verify.sh` 6/6 | bootstrapper `6e955a5` |

## M1.1 and M1.2 · Evidence (2026-11-06)

Operator: "approved: G-A1, G-B1". Bootstrapper `fec6bf2` (install.ps1, driver mode), `d5fc33c` (fragment) and the stdin fix; not pushed.

| Check | Result | Command |
|---|---|---|
| Driver contract | `TestRestartUnderThePowerShellDriverExitsTen` failed first (no `Env.Driver`), then passes: enter → code 10, no `Leave`; q → 0 | `go test ./internal/app` |
| install.ps1 | Pester 3.4 on Windows PowerShell 5.1: 9 passed. With the restart code changed to 11 by hand, 2 failed; restored, 9 passed | `bootstrapper/test/ps1/run.sh` |
| Fragment | Schemes equal the generated files for umbra, void and lux; golden written once and pinned; unknown variant and empty distro rejected | `go test ./internal/theme` |
| Bootstrapper | `verify.sh` 7/7 (new `ps1` check) | `bootstrapper/scripts/verify.sh` |
| Umbrella | first run: 14 PASS, 0 FAIL, but ai and theme were missing: `powershell.exe` read the loop's stdin. Fixed in `bootstrapper` (stdin /dev/null); then 24/24 | `scripts/verify.sh` |
| Not verified | TTY through `irm \| iex` → `wsl.exe --exec` (G-A2, scratch distro); Ubuntu OOBE; font face; fragment write (G-B2) | — |

## G-A2 · Evidence (2026-11-06)

Operator: "Yes, run G-A2". Bootstrapper `a69c055`, umbrella `scripts/wsl-gate-ps1.sh`; not pushed.

| Check | Result | Command |
|---|---|---|
| Probe | A pty reaches Linux through powershell.exe → wsl.exe (`test -t 0/1`, 30×100, input typed); first try hung on ConPTY's `ESC[6n`, answered in driver.py. Double quotes in a wsl.exe argument were dropped by PowerShell 5.1 | by hand, `test/pty/driver.py` |
| install.ps1 | Pester 11 passed (2 new cases failed first: no double quote, `UM_PS1_STAGE1`) | `bootstrapper/test/ps1/run.sh` |
| Real, Arch | 9 ok, 0 failed: (a)–(e), default user umbra, PID 1 systemd; ~90 s (earlier gate: ~30 s stage 1, ~40 s resume); `umbra-test-ps1-arch-549c` dropped | `scripts/wsl-gate-ps1.sh arch` |
| Real, Ubuntu 24.04 | 9 ok, 0 failed; the OOBE never ran; `umbra-test-ps1-ubuntu-70cf` dropped | `scripts/wsl-gate-ps1.sh ubuntu` |
| Umbrella | `verify.sh` 24/24 | `scripts/verify.sh` |
| Not verified | real `irm \| iex` over HTTPS, release with driver mode, Windows Terminal, PowerShell 7, clean Windows user (G-A3) | — |

## G-B2 · Evidence (2026-11-06)

Operator: "Do G-B2"; components: "Two rows (Recommended)". Not pushed.

| Check | Result | Command |
|---|---|---|
| terminal.sh | `unit_terminal.sh` failed first (no script), then 26 ok: fragment, font (4 files, 4 HKCU values, nothing under HKLM), re-run keeps the font, Cascadia Mono fallback, no umbra-setup, remove; `$PROFILE` block idempotent, CRLF kept, user lines byte for byte after remove, policy read never set, Restricted message; doctor 13 and 14; Windows PowerShell parses the block. A mutation (no strip before add) failed the idempotency case | `bash env/wsl/tests/unit_terminal.sh` |
| `--wt-fragment` | 2 Go tests failed first (exit 2), then pass: prints the fragment; no distro or an unknown variant exits 1 | `go test ./cmd/umbra-setup` |
| Catalog | rows `terminal` (yes) and `pwsh` (no) on WSL; selector golden diff only adds them; app goldens and pty flows moved from 10 to 12 rows (30 ok); a stored selection keeps them off | `unit_catalog.sh`, `go test ./internal/app`, `test/pty/test_setup.py` |
| Facts | nerd-fonts v3.5.1 tar.xz sha256 equals the pin; its 4 TTF names; this machine's HKCU font entries; winget flags | `curl` + `sha256sum`, `tar -t`, `reg.exe query`, `winget install --help` |
| Umbrella | `verify.sh` 24/24 | `scripts/verify.sh` |
| Not verified | a real write on this Windows user (G-B3: Windows Terminal light and dark, the font face, the profile in the tab menu); real winget; the real gates' new component counts (gate_real.py edited, not run) | — |

## G-B3 · Evidence (2026-11-06, partial)

Operator: "Yes, run G-B3". On this Windows user: `terminal.sh --run` (void): fragment, 4 font files, 4 HKCU values (`reg.exe query`). `settings.json` was copied to the scratchpad and touched (mtime only) so the running WT reloaded; WT then added its own stub for the profile. The `pwsh` prompt was not run (not asked). Not pushed.

| Check | Result | Command |
|---|---|---|
| Schemes | Umbra Void and Lux exact (`#07060D`, `#F7F5FE`) with `--colorScheme` | `scripts/wt-capture/cap.ps1`, shots 02, 03 |
| Profile | loads, but `profiles.defaults` (tokyonight, FiraCode) outranks its scheme and font: `#1A1B26` | shot 01 |
| umbra-setup | void `#07060D` in every sampled cell on One Half Light and on the dark scheme; lux `#F7F5FE`; umbra `#0E0B1A` | shots 04–07, pixels read with System.Drawing |
| Font | GDI `JetBrainsMono NF`; typographic and system family `JetBrainsMono Nerd Font` | name table (IDs 1, 16), WPF `SystemFontFamilies` |
| Harness | first captures of umbra-setup were blank: `timeout` without `--foreground` stopped it at raw mode; with `--foreground` it draws in 0.03 s (`script -T`) | `scripts/wt-capture/setup.sh` |
| Decision | operator: "Tell the user only". `defaults_hint` failed first (3 cases), then 30 ok; a mutation (whole file instead of `profiles.defaults`) failed the "a profile's own scheme does not count" case. On this machine it named `tokyonight` and `FiraCode Nerd Font`; settings.json sha256 the same before and after | `bash env/wsl/tests/unit_terminal.sh`, `terminal.sh --run` |
| Not verified | WT rendering the profile's own font; the stub after `--remove`; the pwsh prompt; lux bold contrast | — |

## Release 0.4.0 · Evidence (2026-11-06)

Operator: "Hagamos push a los cambios y etiquetemos una nueva versión"; tag move: "Move v0.4.0 (Recommended)". Tag `v0.4.0` (annotated) on bootstrapper `f06bde5`.

| Check | Result | Command |
|---|---|---|
| Before the tag | `goreleaser check`: valid; snapshot built both archives, SBOMs and checksums (its local cosign step stopped on an expired device code, as expected without OIDC); real gates: Ubuntu pass, Arch pass (leave, root-check, resume, rerun), install.ps1 on Arch pass | `goreleaser`, `scripts/wsl-gate-setup.sh ubuntu|arch`, `scripts/wsl-gate-ps1.sh arch` |
| First tag | `release` and `ci` failed at verify: `new-code: shellcheck terminal.sh`. verify.sh now prints the first finding; it was SC2015 (A && B \|\| C) in terminal.sh, then in 13_terminal.sh and 14_pwsh.sh, fixed in three commits; ci on main then success | `gh run view --log-failed` |
| Tag moved | no release or assets existed for the first tag; deleted on GitHub and re-tagged at `f06bde5`; `release` success | `gh release view v0.4.0`, `gh run watch` |
| Release by hand | `cosign verify-blob`: Verified OK; `sha256sum --check`: all OK; `gh attestation verify`: rc 0 for amd64 and arm64; the binary prints `umbra-setup 0.4.0 (Umbra bootstrapper)` | README "Verify umbra-setup" |
| Pin | test moved to 0.4.0 first (14 ok, 2 failed), then `UM_SETUP_VERSION` 0.4.0 and its two sha256 lines: 16 ok; a real `fetch_setup` returns 0.4.0; bootstrapper `verify.sh` 7/7; ci on main success | bootstrapper `0c21df3` |

## Installer: packages, Shell, Make default · Evidence (2026-11-06)

Plan `docs/plans/installer-packages-shell.md`, ADR 0044. Bootstrapper `795866f` (T1), `364bdb6` (T2), `1bf4ed8` (T3), `9c8578e` (T4); not pushed.

| Gate | Result | How |
|---|---|---|
| G-C1 | the pm batches equal 0.4.0's for Ubuntu, Arch and Omarchy (`diff` against `0c21df3`); `unit_packages.sh` 12 failed before, 22 ok after; real Ubuntu 4 ok, real Arch 7 ok | `scripts/wsl-gate-setup.sh ubuntu|arch` |
| G-C2 | the package list, the editor (scrolled, a package left out), the `· 1 out` tag, Review with `--skip-packages`, the editor in es; operator: "Approved, go to T3" | `docs/setup-tui/evidence/g-c2/`, `scripts/wt-capture/shot.sh` |
| G-C3 | `--pwsh7` against a fake winget (install, upgrade, a 6.x); real Ubuntu with fish 4 ok; real Arch 7 ok | `unit_terminal.sh` 36 ok; `UM_GATE_SHELL=fish scripts/wsl-gate-setup.sh ubuntu` |
| G-C4 | real Ubuntu with fish: Make default set fish, 5 ok; real Arch (stage 1, resume): Make default set zsh after `sudo -v`, 8 ok. First Arch try failed: stage 2's sudo rule was gone and no terminal reached sudo; fixed by renewing sudo first. Windows by hand: see below | `scripts/wsl-gate-setup.sh`; `wtsettings` and `main` tests read and change only `defaultProfile`; `--wt-status` read the operator's settings.json (read only) |
| Tests | verify 7/7; PTY 32/32 | `scripts/verify.sh` |
| G-C4, Windows (operator: "Yes, run it") | `terminal.sh --pwsh7`: winget 1.29 lists PowerShell 7.6.9.0 (`Microsoft.PowerShell`, source winget) but `upgrade --id … --exact` says "No installed package found"; fixed to compare with `winget show` first: "PowerShell 7.6.9 is the latest stable; nothing to upgrade"; `15_pwsh7.sh` passes. `default.sh --wt-pwsh7` on the operator's settings.json: backup `settings.json.umbra-20261106T223905Z.bak` (same sha256 as before), `defaultProfile` `{04d0c07a…}` → `{574e775e…}`; the only other difference is Windows Terminal's own stubs for the `arch-test` distro, written 135 ms later on its reload; a new window opens PowerShell 7.6.9 | bootstrapper `fix(setup): pwsh7 compares…`; `diff` against the backup; `docs/setup-tui/evidence/g-c4/01-wt-default-pwsh7.png` |

## Release 0.5.0 · Evidence (2026-11-06)

Operator: "Haz push de la nueva tag 0.5.0". Bootstrapper main pushed to `0939f22`, ci success, then tag `v0.5.0` (annotated) on it.

| Check | Result | How |
|---|---|---|
| Before the tag | `goreleaser check`: valid; bootstrapper verify 7/7; real gates on this code: Ubuntu with fish (Make default) 5 ok, Arch stage 1 and resume 8 ok; Windows by hand (G-C4) | `goreleaser`, `scripts/verify.sh`, `scripts/wsl-gate-setup.sh` |
| Release workflow | success on `v0.5.0`: both archives, the source archive, SBOMs, `checksums.txt` and its Sigstore bundle | `gh run watch`, `gh release view v0.5.0` |
| Release by hand | `cosign verify-blob`: Verified OK; `sha256sum --check`: amd64 and arm64 OK; `gh attestation verify`: rc 0 for both; the binary prints `umbra-setup 0.5.0 (Umbra bootstrapper)` | README "Verify umbra-setup" |
| Pin | test moved to 0.5.0 first (14 ok, 2 failed), then `UM_SETUP_VERSION` 0.5.0 and its two sha256 lines: 16 ok; a real `fetch_setup` returns 0.5.0; verify 7/7; ci on main success | bootstrapper `b9516c4` |

## Approvals

| Gate | Words | Date | Effect |
|---|---|---|---|
| G1 | "approved: G1" | 2026-11-04 | ADRs 0037–0040 Accepted; ux-spec status Approved |
| G-A1, G-B1 | "approved: G-A1, G-B1" | 2026-11-06 | ADRs 0042 and 0043 Accepted; M1.1 and M1.2 built |

Approval words: `approved: G1`, and so on.
