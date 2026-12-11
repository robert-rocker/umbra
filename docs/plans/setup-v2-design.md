# Design · `umbra setup`: one command to a ready environment, and the e2e suite

Superseded by ADR 0066 for the release, mirror and site parts.

- Status: Approved ("Aprobado", 2026-12-09). S1 (the core, A and T) implemented: commits 28d8a9a..5326e4b on `claude/ecstatic-fermi-0en43f`; [ADR 0062](../adr/0062-umbra-setup-manifest-and-stages.md), [ADR 0063](../adr/0063-e2e-setup-suite.md), [ADR 0061](../adr/0061-operator-routines-move-into-umbra.md). S2 (B: root to a ready person) implemented: [ADR 0064](../adr/0064-fish-is-the-default-shell.md) and the S2 amendment of ADR 0062; [plan](setup-v2-s2-plan.md). S3 (the e2e limits) done; full's limit set to 200 s by the person. S4 (flow C) implemented: [ADR 0065](../adr/0065-windows-flow-c.md), [plan](setup-v2-s4-plan.md); gate G-C1 open ([runbook §5](../release/runbook.md#5-gate-g-c1-flow-c-on-a-windows-machine)). Next: S5
- Date: 2026-12-09
- Source: the operator's grill session of 2026-12-08/09 (four rounds, every recommendation accepted unless noted)
- Covers: sub-projects **A** (the core) and **T** (the test suite) in full; **B** (Linux inside the distro) as far as A must carry it; **C** (PowerShell → WSL) as an outline. **D** (Arch desktop: Hyprland and Waybar), **E** (macOS) and **F** (Nix) each get their own design session later.

## 1. Intent

The one-command bootstrapper no longer does what it promises. Today the one-liner installs the binary and runs `umbra plan`, which only previews; configuring needs a separate `umbra apply --mode …`. On Windows, `install.ps1` installs `umbra.exe` only (no `ai/`), and Smart App Control blocks the unsigned binary. The v1 flow that created a WSL distro from PowerShell and configured it (ADR 0042) was retired with v1 and never came back.

The goal: a person pastes one command and, after answering a TUI once, gets a ready environment: their user, their shell, their tools, the theme, the Mode, `gh` set up, the AI tools of their choice installed with the AI-Standard and a step away from login, and Umbra's agents ready. The core install (packages, tools, configs) is measured and kept fast.

## 2. Goals, non-goals, anti-goals

**Goals**
- G1. One entry point, `umbra setup`, reached by both one-liners.
- G2. A TUI that asks everything up front, then runs unattended; logins are batched at the end.
- G3. Every decision recorded in one manifest; the same manifest drives unattended runs, tests and re-runs.
- G4. Full support on Ubuntu/Debian (apt), Fedora (dnf) and Arch (pacman), native or in WSL.
- G5. Measured install times per profile, enforced by a test suite that runs outside GitHub Actions.
- G6. The operator's private routines repository archived: what is still needed moves into `umbra`.

**Non-goals (this design)**
- Changing the Mode from `setup`. The Mode is per environment (ADR 0055); `umbra mode set` stays the only way to change it.
- A Windows-native dev environment. On Windows, Umbra configures only what WSL needs from Windows (§7). A minimal PowerShell prompt (prompt utilities, fzf, zoxide; no dev tools) is a later design.
- The desktop on Arch (D), macOS (E) and Nix (F).
- Reviewing which tools are in the catalog. The 21 current tools are the baseline; a short per-category review comes later.

**Anti-goals** (failure even if it technically works)
- A run that stops halfway to ask something.
- A password or token in the manifest, or in any file other than the Orchestrator's `secrets.env` (mode 600), which exists for that.
- A suite that measures a different code path from the one people run.
- A suite that needs GitHub Actions minutes to be useful.
- Overwriting the person's own AI instruction files.

## 3. Constraints

