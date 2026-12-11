# Status

Session log for the v1.0 release work (the brief is in the operator's private notes). Resume with "Read STATUS.md and continue."

**Last updated:** 2026-11-16 · **Branch:** `fix/matrix-scenarios` · #29 and #30 are merged to `main` (2026-11-16)

## Done this session

| Phase | What | Where |
|---|---|---|
| 0 (inline) | Static audit: philosophy against the tests, release readiness per repo, the install command | `docs/release/v1.0-plan.md` §2 |
| 1 | Dated plan to Dec 31, scope, cut order | `docs/release/v1.0-plan.md` |
| 1 | CI matrix: distro × profile × theme, a scenario per principle, WSL, privacy | `.github/workflows/matrix.yml`, `scripts/test-bootstrap.sh` (`UM_TEST_THEME`), `scripts/test-scenario.sh`, `scripts/scenarios/exits.sh`, `scripts/test-privacy.sh` |
| 1 | 4 milestones and 23 issues (#6–#28, label `release-1.0`) on the private root | GitHub |
| 2 | Site built: hero A "Totality", landing, philosophy, 12 docs pages, generated reference, FAQ, roadmap, changelog, contributing, security | `web/`, `docs/plans/site.md`, `.github/workflows/site.yml` |
| 3 | Release-notes draft, announcement drafts, launch checklist, first-48-hours triage, CHANGELOG entry | `docs/release/` , `CHANGELOG.md` |
| 4 | OSS shortlist (11), upstream tools (10), three picked issues, tracker | the operator's private notes |

## Verified, and not

| Verified here | Result |
|---|---|
| `scripts/test-privacy.sh` | pass: 9 hook fixtures, no home path or address in tracked files; planted data is caught |
| `bash -n` on every changed or new script; YAML parse of both workflows | pass |
| `themes/generate.py --drift`, `--check`; `scripts/site-check.sh` | pass |
| Site: build, links (with and without a base path), contrast in both themes | pass |
| Site: Lighthouse 12 behind gzip | 99–100 performance, 100 accessibility on four pages |
| Site: screenshots at 1440px and 390px, both themes, reduced motion | reviewed; no horizontal scroll |

| **Not** verified | Why |
|---|---|
| 10 of the 12 bootstrap cells, 9 of the 12 scenario cells, both WSL cells | pull requests run a subset; the full matrix can only be started once `matrix.yml` is on `main` (#6) |
| `site.yml`'s publish job | never run; needs a deploy repo and a token |
| The visual reference | Dribbble returned an empty page and the browser extension was not connected; the design uses the brand tokens only |
| Facts marked **verify** in the OSS shortlist (the operator's private notes) | CLA rules, Starship's founder, where Omarchy themes are announced |
| Anything locally that needs Docker or Go | not usable on this machine; CI is the only place the container suites and `verify.sh` have run |

## First CI run (PR #29, 2026-11-16)

Cells that ran: `ubuntu · personal · umbra`, `arch · work · lux`, `ubuntu · exits`, `ubuntu · no-ai-access`, `arch · omarchy`, `privacy`, `verify`, site `build`. All pass now. What the run found:

| Failure | Cause | Fix |
|---|---|---|
| shellcheck note in `test-privacy.sh` | new script | rewritten line |
| No logs kept | `upload-artifact` skips dot directories | logs go to `test-runs/`; failed checks are printed in the job |
| `omarchy`: pacman check | the check expected `pacman -S` at line start; the installer calls `sudo -n pacman -S` | the check accepts both |
| Bootstrap cells: `umbra` smoke, extra, install, doctor | no Go in the containers, no `umbra` release pinned | `test-bootstrap.sh` builds `umbra` on the host and copies it in |
| Bootstrap cells: `15_pwsh7.sh` | checks PowerShell 7 on the Windows side | the harness skips it |
| Bootstrap cells: doctor "modo" check | no Spanish locale in the container | the check pins `UM_LANG=es` |
| `07_devstack.sh`, intermittent | `fnm ls \| grep -q` under `pipefail` | reads the list first. A real bug in the public doctor, older than this branch |
| `TestParsesWhatBashWrites`, about one run in three | `date` in the bash child a few ms ahead of `time.Now` | five seconds of tolerance. Two green runs since; not proof |

`bootstrapper/scripts/verify.sh` now names the failing Go or PTY test in its reason line, because only that line reaches the CI log.

## Decisions

Superseded by [ADR 0066](docs/adr/0066-umbra-is-public.md): umbra is public (the lines about a private core and a private root below are history).

| Decision | By |
|---|---|
| v1.0 is the public surface: Umbra Setup, the Omarchy theme, the site. The core stays `0.x` and private | operator, 2026-11-15 |
| Hero A, "Totality" | operator, 2026-11-15 |
| Site on GitHub Pages at the `github.io` address; no domain | operator, 2026-11-15 |
| Supported targets for v1.0: WSL and native Ubuntu 26.04 and Arch, Omarchy. Fedora cut to Planned | ruling, `v1.0-plan.md` §6 |
| The matrix's theme axis is the first-install variant | ruling, `v1.0-plan.md` §6 |
| Stack: Astro + Starlight, in a new `web/`; `site/` stays until `web/` is live | ruling, `docs/plans/site.md` §3 |
| Issues filed on the private root only | ruling, `v1.0-plan.md` §6 |

## Next

1. The full matrix: #29 is on `main`, so it can run (Actions → `matrix` → Run workflow; the nightly run was removed on 2026-12-08). Fix what it finds (#6).
2. Freeze milestone (Dec 6), in progress on the branch `release/freeze`: see the section below.
3. OSS: next steps in the operator's private notes.
4. Send screenshots of the visual reference if the textures and type should follow it.

## Freeze milestone (Dec 6)

| Issue | State |
|---|---|
| #7 R-02 pin actions | done: none left unpinned |
| #11 R-06 `wsl.conf` backups | answered: the code backs up only on change; `docs/testing.md` was stale. The WSL cell now runs twice |
| #12 R-07 work-mode flip | **a real bug, fixed**: `--yes` with no `--profile` installed personal over a work machine |
| #13 R-08 supported systems | done in the public README; Fedora under Planned |
| #14 R-09 community files, bootstrapper | written. Still to do by hand: enable private vulnerability reporting on the public repo |
| #6 R-01 full matrix | ran on `main` at `b45f8ae` (run 43965254241): all 12 bootstrap cells and both WSL cells pass; `desktop` and `umbra-ai` failed on both distros, both test-side (see below) |
| #8 R-03 vendor pins, #9 R-04 pinned install, #10 R-05 uninstall, #15 R-10 theme repo files, #28 R-23 core wording | not started |

Resolved by [ADR 0066](docs/adr/0066-umbra-is-public.md): `umbra` is the public repository, so pull requests are made on it and squash-merged with the button.

## Full matrix, first run (2026-11-16)

| Cell | Cause | Fix (branch `fix/matrix-scenarios`) |
|---|---|---|
| `desktop`, both distros | the check anchors on the command name, but the installer calls `sudo -n …` and probes with `sudo -n true` | the sudo stub in `scenarios/lib.sh` logs the command without `-n` and skips the probe |
| `umbra-ai`, both distros | no Go in the container and no pinned `umbra` release | `test-scenario.sh` builds `umbra` on the host and adds it to the sources, as `test-bootstrap.sh` does |

The same `-n` prefix had made the Omarchy check "never `pacman -Sy` or `-Syu`" pass without testing anything; with the stub fixed it tests again.

Open: PTY test B1 fails about one `verify` run in six (#31). Not fixed; needs Go locally.

## A commit that carried someone else's work

Commit `7f35d5a` ("test(verify): the Go reason line carries the failing assertion's message") was made with `git add -A` while other work sat uncommitted in the same tree. It also committed the void and lux Omarchy themes: `themes/generate.py`, `themes/omarchy/umbra-void/`, `themes/omarchy/umbra-lux/`, their copies in `bootstrapper/themes/`, `brand/README.md`, `scripts/verify.sh` and one CHANGELOG line. That work is on `main` through #29 under the wrong message. CI was green with it. Commits since then stage files by name.

## Blockers

- Docker access for this user and a Go toolchain, to run the container suites and `verify.sh` locally. Until then every check of that kind costs a CI round trip.
- Publishing the site needs a public deploy repo, a token, and your approval (#21).
