# Public umbra: one source repo, a fresh history

Status: implemented, pending the flip (the person's going-public steps, [runbook §6](../release/runbook.md#6-going-public-the-persons-steps)); approved 2026-12-11. Supersedes ADR 0059 (the public mirror) once done; ADR 0066 records it.

## Intent

`umbra` goes public with a fresh history, and becomes the one repository where Umbra is built, released, signed and documented. Most of today's machinery exists only because `umbra` is private. The person wants those workarounds gone and a clean slate:

- the allowlist mirror to `umbra-bootstrapper` (`mirror/public.txt`, `mirror/overlay/`, `scripts/publish-mirror.sh`);
- the publication audit that needs the operator's private notes;
- releases built in another repository;
- `[skip ci]` rationing of Actions minutes;
- the `umbra-ui` deploy repository that exists only so GitHub Pages can serve the site.

Once this is done, `main` is the stable line: it changes only through pull requests with green checks.

## Goals

1. `robert-rocker/umbra` is public. Its `main` starts from one root commit holding today's tree, cleaned. The author and committer of that commit are `Robert Carrillo <32170285+robert-rocker@users.noreply.github.com>`.
2. The old history is kept privately, never published:
   - a git bundle;
   - a private archive repository, `robert-rocker/umbra-archive`.
3. `umbra` holds all the code, including the TUI (approach A). It builds its own releases, with checksums and build provenance (attestations, which need a public repository: ADR 0038). It serves its own site on GitHub Pages, and is the project SignPath signs.
4. `umbra-bootstrapper` keeps only what users already rely on:
   - the stable one-liner URLs `…/umbra-bootstrapper/main/install.sh` and `install.ps1`;
   - its existing releases.
5. A ruleset protects `umbra`'s `main`. Changes go through a pull request, with the CI checks passing. Force-push and deletion are blocked.

## Non-goals

- **The vault.** It stays a separate private backup (ADR 0002). Its redesign gets its own design session. Nothing here depends on it.
- **Splitting the Go module, or moving code out of `umbra`.** `config/` and `manifests/` stay: the binary embeds both.
- **Changing what the installers or `umbra setup` do.** Only where they download releases from changes.
- **The Omarchy theme mirror** (`projects.tsv`, `mirror.yml`, `omarchy-umbra-theme`). `omarchy theme install` needs a repository whose root is the theme. That is a product need, not a privacy workaround, so it stays.

## Anti-goals

This fails if any of these happen, even when everything else works:

- **Private material goes public.** Examples:
  - work names, hostnames, Ticket keys or company URLs;
  - a personal e-mail address (it is in today's history);
  - links to private repositories (`umbra-ops`, the vault);
  - private plan content.
- **The old history is lost.**
- **The existing one-liners break**, including `UMBRA_VERSION` pins to releases made before the move.
- **Something is published or force-pushed without the person's explicit go-ahead at that moment.**

## Approaches

- **A, chosen.** Everything in `umbra`. `umbra-bootstrapper` becomes the entry door: its two scripts hand over to `umbra`'s, and its old releases stay. This removes the most workarounds. The cost is that the bootstrapper repository loses almost all of its content, and SignPath's application points at `umbra`.
- **B, not chosen.** The TUI lives in `umbra-bootstrapper` as its own Go module that imports `umbra` at a pinned version. It was rejected because almost every S4 task changed the engine and the TUI together. Under B each such change would be two pull requests and a version bump.
- **C, not chosen.** Like A, but `umbra` publishes its releases into `umbra-bootstrapper`. It was rejected because it needs a cross-repository token, which is exactly the kind of workaround this removes.

## Decided by the person

- Approach A.
- `config/` stays in `umbra`.
- The vault stays a private backup and gets its own design later.
- A fresh history. Identity: name `Robert Carrillo`, user `robert-rocker`, the noreply email.
- `main` becomes the stable line, protected by a rule.
- The assistant cannot change repository settings, so the person does these by hand, from steps the work provides:
  - visibility;
  - the ruleset;
  - Pages;
  - secrets.

## The design

### 1. Before anything changes

1. Merge PR #62 (S4) into `main`. That is the person's step.
2. **Back up.**
   - Make a `git clone --mirror` of `umbra` and of `umbra-bootstrapper`, then a `git bundle --all` of each. Keep the bundles outside any public repository.
   - Push the mirror of `umbra`, all branches and tags, to the new **private** `robert-rocker/umbra-archive`.
   - Check that the archive's refs match the original's before going on.

### 2. Clean the tree

This happens on a working branch of today's repository, so every change is reviewable.

- **Remove the mirror machinery:**
  - `mirror/public.txt`, `mirror/overlay/`, `scripts/publish-mirror.sh` and its test;
  - the publication audit and every reference to it in `verify.sh` and the docs.

  Keep these, because a public repository needs them more:
  - the privacy scan;
  - the pre-commit hook.
- **Root files.** Move `LICENSE` (MIT), `SECURITY.md` and the code signing policy and privacy sections from `mirror/overlay/` to the root. The root README absorbs the mirror README's install and verify text. Copyright lines become `Robert Carrillo`, in the root, `ai/` and `themes/omarchy/umbra/` LICENSE files.
- **Releases.** Port the mirror's `release.yml` to `umbra`'s own release workflow:
  - build, checksums, attestations;
  - the AI bundle;
  - a placeholder step for SignPath signing, which stays off until the application is approved.
- **The installers.**
  - `install.sh` and `install.ps1` default to downloading releases from `robert-rocker/umbra`.
  - The Go constant `installScriptURL` (`cmd/umbra/setup_windows_flow.go`) points at `umbra`'s `install.sh`.
  - A pinned version older than the first `umbra` release still downloads from `umbra-bootstrapper`'s releases. The builder decides how: for example, a version cutoff in both scripts.
- **The site.** `site.yml` deploys to `umbra`'s own Pages with GitHub's Pages actions, under `SITE_BASE=/umbra/`. The `umbra-ui` repository, `SITE_DEPLOY_TOKEN` and every reference to them go.
- **CI.** The `[skip ci]` rule and the Actions-minutes notes in the docs end, because public repositories have free minutes. Workflows run on PRs to `main`, and those checks become the ruleset's required checks.
- **Docs.**
  - New ADR 0066, "umbra is public; one source repo". It supersedes ADR 0059 and the private-root parts of ADR 0045, and notes ADR 0002 (the vault, deferred).
  - Rewrite the runbook for the new release, site and signing steps.
  - Fix old links: for example `Robertcl795/...` in `CHANGELOG.md` and older ADRs.
- **The audit**, before the tree is frozen:
  1. Run the privacy scan over the whole tree.
  2. Review by hand everything that was never public: `docs/` (plans, measurements, STATUS, ROADMAP), `web/`, `ai/orchestrator/` and its examples, and `CONTEXT.md`. Look for work names, hostnames, Ticket keys, private repository names, emails and personal data.
  3. Remove or rewrite every finding.
  4. The person runs `scripts/publication-audit.sh` with the vault one last time before deleting it. This is the only run that sees the vault's word lists.

### 3. The fresh history (needs the person's go-ahead, on the spot)

1. From the cleaned tree, create one orphan commit. Author and committer: `Robert Carrillo <32170285+robert-rocker@users.noreply.github.com>`. The message names the archive.
2. Force-push it as `umbra`'s `main`.
3. Delete every other branch and tag on `umbra`. They live on in the archive.
4. Close or retarget any pull request left open.

### 4. Going public

All of these are the person's steps, in GitHub settings:

1. Make `umbra` public.
2. Turn on Pages with source "GitHub Actions".
3. Add the ruleset on `main`:
   - require a pull request;
   - require the CI checks;
   - block force-push and deletion.
4. Remove the secrets that are no longer needed.

The first public release tag is cut from `main` after the ruleset is on.

### 5. `umbra-bootstrapper`

- It keeps its history and its releases: pinned installs and their tags still resolve.
- One new commit replaces the code with:
  - `install.sh`, which runs `umbra`'s `install.sh` from `main` and passes its arguments on;
  - `install.ps1`, which runs `umbra`'s `install.ps1`, ASCII with no BOM;
  - a short README that says Umbra lives in `umbra`, and keeps the LICENSE.
- Its workflows go, except what still serves the old releases. The repository stays public.

### 6. SignPath

The application's homepage and download URL point at `umbra`, using the README section `#code-signing-policy`. The signing step in `umbra`'s release workflow is turned on after approval.

## Settled after the builder check

- **Required checks.** The ruleset requires only the `ci.yml` jobs that run on every pull request: `core · ubuntu-latest`, plus the other `core · <os>` jobs and the `/tui` job, whatever names the cleaned `ci.yml` gives them. `ci.yml` must have no path filter on `pull_request`. `e2e.yml`, `matrix.yml` and `site.yml` are path-filtered or slow, so they are not required. The builder fixes the job names before the freeze, and the person's ruleset steps list them exactly. *(the assistant's call)*
- **Admin bypass.** The person keeps their administrator bypass on the ruleset (decided by the person). It is for emergencies only, for example a check broken by something outside the code. Every normal change goes through a pull request.
- **Old pinned installs.**
  - `umbra-bootstrapper` has releases `v0.2.0` to `v2.1.0`. `umbra`'s first release is `v3.0.0`.
  - The cutoff is the major version. A pin below `v3` downloads from `umbra-bootstrapper`; `latest` and `v3` or later download from `umbra`.
  - `UMBRA_REPO` and `UMBRA_RELEASE_URL` keep their meaning: an explicit override always wins over the cutoff.
  - Checksum verification applies to every release. Attestation verification applies only where the release has attestations.
- **The old site URL.** `umbra-ui` was never created and the site was never published, so no URL needs to keep working. Its references are removed.
- **The audit.**
  - The builder writes every finding to one list in the plan's workspace, with the file, the line, what it is, and the fix: removed, or rewritten generically.
  - References to `umbra-ops`, the vault, `.superpowers/` and `.claude/` content are removed, or rewritten as "the operator's private notes".
  - `Robertcl795` becomes `robert-rocker`, or `Robert Carrillo` where a name is meant.
  - The person reads the findings list and signs off before the force-push. The privacy scan and the last vault run must both come back clean.
- **`tui/` stays its own Go module inside `umbra`.** That keeps A1: the root `go.mod` has no `require`. CI and `release-dist.sh` keep building both modules.
- **SignPath wiring.**
  - The signing step runs only when the repository variable `SIGNPATH_ENABLED` is `true`; otherwise it is skipped, never failed.
  - It signs `umbra.exe` and `umbra-tui.exe` before they are zipped. Checksums and attestations are computed after signing.
- **Secrets.**
  - Known today: `MIRROR_TOKEN`, kept for the Omarchy mirror, and `SITE_DEPLOY_TOKEN`, which may not exist and is removed if it does.
  - The person's checklist says to review Settings → Secrets and variables, Environments, and Dependabot before the flip, because the assistant cannot read them.
- **The Omarchy mirror after the fresh history.**
  - `scripts/mirror.sh` keeps the split's commit ids and refuses a split that is not a fast-forward. The fresh root breaks that continuity.
  - `mirror.sh` therefore changes to snapshot mode for this project: when the theme's tree differs, it adds one commit on top of the mirror's `main` with the new tree. There is no force-push, and the mirror's history and tags stay.
  - Tags named `omarchy-umbra-theme/v*` are re-created on the new history only when a new theme release is cut. *(the assistant's call)*
- **Other branches, tags and pull requests.**
  - Every `umbra` branch other than `main` is deleted at the force-push, and so is every tag. All of them stay in the archive.
  - PR #62 is merged before the freeze. Any other open pull request is listed for the person before the force-push.
- **Verification before the force-push.** The cleaned tree must pass:
  - `scripts/verify.sh`;
  - the privacy scan;
  - the Go tests of both modules;
  - a dry-run release with `release-dist.sh` for every platform;
  - a scratch run of the new installers against that dry-run release, with a local release URL.

## Left to the builder

- **The version cutoff for old pinned releases**, and how the installers express it.
- **The first public version number.** Proposed: `v3.0.0`, because the release location changes. This is the assistant's call; the person can change it.
- **Future commit identity.** Proposed: pull requests are squash-merged by the person, so `main` shows `robert-rocker` as committer. Commits made in sessions keep the `Co-Authored-By` trailer. This is the assistant's call.
- **Task order and test strategy.** Each step that touches the remote waits for the person's go-ahead: the archive push, the force-push, the bootstrapper commit.
