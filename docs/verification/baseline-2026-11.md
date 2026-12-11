# Baseline before the split (Stage 0)

Stage 0 of [the two-monorepos plan](../plans/two-monorepos.md). This is what "green" means on 2026-11-28, so that Stages A and B can show no test was lost. Commit measured: `main` at `ad1a8c5` ("Merge pull request #32", 2026-11-17).

## Result

**Gate 0 is not met yet.** The code is green; two problems outside the code keep `main` red. Both have a known fix (§3).

| Check | Result | Evidence |
|---|---|---|
| `matrix` (full: 12 install cells, 12 scenarios, 2 WSL, plan, privacy, gate) | **29/29 green**, eight nights in a row (runs 24–31) | run 46153367729, 2026-11-28 |
| `ci` (`scripts/verify.sh`) on `ad1a8c5` | **red**: the intermittent PTY test B1 (F1) | run 44019805930 |
| `ci` on the same code plus the hub, on the session branch | green | runs 46199188626, 46199964321 |
| `verify.sh` locally, as a normal user | **21/21 stages pass** | §2 |
| `site` | green on its last trigger (`e9788c9`; `ad1a8c5` touched none of its paths) | run 43969441564 |
| `mirror` | **red** since 2026-11-16: `umbra-bootstrapper` push refused (F2) | runs 43969441691, 44019805968 |
| `hub` (branch `claude/blissful-euler-edwcpe`) | green | runs 46198758324, 46199188603 |

## 2. Counts

Local run of `main` at `ad1a8c5`, as a non-root user, with `zsh`, `shellcheck` and `gawk` installed. Go counts are passed test events from `go test -json`, subtests included.

| Suite | Count | Moves to |
|---|---|---|
| Go, root (`go test ./...`) | 31 pass, 0 fail | AI (`core/`) |
| Go, bootstrapper | 108 pass, 0 fail | UI |
| `test/umbra/smoke.zsh` | 41 ok | AI |
| `test/umbra/parity.zsh` | 32 ok | AI |
| `test/umbra/devices.zsh` | 31 ok | AI |
| `test/umbra/install.zsh` | 8 ok | AI |
| `test/umbra/extra.zsh` | 16 ok | AI |
| `test/umbra/pty/test_tui.py` | 47 ok | AI |
| `test/umbra/docs.py` | 72 ok | AI |
| bootstrapper `test/pty/test_setup.py` | 36 ok | UI |
| `verify.sh` stages: bootstrapper (7), ai (5), theme (1), root (8) | 21 PASS | split |
| hub (branch): shared-contracts 13, markdown-ast-engine 11, hub-client 2, core-be 8, obsidian-bridge 6, web-android 5; e2e 4 | 45 + 4 | AI |
| `matrix` jobs | 29 success | UI |

Stage A's gate compares the AI rows; Stage B's compares the UI rows.

## 3. Findings

### F1. B1 is intermittent on `main`; the fix is waiting in an open pull request

`ci` on `main` failed on B1 ("a light OSC 11 reply preselects lux", `bootstrapper/test/pty/test_setup.py`). Root cause, from the branch `test/b1-trace` (robert-rocker/umbra#33): the scan's `sudo -n true` takes over the terminal while Bubble Tea waits for the background reply, and its flush eats the reply. Commit `2d661ba` runs the probe in its own session. B2 reproduces the race on purpose: it failed before that commit (run 44021168726) and passes after it.

Soak on CI (run 44022086375, job "soak"):

| Build | B1 failures in 150 runs | B2 failures in 10 runs |
|---|---|---|
| with `2d661ba` | 0 | 0 |
| `main` | 1 | — |

**Action:** drop the last commit of #33 (`26b8231`, "TEMP ci: soak B1 … remove before merge"), then merge #33. After that, `ci` on `main` should be green.

### F2. The mirror token cannot push workflow files

`mirror.sh` checks pass for all three mirrors; the push to `umbra-bootstrapper` is refused: "refusing to allow a Personal Access Token to create or update workflow `.github/workflows/ci.yml` without `workflow` scope". The freeze (#30) pinned the bootstrapper's own workflow by commit, so every split since then touches a workflow file.

Effect: the public `umbra-bootstrapper` is at `8481d4f` (2026-11-16) while the split of `main` is `e08b6170c`. It lacks the freeze: work-mode protection (#12), CONTRIBUTING, CODE_OF_CONDUCT, SECURITY, templates, CHANGELOG (#13, #14). The release tags also go out through this job, so this blocks the v1.0 tags.

**Action (operator only, in GitHub settings):** give the fine-grained `MIRROR_TOKEN` the repository permission **Workflows: Read and write** on `umbra-bootstrapper` and `omarchy-umbra-theme`, then re-run the failed job of run 44019805968. `umbra-ai` (`2e9b81b`) and `omarchy-umbra-theme` (`7b5161744`) are up to date.

### F3. `verify.sh` gives false failures as root or with a PATH wrapper

In this build environment, `verify.sh` first reported 18 PTY failures and 4 `install.zsh` failures. Neither is a defect of the code:

- As root, `umbra-setup` opens the root-only "Who will use this distro?" screen, which the PTY cases do not expect. As a normal user: 36/36.
- `install.zsh` builds a PATH from every command except Go. A shell wrapper earlier in the PATH (here an `rm` guard of the sandbox) ends up in it and breaks. Without the wrapper: 8/8.

CI runs as a normal user, so it never sees this. **Suggested:** `verify.sh` warns when `EUID` is 0, and `docs/testing.md` states the prerequisites (non-root, `zsh`, `shellcheck`, `gawk`). Not done in Stage 0, which only measures.

### F4. robert-rocker/umbra#34 should not be merged as it is

#34 carries the session branch: `hub/`, ADR 0049, the plan and this file. Decision D7 keeps `hub/` out of the repo that becomes Umbra-UI. Once Stage A has imported `hub/` into `umbra-ai`, remove `hub/` and `.github/workflows/hub.yml` from the branch. #34 is then docs only (ADR 0049, the plan, this baseline) and can merge.

## 4. Gate 0

Met when:

1. #33 is merged without its TEMP commit, and `ci` on `main` is green (F1);
2. the token has Workflows write, and `mirror` re-runs green with `umbra-bootstrapper` at the split of `main` (F2).

The counts in §2 stand as the baseline. If #33 adds B2, the bootstrapper PTY count becomes 37.