- **A1:** the root Go module has no external `require`. The TUI (Bubble Tea) stays in the `tui/` module, a separate binary.
- **No GitHub API at install time.** Some machines block `api.github.com`. Tools install from `manifests/mise.lock` with `mise install --locked` (ADR 0060). The same rule applies to fish plugins (§6.6).
- **Actions minutes are scarce.** The suite runs on any machine with a container runtime; CI runs it only by hand.
- **Windows binaries must be signed** before flow C can work on a machine with Smart App Control. Signing (SignPath Foundation, MSIX as fallback) is a separate track; it blocks C, not A, B or T.
- **Repository settings** (archiving the private routines repository) can't be changed from the agent's environment: the operator does it.

## 4. Approaches considered

**4.1 How `setup` fits the engine** — picked **(a)**.
- (a) **Stages as the engine's only path.** A new stages package reuses providers, deploy and Mode. `setup`, `plan` and `apply` all run through the stages. One code path to test and measure. Cost: `plan` and `apply` are reorganised.
- (b) `setup` on top of `plan`/`apply`, untouched. Faster at first, but two paths that drift, and the suite would measure a path the advanced commands don't use.
- (c) Rewrite the engine around the manifest. Too much risk for the gain.

**4.2 What the e2e suite is written in** — picked **(a)**.
- (a) **A Go program, stdlib only.** It drives any container runtime (Docker, Podman or `wslc`), holds the distro × profile matrix, records timings as JSON and checks thresholds. Runs on Linux, in WSL and on Windows (`wslc`).
- (b) Bash scripts like `test-mirror.sh`. Simpler to read, but they don't run on native Windows, and matrices, medians and thresholds in bash get fragile.

`scripts/verify.sh` and `scripts/test-mirror.sh` stay as they are.

## 5. Decisions

