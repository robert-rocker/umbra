# Two monorepos: Umbra-AI and Umbra-UI (proposal)

Superseded by ADR 0066 for the release, mirror and site parts.

**Superseded (2026-12-07):** by [consolidation.md](consolidation.md) and [ADR 0052](../adr/0052-one-monorepo-umbra.md): one monorepo, `umbra`, with `umbra-ai` in `ai/`. Kept as history.

**State:** approved 2026-11-28 ("Aprobado, empieza con la etapa 0"); Stage 0 in progress. Each stage ends at a gate the operator approves.
**Superseded in part (2026-12-01):** for Umbra-UI, Stage B is replaced by [umbra-ui.md](umbra-ui.md) (B0, split and go public as `umbra-ui`), which wins where they differ. **2026-12-02:** `umbra` is not renamed. It stays private, and `umbra-ui` is a new public repo whose `main` is a filtered mirror of it ([umbra-ui.md](umbra-ui.md) §4, B-1); this replaces D2's rename and Stage B step 4.
**Asked for:** "Hagamos un plan para verificación del monorepo, y organicemos los repositorios en 2 monorepos" — Umbra-AI (the vault template, Umbra AI, the Android app, the backend that talks to Google Tasks; next phases: verification, Google authentication, sync tuning) and Umbra-UI (themes and tool customization, OS, prompts, browser, the Linux and WSL bootstrapper).

