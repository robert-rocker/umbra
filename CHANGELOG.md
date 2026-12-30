# Changelog

All notable changes to Umbra. The format follows [Keep a Changelog](https://keepachangelog.com/en/1.1.0/); versions are git tags of this repository. Releases `v0.2.0` to `v2.1.0` were published from `umbra-bootstrapper` and stay there; `umbra` releases from `v3.0.0` on.

## [3.0.1] - the first release (3.0.0 had release candidates only)

Releases (2026-12-30): merging a pull request into `main` releases `vX.Y.Z`, and into `dev` a release candidate ([ADR 0071](docs/adr/0071-merges-become-versions.md)).

umbra is public (2026-12-11, [ADR 0066](docs/adr/0066-umbra-is-public.md)): one source repository with a fresh history (the old one is kept privately), its own releases, checksums and build provenance, and its own site on GitHub Pages. `install.sh` and `install.ps1` download `latest` and `v3` or later from `robert-rocker/umbra`, and a pin below `v3` from `umbra-bootstrapper`; `UMBRA_REPO` and `UMBRA_RELEASE_URL` win over that cutoff. `umbra-bootstrapper` becomes a shim that hands the stable one-liner URLs over to `umbra`. The allowlist mirror, its publication audit and the `umbra-ui` deploy path are gone; the Omarchy theme mirror stays and takes one snapshot commit per change. The release signs `umbra.exe` and `umbra-tui.exe` with SignPath only when the repository variable `SIGNPATH_ENABLED` is `true`. `main` is protected by a ruleset (the person's setting): pull requests, squash-merged, with the `ci.yml` checks. The entries below are part of 3.0.0.

Fixed (2026-12-30): setup on managed work devices, and the setup screens.
- The Windows to Linux handoff no longer prints `gpg`, `pacman` or `dnf` output over the setup frame: it goes to a log that shows only when a step fails.
- Setup's sudo no longer fails at the `base` stage where company sudo rules or terminal tickets get in the way. The temporary rule is now `/etc/sudoers.d/zz-umbra-setup-<user>`, checked before use and removed at the end.
- The password screen starts over after a mismatch, and Shift+Tab, Up and Esc go back a field.
- The prompt style chosen on Windows is not asked again in WSL. One Enter on the review starts the run.
- The Orchestrator can be installed now and synced later: the report lists the commands.
- The `zen` prompt follows Starship's Pure preset.
- Long text wraps inside its panel, in the TUI and in `install.ps1`, and the buttons stay visible at 80x24.
- The fish plugin `done` is gone: it started `powershell.exe` with the Windows profile. `umbra update` removes the copy Umbra installed.
- PowerShell 7: where scripts are off by default, the Umbra terminal profile starts with `-ExecutionPolicy RemoteSigned`. Where Group Policy blocks scripts, setup and `umbra doctor` say so and what to do.

Fixed (2026-12-21): WSL shell setup missing after reopening Windows Terminal. Both Windows setup paths (`cmd/umbra/setup_windows_flow.go` and `install.ps1`) now restart the distro (`wsl.exe --terminate <distro>`) after a successful handoff (logged as its own `distro_restart` phase and shown as the final handoff row in the TUI) and rewrite the Windows Terminal fragment to pass `-u <user>` (`wsl.exe -d <distro> -u <user> --cd ~`, validated with `sysuser.CheckName`, keeping ADR 0042). Zsh now installs `zsh-autosuggestions` and `zsh-syntax-highlighting`, deploys `~/.config/zsh/{core,fzf,colors,plugins}.zsh` (with theme colors from `internal/tokens.RenderZsh` and `source <(fzf --zsh)`), adds `~/.local/share/mise/shims` to `PATH` before tool checks, and loads syntax highlighting last; Bash now deploys `~/.bashrc.d/umbra.bash` with one idempotent marked source block in `~/.bashrc`. `umbra doctor` (and the Done screen) now run fresh-login checks with no `-u` flag and against the Windows Terminal profile commandline, failing with `Run \`wsl --terminate <distro>\` and reopen.` when the distro was not restarted or tools/config are missing. `scripts/e2e-wsl.ps1` and `internal/e2e` now terminate the distro and verify login shell and tools across `fish`, `zsh`, and `bash` with no `-u` flag.

Setup S4 (2026-12-10): flow C. On Windows, `umbra setup` enables WSL (one UAC prompt), installs or reuses a distro, writes the Nerd Font and the Windows Terminal fragment, and hands over to `umbra setup` inside the distro; a restart is resumed through RunOnce (`umbra setup --resume`). `install.ps1` downloads `umbra.exe` and `umbra-tui.exe` and runs it; `umbra-tui` has the WSL and distro-picker screens. `--json` never opens the TUI. `scripts/e2e-wsl.ps1` runs it unattended per distro. Nothing ran on Windows yet: the operator gate G-C1 is open, and the font pin in `manifests/windows-font.json` is empty (Cascadia Mono until pinned) ([ADR 0065](docs/adr/0065-windows-flow-c.md), [runbook](docs/release/runbook.md#5-gate-g-c1-flow-c-on-a-windows-machine)).

Setup S3 (2026-12-10): the e2e limits are fixed from the first baseline (commit a2122fa): minimal 60 s, default 90 s, full 200 s (`--limits`). The rule is the largest median over the three distros x 1.25, rounded up to the next 5 s, default capped at 90 s (D32). Medians: minimal 42.0 / 45.0 / 43.8 s (ubuntu / fedora / arch), so 56.25, so 60; default 72.8 / 66.2 / 64.0 s, so 91, so 95, capped at 90. The runs went through an HTTPS-intercepting proxy, so the times are an upper bound. full was provisional at 180 s, then set to 200 s by the person (S4): rust and helm were unreachable in the test containers, so no full run completed; it is fixed from an operator baseline where they install ([ADR 0063](docs/adr/0063-e2e-setup-suite.md)).

Setup S4 (2026-12-10): full's e2e limit is 200 s, set by the person, not derived: rust and helm were unreachable in the baseline's containers ([ADR 0063](docs/adr/0063-e2e-setup-suite.md)).

Fixes after the PR #56 merge (2026-12-09): the site's `/concepts/profiles/` redirect kept the `/umbra-ui/` base, and its configuration reference lists claude and copilot; `scripts/mirror.sh` pushes nothing for a mirror already at its split, so a push to `main` that does not touch the theme needs no `MIRROR_TOKEN`; eza targets no macOS (it publishes no macOS binaries, so `mise.lock` cannot lock one). [The operator runbook](docs/release/runbook.md) covers the site, the mirrors and the first run on the work machine.

Fixed (2026-12-10): the Orchestrator's environment now uses Python 3.13 (`ai/.python-version`), so setup no longer fails on a distro whose python3 has no wheels for its dependencies (Fedora 45's 3.15: `onnxruntime` ships no cp315 wheel). `TestAIPythonHasWheelsForEveryWheelOnlyPackage` checks the pin against `ai/uv.lock`.

Setup S2 (2026-12-10): `umbra setup` now goes from root to a ready person in ten stages (detect, user, base, shell, tools, config, ai, agents, logins, report) ([ADR 0062's S2 amendment](docs/adr/0062-umbra-setup-manifest-and-stages.md#s2-amendment-2026-12-10)). Run as root, it creates the user and runs the rest as them through a temporary sudoers drop-in that is always removed; run as a person, it asks `sudo` once. fish is the default login shell, with fisher and three pinned plugins checked by a content checksum ([ADR 0064](docs/adr/0064-fish-is-the-default-shell.md); `scripts/fish-pins.sh` refreshes the pins). The manifest is version 2 (`user`, `shell`, `ai`, `agents`, `logins`; version 1 files still load). The AI tools get the AI-Standard and the person's own `.md` files merged in marked blocks, including private `gist:` and `repo:` sources after `gh` login; the agents stage sets the Orchestrator up to its install level; the logins are guided in the TUI or left pending. A re-run shows what changes and undoes what was unticked: mise tools uninstalled, configs restored. `umbra-tui` asks every question first and runs the stages; `umbra setup` opens it on a terminal, and `install.sh` ends in `umbra setup` through `/dev/tty`. Ctrl+C, SIGTERM and SIGHUP stop a run at a stage boundary. The e2e suite runs from root and checks the person's login shell, tools, doctor, `.md` files and Orchestrator. Operator steps: confirm the fish pins on the first e2e run with network access ([runbook](docs/release/runbook.md#4-the-fish-plugin-pins)).

Setup S1 (2026-12-09): `umbra setup` runs a manifest (`~/.config/umbra/manifest.json`: theme, profile and tool changes; never the Mode) in timed stages, with `--resume`, `--dry-run` and a JSON report ([ADR 0062](docs/adr/0062-umbra-setup-manifest-and-stages.md)); `apply` runs the same stages and no longer stops the configs when a tool fails. The tool catalog has categories, the minimal, default and full profiles, requirements and Spanish descriptions; Claude Code and the GitHub Copilot CLI join it. `go run ./cmd/umbra-e2e` runs setup from a release in fresh Ubuntu, Fedora and Arch containers and checks the install times ([ADR 0063](docs/adr/0063-e2e-setup-suite.md)). Its first run fixed three bugs on fresh images: `sudo` as root, an empty package index, and a mise bootstrap that hid a failed download and was never found in `~/.local/bin`. The operator routines moved from a private repository into `scripts/` ([ADR 0061](docs/adr/0061-operator-routines-move-into-umbra.md)). Next: the first `mise.lock` and a baseline run (operator).

Mirror (2026-12-08): the first publication, v2.0.0 from Windows, built no release and the Windows one-liner failed. Three fixes: `publish-mirror.sh` builds the published tree from the commit's objects, so every file keeps its mode and bytes (Git for Windows had dropped every exec bit, and the release stopped at `release-dist.sh: Permission denied`); `install.ps1` is ASCII with no BOM (`irm | iex` ran its first line as code: "ADR is not recognized"); the AI READMEs the mirror publishes no longer link to private docs (the mirror's CI failed its links check). `test-mirror.sh` publishes with Git for Windows' settings and runs the mirror's CI on the published tree.

Docs (2026-12-08): `docs/testing.md` describes only v2's tests: the v1 bootstrapper's suites, matrix, coverage table and checklist (`test-all.sh`, `scripts/scenarios/`, chezmoi, the WSL gates, `umbra-setup`, the vault) are gone; it now lists the suites `scripts/verify.sh` runs, the CI workflows, every script in `scripts/`, and a checklist for real Windows, macOS, WSL, Omarchy and work-machine runs.

Tools (2026-12-08): the engine installs a tool that is in the embedded `manifests/mise.lock` with `mise install --locked`, from the lock's URL and checksum, without GitHub's API ([ADR 0060](docs/adr/0060-mise-stays-nix-not-adopted.md)); `scripts/mise-lock.sh` makes the lock (it needs `api.github.com`, so the first one comes from the operator's machine); until then every tool installs as before. `mise.toml` now matches `tools.json`. The site's Install page sent Windows users to a repository with no installer (404); it now names `umbra-bootstrapper`, and verify fails on any other installer URL.

CI (2026-12-08): the `matrix` workflow no longer runs daily, to save Actions minutes; pull requests, `v*` tags and a manual run still start it.

Consolidation M7 (2026-12-08): nothing in the tree points at `umbra-ai` any more, except history: the generated adapters say `umbra/ai`, ADRs 0018 and 0036 are superseded, the docs index's vault section is now about the Mode. ADR 0060 is accepted. Archiving the `umbra-ai` repository is the operator's step.

Consolidation M6 (2026-12-08): the Nix spike ([ADR 0060](docs/adr/0060-mise-stays-nix-not-adopted.md)): the same 14 tools with Home Manager and with mise; mise stays (9 s against 43 s, 455 MiB against 1,000 MiB, no root, native Windows). Next: a `mise.lock` installed with `--locked`, so a machine that blocks `api.github.com` still installs.

Consolidation M5 (2026-12-08): `umbra-bootstrapper` becomes the public mirror ([ADR 0059](docs/adr/0059-public-mirror-umbra-bootstrapper.md)): `scripts/publish-mirror.sh` publishes an allowlisted tree as one commit after the publication audit; releases carry `umbra-ai.tar.gz`; the one-liner installs from the mirror's releases, with the AI directory in `~/.local/share/umbra/ai`; `umbra orchestrator` runs the Orchestrator from it. The JIRA project key has no default.

Consolidation M4 (2026-12-08): one binary ([ADR 0058](docs/adr/0058-one-binary-umbra.md)). `umbra ai`, `umbra completion zsh|fish`, `umbra help <command>` and `umbra mode --prompt` join the engine's commands; `umbra doctor` also checks python, uv and the Agent CLIs; `install.sh` links `um` to `umbra`. The `um` core in `ai/core`, with glamour and its Spanish messages, is removed.

Consolidation M3.5 (2026-12-08): the Scout (`umbra-orchestrator scout`, with `--dry-run`): Claims matching Tickets over JIRA REST, Cloud or Server, and cancels or flags Runs whose Tickets change; Windows toasts in work Mode and AnyType Tasks in personal Mode for every Attention Event; `umbra-orchestrator units` for systemd --user.

Consolidation M3.4 (2026-12-07): `umbra-orchestrator ui`, the Streamlit inbox: Runs waiting for the operator, Attention Events, the Grill Session form and Plan Approval; its database connection may write only the operator's answers.

Consolidation M3.3 (2026-12-07): the Coder: a LangGraph graph per Run through every Gate, with the Grill Session and Plan Approval as interrupts, at most 3 rounds and 2 fix attempts, a git worktree per Run on `agent/<KEY>` and a local commit; the worker, the only process that resumes Runs; `umbra-orchestrator enqueue`, `worker`, `runs` and `retry`.

Consolidation M3.2 (2026-12-07): the Agent Adapter (`claude`, `copilot`, and `gemini` for the `agy` Profiles; the Gate decides read or edit, the Mode decides which Agents) and the Orchestrator's SQLite schema, with its rules enforced by the schema; `umbra-orchestrator smoke` runs each Gate's Agent once.

Consolidation M3.1 (2026-12-07): `ai/orchestrator/`, the Orchestrator's uv project ([ADR 0054](docs/adr/0054-orchestrator-python-langgraph-sqlite.md)): settings, secrets and the Mode are read and checked by `umbra-orchestrator check`; a verify stage runs its tests.

Consolidation M2 (2026-12-07): one Mode per environment ([ADR 0055](docs/adr/0055-one-mode-per-environment.md)). `--profile` is now `--mode`; the first `umbra apply --mode personal|work` records the Mode, later commands use it and refuse another, and only `umbra mode set` changes it, after showing what changes and asking. `um`, `um ai`, the evals and the AnyType tools read the same Mode; `UM_MODE` no longer overrides it.

Consolidation M0–M1 (2026-12-07): `umbra-ai` is imported into `ai/` with its history ([ADR 0052](docs/adr/0052-one-monorepo-umbra.md), [plan](docs/plans/consolidation.md)); ADRs 0052–0057; one ADR directory and one glossary (`CONTEXT.md`); `ai/` is a uv workspace checked by `scripts/verify.sh`.

M2 and C0 (2026-11-07): Umbra is one private monorepo with public mirrors, the core is planned to v1, and the ADRs are regrouped.

### Fixed

- **Work never flips to personal on its own** (#12): `install.sh --yes` and `bootstrap.sh --yes` with no `--profile` installed the personal profile over a machine set up as work. They now keep the stored profile (`resolve_profile` in `install/common.sh`); naming `--profile personal` on a work machine still switches and warns. Seven unit checks in `unit_install.sh`, and the work cells of the matrix re-run with no profile and check that work stays and no personal-only tool appears.
- `07_devstack.sh` piped `fnm ls` into `grep -q` under `pipefail` and failed at random; `TestParsesWhatBashWrites` allowed no clock skew between `date` and Go and failed about one CI run in three.
- The container harness: `umbra` is built on the host and copied in (the containers have no Go); the Omarchy scenario accepts `sudo -n pacman`; the Windows-only `15_pwsh7.sh` is skipped; the doctor check pins `UM_LANG=es`.

### Changed (release work)

- The WSL cell of the matrix runs twice and one WSL cell runs on pull requests (#11): `/etc/wsl.conf` is backed up only when it changes, so the "one run only" rule in `docs/testing.md` was stale.
- Every action in `matrix.yml`, `site.yml` and the bootstrapper's `ci.yml` is pinned by commit (#7).
- `umbra-bootstrapper` has `CONTRIBUTING.md`, `CODE_OF_CONDUCT.md`, `SECURITY.md`, issue and pull request templates, a public `CHANGELOG.md`, a supported-systems table and Fedora under Planned (#13, #14).

### Added

- Omarchy themes for void and lux: `themes/generate.py` writes `themes/omarchy/umbra-void/` and `themes/omarchy/umbra-lux/` (`colors.toml`, `icons.theme`, two wallpapers each, recolored from the logos) beside `umbra`, with copies of the text files in `bootstrapper/themes/omarchy/`. The `umbra` theme is unchanged. Not mirrored to a theme repo and not installed by `install.sh` yet.
- Release plan to v1.0 (`docs/release/v1.0-plan.md`): v1.0 is the public surface (Umbra Setup, the Omarchy theme, the site); the core stays `0.x`. Launch kit, announcement drafts and release-notes draft beside it.
- `.github/workflows/matrix.yml`: the philosophy checks as a permanent matrix. Bootstrap cells are distro × profile × theme (12), plus one scenario per principle, the WSL path and a privacy job. Pull requests run a subset; the full matrix runs nightly, on tags and on demand. Not run yet: its first run is issue R-01.
- `scripts/test-bootstrap.sh` takes `UM_TEST_THEME` (the variant of the first install); `scripts/test-scenario.sh` runs one scenario on its own; `scripts/scenarios/exits.sh` checks each exit (`UM_ENABLE_K8S=0`, `UM_THEME=lux`, `--skip`, an unticked item, `~/.zshrc.local`, `UM_SHELL=fish`).
- `scripts/test-privacy.sh`: the pre-commit hook against fixtures (vault paths, `.env`, `.key`, `.pem`), and a scan of tracked files for home paths and e-mail addresses that prints `file:line` only.
- `web/`: the site (Astro + Starlight): landing with the "Totality" hero, philosophy, getting started per target, concepts, guides, a flag and variable reference generated from the installer's source, FAQ, roadmap, changelog, contributing, security. Dark theme = `umbra`, light theme = `lux`, both from `brand/tokens/umbra.json`. Built and checked locally, not published (`docs/plans/site.md`). `.github/workflows/site.yml` builds, checks and publishes on demand.
- A shortlist of open-source projects, the upstream tools Umbra depends on, and three picked issues (now in the operator's private notes).
- `umbra-setup` asks the terminal for its background (OSC 11): a light background preselects lux and the theme screen says why; `UM_THEME`, a stored pick and the user's own move win (M1 G-B4).
- `projects.tsv` and `.github/workflows/mirror.yml`: each project is published to its own repo by `git subtree split`, fast-forward only; a root tag `<repo>/vX.Y.Z` becomes `vX.Y.Z` on the mirror ([ADR 0045](docs/adr/0045-private-monorepo-public-mirrors.md)). Needs the secret `MIRROR_TOKEN`.
- Plans and ADRs for the core: `docs/plans/core.md` (phases C0–C6 to v1), ADR 0046 (Go for v1), 0047 and 0048 (proposed), the plugin contract draft `docs/plans/plugin-contract/`; a Rust spike in `ai/spikes/rust-core/` (not built or shipped).

### Changed

- **C1: `um` is now `umbra`**, at the monorepo root under ADR 0048's layout (`cmd/umbra`, `internal/core`, `internal/workspace`, …). `um` is its short alias, linked only when the name is free or already Umbra's. `scripts/install-umbra.sh` installs it, the bootstrapper's `um` item clones the private monorepo to get it, and the user docs moved to `docs/umbra/`. Note templates are embedded in the binary. User-facing text still says `um`.
- `umbra-bootstrapper`, `umbra-ai` and `omarchy-umbra-theme` are imported with their full history at `bootstrapper/`, `ai/` and `themes/omarchy/umbra/`; there are no submodules. CI is one checkout with no `SUBMODULES_TOKEN`; `verify.sh` runs each project's checks from `projects.tsv` (M2).
- Releases of `umbra-setup` are tagged in the monorepo as `umbra-bootstrapper/v<version>` (`docs/setup-tui/release.md`).
- The ADR index in `docs/README.md` is grouped by area.

### Removed

- The zsh `um` (`lib/*.zsh`, `libexec/um-legacy`, the `bin/um` shim). Its output for the 32 parity cases is frozen in `test/umbra/golden/parity/`, and `stats.awk` stays as a test oracle (ADR 0030).
- ADRs that no longer apply: 0001, 0003, 0008, 0009, 0010, 0014, 0016, 0026, 0041 (superseded, or records of finished migrations). `docs/README.md` lists what replaced each; git history keeps them.

## Housecleaning (2026-11-03, unreleased)

Housecleaning run (2026-11-03): one color map with three variants, archived run records, operator routines split out, docs rebuilt around Getting started, Philosophy and Stack, the AI-Standard, and `umbra-ai` public. The run's records are archived in the operator's private notes.

### Added

- Color map v0.2 with the variants umbra, void and lux, and generated themes for Alacritty, Kitty, tmux, zellij, btop, Neovim, VS Code, Hyprland and Waybar ([ADR 0025](docs/adr/0025-color-map-variants.md)). `themes/generate.py --drift`, `--contrast` and `--validate` run in `verify.sh`.
- The bootstrapper menu asks for the variant (`UM_THEME=umbra|void|lux`). zellij uses the Umbra theme instead of catppuccin-mocha, and Neovim loads the Umbra colorscheme.
- Public docs in `umbra-bootstrapper`: Getting started (README), `docs/philosophy.md`, `docs/stack/` ([ADR 0029](docs/adr/0029-docs-structure.md)).
- The AI-Standard in `umbra-ai` ([ADR 0028](docs/adr/0028-ai-standard-architecture.md)): generic rules for frontend, backend, ops and tests with checkable rule IDs, nine workflows, generated adapters for Claude Code, Copilot and Antigravity, `um ai setup|init|profile|route|status`, evals and automation smoke examples. The bootstrapper installs it through `um ai setup`; the work profile gets the generic standard with no MCP server.
- `umbra-ai` is public under MIT with a fresh history; the old history is a verified bundle in the operator's private notes (ADR 0026). `umbra-bootstrapper` tagged `v0.2.0`.

### Changed

- Operator routines moved to a private sibling repository ([ADR 0027](docs/adr/0027-operator-routines-private-repo.md)).
- Test logs go to `$XDG_STATE_HOME/umbra/`; `*.log`, `runs/` and `test-runs/` are ignored.
- The vault clone sits at `umbra/vault/` (ADR 0002).
- `verify.sh` stage `docs` requires each top-level directory in the root README's repo map, instead of a README in each.

### Removed

- 701 tracked test logs; the run records of the migration, platform and bootstrap-fix runs, and the completed plans (archived in the operator's private notes); the legacy Windows Terminal and Starship themes (their names fall back to umbra); the duplicate and stale installer docs (merged into the stack pages).

## Bootstrap fix (on `main` since 2026-10-31, no tag)

The bootstrapper works from a fresh WSL distro, tested on real disposable Arch and Ubuntu 26.04 distros on WSL 3.0.3.0.

### Added

- Stage 1 for a distro with only `root`, on Arch and Ubuntu: prepares the distro, stops with the restart commands, and `umbra bootstrap resume` runs stage 2 as the new user ([ADR 0021](docs/adr/0021-privilege-model.md)–[0023](docs/adr/0023-phase-contract.md)).
- WSL detection: version, kernel, interop, systemd, networking mode, `wslc`, the filesystem of Windows drives, and whether `/etc/wsl.conf` keys took effect. P0 logs it and the doctor reports it (v1 `umbra-bootstrapper`).
- `scripts/wsl-test-distro.sh` and `scripts/wsl-gate.sh`: gates on real disposable distros ([ADR 0024](docs/adr/0024-real-wsl-test-tier.md)).

### Changed

- All `sudo` goes through `run_priv`, which never calls `sudo` as root and exits 77 with the reason when there is no way to get root.
- `/etc/wsl.conf` is merged, never replaced, and backed up only when it changes.
- The Windows `.wslconfig` is written only with `--enable-wslconfig`.
- On Ubuntu, Starship installs to `~/.local/bin`.

### Fixed

- A fresh Arch failed at once with `sudo: command not found`.
- An imported Arch could not verify packages, because nothing set up the pacman keyring.
- With no terminal, the password prompt hung.
- Stage 2 could be lost with no message on the first launch after the restart.
- `tests/99_smoke.sh` failed on any machine without `umbra-ai`.
- Root on Ubuntu stopped with no way forward.
- On Ubuntu with no terminal, the Starship installer stalled for five minutes on its own `sudo`, then failed.

### Removed

- `wsl.exe --shutdown` from the bootstrapper: it stops every distro on the machine.
- `UM_PASSWORD`: use `UM_USER_PASSWORD_FILE` or a terminal.

### Line endings

- Every repo has `* text=auto eol=lf` in `.gitattributes`.

## [0.3.0] - 2026-10-29

Platform run (its brief and run state are in the operator's private notes): an umbrella with submodules, one setup command, the public theme and bootstrapper.

### Added

- **One command** (ADR 0016–[0018](docs/adr/0018-umbra-ai-distribution.md)): `curl -fsSL https://raw.githubusercontent.com/robert-rocker/umbra-bootstrapper/main/install.sh | bash` detects WSL Ubuntu/Arch, native Ubuntu/Arch or Omarchy and opens a component menu (gum 2.0.2, pinned and sha256-checked); `--yes`, `--profile`, `--components`, `--skip` and `UM_SELECT` skip it and give the same chezmoi data.
- Native Ubuntu and Arch: the WSL components without WSL tuning, plus Ghostty and JetBrainsMono Nerd Font (pinned) themed from the tokens ([ADR 0017](docs/adr/0017-native-linux-desktop.md)).
- Umbra AI item: `um`, the vault (clone with `UM_VAULT_REPO` or `um init`), the AI standard, AI CLIs and Ollama; offered only with access to the private repo, otherwise skipped with a message ([ADR 0018](docs/adr/0018-umbra-ai-distribution.md)).
- Omarchy: the theme arrives by `omarchy theme install` ([ADR 0019](docs/adr/0019-omarchy-theme-via-theme-install.md)); then only zsh, Starship and extra tools with `pacman -S --needed` ([ADR 0011](docs/adr/0011-omarchy-owns-its-defaults.md)).
- Theme repo `omarchy-umbra-theme`: generated README, LICENSE (MIT + CC BY 4.0 for images, [ADR 0015](docs/adr/0015-licenses-for-public-repos.md)), two 3840×2160 wallpapers from the brand logos, a placeholder `preview.png`.
- Homepage in `site/` (plain HTML, colors from `tokens.css`; [ADR 0020](docs/adr/0020-homepage.md)); published in a later stage.
- `scripts/publication-audit.sh`: full-history audit of repos before they become public; `scripts/site-check.sh`; container scenarios in `scripts/scenarios/`.

### Changed

- Umbra is an umbrella repo with three submodules (ADR 0014, supersedes 0001): `bootstrapper/` (`umbra-bootstrapper`, public), `ai/` (`umbra-ai`, private), `themes/omarchy/umbra/` (`omarchy-umbra-theme`, public). Each kept the history of its folders.
- `umbra-bootstrapper` and `omarchy-umbra-theme` commit identities use the GitHub noreply address (Stage 5 audit).
- chezmoi no longer deploys the Omarchy theme folder (ADR 0019 amends 0012).

### Tests

- `test-all.sh`: 828 checks (Stage 0: 739), incl. selector = flags, native desktop, no Umbra AI access, Umbra AI, Omarchy simulation and the theme repo deployed by copy. `verify.sh`: 14 stages over the root and the submodules.

### Known gaps

- `preview.png` is a placeholder; the omarchy.org listing and the homepage publication wait for Stage 9.
- The manual checklist (real TTY menu, real desktops, real Omarchy, real WSL) is open.

## Before 0.3.0 (Phase 1 and chezmoi, tagged `v0.3.0-pre`)

### Added

- Phase 1 ([ADR 0013](docs/adr/0013-theme-generator.md)): `themes/generate.py` renders the Omarchy theme, a Windows Terminal scheme, zsh and fish colors, a bat theme and an `umbra` starship theme from `brand/tokens/umbra.json`; `verify.sh` stage `themes` keeps them in sync. chezmoi deploys them; `umbra` is the default prompt theme.
- On Omarchy, chezmoi deploys the Umbra theme to `~/.config/omarchy/themes/umbra/` ([ADR 0012](docs/adr/0012-umbra-omarchy-theme-delivery.md)); nothing else there yet.

- chezmoi manages the dotfiles ([ADR 0006](docs/adr/0006-chezmoi-for-dotfiles.md)): `.chezmoiroot` → `env/`; templates for os, profile, shell and theme; the install phases run as chezmoi scripts; data stays in `~/.config/chezmoi/`.
- `env/wsl/install/checksums.sha256`: chezmoi (Ubuntu `.deb`) and eight release binaries pinned to versions with sha256; `install_release_bin` refuses a missing or wrong hash.

### Changed

- Configs moved from `env/wsl/` to chezmoi names in `env/` and are copied, not symlinked. `install/link.sh` retired; `install/run.sh` remains as a fallback without dotfiles.
- Theme switch: `UM_THEME=<name> chezmoi init --apply`.
- zellij, yazi, sshs and fastfetch no longer download `latest`; the duf (amd64) and fastfetch (arm64) asset names are corrected.
- ADR 0003 superseded by 0006.

### Fixed

- The one-time switch from v0.2.0 recognizes dangling symlinks into the checkout (their targets moved in the upgrade) and removes them instead of backing them up.

### Tests

- Stage 7a: a plain `chezmoi apply` after the bootstrap changes nothing; unmanaged files survive; edited managed files are restored; `um doctor` works; adoption from v0.2.0; `UM_OS=omarchy` is a no-op; wrong or missing sha256 refused (release binaries, chezmoi `.deb`).

### Known gaps

- Machines installed with v0.2.0 switch once from symlinks to files (backups kept; rollback in `env/README.md`).
- Omarchy: chezmoi managed nothing until 0.3.0 (ADR 0011 add-ons).
- fish's config adds only `$PNPM_HOME` to PATH (the zsh fix of v0.2.0 was not ported; fish is theme-only).

## [0.2.0] - 2026-10-28

Migration of the two `lux-*` repositories into Umbra (`docs/migration/`).

### Added

- `env/wsl/`: the WSL Ubuntu/Arch bootstrapper from lux-dotfiles (`1b1239a`): packages, zsh, starship, Neovim, zellij, k8s tools, language toolchains, AI CLIs, WSL tuning, fastfetch, and its checkpoint tests (ADR 0008).
- Bootstrapper switches: `--yes`, `--profile personal|work`, `--components`, `--skip`, and `UM_IS_WSL` for tests.
- `toolkit/ai-standard/`: Claude agents, slash commands and skills, Copilot instruction sets, and a local vector context DB with an MCP server. Deployed in the personal profile only.
- `themes/terminals/windows-terminal/`: four Windows Terminal schemes as Phase 1 references.
- The first vault's content, history bundle and conventions, in the operator's private notes (ADR 0010).
- Work-mode AI tools: company Copilot, company Claude Code, offline local Ollama ([ADR 0007](docs/adr/0007-work-mode-ai-tools.md)).
- Tests: `scripts/test-all.sh` (host suites plus Ubuntu 26.04 and Arch containers for personal, work, WSL mode and selected phases), `cli/test/extra.zsh`, `env/wsl/tests/unit_flags.sh`. 581 checks; see [docs/testing.md](docs/testing.md).
- Migration tooling: `scripts/migration-gates.sh`, `scripts/migration-verify.sh`, `scripts/test-bootstrap.sh` (ADR 0009).
- `scripts/verify.sh` stage 7, `env-syntax`.
- Philosophy (v1 `umbra-bootstrapper`), [manual WSL checklist](docs/testing.md#manual-checklist).

### Changed

- lux-dotfiles names became Umbra names: `DOT_*` → `UM_*`, `DOTFILES_DIR` → `UM_ENV_DIR`, the clone goes to `~/dev/umbra` (ADR 0005).
- fish is installed and linked only when it is the chosen shell (ADR 0004).
- The bootstrapper's second run is a no-op: pnpm's `$PNPM_HOME/bin` is on PATH, `~/.cargo/env` is loaded before the rustup check, and MCP registration is read from `~/.claude.json` instead of `claude mcp list`.
- Bootstrapper docs corrected to match the code: defaults of `UM_ENABLE_K8S` and `UM_ENABLE_WSLCONFIG`, unlinked configs, `make` targets replaced by script calls, install from a clone while the repo is private.
- [docs/modes.md](docs/README.md#vault-and-modes) lists the work-mode AI tools of ADR 0007.

### Deferred

- Native Windows installer (`bootstrap.ps1`, `windows/`); stays in lux-dotfiles.
- The full-screen tool picker (lux-dotfiles branch `800fc4e`), and an `um install` entry point.
- The `lux` vault CLI (tag `lux-g3-v0.1.0`) as reference for Phase 3.
- Starship and Windows Terminal colors regenerated from `brand/tokens` (Phase 1).
- Pinned, checksummed downloads (chezmoi plan).

### Removed

Not carried over from lux-dotfiles: the dead v1.0 installer (`installer/`, `lib/`), the Makefile, a one-off task prompt, and the MIT license (the owner relicensed the copied code under Umbra's terms, ADR 0001). All remain in lux-dotfiles at `1b1239a`.

### Known gaps

- `env/wsl/install/wsl.sh` writes a new backup of `/etc/wsl.conf` on every run.
- Six behaviors need a real terminal or Windows host; see the manual checklist.

## [0.1.0] - 2026-10-28

### Added

- Umbrella repo scaffold: layer directories, ADRs 0001–0005, CI running `scripts/verify.sh`, pre-commit vault leak guard.
- `um` CLI in `cli/` (prototyped as `jv`), 41 smoke checks, `vault-template/`.
- Brand tokens and four logos in `brand/`.

[0.2.0]: https://github.com/robert-rocker/umbra/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/robert-rocker/umbra/releases/tag/v0.1.0