| # | Decision |
|---|---|
| D1 | Order: T and A together, then B, then C; D, E and F later, each with its own design |
| D2 | In WSL, PowerShell installs the distro without launching it (skipping the Ubuntu/Fedora first-run prompt). The Linux TUI starts as root, asks for the user and password, creates the user, makes it the WSL default, and continues as that user in `$HOME`. The same code serves native Arch |
| D3 | Two binaries: `umbra` (zero-dep) and `umbra-tui`. If signing two `.exe` proves hard, merge them (and amend A1) |
| D4 | One manifest records every decision; the TUI only fills it |
| D5 | Enabling WSL: the TUI elevates (UAC), enables WSL, warns about the restart, and resumes by itself after login with the saved answers |
| D6 | On Windows: only the Nerd Font and the Windows Terminal profile for the distro, in the chosen theme |
| D7 | The clock starts once WSL is on, the distro is installed and the user exists. Enabling WSL and downloading the distro are measured and reported separately |
| D8 | The private routines repository is archived; see §9 |
| D9 | The person's own AI `.md` files are merged with Umbra's, never replaced: files already on the machine, and optionally a private repo or gist the TUI asks for |
| D10 | "Agents ready" = installed, uv environment synced, `umbra orchestrator check` green at its new install level (D31). Credentials are asked in the TUI with a skip, or later with a command; the JIRA token goes only to the Orchestrator's `secrets.env` (mode 600) |
| D11 | Tool catalog: per-tool data (category, profiles, Mode, install per OS, dependencies); start from the 21 current tools |
| D12 | Ask everything first, run unattended, batch logins at the end |
| D13 | Linux stages, in order: detect, user, base, shell, tools, config, ai, agents, logins, report (§6.3) |
| D14 | One `~/.config/umbra/manifest.json`, versioned; it never holds passwords or credentials. It does **not** hold the Mode: the Mode file stays the one record (D30) |
| D15 | `sudo` asked once at the start and kept alive; root work (user, base, shell) comes first |
| D16 | fish is the default shell; zsh optional; bash kept if the person declines. Supersedes ADR 0004 and the shell part of ADR 0044 |
| D17 | AI tools offered: Claude Code, GitHub Copilot, opencode, filtered by Mode (work: company tools only). Antigravity is a desktop IDE: it leaves the Linux/WSL TUI until D or the Windows-side design |
| D18 | Full support: Ubuntu/Debian, Fedora, Arch. Any other distro: binary and mise tools only, with a warning |
| D19 | Measurement: a fresh container, real network, no caches; three runs, the median |
| D20 | Three profiles: minimal, default, full, each with its own threshold (§6.5) |
| D21 | fish, fisher and its plugins are in every profile, and their time counts |
| D22 | `umbra setup` is the entry point; with a TTY it opens the TUI, without one (or with `--manifest`) it runs unattended; `plan`/`apply` stay as advanced commands. `setup` never changes the Mode |
| D23 | Re-running loads the manifest as the starting selection, shows what would change, applies the difference. Unticking stops Umbra managing it and restores its backed-up configs; mise tools are uninstalled; system packages and package-manager AI CLIs stay; a new shell becomes the login shell and the old one stays installed |
| D24 | A failed user, base or shell stage stops the run; a failed tool or AI is recorded and reported at the end; `umbra setup --resume` continues from the first unfinished stage |
| D25 | Existing configs: back up and replace (as today; `umbra uninstall` restores), except the AI `.md` files (D9) |
| D26 | TUI language from `LANG`, English by default |
| D27 | Suite matrix per distro: default ×3 (median), minimal ×1, full ×1: 15 runs. Per-stage timings saved in the repo |
| D28 | Container runtime: Docker, Podman or `wslc`, using only what the three share. On the operator's machine, Podman or `wslc` in WSL (no Docker Desktop) |
| D29 | fish plugins via fisher, installed by Umbra from pinned versions with checksums (no GitHub API), with `fish_plugins` written so `fisher update` works later. Plugins: fzf.fish, autopair.fish. starship and zoxide use their own `init fish` |
| D30 | The Mode stays in its own file, `~/.local/state/umbra/mode` (Windows: under `%LOCALAPPDATA%`), read by `umbra`, `umbra ai`, the Orchestrator and the zsh prompt without a process (ADR 0055 unchanged). An environment variable was considered and rejected: the work Mode is a safety boundary, and any process can set or inherit a variable |
| D31 | `umbra orchestrator check` gains an install level: the environment synced and the Mode present is green; JIRA or projects not configured are reported as pending, not as errors. The suite asserts that level |
| D32 | Thresholds are the same for every distro. The first baseline run only reports; the thresholds are fixed from it. If default can't make 90 s, performance work comes first: parallel downloads; build tools only when a selected tool needs them; the agents' environment prepared while the person does the logins (verified in the report, outside the clock) |

## 6. The core (A)

### 6.1 Entry points

```
curl … install.sh | bash          (Linux, macOS later, WSL)
irm  … install.ps1 | iex          (Windows; flow C)
          │
          ▼
   umbra setup                     TTY → umbra-tui; no TTY or --manifest → unattended
```

- `install.sh` downloads `umbra`, `umbra-tui` and `umbra-ai.tar.gz`, verifies them against `checksums.txt` (as today), then runs `umbra setup`. Under `curl | bash` stdin is the pipe, so the TUI must read and write the terminal through `/dev/tty`.
- `umbra setup` starts `umbra-tui` when it's on `PATH` and there is a TTY. Without either it runs from `--manifest`, or from the existing manifest; with neither it stops and says what's missing.
- `install.ps1` follows the same pattern with `umbra.exe` and `umbra-tui.exe` (flow C, §7).

### 6.2 The manifest

`~/.config/umbra/manifest.json` (Windows: `%APPDATA%\umbra\manifest.json`), written by the TUI or by hand, read by the engine. A sketch; the builder fixes the exact field names:

```json
{
  "version": 1,
  "theme": "umbra",
  "lang": "en",
  "user": { "name": "robert", "create": true },
  "shell": { "name": "fish", "make_default": true },
  "profile": "default",
  "tools": { "add": ["kubectl"], "remove": ["zellij"] },
  "ai": { "tools": ["claude", "copilot"], "md_sources": ["~/notes/agents.md", "gist:<id>"] },
  "agents": { "orchestrator": true },
  "gh": { "login": true },
  "logins": ["gh", "claude", "copilot"]
}
```