Related: [ADR 0045](../adr/0045-private-monorepo-public-mirrors.md) (today's private monorepo with public mirrors), [ADR 0049](../adr/0049-umbra-hub-event-stream-poc.md) (the hub POC), [v1.0 plan](../release/v1.0-plan.md) (public surface tagged Dec 28).

## 1. Today

| Repo | What it is | Visibility |
|---|---|---|
| `umbra` | private monorepo: bootstrapper, themes, brand, site, web, the Go core `umbra`/`um`, `ai/`, `hub/` (branch only), docs, CI | private |
| `umbra-bootstrapper` | mirror of `bootstrapper/` (the one-liner's raw URL lives here) | public |
| `omarchy-umbra-theme` | mirror of `themes/omarchy/umbra/` | public |
| `umbra-ai` | mirror of `ai/` (identical on 2026-11-28) | private |
| the operator's routines repository | operator routines, finds the monorepo as `../umbra` or `UMBRA_ROOT` | private |

Couplings that a split must keep working:

1. **The `umbra` binary.** The bootstrapper's CI (`test-bootstrap.sh`, `test-scenario.sh`) builds `./cmd/umbra` from the root, because no release is pinned (`scripts/umbra-release.env` is empty, ADR 0034).
2. **The AI-Standard directory.** The bootstrapper's `ai` component runs `$UM_AI_DIR/tools/umbra_ai.py` and `$UM_AI_DIR/context` from a clone of `umbra-ai`.
3. **Brand tokens.** `themes/generate.py` writes `internal/theme/tokens_gen.go` into the core; the hub's web app copies the palette by hand.
4. **The vault template.** `verify.sh` checks that `umbra init` writes exactly `ai/vault-template/`.
5. **Mirrors.** `mirror.yml` pushes `projects.tsv` paths fast-forward only; `umbra-ai` is one of them.
6. **The bootstrapper's `um` item** (found in Stage A). It clones the core from `robert-rocker/umbra` (`UM_CORE_REPO_*`, `bootstrapper/env/wsl/install/common.sh`) and expects `scripts/install-umbra.sh` and `cmd/umbra` at the root of that clone. It also looks for the AI-Standard in `$UM_CORE_CLONE_DIR/ai`.

## 2. Target

### Umbra-AI (`robert-rocker/umbra-ai`, promoted from mirror to monorepo)

```
umbra-ai/
  standard/ adapters/ profiles/ routing/ tools/ evals/ context/ um-ai/   AI-Standard, unchanged paths (coupling 2)
  vault-template/                                                          the template for other users
  core/                 Go: cmd/umbra, internal/, test/umbra, share/zsh, go.mod   (the CLI: tasks, habits, review, init, ai)
  packages/             shared-contracts, markdown-ast-engine, hub-client
  apps/                 umbra-core-be (NestJS + Google Tasks), umbra-web-android, obsidian-umbra-bridge
  e2e/
  docs/                 adr/, plans/, umbra/ (CLI docs), verification/
  scripts/verify.sh     one entry point: Python, Go, pnpm + Turborepo
  pnpm-workspace.yaml  turbo.json
```

Keeping the AI-Standard at the root keeps coupling 2 as it is: the bootstrapper's `UM_AI_DIR` contract does not change.

### Umbra-UI (`robert-rocker/umbra-ui`, today's `umbra` renamed)

```
umbra-ui/
  bootstrapper/         → mirror umbra-bootstrapper (unchanged)
  themes/               generator and targets; themes/omarchy/umbra → mirror omarchy-umbra-theme (unchanged)
  brand/                the source of the palette and logos
  os/                   new home for OS-level customization as it grows (Omarchy, Hyprland, WSL, Windows Terminal)
  prompts/              Starship (confirmed, D5)
  browser/              new: browser theme and settings (nothing exists yet)
  site/ web/            homepage and docs site
  docs/  scripts/  .github/
```

Renaming keeps the issues (#6–#28, milestone `release-1.0`), Actions history, secrets (`MIRROR_TOKEN`) and the mirrors. GitHub redirects the old name; the one-liner does not depend on it (its raw URL is on `umbra-bootstrapper`).

### Where every path goes

| Today (`umbra`) | Destination | Note |
|---|---|---|
| `bootstrapper/`, `themes/`, `brand/`, `site/`, `web/` | UI | mirrors stay as they are |
| `cmd/`, `internal/`, `test/umbra/`, `share/zsh/`, `go.mod`, `go.sum` | AI `core/` | module path changes to `github.com/robert-rocker/umbra-ai/core` (mechanical import rewrite) |
| `ai/` | AI root | it already is the root of `umbra-ai` |
| `hub/` (branch `claude/blissful-euler-edwcpe`) | AI `packages/`, `apps/`, `e2e/` | imported from the branch, not merged into `umbra` first (D7) |
| `scripts/install-umbra.sh`, `scripts/umbra-release.env` | AI | the core's install and release pin |
| `scripts/test-bootstrap.sh`, `test-scenario.sh`, `scenarios/`, `wsl-*`, `test-all.sh`, `site-check.sh`, `wt-capture/`, `mirror.sh`, `container-checkout.sh` | UI | |
| `scripts/verify.sh` | both, split | each repo keeps its own stages |
| `scripts/test-privacy.sh`, `scripts/hooks/`, `install-hooks.sh` | both, copied | the vault leak guard applies to both |
| `.github/workflows/matrix.yml`, `mirror.yml`, `site.yml` | UI | |
| `.github/workflows/ci.yml` | both, split | |
| `.github/workflows/hub.yml` | AI | becomes part of AI's `ci.yml` |
| `docs/release/`, `docs/setup-tui/`, `docs/plans/{homepage,site,site-shots,installer-packages-shell,setup-integration}` | UI | |
| `docs/umbra/`, `docs/um-tui/`, `docs/plans/{core,plugin-contract}` | AI | |
| `docs/plans/direction.md`, `ROADMAP.md`, `STATUS.md`, `CHANGELOG.md` | UI, and a new set in AI | `direction.md` gets the split as an amendment |
| `docs/testing.md` | split | |
| `projects.tsv` | UI, without the `ai` line | `umbra-ai` stops being a mirror |

### ADRs

Each ADR goes to the repo its subject lives in and keeps its number. New ADRs continue from 0050 in each repo. Links between repos become full URLs.

- **UI:** 0004, 0006, 0011, 0012, 0013, 0017, 0019, 0020, 0021, 0022, 0023, 0024, 0025, 0037, 0038, 0039, 0040, 0042, 0043, 0044, 0045 (history; superseded by the split ADR).
- **AI:** 0002, 0005, 0018, 0028, 0030, 0031, 0032, 0033, 0034, 0035, 0036, 0046, 0047, 0048, 0049.
- **Cross-cutting, kept in UI and linked from AI:** 0007 (work mode), 0015 (licenses), 0027 (operator routines), 0029 (docs structure).

A new ADR, "Two monorepos", records the split and supersedes 0045's single-root part. Its mirror rule (public mirrors written by CI) stays.

### Contracts between the two repos after the split

| Contract | Owner | Consumer | How it is checked |
|---|---|---|---|
| `umbra` release: archives plus `checksums.txt` per version | AI (release workflow) | UI: `umbra-release.env`, bootstrapper CI | UI CI downloads the pinned release with a read-only token on `umbra-ai` (D4) and checks the sha256 |
| AI-Standard layout (`tools/umbra_ai.py`, `context/`) | AI | UI bootstrapper `ai` component | `scenarios/umbra-ai.sh` in UI against the pinned AI tag |
| `brand/tokens/umbra.json` | UI | AI (Go theme, web app CSS) | AI vendors a copy; AI CI fails if it drifts from the pinned UI tag |
| `vault-template/` = `umbra init` output | AI | — | AI's verify, as today |

## 3. Stages

Each stage leaves both sides green. Gates are the operator's.

### Stage 0 — baseline verification of the monorepo as it is (now)

Before moving anything, record what "green" means, so the split can be proven not to lose a test.

1. Run on `main`: `ci` (verify.sh), the **full** `matrix` (issue #6: 12 bootstrap cells, 12 scenario cells, 2 WSL cells), `site`. Fix or file what fails; the release needs this anyway.
2. Run `hub` on its branch (green on 2026-11-28: `hub` run 46199188603, `ci` run 46199188626).
3. Write `docs/verification/baseline-2026-11.md`: run ids, and per suite the number of tests (Go packages and tests, zsh suites, PTY, bootstrapper Go/PTY, bats, Python checks, the hub's 47 + 4), plus the last commit each mirror points to.

**Gate 0:** all workflows green, baseline written.

### Stage A — create Umbra-AI (now; does not touch the release surface)

1. Disable the `ai` mirror: remove its line from `projects.tsv` (the last mirrored commit stays in `umbra-ai`).
2. In `umbra-ai`, import with history (`git filter-repo --path … --path-rename …` on a fresh clone of `umbra`, then merge with `--allow-unrelated-histories`):
   - `cmd/ internal/ test/umbra share/zsh go.mod go.sum scripts/install-umbra.sh scripts/umbra-release.env` → `core/…`
   - `hub/*` from the branch → `packages/ apps/ e2e/` plus the root workspace files
   - `docs/umbra docs/um-tui docs/plans/core.md docs/plans/plugin-contract` and the AI ADRs → `docs/…`
3. Rewrite the Go module path and imports; move the hub's root files to the repo root.
4. AI `scripts/verify.sh`: AI-Standard checks, Go (`go vet`, build, `go test`, the zsh/PTY/docs suites, `umbra init` = `vault-template/`), pnpm + Turborepo build, test, typecheck. One `ci.yml` with the Postgres service, plus the e2e job.
5. Release workflow for `umbra` binaries (the first one satisfies ADR 0034's pin).
6. In `umbra`: freeze the moved paths. A CI check fails any change under `cmd/ internal/ test/umbra share/ ai/` with "moved to umbra-ai". The code stays there, read-only, until Stage B, so the v1.0 matrix keeps building as it does today.

**Gate A:** AI CI green with the same test counts as the baseline. `git log --follow` on five sampled files shows their full history. A fresh `umbra init` from AI's build matches `vault-template/`.

**Progress (2026-11-29).** Steps 1–4 are on the branches `claude/blissful-euler-edwcpe` of both repos. In `umbra-ai`: the core (44 commits) and the hub (2 commits) imported with history, the Go module renamed, one `verify.sh` and one `ci.yml`. In `umbra`: `ai` removed from `projects.tsv`, the `frozen` CI job (`scripts/check-frozen.sh`), `hub/` and ADR 0049 removed from the branch. What Stage A found:

- **Merge order.** Merge `umbra` (robert-rocker/umbra#34, which drops `ai` from `projects.tsv`) **before** the `umbra-ai` branch reaches `umbra-ai` `main`. In the other order, the next `mirror` run of `umbra` finds `umbra-ai` ahead of its split: `mirror.sh` pushes nothing, but the job goes red.
- **`um ai` outside a checkout.** `um ai` now finds the AI-Standard through `UM_AI_DIR`, or else in the checkout around `core/`. A release install has no checkout, so in Stage B the bootstrapper exports `UM_AI_DIR` (it already knows the clone).
- **Coupling 6.** In Stage B the bootstrapper's `um` item clones `umbra-ai` and runs `core/scripts/install-umbra.sh`; `find_umbra_ai` accepts the clone root. Core releases are tagged `core/vX.Y.Z` in `umbra-ai`.
- **History.** The imported core history reaches back to 2026-11-03, before M2, with commit messages from the private root. Fine while `umbra-ai` is private (D10). Before any public mirror of `umbra-ai` or the hub, audit that history and split with `mirror.sh`'s root-commit check.

### Stage B — slim `umbra` down to Umbra-UI (after the v1.0 tags, Dec 28)

1. UI's bootstrapper CI uses the pinned `umbra` release instead of building `./cmd/umbra` (`test-bootstrap.sh` lines 77–89, `test-scenario.sh` 46–56). The bootstrapper's `um` item clones `umbra-ai` and runs `core/scripts/install-umbra.sh`, and exports `UM_AI_DIR` (coupling 6).
2. Remove the moved paths. Split `verify.sh`, `ci.yml`, `docs/testing.md`; update the root README repo map (the `docs` stage checks it).
3. Move OS, prompt and browser material into `os/`, `prompts/`, `browser/` only as it grows; no empty directories (the repo map stage would flag them anyway).
4. ~~Rename `umbra` → `umbra-ui`.~~ Replaced on 2026-12-02: `umbra` stays private and `umbra-ui` is its filtered public mirror ([umbra-ui.md](umbra-ui.md) B-1). Update clones' remotes and the operator's private routines (`UMBRA_UI_ROOT`, `UMBRA_AI_ROOT`; `publication-audit.sh` and `migration-verify.sh` scan both).
5. Write the "Two monorepos" ADR in both repos; amend `direction.md`.

**Gate B:**
- UI's `ci` and full `matrix` are green, with the baseline's counts minus the suites that moved.
- `mirror.yml` still fast-forwards both public mirrors, and `mirror.sh` refuses nothing.
- In a fresh Ubuntu 26.04 and Arch container, the one-liner from the public raw URL installs and `umbra-setup` finishes.
- `test-privacy.sh` passes in both repos, and the operator's publication audit passes on both.

## 4. Umbra-AI after the split

### Phase 1 — verification (what ADR 0049 left unverified)

| # | What | How | Evidence |
|---|---|---|---|
| 1.1 | One green pipeline | AI `verify.sh` + CI from Stage A | run id |
| 1.2 | Android build | CI job: JDK 21 and Android SDK, `cap sync`, `assembleDebug`, APK as an artifact | APK built in CI |
| 1.3 | Android on a device | checklist: install, the 5 shortcuts and their deep links, offline capture in airplane mode, Pomodoro notification with the screen locked (Android 14+ `specialUse` service), notification permission, haptics | recording or screenshots per item |
| 1.4 | Obsidian plugin in Obsidian | test vault; checklist: catch-up on open, live update from the phone, tick → phone, typed line → one capture, outbox file while offline and after a restart, no echo (hub event count does not grow on idle) | hub log counts before and after |
| 1.5 | Home lab | `docker compose up` on the NAS, Tailscale Serve HTTPS, phone and desktop reach it over the tailnet; nightly `pg_dump`, plus a restore drill: drop the read models and the vault, replay, diff | diff empty |
| 1.6 | Performance | the proposal's "<15 ms" for quick views: p95 of `/views/*` with 10k and 100k events (autocannon), replay time | numbers in `docs/verification/` |
| 1.7 | Faults | kill the hub mid-commit, network flaps, a device clock 10 min ahead, two phones offline for a day | no lost or duplicated event; vault hashes equal on every node |
| 1.8 | Security pass | token handling, CORS, payload limits, `pnpm audit`, secret scan, a short threat model | findings filed |

Known gap found while planning: renaming, moving or deleting a note in Obsidian is not modeled yet (it becomes a new stream; deletes are ignored). Phase 1 records it; Phase 3 fixes it.

### Phase 2 — authentication with Google

1. **Google Tasks consent, server side.** `/auth/google/start` and `/auth/google/callback` on the hub: authorization code with PKCE and `state`, scope `tasks` only. The refresh token is stored encrypted at rest (AES-GCM, key from a secret), with revoke and re-consent in the app's settings. This replaces today's `GOOGLE_REFRESH_TOKEN` variable.
2. **To check before building:** a Google Cloud app in "Testing" status issues refresh tokens that expire after 7 days. The app must be published (unverified, single user) for a long-lived token. Also check whether Google accepts a redirect URI on the tailnet's `*.ts.net` HTTPS host, or whether the consent has to run through a loopback flow on the desktop. Both facts must be checked against Google's current documentation at the time.
3. **Who may talk to the hub.** Replace the shared `HUB_TOKEN` with per-device tokens issued by pairing (a QR code shown by the hub), revocable one by one. Optionally, "Sign in with Google": the hub verifies the ID token against an allowlist of one account (D9).
4. **Two-way Tasks.** Poll Google with `updatedMin`. Completion or reopening in Google becomes `TASK_STATUS_TOGGLED` from `core-server`. The ordering rule between Google's `updated` time and the HLC is decided in the phase's ADR.
5. **Tests:** contract tests against a fake Google server with recorded responses; refresh failure keeps effects pending and shows a banner in the app.

**Exit:** a capture on the phone with a fixed date appears in the Google Tasks app; completing it on either side completes it on the other; revoking access stops the effects cleanly.

### Phase 3 — tuning the sync

1. **One log, not two.** `um` (ADR 0035's per-device TSV and Syncthing) and the hub converge. Proposal: `um` writes to the hub when one is configured and keeps TSV as the offline fallback. A new ADR decides what Syncthing still carries.
2. **Partial replication and snapshots.** Clients subscribe to a set of streams and a time window instead of the whole log; per-stream snapshots; a size budget for IndexedDB. The server log stays append-only.
3. **Clock drift without data loss.** Today an event more than 5 minutes ahead is rejected, and the app rolls it back. Instead: the client learns its offset from `serverHlc` and re-stamps, or the hub accepts the event and flags it.
4. **Visible conflicts.** When last-writer-wins drops an editor section, keep the losing text in a conflict section or file. No silent loss.
5. **File lifecycle.** `NOTE_MOVED` and `NOTE_DELETED` events; renames keep their stream.
6. **Observability.** Projector lag, effect queue depth, per-device last-seen; a sync screen in the app.
7. **Continuous convergence check.** A nightly job compares vault hashes across the nodes.

**Exit:** the fault suite of 1.7 extended with drift, renames and two phones passes with zero lost edits; one month of daily use.

## 5. Umbra-UI after the split

The v1.0 plan stands (tags Dec 28, site Dec 20). After v1.0:

- **OS:** Omarchy, Hyprland, WSL, Windows Terminal; the existing bootstrapper phases.
- **Prompts:** Starship (D5, confirmed).
- **Browser:** new. Pick the browsers and the scope (theme only, or settings and extensions too) in its first ADR.
- **Tool themes:** as today, from `brand/` through `themes/generate.py`.

## 6. Decisions for the operator

| # | Decision | Recommendation |
|---|---|---|
| D1 | Where the Go core `umbra`/`um` goes | **Umbra-AI.** It is the vault and AI client (tasks, habits, review, `um ai`), and Phase 3 merges its event logs with the hub's. Umbra-UI installs its release. |
| D2 | Repo mechanics | **Rename `umbra` → `umbra-ui` and promote `umbra-ai`**, not two new repos: this keeps issues, milestones, secrets, Actions history and both mirrors. |
| D3 | Timing | **Stage 0 and A now, Stage B after the Dec 28 tags.** The release surface is all UI, and Stage B changes how its CI gets `umbra`. |
| D4 | How UI CI reads private Umbra-AI releases | A fine-grained read-only token on `umbra-ai` as a UI secret. Public users keep skipping the AI component (as `no-ai-access` tests today). |
| D5 | "Prompts" in Umbra-UI | **Confirmed 2026-11-28: Starship** ("Con prompts me refiero a Starship"). AI prompt files stay in Umbra-AI's AI-Standard. |
| D6 | The operator's routines repository | Stays a separate private repo; it learns both roots. |
| D7 | Merge the hub into `umbra` first? | **No.** Import it from its branch into `umbra-ai`, so it never lands in the repo that is about to become UI. |
| D8 | ADR numbers | Keep the numbers; new ADRs continue from 0050 in each repo. |
| D9 | Hub identity in Phase 2 | Per-device tokens by pairing first; Google sign-in as an option. |
| D10 | Visibility of Umbra-AI | Private, as ADR 0045 has it, with a public mirror of the hub (`umbra-hub`) when it is portfolio-ready. |

## 7. Risks

- **Moving the core breaks the release matrix.** Mitigated by D3 (the core stays frozen in place until after the tags) and by the Stage 0 baseline.
- **Private history leaking into a public mirror** (the 2026-11-07 incident). Mitigated: `mirror.sh` keeps its root-commit check; `umbra-ai` stays private; the future `umbra-hub` mirror gets the same split-and-check job.
- **Go module rename touches every import.** It is mechanical, but it must land in one commit with the tests green.
- **Two places to change during Stage A.** The freeze check in `umbra` makes the second place fail loudly.
