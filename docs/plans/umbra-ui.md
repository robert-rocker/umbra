# Umbra UI: v1.0, then v2 on Nix and WinGet (proposal)

Superseded by ADR 0066 for the release, mirror and site parts.

**State:** Track A (v1.0) completed; **Track B (v2) is superseded on 2026-12-03 by [ADR 0050](../adr/0050-universal-cross-os-architecture.md)** (zero-dependency Go core, localized `/tui` module, `mise` universal toolchain, thin native OS providers, and plain `config/`). Kept as the historical record for Track A and decisions U1–U9.

Written as a proposal on 2026-12-01 from the operator's answers to two rounds of questions; §0 is the status at approval. Each phase is planned from the status when it starts, and ends at the operator's approval.


## 0. Status (2026-12-02, Track B planned)

- **Track A is down to 1.0.x.** The release notes are out (#46), the pre-commit hook is in (#47), and the site matches 1.0.0 (#48; #22 closed with its static transcript). What is left: 1.0.1 (#8, #9, #10), #15, #31, and the real-Omarchy checks (#17, #18), which the operator can now run on their own Omarchy machine. A2's steps 2 and 3 move into B0 (§4).
- **CI:** `ci` and `mirror` run on every push to `main`, and `site` on pushes that touch `web/`. `matrix` runs on pull requests (a reduced set), nightly, and on tags; it never ran on a push to `main`.
- **Found while planning B0, in `umbra-ai`:** there is no core release to install. The tag `core/v0.1.0` exists, but its `release` run failed on 2026-11-29, so `umbra-ai` has no releases and `scripts/umbra-release.env` is still empty. The refocus (umbra-ai #4 and #5) also removed `um`'s tasks, habits and notes; the core keeps `um ai`, `um mode` and `um doctor`. v1 checks only `um doctor` and the mode, so it is not affected, but the frozen copy here is no longer the same program.

### Status at approval (2026-12-01)

- **A0 is done.** Four bugs fixed, each with a test that failed before its fix: the Windows Terminal step stopped the install (#36), Neovim on Ubuntu 24.04 (#37), the second restart `wsl.conf` needed (#38), and event timestamps on Ubuntu 26.04's uutils `date` (#42). The PowerShell one-liner ran on fresh Arch and Ubuntu 24.04 distros through stage 2, with `phase doctor ok`. G-A3's doctor is P6's, not `umbra doctor` (#39). The operator waived the screens in Umbra colors.
- **v1.0.0 is tagged, early.** The operator froze and tagged on Dec 1 instead of Dec 28, without an RC. `umbra-bootstrapper/v1.0.0`, `omarchy-umbra-theme/v1.0.0` and `v1.0.0` are on `fea8662`, mirrored to both public repos. umbra-setup 1.0.0 is released, signed and attested (checked by hand), and pinned (#42).
- **GitHub Actions works again** (billing fixed on Dec 1): `ci` and `mirror` run on push, `matrix` on pull requests, nightly and on tags. The premise of U3 is gone; U3 was asked again and decided on Dec 2: CI on every push, plus the pre-commit hook.
- **Left for v1.0** (§3, A1–A3): release notes from the CHANGELOG on the v1.0.0 release, the site, the launch checklist, the pre-commit hook, and the manual checklist on real Omarchy.

## 1. What Umbra UI is

A public collection of tools, setups and dotfiles that gives one person the same experience on every machine: **most tools, configs, keybindings, git and gh, and the AI tools configured the same way** on WSL, Omarchy and Windows 11, with macOS designed for and built later.

- **One command** starts it. Run from Windows, it detects the OS and lets the user choose what to customize: Windows itself (PowerShell), a WSL distro, or both.
- **Distros:** Arch, Debian/Ubuntu and Fedora, under WSL or native. On Omarchy, Umbra adds a desktop layer (Hyprland, Waybar) besides the personal one.
- **Windows Terminal** settings, PowerToys, GlazeWM and PowerShell 7 as the default shell are in scope.

## 2. Decisions (2026-12-01)

| # | Decision | Operator's answer |
|---|---|---|
| U1 | The public v1.0 stands: freeze Dec 6, RC Dec 13, site Dec 20, tags Dec 28. *Dec 1: frozen and tagged that day, without an RC ("Let's freeze now. Create V1.0 tag"); the site and release notes follow (§3)* | "The public still stands" |
| U2 | Order: fix the WSL install and ship v1.0 on today's architecture; the restructure is v2, planned now, started after Dec 28 | "Fix WSL, ship v1.0, then restructure" |
| U3 | CI only when a tag is cut; everyday checks run in a pre-commit hook. For v1.0, the release matrix runs locally (private Actions are blocked by billing). *Dec 2: CI stays on every push; the pre-commit hook runs fast checks on what is staged (A1)* | "CI only to when tags are needed, and use pre-commit hooks"; "Local only for v1.0"; Dec 2: "CI on every push" |
| U4 | Linux, WSL and macOS: Nix, with Home Manager (and nix-darwin on macOS), for the user layer: shell, prompt, dev tools, configs | "Nix with home-manager" |
| U5 | Windows 11: a WinGet Configuration file (`winget configure`) for apps and settings (PowerToys, GlazeWM, Windows Terminal, PowerShell 7 as default), plus native symlinks for shared configs | "winget configure"; "WinGet Configuration + native symlinks" |
| U6 | chezmoi is dropped. The Go installer (Bubble Tea) orchestrates the two declarative engines directly | "Drop chezmoi entirely and let Bubble Tea TUI orchestrate two declarative engines directly" |
| U7 | Omarchy keeps its own base; Umbra manages the desktop layer on top (Hyprland, Waybar), and Nix handles the user shell, prompt and dev tools | "For Omarchy: manage the desktop layer and Nix handle user shell, prompt and devtools" |
| U8 | One public repo, `umbra-ui`; the `umbra-bootstrapper` mirror retires. `omarchy-umbra-theme` stays a mirror (Omarchy installs a theme from a repo whose root is the theme). *Dec 2: `umbra` stays private and is where the work happens; `umbra-ui` is a new public repo whose `main` is a filtered mirror of it (§4, B-1)* | "One public repo"; Dec 2: "umbra private + mirror" |
| U9 | macOS: a darwin slot in the flake and the installer, nothing built or tested until there is a Mac | "Design for it, build later" |

**Derived (flag if wrong):** shared configs are plain files in `config/`, one source for every OS. Home Manager links them on Linux and macOS, and the installer symlinks them on Windows. Nix-specific settings (`programs.*`) are only for what has no Windows twin. Without this, "configured the same way" would mean keeping two descriptions in sync.

## 3. Track A: v1.0 on today's architecture (Dec 1 – 28)

### A0. Diagnose and fix the WSL install (Dec 1 – 6)

The one-liner's real-machine gate on a Windows user that never ran Umbra (G-A3, [setup-integration.md](setup-integration.md)) has never passed, and CI has no evidence: every job since Nov 29 was refused for billing before it started.

1. Get the operator's failure: the command run (`irm … | iex` or `install.sh` inside a distro), the distro, the screen it stopped on, and the tail of `~/.local/state/um/setup-*.log` (or `/root/…` for stage 1).
2. Reproduce it locally: the stage-1 and stage-2 scripts in an Arch and an Ubuntu container (`scripts/test-bootstrap.sh`), and the Pester tests of `install.ps1`.
3. Fix with a failing test first. One bug, one PR.

**Done when:** the failing case has a test that failed before the fix. The operator runs the PowerShell one-liner on a Windows user that has never run Umbra, for Arch and for Ubuntu, and stage 2 ends with the doctor passing (P6's `phase doctor ok`, #39), with screenshots or the log as evidence. That closes G-A3.

**Done 2026-12-01.** See §0. The runs used fresh distros on the operator's Windows user, and the evidence is the setup logs and events. The colored screens were waived.

### A3. Tags (done 2026-12-01, early)

`v1.0.0` is on both mirrors and the root, on a commit with green `ci` and `mirror` runs. umbra-setup 1.0.0 is released, signed, checked by hand (`release.md` step 5) and pinned. There was no RC: the operator tagged on the day A0 closed.

### A1. Release notes and the checks the RC would have had (planned when it starts)

The RC is gone. What it would have checked is still worth doing on 1.0.x:

1. Release notes: the CHANGELOG's `[1.0.0]` section, not GoReleaser's commit list, on the `v1.0.0` release of both public repos.
2. The manual checklist of `docs/testing.md` on a real WSL and a **real Omarchy on the current release, whose Hyprland config is Lua**. The theme's Hyprland files are `.conf` today; confirm that Omarchy still loads them, and port them if not (a 1.0.x fix).
3. A pre-commit hook for the everyday checks: shellcheck on changed scripts, `go vet` and short Go tests for changed packages, theme drift, the privacy scan, and docs links. Whether CI stays on every push is asked first (U3).

**Status (2026-12-02):** the `release-1.0` issues are triaged (closed with evidence, or moved to `1.0.x`, `A2` or `v2`). The release notes are published on both public repos (#46). The real-Omarchy check is deferred to 1.0.x (#18): there is no current Omarchy machine now. U3 is decided (CI on every push) and the hook's checks are in (step 4). #31, the flaky PTY test, was deferred to 1.0.x; A1 closed on Dec 2.

**Done when:** the release notes are out; the checklist is ticked on real WSL and real Omarchy; and the hook is in, if U3 keeps it.

### A2. Site and launch (planned 2026-12-02)

A1 closed on Dec 2 with #31 (the flaky PTY test) deferred to 1.0.x. The site in `web/` builds green but was never published, and its content was from Nov 15.

**Decisions (Dec 2):**
- **Address:** `https://robert-rocker.github.io/umbra-ui/` ("github.io/umbra-ui, as planned but with the suggested name"). The built site goes to the `gh-pages` branch of the public repo `umbra-ui`, so B0 can put v2's filtered history on its `main` without moving the site.
- **The landing terminal:** a static transcript of real lines from a test run, not a recording (R-17's fallback).
- **Launch:** after 1.0.1. A2 publishes and checks the site; the announcements wait for the 1.0.x fixes (#8, #9, #10).

**Steps** (each ends at the operator's approval):
1. Content matches 1.0.0: the Windows command, the WSL versions, the roadmap, the changelog, the real transcript (#13, #22).
2. Retire `site/`, `scripts/site-check.sh` and the `site` stage of `verify.sh` (ADR 0020 is superseded by the site plan).
3. Publish (#21): create `umbra-ui` (public, empty), the operator adds `SITE_DEPLOY_TOKEN`, Pages serves `gh-pages`, then the `site` workflow with `publish=true`.
4. Checks on the live address (#23): the link check `--online`, and Lighthouse by the PageSpeed Insights API, recorded in `launch.md`.
5. Launch kit (#26): the announcements and `launch.md` rewritten for 1.0.1, ready for the operator to post.
6. #24 (domain) closed as decided (no domain); #17 (theme screenshot, omarchy.org listing) moved to 1.0.x, since it needs a real Omarchy machine.

**Done when:** the site answers on its public address with the link check and Lighthouse (≥ 90, performance and accessibility) passing; the launch kit is ready for 1.0.1.

**Status (2026-12-02):** step 1 is done (#48; #22 closed with its static transcript). Planning Track B moved steps 2–4 into B0 (§4): `umbra-ui` is created once, from filtered history, and the site is published to its `gh-pages` then. Step 5 is written after B0, so the announcements point at `umbra-ui` and not at `umbra-bootstrapper`, which B0 archives. Step 6 stands; #17 can now be done on the operator's Omarchy machine.

## 4. Track B: v2 on Nix and WinGet (from 1.0.1)

### Decisions (Dec 2)

| # | Decision | Operator's answer |
|---|---|---|
| B-1 | The two repos: `umbra` stays private and is where the work happens; the plans stay there. `umbra-ui` is a new public repo. Its `main` is built from `umbra`'s history by a filter that keeps only the paths on an allowlist; CI re-runs the same filter on every push to `main` and pushes fast-forward only. A path is private until it is listed. The site goes to `umbra-ui`'s `gh-pages`; v2 lands on its `main`. This replaces "`umbra` is renamed `umbra-ui`" here and in [two-monorepos.md](two-monorepos.md) (D2, Stage B step 4) | "umbra private + mirror" |
| B-2 | Order: 1.0.1 (#8, #9, #10) ships from `umbra-bootstrapper` as it is today; then B0, which creates `umbra-ui` and replaces A2's steps 2–4; then the launch, which points at `umbra-ui` | "1.0.1, then B0, then launch" |
| B-3 | Start now, in that order, with no fixed date: B0 begins when 1.0.1 is out. B0 step 1 (the core release in `umbra-ai`) does not touch v1 and can start before | "Now, in order" |
| B-4 | B2 and the real-Omarchy checks of 1.0.x (#17, #18) are verified on the operator's own Omarchy machine | "I'll test in my Omarchy machine" |

### Target layout (`umbra-ui`, public)

```
flake.nix  flake.lock    homeConfigurations: <profile> x <platform> (wsl, omarchy, linux); darwinConfigurations (slot)
nix/                     modules: shell, prompt, git-gh, editor, multiplexer, devtools, ai, theme, wsl, omarchy-desktop
config/                  plain shared configs, one source: git, gh, starship, nvim, tmux/zellij, keybindings, glazewm,
                         windows-terminal fragments, PowerShell profile
windows/                 configuration.dsc.yaml (winget configure), links.tsv (config file -> Windows path)
omarchy/                 the desktop layer in Omarchy's Lua (Hyprland bindings and rules, Waybar)
themes/                  palette generator; only the targets in use
setup/                   the Go installer (Bubble Tea): linux, windows, darwin builds
install.sh  install.ps1  the one-liners
brand/  site/  web/  docs/  scripts/ (pre-commit hook, local matrix)
```

### How one run works

- **On Windows (`install.ps1`):** it downloads the verified `umbra-setup` for Windows, which asks: Windows, WSL, or both; for WSL, which distro (Arch, Ubuntu/Debian, Fedora); then profile and theme.
  - Windows: `winget configure windows/configuration.dsc.yaml`. That enables Developer Mode, which symlinks need, installs PowerShell 7, Windows Terminal, PowerToys and GlazeWM, and makes PowerShell 7 the default. Then the installer creates the symlinks in `links.tsv`.
  - WSL: it installs the distro and runs `umbra-setup` inside it.
- **On Linux (`install.sh`, or inside the distro):** `umbra-setup` installs Nix (multi-user, with systemd), writes the answers to `~/.config/umbra/settings.json`, and runs `home-manager switch --flake <repo>#<profile>-<platform>`.
  - On Omarchy it also places the desktop layer where Omarchy's Lua config loads it, never editing Omarchy's own files.
- **Re-running** is the update: both engines are declarative, so a second run changes only what differs.

### Phases (about one deliverable a week; each phase ends at the operator's approval)

| Phase | Deliverables | Done when |
|---|---|---|
| **B0 Split and go public** | Stage B of two-monorepos: the frozen `cmd/ internal/ ai/ test/` copies leave, and the core is installed from its `umbra-ai` release. `umbra` stays private (B-1). **`umbra-ui` starts from filtered history** (`git filter-repo` keeping only the allowlisted paths), after the operator's publication audit passes, and `mirror` keeps its `main` up to date. The site is published to its `gh-pages` (A2 steps 2–4). The `umbra-bootstrapper` mirror is archived, with a README pointing to `umbra-ui`. Steps below | The audit is clean on the filtered history; the one-liner URL in the README works from the public repo; the mirror is archived |
| **B1 Nix user layer on WSL** | Flake skeleton; modules for shell, prompt, git and gh, nvim, multiplexer, dev tools and theme, all linking `config/`; `umbra-setup` installs Nix and runs Home Manager | On the operator's WSL distro, a fresh distro reaches the same shell, prompt, git and gh, and editor as today with one command, and a second run changes nothing |
| **B2 Omarchy** | The same user layer, plus the desktop layer in Lua (Hyprland, Waybar) | On the operator's Omarchy machine (B-4): the layer loads with no config errors and the user layer matches B1; quick capture's binding moves into the desktop layer |
| **B3 Windows 11** | `configuration.dsc.yaml`, `links.tsv`, `umbra-setup` for Windows, and the choice between Windows, WSL and both | On a Windows user that never ran Umbra: PowerShell 7 is the default, Windows Terminal has the theme, and PowerToys, GlazeWM and the shared configs are linked; a second run changes nothing |
| **B4 Distros, migration, tag CI** | Debian and Fedora profiles; v1 users move from chezmoi (existing files backed up, never overwritten); a tag workflow in the public repo, where Actions is free: `nix flake check`, Home Manager builds, a container per distro, and `winget configure` validation on a Windows runner; docs and site updated | The tag workflow is green on `v2.0.0-rc.1`; a v1 install upgrades in place on WSL and Omarchy |

The `um ai` component: `umbra-ai` stays private, so the public flake cannot fetch it. The operator's own profile installs `um ai` from the `umbra-ai` release with a token; public users skip it, as `no-ai-access` does in v1. That release does not exist yet; B0 step 1 makes it.

### B0 steps (planned 2026-12-02; starts when 1.0.1 is out, step 1 before)

Each step ends at the operator's approval. ⚠ marks a public or irreversible step; its text is shown to the operator first.

1. **A working core release, in `umbra-ai`.** Find why the `core/v0.1.0` release run failed, fix it with a failing test first, and release `core/v0.1.1`. *Done when* the release has its archives and `checksums.txt`, and `core/scripts/install-umbra.sh` installs it on a machine without Go.
2. **v1 uses that release, in `umbra`.** The bootstrapper's `um` item clones `umbra-ai` and runs `core/scripts/install-umbra.sh`, and exports `UM_AI_DIR` (two-monorepos coupling 6). `test-bootstrap.sh` and `test-scenario.sh` install the pinned release instead of building `./cmd/umbra`. The operator adds a read-only `umbra-ai` token as a secret (two-monorepos D4). *Done when* the changed checks failed before the change and pass after.
3. **Remove the moved paths.** `cmd/ internal/ test/umbra/ share/ ai/ go.mod go.sum`, `scripts/check-frozen.sh`, and A2 step 2 (`site/`, `scripts/site-check.sh`, the `site` stage of `verify.sh`; ADR 0020 superseded). Split `verify.sh`, `ci.yml` and `docs/testing.md`; update the README repo map. *Done when* `ci` and the full `matrix` are green with the baseline's counts minus the suites that moved.
4. **The public set.** A path allowlist in the repo and a filter script around `git filter-repo`. The operator reviews the allowlist; anything not on it, the plans included, stays private. *Done when* two runs from fresh clones give the same commit ids.
5. **The audit, on the operator's machine.** The operator's publication audit and `privacy-scan.py history` on the filtered repo. It has to run there: the audit reads its Gate P patterns and work markers from the operator's private notes, which only the operator's machine has, and without them it reports `n/a` for both. *Done when* both report no findings, with Gate P and the work markers active; the counts and the list of commit identities are shown to the operator.
6. ⚠ **Create `robert-rocker/umbra-ui`, public, and push the filtered `main`.** The README and the repo description are shown first.
7. **`mirror` writes `umbra-ui`'s `main`** from the same filter on every push to `main`, fast-forward only, so `mirror.sh` refuses a rewritten history. Then A2 steps 3 and 4: the operator adds `SITE_DEPLOY_TOKEN`; ⚠ Pages serves `gh-pages`; `site` runs with `publish=true`; the link check `--online` and Lighthouse run on the live address. *Done when* a push to `umbra`'s `main` shows up on `umbra-ui`'s `main` and the site answers at `https://robert-rocker.github.io/umbra-ui/`.
8. **The one-liner from `umbra-ui`.** The README and the site give its raw URL. `install.sh` keeps fetching umbra-setup 1.0.x from `umbra-bootstrapper`'s releases, so the signatures and attestations do not change. *Done when* the one-liner from the public raw URL installs in fresh Ubuntu 26.04 and Arch containers.
9. ⚠ **Archive `umbra-bootstrapper`.** First a README pointing to `umbra-ui`, and its line leaves `projects.tsv`. Its releases and raw URLs keep working after archiving.
10. **Records.** The "Two monorepos" ADR (0050) in both repos, superseding 0045's single-root part; `direction.md` amended; the operator's routines scan `umbra-ui` too.

**Done when:** the audit is clean, with Gate P active, on the history that goes public; `umbra-ui` is public and its `main` is the filter's output; the one-liner from `umbra-ui` installs in both containers; `ci` and the full `matrix` are green; the site answers on its address; `umbra-bootstrapper` is archived with its pointer. Then comes the launch (A2 step 5).

## 5. Cut or replaced in v2

| Today | v2 |
|---|---|
| chezmoi and `run_onchange_` install scripts (ADR 0006) | Home Manager on Linux/macOS, WinGet Configuration on Windows |
| `env/wsl/install/*.sh` phases (~6k lines) and `packages.tsv` | Nix modules and the DSC file |
| `umbra-setup` install phases | `umbra-setup` keeps the questions, the engine runs, progress and `doctor` |
| The full matrix on tags and nightly, a reduced set on pull requests (it never ran on every push); `ci` on every push | `ci` on every push and the pre-commit hook (U3, Dec 2); the matrix in the public repo, where Actions is free |
| `umbra-bootstrapper` mirror | Archived; `umbra-ui` is public, a filtered mirror of `umbra` (B-1) |
| Theme targets not in use | Removed from the generator (list them in B1) |
| Hyprland `.conf` theme files | Lua, in the Omarchy desktop layer |

## 6. Risks

1. **Private history going public (the 2026-11-07 incident).** Making `umbra` public as it stands would publish everything in its history. Mitigation: B0 starts the public repo from filtered history, and nothing is pushed public until the publication audit is clean. After B0, `umbra-ui` gets only allowlisted paths, through the same filter, fast-forward only (B-1); a new path is private until it is listed.
2. **Capacity.** Track A needs the WSL fix and a release in four weeks. Mitigation: Track B waits for Dec 28 (*Dec 2: it starts after 1.0.1 instead, B-3*). If A0 is not fixed by Dec 13, the Dec 28 date moves; it does not ship a broken one-liner. *Dec 1: A0 is fixed and v1.0.0 is out; what is left of Track A (A1, A2) is small.*
3. **Home Manager and Omarchy owning the same files.** Mitigation: Home Manager manages only paths listed in the user layer; the desktop layer uses Omarchy's documented override points (`~/.config/hypr/*.lua`, and Omarchy's `o.bind`, `o.window` and `o.rebind`); a B2 check lists every file each side writes, with no overlap.
4. **Nix and WinGet Configuration are new here.** Mitigation: each phase ends on a real machine; the DSC file uses only Microsoft's documented resources; B1 starts with the operator's daily distro, not every distro at once.