- `version` lets a later Umbra migrate an older manifest.
- No `mode`: the Mode file (`~/.local/state/umbra/mode`) stays the one record (D30). On a first run with no Mode, the TUI's Mode screen writes that file, as `umbra apply --mode` does today.
- `tools` is the profile plus the person's deltas, so the profile can change underneath without losing their edits.
- No passwords, tokens or credentials, ever. The user's password goes straight from the TUI to `chpasswd` on stdin; an unattended run reads it from stdin (`--password-stdin`), so the suite runs the same path (builder's call, accepted as design).
- Run state (which stages finished, timings) is **not** in the manifest: it goes to the state dir (`~/.local/state/umbra/setup/`), so `--resume` and the report can read it.

### 6.3 Stages

Every stage is a module with the same contract: **detect** (what is there), **plan** (what would change), **apply**, **verify**, and it **records** its time and outcome. `plan` and `apply` are built from these stages (approach 4.1a). `umbra-tui` and `umbra setup` only call the engine (ADR 0050 rule A3).

| # | Stage | Runs as | Fails the run? | Does |
|---|---|---|---|---|
| 0 | detect | any | yes | OS, distro and family, WSL or native, arch, root or not, existing user, existing configs and AI `.md` files, existing manifest |
| 1 | user | root | yes | only when running as root with no default user (WSL D2, native Arch): create the user, set the password, sudo (wheel/sudo group), WSL default user in `/etc/wsl.conf`; then re-exec as that user in `$HOME` |
| 2 | base | root/sudo | yes | system packages: git, curl, ca-certificates, sudo, build tools, locale; the native packages the selected tools need |
| 3 | shell | root/sudo, then user | yes | install the shell, make it the login shell; fish: fisher and plugins (D29) |
| 4 | tools | user | per tool | mise, then the selected tools from the lock |
| 5 | config | user | per config | configs, prompt and theme; backup and replace (D25) |
| 6 | ai | user | per tool | the selected AI CLIs, `umbra ai setup` with the AI-Standard, merge of the person's `.md` (D9) through marked blocks (`internal/deploy/marked.go`) |
| 7 | agents | user | per agent | uv, the Orchestrator's environment, `umbra orchestrator check` at install level (D31); credentials if given (token to `secrets.env`), else a reminder |
| 8 | logins | user | no | guided, one after the other: `gh auth login`, then each AI's login; then private `.md` sources (gists, repos) are fetched with `gh` and merged (§6.7) |
| 9 | report | user | no | `umbra doctor`, what failed and why, per-stage times; written to the state dir and printed |

