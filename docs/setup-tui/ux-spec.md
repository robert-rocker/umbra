# setup-tui · UX spec and engine (gate G1)

- Status: **Approved** (operator: "approved: G1", 2026-11-04)
- Date: 2026-11-04
- Inputs: G0 answers ([STATE.md](STATE.md)), the mockup (in the operator's private notes), [`docs/um-tui/ux-spec.md`](../um-tui/ux-spec.md) (Elm rules, roles, color profiles), ADRs 0006, 0013, 0014, 0016, 0021–0023, 0025, 0030, 0033, 0034, `brand/tokens/umbra.json` v0.2.0, `bootstrapper/install.sh`, `env/wsl/install/selector.sh`, `env/wsl/install/common.sh`, `env/.chezmoi.toml.tmpl`, `env/.chezmoiscripts/`.
- ADRs written with this spec, all **Accepted** at G1: [0037](../adr/0037-umbra-setup-tui.md) umbra-setup as the TUI and entry point · [0038](../adr/0038-umbra-setup-release-verification.md) release and verification · [0039](../adr/0039-component-catalog.md) one component catalog · [0040](../adr/0040-phase-event-stream.md) phase event stream.

## 1. Scope

In scope:
- `umbra-setup`, a Go binary in the bootstrapper. It is the first thing a new user sees and also a manager they can re-run (E3).
- Seven screens (§3), plus the WSL restart point and two edge screens.
- The catalog (ADR 0039) as the base of the ecosystem's growth (E1).
- Release and verification (ADR 0038). gum was the fallback (E4) until 0.3.0 was pinned; removed 2026-11-05.

Out of scope (each needs its own decision later):
- A home dashboard in the style of mirador (E1: "dashboard después"). Prior art recorded for that ADR: mirador is Rust and ratatui, configured in TOML, and its plugins are child processes speaking JSON Lines over stdio, with the host doing all rendering (https://github.com/jchultarsky/mirador/blob/main/docs/plugin-protocol.md).
- Removing an installed component (ADR 0037, Consequences).
- New components beyond today's ten. The catalog makes each one a row, a phase and a check.
- Changes to `um`.

## 2. Architecture

```
bootstrapper/
├── cmd/umbra-setup/main.go      entry: flags → TTY? tea.NewProgram(app.New(env)) : exit 2 with the flags hint
├── internal/app                 root Model: screen, env, catalog, selection, theme, size, run; routes messages
├── internal/screens/            boot · profile · components · theme · review · run · done · restart
├── internal/ui                  header, steps, footer (bubbles/help + key.Binding tables), panel, meter
├── internal/theme               tokens_gen.go (GENERATED, target of themes/generate.py), roles, profile detection
├── internal/i18n                en.json, es.json (go:embed), Resolve as in um (ADR 0033)
├── internal/catalog             parse components.tsv (pure), platform filter, defaults
├── internal/plan                Selection → Args (pure), Args → argv for install.sh/bootstrap.sh
├── internal/events              TSV event line → typed message (pure)
├── internal/effects             scan, read catalog, sudo -v, exec bootstrap.sh, tail UM_EVENTS, clock, env
├── .goreleaser.yaml             ADR 0038
└── test/                        golden/ (View per screen × variant × profile), pty/ (Python driver from um)
```

### 2.1 Elm rules

E1–E6 of `docs/um-tui/ux-spec.md` §1.1 apply word for word, with the same `arch_test.go` over `internal/app`, `internal/screens/...`, `internal/ui`, `internal/catalog`, `internal/plan` and `internal/events`. These packages may not import `os`, `os/exec`, `io/fs`, `net` or `syscall`, and may not call `time.Now`.

Shape of the root model:

```go
type Model struct {
    env     effects.Env   // injected: Platform, User, IsRoot, Lang, Theme, Profile, Today, Size
    screen  screenID      // boot, profile, components, theme, review, run, done, restart, small, failed
    cat     catalog.Catalog
    sel     plan.Selection // Profile, Items, Variant
    run     runState       // phases []phase, current, log ring buffer, started
    ...                    // one sub-model per screen; huh forms live inside profile
}
```

### 2.2 Messages

Messages are named structs, never strings. They are complete for G3–G4:

| Message | From | Effect on the model |
|---|---|---|
| `scanFactMsg{Key, Value, State}` | `effects.Scan` (one `tea.Cmd` per fact) | fills the scan list; `umbra-ai` access may arrive last |
| `catalogMsg{Catalog}` / `catalogErrMsg{Err}` | `effects.ReadCatalog(platform)` | items for the platform, defaults; the error goes to the failed screen |
| `storedSelectionMsg{Selection}` | `effects.ReadChezmoiData` | a re-run opens with the stored profile, items and variant |
| `navMsg{To}` | screens | changes `screen`; `esc` sends `navMsg{prev}` |
| `toggleMsg{ID}`, `themePreviewMsg{Variant}` | key handling | selection, live re-theme |
| `sudoReadyMsg` / `sudoFailedMsg{Err}` | `tea.ExecProcess(sudo -v)` | starts the run, or goes back to Review with the reason |
| `phaseStartedMsg{ID, At}`, `phaseDoneMsg{ID, OK, At}`, `logLineMsg{Phase, Level, Text}` | `effects.TailEvents` | run screen |
| `runExitedMsg{Code}` | `effects.RunBootstrap` | Done (code 0), restart (stage 1 marker present) or failed |
| `tickMsg` | `tea.Tick`, 100 ms, only while scan or run is active | spinners and elapsed time; no tick at rest |

### 2.3 Hand-off from `install.sh`

```
install.sh ──(TTY, no --yes/--components/--skip, UM_SELECT unset)──▶ fetch umbra-setup (ADR 0038)
   │                                                        │ verified
   │ not verifiable ──▶ stop, name --yes/--components     ▼
   │                                              exec umbra-setup --from-install  (stdin </dev/tty)
   └─(no TTY or explicit flags)──▶ bootstrap.sh as today       │
                                                             Review → Install
                                                             ▼
                                         bootstrap.sh --profile P --components C [--skip S] --theme V
                                         UM_EVENTS=$XDG_RUNTIME_DIR/umbra-setup-<pid>.events (FIFO)
```

`plan.Args` gives exactly the arguments the gum path gave, so the chezmoi data is identical (the current Gate 3). After the menu, `install.sh` sets `UM_ENABLE_K8S` from the selection. `umbra-setup` does the same and passes it as `--enable-k8s` or `--disable-k8s`. The `profile` prompt in `.chezmoi.toml.tmpl` never fires, because `UM_MODE` is always set.

## 3. Screens

80×24 is the minimum. Each screen has a header (`◢◤ UMBRA//SETUP`, then platform · profile · variant · version), the step row (`■` done, `◆` current, `◇` next), one body and a footer of keys from its `key.Binding` table. The mockup shows each screen in its first form.

| Screen | Body | Keys | Leaves to |
|---|---|---|---|
| boot | wordmark (glitch once, §6.3), tagline, SYSTEM SCAN: platform, systemd, user and sudo, desktop, terminal and color profile, network, umbra-ai access; "The scan is read-only. Nothing is installed before Review." | `enter` (once the required facts are in), `q` | profile; failed if the platform is unsupported |
| profile | huh `Select`: personal / work, each with its limits (bootstrapper philosophy table); warning line for work; "Next time: `install.sh --profile …`" | `↑↓`, `enter`, `esc`, `q` | components |
| components | left, focused: catalog list (screen `components`) with `[■]`/`[ ]`, count, `· N out` when packages are left out; right: DETAIL: summary, the item's packages from `packages.tsv` (`· name: description`, `+N more · e to see all and edit`), deploys, work (ADR 0044). Re-run: installed items show `installed` and cannot be unticked | `↑↓`, `space`, `a` all, `n` none, `e` package editor (packages, lang, k8s), `enter`, `esc` | shell |
| packages (editor) | one row per package: `[■]`/`[ ]`, name, description; needed ones marked `(needed)` and locked; a window around the cursor, `rows a–b`; count | `↑↓`, `space`, `a`, `n`, `esc` done | components |
| shell | left: `(●)` Zsh / Fish / No shell setup (screen `shell-choice`), then WINDOWS `[ ] Update to PowerShell 7` (screen `shell-extra`, WSL only); right: what the row gets and its packages | `↑↓`, `space`, `enter`, `esc` | theme |
| theme | three cards umbra · void · lux with role swatches and a prompt sample; the cursor re-themes the whole screen (`themePreviewMsg`); what follows the variant; "Next time: `UM_THEME=… chezmoi init --apply`" | `←→`, `enter`, `esc` | review |
| review | PLAN: platform, profile, theme, install, skip, sudo, "re-run: safe"; the equivalent command wrapped at 62 columns; buttons `[ Install ]` `[ Dry run ]` `[ Back ]` | `←→`, `enter`, `esc`, `q` | run (after `sudo -v`), or dry run output in a viewport |
| run | PHASES (focused): every phase from the catalog's `scripts` plus `summary`, state `○ ◐ ● ✕ –`, time; LOG of the current phase (last 200 lines kept); progress bar | `l` full log (viewport), `ctrl+c` stop after this phase | default, done, restart or failed |
| default (Make default) | after a passed run with a shell or PowerShell 7 to make default: one row each (`[■]`, what, `now …`); Windows Terminal without a PowerShell 7 profile yet: a hint, not ticked. Skipped when nothing changes, and on Omarchy | `↑↓`, `space`, `enter` make default, `esc` keep current | done (it lists what changed) |
| done | "✓ Umbra is set up. N of N phases passed." DOCTOR results (`env/wsl/tests/*`), NEXT steps, log path | `enter` exit, `l` log | exit 0 |
| restart | stage 1 finished as root on fresh WSL: the `wsl.exe --terminate` / `wsl.exe -d` lines and `umbra bootstrap resume`, as in the bootstrapper README | `enter` exit | exit 0 |
| small | the terminal is under 80×24: "Terminal is {w}×{h}; umbra-setup needs 80×24. Resize it, or run install.sh --yes." Redraws on resize | `q` | the previous screen once it is big enough |
| failed | which phase failed, its gate message (ADR 0023: names cause and fix), the last 10 log lines, log path, the command to resume | `l`, `enter` exit | exit 1 |

### 3.1 Run behavior

- **sudo.** As a regular user, `Install` first runs `sudo -v` through `tea.ExecProcess`, so the TUI releases the terminal while sudo asks for the password. During the run an effect refreshes it with `sudo -n -v` every 60 s. As root (fresh WSL stage 1), there is no sudo step. The sudo timestamp timeout is `verify`; the refresh does not depend on its value.
- **Child process.** `bootstrap.sh` runs with stdin from `/dev/null` and stdout and stderr captured into the log file `~/.local/state/um/setup-<UTC timestamp>.log`. Events come from the `UM_EVENTS` FIFO (ADR 0040). An unexpected prompt fails fast (exit 77 from `run_priv`) instead of hanging.
- **Stop.** The first `ctrl+c` asks "Stop after {phase}? Nothing else will start." A second confirms and sends SIGINT to the child only after the current phase sends `ok` or `fail`. `ctrl+c` before Install leaves with exit 130 and "Cancelled. Nothing was installed."
- **Phases that do not run.** On a re-run, chezmoi skips scripts whose inputs did not change. A phase with no `start` event by the end shows `–` and `unchanged`.
- **Exit codes.** 0 done or restart, 10 stage 1 done under `install.ps1` (`UM_DRIVER=ps1`; the driver restarts the distro, ADR 0042), 1 a phase failed, 2 incomplete input without a TTY (U1 of `um`), 130 cancelled before Install.

## 4. Contracts

| Id | Contract | Proof (gate) |
|---|---|---|
| C1 | `plan.Args(sel, platform)` gives the same `--components` as `items_to_components` for every platform and selection. | table test with bash as the oracle, 5 platforms × the defaults × 3 hand-picked selections (G2) |
| C2 | The catalog comes only from `components.tsv` (ADR 0039). `selector_items` reads it, and its output is byte-identical to a golden captured before the change. | golden for 5 platforms; no component id is hard-coded in Go (AST test) (G2) |
| C3 | Event stream v1 (ADR 0040). Without `UM_EVENTS`, output is byte-identical. | unit tests of `phase_start`, `phase_gate`, `log_*`; golden of the parser; byte-diff of a container run with and without (G2, G4) |
| C4 | `internal/theme/tokens_gen.go` is a `generate.py` target. `--drift` covers it, and no hex literal exists elsewhere in the Go code. | `scripts/verify.sh` stage `themes`; literal test (G2) |
| C5 | Fallbacks: no TTY, `--yes`, explicit flags, binary not verifiable (stops and names the flags; gum until 2026-11-05), terminal too small. Each one gives the same chezmoi data as the TUI. | container test per path (G3, G5) |
| C6 | The Elm rules of §2.1. | `arch_test.go`, golden `View` tests (G3) |

### 4.1 Catalog rows for today's ten items (draft, checked at G2)

| id | components | scripts (`env/.chezmoiscripts/`) | check |
|---|---|---|---|
| packages | packages | `run_onchange_before_10-packages.sh` | `01_packages.sh` |
| shell | shell | `run_onchange_before_20-shell.sh` | `03_shell.sh` |
| prompt | prompt | `run_onchange_before_30-prompt.sh` | `04_prompt.sh` |
| nvim | nvim | `run_onchange_before_40-nvim.sh` | `05_nvim.sh` |
| k8s | k8s | `run_onchange_before_50-k8s.sh` | `06_dev.sh` |
| zellij | zellij | `run_onchange_before_60-zellij.sh` | — |
| lang | lang | `run_onchange_before_70-lang.sh` | `06_dev.sh` |
| desktop | desktop | `run_onchange_before_85-desktop.sh` | — |
| wsl | wsl | `run_onchange_before_90-wsl.sh` | `08_wsl.sh` |
| terminal (WSL, added 2026-11-06, ADR 0043) | terminal | `run_onchange_after_50-terminal.sh` | `13_terminal.sh` |
| pwsh (WSL, off by default, ADR 0043) | pwsh | `run_onchange_after_51-pwsh.sh` | `14_pwsh.sh` |
| fastfetch | fastfetch | `run_onchange_after_20-fastfetch.sh` | `12_fastfetch.sh` |
| umbra-ai | ai-cli,ai-standard,um,vault,ollama | `run_onchange_before_80-ai-cli.sh`, `run_onchange_after_10-ai-standard.sh`, `run_onchange_after_40-umbra-ai.sh` | `09_ai.sh` |

Every run also has `run_once_before_00-retire-links.sh`, `run_onchange_after_30-bat-cache.sh` (no component gate) and `run_onchange_after_99-summary.sh`, and the doctor (`99_smoke.sh`). Checked at G2 from each script's `component_enabled` call: Ollama is installed by `run_onchange_after_40-umbra-ai.sh`, and the k8s script runs only on `wsl-*` (its template starts with `hasPrefix "wsl-" .os`), although the menu offers k8s on native Ubuntu and Arch too. That mismatch is older than this work and is left as it is (GL-PER-02).

## 5. Copy (en and es)

The voice rules of `um` §7 apply: plain, exact and calm, sentence case, no exclamation marks, every default names its exit. Keys live in `internal/i18n/{en,es}.json`. A test fails on a key missing in either language, or a key never used. First keys:

| Key | en | es |
|---|---|---|
| `boot.tagline` | `Dark by default. Sharp by design.` | `Dark by default. Sharp by design.` (brand tagline, not translated) |
| `boot.readonly` | `The scan is read-only. Nothing is installed before Review.` | `El escaneo solo lee. No se instala nada antes de Revisar.` |
| `profile.ask` | `Which profile is this machine?` | `¿Qué perfil tiene esta máquina?` |
| `profile.work.warn` | `Work mode limits what Umbra does. Check your company's rules first.` | `El modo work limita lo que hace Umbra. Revisa antes las reglas de tu empresa.` |
| `comp.count` | `{n} of {total} selected` | `{n} de {total} seleccionados` |
| `comp.installed` | `installed` | `instalado` |
| `theme.ask` | `Pick a variant. The whole screen redraws in the one under the cursor.` | `Elige una variante. Toda la pantalla se redibuja con la que está bajo el cursor.` |
| `review.install` / `.dry` / `.back` | `Install` / `Dry run` / `Back` | `Instalar` / `Simular` / `Volver` |
| `review.sudo` | `asks once for your password` | `pide tu contraseña una vez` |
| `next` | `Next time: {cmd}` | `La próxima vez: {cmd}` (same as `um`'s `wiz.next`) |
| `run.stop.ask` | `Stop after {phase}? Nothing else will start.` | `¿Parar después de {phase}? No empezará nada más.` |
| `run.unchanged` | `unchanged` | `sin cambios` |
| `done.ok` | `Umbra is set up. {n} of {n} phases passed.` | `Umbra está listo. Pasaron {n} de {n} fases.` |
| `cancelled` | `Cancelled. Nothing was installed.` | `Cancelado. No se instaló nada.` |
| `small` | `Terminal is {w}×{h}; umbra-setup needs 80×24. Resize it, or run install.sh --yes.` | `La terminal mide {w}×{h}; umbra-setup necesita 80×24. Agrándala o ejecuta install.sh --yes.` |
| `err.notty` | `umbra-setup: needs a terminal. Run install.sh --yes --components … instead.` | `umbra-setup: necesita una terminal. Ejecuta install.sh --yes --components … en su lugar.` |

The catalog's labels and summaries come from `components.tsv` (`label_en`/`label_es`, `summary_en`/`summary_es`), not from these files.

## 6. Theming and brand (D4: "Apeguemonos a branding")

### 6.1 Element → role

Roles and color profiles are those of `um` (ux-spec §5.1, §5.2). Truecolor comes from `tokens_gen.go`. The ANSI-16 fallback uses the same explicit slot map, with SGR 30–37 written through `x/ansi.BasicColor`. With `NO_COLOR` or no TTY, no escape codes are written at all. The theme is resolved as in `um`: `UM_THEME`, then `COLORFGBG`, then `umbra`, with no terminal query.

| Element | Role | Rendering |
|---|---|---|
| focus marker `›` | `accent` | the one light per view |
| focused panel border `┏━┓` | gradient `accent` → `accent2` | `BorderForegroundBlend` (lipgloss v2.0.6 `set.go:628`, read in the module cache); ANSI-16: `accent`; none: plain |
| other panel borders `┌─┐` | `border` | |
| brand mark `◢◤` and `//` in the header | `accent2` | the only `accent2` besides gradients |
| panel title (focused / not) | `fg` bold / `fg-muted` | |
| `[ OK ]` / `[ !! ]` / `[ -- ]` / spinner | `ok` / `error` / `fg-muted` / `info` | the shape tells them apart, not the color alone |
| phase `●` done, `◐` running, `✕` failed, `○` waiting, `–` unchanged | `ok`, `info`, `error`, `fg-muted`, `fg-muted` | |
| selected row | `selection` bg + `fg` | ANSI-16: reverse video; none: only the `›` marker |
| flags in DETAIL, "Next time" command | `link`, `info` | |
| warning lines | `warn`, prefixed `!` | |
| progress bar | `gradient.corona` | `lipgloss.Blend1D` (`blending.go:18`); ANSI-16: `accent`; none: `#` and `.` |
| swatches on the theme screen | each variant's own role colors | ANSI-16: that variant's slots |

### 6.2 Gradients in lux

`gradient.corona` and `gradient.activeBorder` in the map are dark hex values. Corona `#FFC857` on `dawn` is far below 3:1 (`verify` with `generate.py --contrast` once it is a role). The lux variant therefore builds both gradients from its own roles: `accent` → `accent2` for the border and `accent` → `accent2` → `warn` for the bar. Adding per-variant gradients to `brand/tokens/umbra.json` is a separate, proposed change (GL-PER-02, T4).

### 6.3 Motion

- The glitch on the wordmark runs once: 3 frames over at most 600 ms, shifting the two wordmark rows by one cell with `info` and `accent2` fringes. A key press skips it.
- It is off when `NO_COLOR` is set, stdout is not a TTY, `TERM=dumb`, or `UM_REDUCED_MOTION=1` (a new variable, documented with the others).
- Spinners tick only while scan or run is active.
- The corona sweep (amended 2026-11-05, operator: "el logo de Umbra se queda estático. No hay animaciones"): while the logo is on screen, a band five cells wide in `gradient.corona` (accent → plasma → corona at its center) crosses the letters left to right in about 1 s, then rests 2.5 s and repeats. On boot it crosses the two wordmark rows; on Run, the header's `UMBRA`. The text never changes, only its color; spaces are never colored. ANSI-16: `warn` at the center, `accent2` around it. It is off under the same conditions as the glitch, and nothing ticks for it on the other screens.

### 6.4 Proportion

70/20/7/3 holds per screen: the background is `bg`, panels and borders are `surface` and `border`, ultraviolet appears only in the marker and the focused border, and the other accents appear only in states. The golden tests count the cells per role in each screen. A screen whose `accent` plus `accent2` cells go above 10% of the non-blank cells fails (an approximation of 7 + 3, `verify` against the brand intent).

## 7. Release and verification

As [ADR 0038](../adr/0038-umbra-setup-release-verification.md) says. The flow in `install.sh`:

1. Pick the asset for `uname -m` (`x86_64`, `aarch64`) and the version pinned in `selector.sh` .
2. Download to `UM_SETUP_DIR`, a temp dir that is removed on exit. Check it against `checksums.sha256` (required).
3. `cosign` on `PATH`: download `checksums.txt` and `checksums.txt.sigstore.json`, run `cosign verify-blob --certificate-identity 'https://github.com/robert-rocker/umbra-bootstrapper/.github/workflows/release.yml@refs/tags/v<ver>' --certificate-oidc-issuer 'https://token.actions.githubusercontent.com' --bundle checksums.txt.sigstore.json checksums.txt`, and confirm that the asset's line matches.
4. `gh` logged in: `gh attestation verify <asset> -R robert-rocker/umbra-bootstrapper`.
5. Install it to `~/.local/bin/umbra-setup` (mode 0755). Skip that if the file exists and is not ours (its `--version` lacks the Umbra marker).
6. Not available (no pin, download failed): print the reason and stop with the flags to use instead. A failed check in steps 2–4: stop. (gum was the fallback until 2026-11-05.)

## 8. Test plan

| Gate item | Test |
|---|---|
| C1–C4 | as in §4 |
| Each screen | golden `View()` × 3 variants × 3 profiles (truecolor, ANSI-16, none) at 80×24, plus 120×32 for the two-pane screens |
| Flows | PTY tests with `um`'s Python driver (`ai/cli/test/pty/`): first run, re-run with stored data, work profile, cancel before Install, stop during run, too small then resized, no TTY (exit 2) |
| Run | container (Arch, Ubuntu) with `--dry-run` first, then a real run behind a fake `sudo` (as the current container tests do), with events checked against the catalog's phases |
| i18n | missing or unused key, `UM_LANG=es` golden for each screen |
| Release | `goreleaser release --snapshot --clean` locally (no upload); install.sh against the snapshot with a test checksum; tampered binary → stops; cosign absent → reported, skipped |
| Real WSL | fresh Arch and Ubuntu 26.04 through stage 1 → restart → resume, in Windows Terminal (manual checklist, never marked passed without a run) |

## 9. Gates

Each gate ends with its evidence: commands and results, and tests that fail before and pass after. One commit per gate per repo, bootstrapper submodule first, then the root. Nothing is pushed, tagged or published by an agent.

| Gate | Work | Req | Route |
|---|---|---|---|
| G2 | `components.tsv`, and `selector.sh` reading it (golden first); `internal/catalog`, `internal/plan`, `internal/events`; `phase_start` and event writing in `common.sh`; `generate.py` target `tokens_gen.go` | ADR 0039, 0040, 0013; C1–C4 | domain=backend size=M risk=medium (touches working bash) tests=unit+golden mode=personal |
| G3 | `go.mod` (versions read with `go list -m`, not from memory), app, ui, screens boot → review with fake effects, i18n, `arch_test.go`, goldens, PTY flows | ADR 0037; §2, §3, §5, §6; C5, C6 | domain=frontend size=L risk=low tests=golden+pty mode=personal |
| G4 | real effects (scan, sudo, run, tail), run/done/restart/failed screens, container runs | ADR 0040; §3.1 | domain=fullstack size=M risk=medium tests=container mode=personal |
| G5 | `.goreleaser.yaml`, release workflow (actions pinned by SHA), `install.sh` download and verification, gum fallback, README verify section, real WSL checklist | ADR 0038; §7 | domain=infra size=M risk=high (supply chain) tests=container+manual mode=personal |

New dependencies (U4 spirit): the Go toolchain at build time (installed: `go1.27.3`, per `docs/um-tui/STATE.md`); the Charm modules `um` already uses; GoReleaser, cosign and Syft in CI only. Nothing new at runtime: users get one static binary.

## 10. Open items

| Item | Status |
|---|---|
| The angle of the focused border gradient | resolved at G3: the border is drawn cell by cell from `lipgloss.Blend2D(w, h, 45, …)`, whose doc says 45° runs bottom-left to top-right, row-major (`blending.go:86-90`); a theme test checks the corners |
| Per-variant gradients in the color map | separate proposed change (§6.2) |
| Component → script mapping, and where Ollama is installed | checked at G2 (§4.1) |
| sudo timestamp timeout under WSL | `verify` at G4; the refresh makes it irrelevant. Ubuntu 26.04 ships sudo-rs 0.2.13 (prompt `[sudo: authenticate] Password:`), which also keeps the timestamp per terminal |
| Whether gum releases are signed the same way as catwalk's | `verify`; ADR 0038 cites catwalk only |
| SLSA level and plan limits of GitHub attestations | `verify`; from a search snippet only |
| Removing components in the manager | later decision (ADR 0037) |
| Dashboard | later ADR (E1) |

## Gate G1 self-check

| Check | Result |
|---|---|
| Every decision traces to a G0 answer or an ADR | D1→0037, D2/E2/E4→0038, D3→0040 and §3.1, D4→§6, D5→0039, D6→0037 and §5, E1→§1, E3→0037 |
| Facts cite a source read in this session, or are `verify` | yes: §10 lists each `verify` |
| No code, no commit, no push | yes: only docs under `docs/` changed |

## Implementation deviations (G2)

| Item | Spec or ADR | Implemented | Why |
|---|---|---|---|
| Catalog `default` values | ADR 0039: `yes`, `no`, `desktop`, `access` | `yes`, `no`, `desktop-session`, `ai-access` (ADR text updated) | `desktop` is also a component id; the C2 test (no component id as a Go literal) flagged `catalog.go` |
| One id literal in Go | C2: no component id in Go | `plan.k8sComponent = "k8s"`, allowed by name in `arch_test.go` | `bootstrap.sh --enable-k8s` names that component, as `install.sh` does after its menu |
| What `plan.Args` equals | §2.3: the gum path's chezmoi data | the flags of the Review "Next time" command, `install.sh --yes --profile … --components … --theme …`, plus `--enable-k8s`/`--disable-k8s` | the child runs without a TTY, so it gets `--yes`; that sets `UM_NONINTERACTIVE=1`, which chezmoi stores (`noninteractive`), unlike the gum path |
| Gradients in Go | §6.1 | `Gradients` and `ActiveBorderAngle` are in the bootstrapper's `tokens_gen.go` only; `um`'s file is unchanged | `um` does not use them (GL-PER-02) |
| Stage 1 events | ADR 0040: stage 1 uses the runner's ids | not wired yet; moved to G4 with the chezmoi scripts' `phase_start` lines | G2 is the helpers and their contract; wiring callers belongs with the Run screen |

## Implementation deviations (G3)

| Item | Spec | Implemented | Why |
|---|---|---|---|
| Gradient border on lone panels | §6.1: the focused panel border is the gradient | only screens with two or more panels (components, theme) mark one as focused; boot, profile and review use the `border` role | measured at G3: the gradient border alone covered 12–29% of drawn cells, against 7 + 3 (§6.4). Now accent covers 0.2–5.1% of the screen in every variant (`TestAccentShare`) |
| Profile picker | §3: a huh `Select` | a two-row list in the screen's own pure `Update` | huh binds values through pointers, which breaks E1 and golden tests; no huh or bubbles module is needed (`go.mod`: bubbletea, lipgloss, x/ansi, x/term) |
| Footer | §2: bubbles/help with `key.Binding` tables | each screen returns its `[]ui.Key` | same reason, one dependency fewer |
| Install and Dry run | §3: run `bootstrap.sh` | G3 prints "This build does not install yet…" and the `install.sh` line, exit 0 | running is G4 |
| Scan facts | §3: platform, systemd, user and sudo, desktop, terminal, network, access | platform, user (root noted), desktop, terminal with color profile, umbra-ai from `UM_AI_ACCESS` only | systemd, sudo, network and the real access check are effects of G4 |
| Background | not in the spec | truecolor paints the variant's `bg` through `tea.View.BackgroundColor` (OSC 11) and Bubble Tea resets it on exit (OSC 111, PTY F1) | without it, the lux preview in a dark terminal shows dark text on a dark background |
| Re-run with stored data | §2.2 `storedSelectionMsg` | not yet | G4 reads the chezmoi data |
| Glitch | §6.3: 3 frames ≤ 600 ms | frames 1 and 2 (shift in `info`, then `accent2`), 200 ms each, then still; off with `UM_REDUCED_MOTION=1`, `NO_COLOR`, no TTY or `TERM=dumb`; any key stops it | as specified; 2 visible frames plus the still one |
| ANSI-16 border | not in §6.1 | slot 8 (bright black) | `border` had no slot in `um`'s map |

## Implementation deviations (G4)

| Item | Spec | Implemented | Why |
|---|---|---|---|
| What Install runs | §2.3: `bootstrap.sh` with the flags | `install.sh` with the Review line's flags (`--yes --profile … --components … --theme … --enable-k8s/--disable-k8s`) | `install.sh` also clones umbra-ai and installs the Omarchy theme before it execs `bootstrap.sh`; running it makes C5 hold by construction (PTY G1 checks the exact arguments) |
| Events transport | ADR 0040: a file or FIFO | a regular file next to the log, read every 100 ms from an offset | a FIFO writer blocks on open when the reader is gone, so a crashed TUI would hang the install |
| Stop | §3.1: SIGINT after the current phase ends | the `UM_STOP` file (ADR 0040, added at G4); no signal | the PTY test G3 caught the race: a signal sent after reading `ok` arrived after the next phase had started |
| Phase end | ADR 0040: `phase_gate` writes ok/fail | plus an EXIT trap and `phase_skip` (13 scripts: `|| exit 0` → `|| phase_skip`) | scripts without a gate (desktop, ai-standard, fastfetch, umbra-ai, summary) and unselected components left phases open |
| Doctor | §3: results of `env/wsl/tests/*` | `tests/99_smoke.sh` runs as the last phase, in the TUI; Done shows its last 8 lines | the bootstrap runs the doctor only in `finish.sh`, when a stage 2 is pending |
| Full log viewer (`l`) | §3 | not built; the log path is shown on run, done and failed | not needed for the gate; a later change |
| Re-run | §3: installed items cannot be unticked | as specified; the stored profile and theme are used unless `UM_THEME` is set | |
| Git prompts | not in the spec | the child gets `GIT_TERMINAL_PROMPT=0` | git asks on `/dev/tty`, which would draw over the TUI |
| Every phase script changed | — | `common.sh` and `um-env.sh` changed, so chezmoi renders every `run_onchange_` script differently and runs each once more on the next apply | the header of each script hashes `common.sh` (`.chezmoitemplates/um-env.sh`); re-running is idempotent (philosophy: "a second run changes nothing") |

## Implementation deviations (G5)

| Item | Spec or ADR | Implemented | Why |
|---|---|---|---|
| A failed check | ADR 0038: "falls back to the gum selector" when the binary "cannot be fetched or verified", and also "a failed extra check stops the install" | not available (no pinned version, no pin line, download failed) → gum; any failed check (sha256, cosign, the signed `checksums.txt` disagreeing with the pin, attestation) → `install.sh` stops with exit 1 and names `--yes --components …` | the two sentences disagreed; a failed check is a sign of tampering, so the safe reading wins (`fetch_setup` returns 1 or 2; `unit_setup_fetch.sh`, PTY H2) |
| Pinned version | ADR 0038: "one pinned version" | `UM_SETUP_VERSION` is empty until the first release; the steps to pin it are in [release.md](release.md) | no release exists yet, and agents do not publish one |
| Test hooks | — | `UM_SETUP_DOWNLOAD_BASE` (download base) and `UM_CHECKSUMS` (pin file); the pin is always looked up by the GitHub release URL | file:// releases in tests; whoever sets the environment already runs the code |
| Where `umbra-setup` finds the checkout | §2 | the flag, `UM_ENV_DIR`, next to the binary, the working directory, then `~/.local/share/umbra/bootstrapper` and `~/dev/umbra-bootstrapper` | a re-run from `~/.local/bin` had no checkout next to it (PTY H4) |
| CI actions | — | `setup-go` in `ci.yml` pinned by SHA too | it was added in G2 by tag |
| GoReleaser config | §7 | written, not validated | GoReleaser is not installed here: `goreleaser check` is step 1 of release.md |
| Account screen (new) | §3: as root, stage 1 runs and ends at the restart point | as root on WSL, an ACCOUNT screen inside the PROFILE step asks for the user and a password (masked, never drawn); the user goes as `--user`, the password in a 0600 file in a 0700 temp dir named by `UM_USER_PASSWORD_FILE`, removed when the child exits. An existing regular user is named. Root outside WSL stops at boot | stage 1 asks both on a terminal, and under umbra-setup it has none: the root path could not work (found while preparing the Arch gate; `TestRootAsksForTheAccount…`, `TestStartPassesThePasswordAsAFileAndRemovesIt`, real Arch gate) |
| Doctor's selection | §3 | the doctor gets `UM_COMPONENTS`, `UM_SKIP` and `UM_MODE` of the run (`plan.DoctorEnv`) | without them `99_smoke.sh` checked components nobody chose and failed (real Ubuntu gate: "kubectl not installed"); `finish.sh` has them |
| Window title | not in the spec | `Umbra setup · <screen>[ <state>]`, e.g. `components 3/9`, `review install` | Bubble Tea writes only the cells that change, so a test cannot always read whole lines from the stream; a title is written whole. The terminal tab also shows the step |
| PTY driver | §8: `um`'s driver | a copy with the PTY size set, CSI d, and `title:` steps | the real WSL runs showed the screen emulator losing rows (CSI d) and text arriving in pieces |
| Real WSL | §8: manual checklist | `scripts/wsl-gate-setup.sh ubuntu\|arch` runs it on disposable distros with the PTY driver inside: Ubuntu (user, sudo-rs password, install, doctor, re-run) and Arch (root, account, stage 1, restart, resume, re-run). Only how it looks in Windows Terminal stays manual | the operator approved the real-WSL tier for G5 |

## Implementation deviations (after 0.3.0)

| What | Spec said | Now | Why |
|---|---|---|---|
| Motion | §6.3: "Nothing else moves" after the glitch | the corona sweep on boot and on Run (§6.3, amended) | operator, 2026-11-05: the logo looked static during the install |
| Stage 2 | §2.3: `umbra bootstrap resume` runs `bootstrap.sh` | in a terminal it opens `umbra-setup --resume`: boot scans and says "Stage 2", then the staged selection runs on the run screen without Profile…Review, sudo is asked at most once, and finish.sh's doctor is the doctor row; `--plain`, no terminal or no umbra-setup of ours keep the plain log. Stage 1 copies the verified binary it runs from (`UM_SETUP_BIN`) to the new user's `~/.local/bin` | operator, 2026-11-05: stage 2 printed pacman logs instead of the progress screen |
| Account fields | a bar drawn at the field's end | the terminal's own bar cursor right after the text, blinking unless NO_MOTION | operator, 2026-11-05: the bar was static and on the wrong side |
| Run, stage 1 | rows from the catalog; unknown ids before the doctor | stage 1 lists P0…P3r (contract test with `stage1.sh`); an unlisted phase goes after the last phase that started | operator, 2026-11-05: P0 and P1 showed at the bottom |
| Background | OSC 11 (`View.BackgroundColor`) only | also every cell, after each SGR reset (truecolor) | operator, 2026-11-05: void on a light Windows Terminal scheme |
| Restart (WSL) | enter closes umbra-setup | enter leaves WSL: `wsl.exe --terminate <distro>` after the screen closed; q only closes; without interop the commands are printed | operator, 2026-11-05; next steps in `docs/plans/setup-integration.md` |
| Umbra AI under work | "limited (ADR 0007)" | "restricted to the work policies" | operator, 2026-11-05 |

## Implementation deviations (installer-packages-shell, ADR 0044)

| What | Spec said | Now | Why |
|---|---|---|---|
| Components detail | installs, deploys, phase, check, work, add/skip flags | the package list, deploys, work; `e` opens the editor | operator, 2026-11-06: see exactly what is installed (G-C2 approved the look) |
| Steps | seven | nine: … components, shell, theme, review, run, default, done; the row shrinks to fit 80 columns | operator, 2026-11-06 |
| Arguments | `--components … --theme …` | also `--shell <zsh|fish>` and `--skip-packages a,b` | the Shell screen and the editor |
| Login shell | set by the run (zsh.sh, `--yes`) | set on Make default after the user confirms; the run gets `UM_LOGIN_SHELL=keep` | operator, 2026-11-06: "Make default" step |

