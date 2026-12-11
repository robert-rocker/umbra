# Testing

Every function has at least one automated test, or an item in the [manual checklist](#manual-checklist) that says why it cannot be automated. Run the checks as a normal user: as root, the AI-Standard's install suite gives false failures (baseline F3).

The v1 Bash bootstrapper's suites (`test-all.sh`, `test-bootstrap.sh`, `scripts/scenarios/`, the WSL gates and the `umbra-setup` PTY tests) left with it in ADR 0050; this page described them until 2026-12-08, and git history keeps that text (`git log -- docs/testing.md`).

## Suites

| Suite | Command | Needs | Checks |
|---|---|---|---|
| Repository checks | `scripts/verify.sh` | bash, zsh, shellcheck, rg, gawk, git, python3, Go, uv | 17 checks: each project's own (`themes/omarchy/umbra`, and `ai/` with seven: syntax, adapters, standard, um-ai, anytype, uv, orchestrator), then the root's: syntax, no-vault-tracked, brand, docs, themes, projects, core, install, release. CI runs it |
| Go core and TUI (ADR 0050) | `go test ./...`, `cd tui && go test ./...` (verify stage `core`) | Go | the architecture rules A1–A5 (`internal/archtest`), the planner, doctor and work-Mode policy, the deploy ledger (backups, symlink-to-copy fallback, diff, uninstall), the providers' commands, the runtime, `cmd/umbra`, and the TUI module |
| One Mode per environment (ADR 0055) | `go test ./internal/deploy ./pkg/umbra/runtime ./cmd/umbra`, `cd tui && go test ./...` | Go | the Mode file and ledger version 2; no Mode is refused; the first apply records it; diff, doctor and apply refuse another Mode, plan previews any; `umbra mode set` shows installs, configs written, removed and restored, and what stays installed, applies nothing when answered "n", removes the old Mode's configs and records the new one; legacy records are shown, never adopted; the wizard keeps a recorded Mode |
| One binary, `umbra` and `um` (ADR 0058) | `go test ./cmd/umbra ./internal/domain`; `bash ai/tools/smoke.sh` | Go, python3, zsh (syntax check of the completion) | `umbra ai` hands every argument (its own `--profile` included) to `python3 -I <ai>/tools/umbra_ai.py` and returns its exit code; finds `ai/` through `UM_AI_DIR` or around the binary's real path (through a `um` link); refuses with no AI directory or no python; `mode --prompt` prints `[work] ` only in work Mode and never fails; `help <command>`; the zsh and fish completions name every command and every flag the binary accepts, and parse; the doctor's AI checks (python, uv, the Agents per Mode) warn and never fail it. The `um ai` smoke (20 checks) runs through a `um` link to a binary built from the checkout |
| Tools from `mise.lock` (ADR 0060) | `go test ./internal/providers ./manifests` | Go | the lockfile is split per tool and merged into a user's global lock without touching their entries, and a lock of another format version is left alone; a locked tool is declared with `mise config set --global` and installed with `mise install --locked`; an unlocked tool, or a `MISE_GLOBAL_CONFIG_FILE` setup, installs with `mise use --global`; `mise.toml` matches `tools.json`; a generated lock covers every tool on every platform it targets |
| `umbra setup` and its stages (ADR 0062) | `go test ./internal/domain ./internal/stages ./internal/setupfile ./pkg/umbra/runtime ./cmd/umbra` | Go | profiles nest (minimal ⊂ default ⊂ full) and resolve with requirements, refusing unknown, Mode-blocked and still-required tools; the stage runner's times, fatal stop, item failures, state file and resume; the manifest loads strictly; `Setup` refuses with no Mode, records it on a first run, installs exactly the resolved tools, writes the report and state, marks a failing tool partial and reruns the tools stage on `--resume` (every stage after a manifest or Mode change); `apply` runs the same stages, keeps its counts, and records the Mode, as `mode set` does, when only a tool failed; the CLI's exit codes and JSON report |
| `umbra setup` S2: user, shell, ai, agents, logins (ADRs 0062, 0064) | `go test ./internal/sysuser ./internal/sudo ./internal/fishplug ./internal/setupfile ./pkg/umbra/runtime ./cmd/umbra`, `cd tui && go test ./...` | Go | the manifest v2 loads strictly and v1 loads as v2 with fish; one user-name rule (`TestValidUserNameIsTheManifestRule`); `sudo` asked once and kept alive; the pinned fish plugins (`TestInstallRefusesAChecksumMismatch`, `TestInstallWritesNothingWhenALaterPinMismatches`, `TestInstallRefusesPathTraversal`, `TestChecksumAgreesWithTheScript`: the Go checksum equals `scripts/fish-pins.sh`'s); the root handoff and its sudoers drop-in, revoked after a failure, a panic or a cancel (`TestHandoffRevokesSudoWhenTheChildFails`, `…Panics`, `…WhenCancelled`, `TestHandoffNeverHidesARevokeFailure`), the child's events streamed live, and no password in a report or an event (`TestPasswordNeverInReportOrEvents`); the ai stage's `.md` merge (short block names, one `.md` suffix, no symlink followed, every target checked before a write); the agents stage; the logins in order, skipping signed-in tools and left pending when unattended (`TestLoginsUnattendedArePending`), private sources fetched after `gh` and never leaked (`TestPrivateSourcesFetchedAfterGhLogin`), the wrapped login's environment (`TestWrappedLoginKeepsTheTerminalAndBrowserEnvironment`); re-runs that uninstall unticked tools and restore unticked configs (`TestRerunUninstallsUntickedMiseTools`, `TestRerunRestoresUntickedConfigs`, `TestRerunKeepsAnEditedConfig`); `PlanSetup` writing nothing and setting `NeedsRoot`; cancellation through `SetupOptions.Context` and through signals, and the handoff child surviving a repeated one (`handoff_signal_test.go`); the TUI's screens, its stage table and its Ctrl+C rules during a login (`tui/internal/wizard`) |
| The `install` stage of `verify.sh` | `bash scripts/test-install.sh` | bash, tar, sha256sum | `install.sh` against a fake release, with no network and no root: `umbra-tui` is fetched and verified with the other assets, arguments pass through, and a bare run ends in `umbra setup` only when `/dev/tty` can be opened |
| The setup suite (ADR 0063) | `go run ./cmd/umbra-e2e --dist DIR` (unit tests: `go test ./internal/e2e ./cmd/umbra-e2e`) | Docker, Podman or `wslc`; a release in `DIR` (`RELEASE_PLATFORMS=linux/amd64 scripts/release-dist.sh v0.0.0-e2e DIR`); a complete `manifests/mise.lock` for the tools stage | `umbra setup` from that release in fresh Ubuntu, Fedora and Arch containers: default ×3, minimal and full ×1 per distro; each report appended to `docs/measurements/setup.jsonl`; the median install time against 60/90/200 s for minimal/default/full (`--baseline` only reports; fixed from the first baseline, a2122fa: the largest median x 1.25 rounded up to 5 s, default capped at 90 s; full's 200 s was set by the person, 2026-12-10, not derived); `failed` and `env` findings. As root, `run.sh` runs the user stage, then checks the person's environment: `Result.Checks` records the login shell, the tools missing from their `PATH`, `umbra doctor`, whether the person's `CLAUDE.md` and `AGENTS.md` survived the merge, and `umbra orchestrator check` (when the profile has agents). A failing check is a `failed` finding, and so is a report with no checks file or an unreadable one ("checks did not run"); a baseline run relaxes only the times. Not in `verify.sh`: it downloads packages and takes minutes |
| Themes (ADR 0013, 0025) | `go run ./cmd/umbra theme verify` (verify stage `themes`) | Go | generated files match the color map, wallpaper stamps, drift 0, WCAG AA contrast per variant, every output's format and Omarchy's keys |
| The WSL suite (ADR 0065) | `pwsh scripts\e2e-wsl.ps1 -Dist DIR -Distro ubuntu|fedora|arch -Manifest FILE [-Name NAME]` (unit tests: `go test ./internal/wsl ./internal/winsys ./pkg/umbra/runtime ./cmd/umbra`, `cd tui && go test ./...`) | A Windows machine with WSL and a release in `DIR`; the unit tests run anywhere | flow C unattended for one distro: `umbra setup --distro --password-stdin --json`, then the Linux report read through `wsl.exe`; appends one JSON line (`"runtime": "wsl"`) to `docs\measurements\setup.jsonl` (`-Results`), which the operator commits; with `-Name` the distro is unregistered at the end. Not in `verify.sh` and never run in CI: the operator runs it at gate G-C1 ([runbook §5](release/runbook.md#5-gate-g-c1-flow-c-on-a-windows-machine)) |
| AI-Standard (ADR 0028) | `ai/scripts/verify.sh` (the `ai:` lines of verify) | python3, zsh, Go, uv | adapters match `standard/`; the standard's own checks (conflicts, duplicates, budget, links, sources); the `um ai` smoke; the AnyType setup against a fake local API; the uv lock is current |
| Orchestrator (ADR 0054) | `uv run --frozen --package umbra-orchestrator --extra ui pytest orchestrator`, in `ai/` | uv | settings and secrets, the Agent Adapter, the SQLite schema's rules, the Coder graph through every Gate and its limits, the worker, the Streamlit inbox (AppTest), the Scout over a fake JIRA |
| Privacy and the pre-commit hook | `scripts/test-privacy.sh`, `scripts/test-hook.sh` | bash, rg, shellcheck, git | no home path or personal e-mail address in any tracked file; the hook against fixtures in a throwaway repository |
| Site | `cd web && npm run check`; after `npm run build`, `node scripts/links.mjs` | Node | generated tokens and configuration reference are current, contrast; the built pages' links, and none to a private repository. `site.yml` runs them |

## CI

| Workflow | When | Runs |
|---|---|---|
| `ci.yml` | every push and pull request | `verify`: `scripts/verify.sh` on Ubuntu. `core`: on Linux, macOS and Windows, `go vet`, `go test` (with `-race` off Windows), the TUI module's tests and build, and the CLI: `plan` in both Modes, `doctor`, `theme verify`, and apply → diff 0 → re-apply 0 → uninstall in a sandbox |
| `matrix.yml` | pull requests, `v*` tags, by hand (no daily run since 2026-12-08) | `native`: the full lifecycle (plan, apply with a pre-existing file backed up, diff 0, re-apply 0, uninstall restoring it) on Linux, macOS and Windows, in each Mode and a theme; `containers`: the static Linux binary in Ubuntu 26.04, Arch and Fedora, which must detect the distro and package manager and run the lifecycle; `privacy`; `gate` fails if any of them did |
| `site.yml` | pull requests and pushes to `main` that touch `web/`, `brand/tokens/` or `manifests/`; by hand to publish | the site checks above, then the build; the deploy job (umbra's own Pages) runs only from a manual run with `publish` ticked, on `main` |
| `e2e.yml` | by hand only | the setup suite with Docker on Ubuntu (inputs: the distros, and whether it is a baseline); uploads the results file |
| `release.yml` | `v*` tags | verifies the core and the TUI, then `scripts/release-dist.sh`: the per-platform archives, `umbra-ai.tar.gz` and `checksums.txt`; signs the Windows binaries when the repository variable `SIGNPATH_ENABLED` is `true`; attests the provenance and publishes the release ([ADR 0066](adr/0066-umbra-is-public.md)) |
| `mirror.yml` | pushes to `main`, `*/v*` tags | `scripts/mirror.sh`: each project of `projects.tsv` to its repository (the Omarchy theme), in snapshot mode |

The lifecycle runs pass `--skip-packages --skip-tools`: CI proves the engine and the configs, not the downloads of the OS package managers and mise.

## Running

```sh
scripts/verify.sh                               # everything above but the site; a few minutes
go test ./... && (cd tui && go test ./...)       # the Go core alone
go run ./cmd/umbra-e2e --dist dist --baseline    # the setup suite; needs a container runtime and a release in dist/
```

## Scripts

`scripts/` holds the CI, guard, test-harness and release scripts (housecleaning decision 39). The operator's routines are here too ([ADR 0061](adr/0061-operator-routines-move-into-umbra.md)). The publication audit and the allowlist mirror's publishing script are gone: `umbra` is public and releases itself ([ADR 0066](adr/0066-umbra-is-public.md)).

| Script | What it does |
|---|---|
| `verify.sh` | runs each project's own `scripts/verify.sh` (`projects.tsv`, and `ai/`), then the root stages; PASS/FAIL per check; CI runs it |
| `install-hooks.sh`, `hooks/pre-commit`, `lib/` | sets `core.hooksPath`. The hook rejects anything under `vault/` and files ending in `.env`, `.pem`, `.key`, then checks what is staged: no home path or personal e-mail address, relative links in Markdown, `bash -n` and shellcheck on the scripts CI shellchecks, `go vet` and `go test -short` for staged packages, and current generated themes. A check whose tool is missing is skipped with a note; CI runs everything on every push (U3) |
| `test-hook.sh`, `test-privacy.sh` | the hook against fixtures in a throwaway repo, and the privacy scan of every tracked file; CI runs both (`matrix.yml`, privacy job) |
| `privacy-scan.py` | the masked census scan (`python3 -I scripts/privacy-scan.py tree <repo>…` or `history <repo>`); work, employer and client names are passed at run time in `UM_PRIVACY_WORK_TERMS` (`a|b`, `|`-separated), never committed. When it is unset the scan prints `work-term: not checked (UM_PRIVACY_WORK_TERMS unset)`: set it before a scan that is meant to count |
| `site-assets.sh` | the homepage's WebP images from the theme's preview and wallpapers; needs ImageMagick |
| `test-install.sh` | the `install` stage of `verify.sh`: `install.sh` against a fake release (suite above) |
| `fish-pins.sh` | fills in `manifests/fish.json`'s content checksums from a clone of each pinned plugin at its tag; `--sum DIR` prints the checksum of a plugin tree; the operator runs it ([ADR 0064](adr/0064-fish-is-the-default-shell.md), [runbook](release/runbook.md#4-the-fish-plugin-pins)) |
| `release-dist.sh` | the release assets, used by `release.yml` (and by the dry-run release the install and e2e tests build) |
| `mirror.sh` | publishes each project of `projects.tsv` (today the Omarchy theme) to its own repository; `mirror.yml` runs it ([ADR 0045](adr/0045-private-monorepo-public-mirrors.md)). Since the fresh history ([ADR 0066](adr/0066-umbra-is-public.md)) a changed project becomes one snapshot commit on the mirror's `main`, never a force-push; a theme tag needs a mirror `main` commit with the same tree, else it refuses with "push main first". `scripts/test-projects-mirror.sh` covers it |
| `mise-lock.sh` | regenerates `manifests/mise.lock` from `manifests/mise.toml` for the five platforms ([ADR 0060](adr/0060-mise-stays-nix-not-adopted.md)); needs `api.github.com`, so it runs on the operator's machine; keeps the new lock only if `go test ./manifests` accepts it |

## Manual checklist

What the automated tests cannot prove: a real terminal, display, Windows or macOS host, Omarchy machine, or the work machine's network. Tick items here when they are run, and write the date.

### Install and apply on a real machine

- [ ] [windows-install] After the first `umbra` release (`v3.0.0`): in PowerShell 5.1 and 7, without admin, `irm https://raw.githubusercontent.com/robert-rocker/umbra-bootstrapper/main/install.ps1 | iex` downloads `umbra.exe`, checks it against `checksums.txt`, and prints the plan; ExecutionPolicy is unchanged.
- [ ] [windows-flow-c] Gate G-C1 ([runbook §5](release/runbook.md#5-gate-g-c1-flow-c-on-a-windows-machine)): the font pinned, the `verify` facts checked, `scripts/e2e-wsl.ps1` run for ubuntu, fedora and arch, the distro picker and the Windows Terminal profile screenshotted.
- [ ] [windows-apply] `umbra apply --mode personal`: PowerShell 7, Windows Terminal and mise through winget; the Windows Terminal fragment and the PowerShell profile; without Developer Mode, configs are managed copies, and an edited one is not overwritten without `--force`.
- [ ] [macos-apply] On macOS: the one-liner, then `umbra apply --mode personal`: mise and Ghostty through brew, the configs, the prompt.
- [ ] [wsl-apply] In a throwaway WSL distro (`wsl --install archlinux --name umbra-manual`; remove it with `wsl --unregister umbra-manual`): `umbra apply` writes `/etc/wsl.conf` (component `base`) with a backup; after `wsl.exe --terminate`, systemd is PID 1.
- [ ] [work-machine] On the work machine: `install.sh` from the release with no personal GitHub credentials, `um ai status`, `umbra orchestrator check`; no personal-only tool is planned in work Mode; company policy allows the tools of ADR 0007 before they are used.
- [ ] [setup-root] On a fresh Ubuntu, Fedora and Arch (or a throwaway WSL distro), as root: the one-liner opens the TUI; answering it creates the user, `fish` is their login shell, the three plugins load (`fisher list`), the tools are on `PATH`, and the report lists the pending logins. Run `umbra setup` again with a tool unticked: it is uninstalled.
- [ ] [setup-sudo] As a person with `sudo`: the password is asked once and the run does not stop for it again; Ctrl+C stops at a stage boundary and a second Ctrl+C ends an interactive run.
- [ ] [setup-logins] In the TUI's logins screen, `gh`, `claude` and `copilot` log in with the terminal and a browser (WSL opens the Windows one); Ctrl+C inside a login does not cancel the run.
- [ ] [fish-pins-e2e] On the first `umbra-e2e` run with network access, the shell stage passes on every distro: the pins in `manifests/fish.json` match what codeload serves ([ADR 0064](adr/0064-fish-is-the-default-shell.md)).
- [ ] [mise-locked] Once `scripts/mise-lock.sh` has made the lock: on a machine that cannot reach `api.github.com`, `umbra apply` installs the tools; `~/.config/mise/mise.lock` keeps any entries it had.

### Desktops and Omarchy

- [ ] [desktop-ubuntu] Native Ubuntu desktop: Ghostty opens with the Umbra colors and JetBrainsMono Nerd Font; Starship icons render; GNOME settings and the default terminal are unchanged.
- [ ] [desktop-arch] Native Arch desktop: the same.
- [ ] [omarchy-theme] Omarchy: Style > Theme lists "umbra"; `omarchy theme install` of the public theme repo applies it to the desktop, terminal, Neovim, btop and Waybar; selected text stays readable; Omarchy's base files are unchanged (the Lua layer is additive); no `pacman -Syu` ran.
- [ ] [omarchy-wallpapers] Both Umbra wallpapers appear in the background switcher and fill a 4K screen without artifacts; the theme menu shows `preview.png`.

### Themes

- [ ] [theme-wt] Windows Terminal: the Umbra schemes from the fragment are listed; colors match the Omarchy terminal.
- [ ] [theme-tools] In zsh: `fzf` and `bat some-file` use the Umbra colors; the Starship prompt uses ultraviolet and plasma.
- [ ] [theme-variants] `umbra apply --theme void`, then `--theme lux`: prompt, fzf, bat, zellij and Neovim switch variant; in lux every prompt segment and `ls` color is readable on the light background.
- [ ] [theme-new-targets] On a native desktop: Alacritty and Kitty with the `import`/`include` line, btop with `color_theme = "umbra"`, tmux with `source-file`, and VS Code lists "Umbra", "Umbra Void", "Umbra Lux" under Color Theme.

### The TUI and the Orchestrator on a real terminal

- [ ] [tui-real-terminal] `umbra-tui` in Windows Terminal (WSL), Ghostty and Alacritty: its screens render, keys work, colors follow the theme; with `COLORTERM` unset and in a 16-color terminal, text stays readable.
- [ ] [completion-zsh] `source <(umbra completion zsh)` in the user's real zsh (plugins loaded): `umbra <Tab>` lists the commands and `umbra apply --<Tab>` its flags.
- [ ] [orchestrator-e2e] On the work machine, a real Ticket through every Gate to a local commit (refocus Phase 1's definition of done; consolidation plan §1).