Rules:
- **Questions first** (D12): the TUI collects everything, including the user's password and `sudo`, before stage 0 runs anything that changes the machine.
- **`sudo` once** (D15): when not root, one prompt at the start, kept alive until stage 3 ends. Unattended and not root, `sudo -n true` must succeed; if not, the run stops before changing anything and says why (my call).
- **Clock** (D7): starts at stage 2 (or stage 1 on native Arch; on WSL the user creation is part of C's pre-clock work). Stage 8 is not timed; its wait is the person's.
- **Failures** (D24) and **`--resume`** read the state dir.
- **Re-runs** (D23): the TUI preloads the manifest, shows the plan's diff, applies only the difference. Every stage's contract includes the "no longer selected" case (D23).
- **Omarchy** keeps its own login shell (ADR 0011) until sub-project D; stage 3 installs fish there but doesn't make it the login shell (my call).

### 6.4 The catalog

`manifests/tools.json` grows from today's `{id, mise_pkg, component, command, work_safe, description}` to carry, per tool:
- `category`: prompt-shell, dev, kubernetes, ai, umbra (replaces or maps `component`; the builder decides)
- `profiles`: which of minimal/default/full include it
- `work_safe` (as today)
- `install`: per OS family (`mise`, or `apt`/`dnf`/`pacman`/`brew`/`winget` names) and its native dependencies
- `requires`: other catalog ids
- `description` (en, es), shown in the TUI

Claude Code and GitHub Copilot join the catalog and `mise.lock` like any other tool (category ai), so they install without the GitHub API (my call). The OS manifests (`manifests/os/*.json`) keep the base packages. One test checks that `tools.json`, `mise.toml` and `mise.lock` agree (as `TestMiseTomlMatchesTheToolCatalog` does today).

### 6.5 Profiles and thresholds

| Profile | Contents | Threshold |
|---|---|---|
| minimal | fish, fisher and plugins, starship, fzf, zoxide, eza, bat, ripgrep, fd, gh | ≤ 60 s |
| default | minimal + node, pnpm, uv, neovim, lazygit, just, fastfetch, zellij + the selected AI tools + the agents | ≤ 90 s |
| full | the whole catalog (Rust, kubectl, helm, k3d, opencode, …) | ≤ 200 s (set by the person, 2026-12-10) |

The person can tick or untick any tool after picking a profile; work Mode filters on top. The thresholds are the same for every distro; the first baseline (commit a2122fa) fixed them: the largest median over the three distros x 1.25, rounded up to the next 5 s (minimal: 45.0 s median, 56.25, so 60 s; default: 72.8 s median, 91, so 95 s, capped at 90 s by D32). The baseline ran through an HTTPS-intercepting proxy, so its times are an upper bound. full is 200 s, set by the person (2026-12-10), not derived: rust (static.rust-lang.org) and helm (get.helm.sh) were unreachable in the test containers, so no full run completed. Default never goes above 90 s (D32). The suite's default manifest selects Claude Code and Copilot (my call).

### 6.6 fish

fish is the default shell (D16), with config at `config/fish/` deployed like the zsh config is today. fisher and the plugins come from pinned tarballs whose URLs are on `codeload.github.com` (not the API) and whose checksums are in the repo. Umbra writes `~/.config/fish/fish_plugins` so `fisher update` works later. starship and zoxide are set up with their own `init fish` lines in Umbra's marked block.

### 6.7 The person's AI instruction files (D9)

Umbra never overwrites them (my call on the mechanics):
- **Claude Code:** nothing to merge. Umbra's rules live in `~/.claude/rules|skills|agents` as `umbra-*` files, which Claude Code loads next to the person's own `~/.claude/CLAUDE.md`. Umbra leaves that file alone, as `umbra ai setup` does today.
- **Agents with one instruction file** (opencode's `AGENTS.md`): the person's file keeps its content; Umbra's part goes in a marked block (`internal/deploy/marked.go`), updated in place on later runs.
- **Copilot:** no user-level file exists (`um ai init` writes repo files), so nothing to merge.
- **Sources:** local paths and public URLs are read in stage 6; a private gist or repo is fetched with `gh` after its login in stage 8. Each source is mapped to an agent in the TUI; its content goes where that agent reads the person's own instructions (`~/.claude/CLAUDE.md` for Claude, the file outside the marked block for one-file agents).
- The merge lives in `ai/tools/umbra_ai.py` (`umbra ai setup` grows a `--md` option); stage 6 calls it.

### 6.8 The TUI

`umbra-tui` grows from today's Mode → Theme → Review → Running → Done into:

```
[user]* → Mode (first run only) → Shell → Profile → Tools → Theme → AI tools → AI .md sources → Agents (+credentials, skippable) → gh → Review → Running (stages, progress, times) → Logins → Report
* only when stage 0 finds root with no default user
```

Mode appears only when the environment has none: `setup` never changes it (D22). Every screen writes into the manifest; Review shows the manifest's plan before anything runs.

## 7. PowerShell → WSL (C, outline)

Blocked by signing (§3). The flow, to be detailed in its own plan:

1. `install.ps1` installs `umbra.exe` and `umbra-tui.exe`, then runs `umbra setup`.
2. WSL off → ask, elevate, enable, register a resume-after-login entry, restart (D5).
3. WSL on → the distro picker: Ubuntu, Fedora, Arch, each with its fastfetch logo (embedded; fastfetch is MIT) and a short description.
4. Install the chosen distro with `--no-launch`, with progress; stage 1 as root inside it (D2).
5. The Nerd Font and the Windows Terminal profile with the theme (D6; ADR 0043's fragment approach).
6. Hand over to the Linux TUI inside the distro, in `$HOME` (not `/mnt/c`), carrying the answers already given; the rest is flow B.

The WSL-enable and distro-download times are reported, not enforced (D7).

## 8. The e2e suite (T)

A Go program in the root module (stdlib only), e.g. `cmd/umbra-e2e` or `e2e/` (builder's call).

- **Runtimes:** `docker`, `podman` or `wslc`, picked by flag or found on `PATH`. Only `pull`, `run --rm` with a bind mount and env, and `exec`, so the three behave the same. No `cp`.
- **Images:** `ubuntu:24.04`, the latest stable `fedora`, `archlinux:latest`, each started fresh, as root, with no default user, so stage 1 runs as it does in WSL.
- **What runs:** the release under test (built locally) and a manifest per profile, through the unattended path: `umbra setup --manifest`. Exactly the code the TUI calls.
- **Matrix** (D27): per distro, default ×3, minimal ×1, full ×1.
- **Checks per run:** the report says every stage passed; `umbra doctor` is green; fish is the user's login shell; the selected tools are on `PATH`; a pre-seeded `~/.claude/CLAUDE.md` and a pre-seeded `AGENTS.md` keep the person's content (§6.7); `umbra orchestrator check` passes at install level (default and full). The user's password is piped on stdin, as an unattended run would.
- **Timing:** per-stage times from the report; the median of the three default runs against 90 s, the single minimal and full runs against their thresholds. Fails over the threshold, except the first baseline run, which only reports (D32).
- **Results:** appended as JSON lines to a file in the repo (e.g. `docs/measurements/setup.jsonl`: date, commit, runtime, distro, profile, per-stage seconds), so regressions show over time.
- **Windows/WSL:** a PowerShell script that runs flow C on the operator's machine, measures the pre-clock part and the clock, and writes the same JSON.
- **CI:** a workflow that runs the suite only by hand (`workflow_dispatch`).
- **Prerequisite:** a complete `manifests/mise.lock`. Without it, tool installs hit the GitHub API, which is blocked in the agent's cloud environment and rate-limited elsewhere.

## 9. The operator's routines

| Script | Goes |
|---|---|
| `publication-audit.sh` | `umbra/scripts/`; `publish-mirror.sh` looks for it there; `UMBRA_OPS` goes away. It falls back to `python` when `python3` is missing (Git for Windows) |
| `privacy-scan.py` | `umbra/scripts/` |
| `site-assets.sh` | `umbra/scripts/`; `brand/README.md` updated |
| `migration-verify.sh`, `migration-gates.sh` | deleted: the migration is finished; Gate P lives on inside the audit |

ADR 0027 is superseded. The operator archives the private routines repository (settings writes are refused from the agent's environment).

## 10. Records to write

- ADR: `umbra setup`, the manifest and the stages (D4, D12–D15, D22–D25, D30).
- ADR: fish first (D16, D21, D29), superseding ADR 0004 and the shell part of ADR 0044.
- ADR: the e2e suite and its thresholds (D19, D20, D27, D28), superseding ADR 0027 for the operator routines.
- Flow C revives ADR 0042's entry point; its plan amends or supersedes it.

## 11. Operator steps

1. Generate `manifests/mise.lock` once the plan's catalog work lands (the plan gives the exact steps).
2. Have Podman or `wslc` available in WSL for the suite.
3. Archive the private routines repository once §9 lands.
4. Apply to SignPath Foundation (or decide on MSIX) before flow C.

## 12. Left to the builder

- Exact manifest field names and the JSON schema.
- Package layout of the stages and where the e2e program lives.
- How `plan`/`apply` output maps onto stages (as long as there is one code path).
- The base packages per family, and which native packages each tool needs.
- The pinned fisher and plugin versions.
- The TUI's layout within each screen.
- The JSON results file's exact location and format.
