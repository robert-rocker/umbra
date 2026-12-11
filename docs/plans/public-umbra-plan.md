# Public umbra Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `robert-rocker/umbra` becomes the one public source repository. Its `main` restarts from a single audited root commit. It builds its own releases and site. `umbra-bootstrapper` becomes the stable entry door.

**Architecture:**
- Clean today's tree on a working branch, with every change reviewed: the mirror machinery goes, the installers learn a v3 cutoff, the releases, the site and the Omarchy mirror are rewired, and the private material is audited out.
- Then snapshot the tree as one orphan commit and force-push it as `main`.
- The person flips the repository's settings.
- `umbra-bootstrapper` gets one shim commit.
- The old history goes first to a private archive.

**Tech Stack:** bash, GitHub Actions, Go (unchanged modules), Astro (the site), PowerShell 5.1 (the installers), `gh api`.

**Spec:** `docs/plans/public-umbra-design.md` (approved 2026-12-11).

## Global Constraints

- **Identity of the fresh root commit**, author and committer: `Robert Carrillo <32170285+robert-rocker@users.noreply.github.com>`.
- **Go modules.** The root `go.mod` gets no `require` (A1). `tui/` stays its own Go module.
- **Gated actions.** Each needs the person's explicit go-ahead at that moment:
  - the push to `umbra-archive`;
  - the force-push of `main`;
  - deleting branches and tags;
  - the `umbra-bootstrapper` commit;
  - any push to `omarchy-umbra-theme`.
- **Settings are the person's to change**: visibility, Pages, the ruleset, secrets. The assistant writes the steps; it never tries to change them.
- **CI rationing until the flip.** Until `umbra` is public, every commit subject carries `[skip ci]`, and after each push `gh api "repos/robert-rocker/umbra/actions/runs?head_sha=$(git rev-parse HEAD)" --jq .total_count` must print `0`.
- **Versions.** The first `umbra` release is `v3.0.0`. A pin below `v3` resolves to `umbra-bootstrapper`'s releases. `UMBRA_REPO` and `UMBRA_RELEASE_URL` always win over the cutoff.
- **SignPath.** The signing step runs only when the repository variable `SIGNPATH_ENABLED` is `true`, and is skipped otherwise. It signs `umbra.exe` and `umbra-tui.exe` before zipping; checksums and attestations come after.
- **Things that stay.** `config/`, `manifests/`, the privacy scan and the pre-commit hook stay, and so do `projects.tsv`, `mirror.yml` and `omarchy-umbra-theme`.
- **Stale references.** No reference to `umbra-ops`, the vault, `umbra-ui`, `SITE_DEPLOY_TOKEN`, `publish-mirror.sh` or `Robertcl795` may survive in the tree, except in the Status lines of superseded ADRs. `Robertcl795` becomes `robert-rocker`, or `Robert Carrillo` where a name is meant.
- **Scripts.** `install.ps1` and every `.ps1` stay ASCII with no BOM, and never change the execution policy.
- **No model identifiers** in code or docs. Commits end with the session's trailer lines.

## Review Focus

1. **A person who pins an old release keeps getting it.** `UMBRA_VERSION=v2.1.0` must install from `umbra-bootstrapper`, while `latest` and `v3.0.0` install from `umbra`. Task 2: `t_pin_old_release`, `t_pin_new_release`, `t_override_wins`.
2. **The bootstrapper one-liner forwards arguments and environment.** `curl …/umbra-bootstrapper/main/install.sh | bash -s -- setup --mode work` with `UMBRA_VERSION` set must reach `umbra`'s installer unchanged (the arguments are an `umbra` command line). Task 10: `t_shim_forwards`.
3. **Private material in files that were never public.** That covers `docs/`, `web/`, `ai/orchestrator/`, `STATUS.md`, `ROADMAP.md` and `CONTEXT.md`. The audit list must be signed off before the force-push (Task 7, Task 8).
4. **The Omarchy mirror after the fresh root.** Its first run must add one commit on top, never force, and keep the mirror's history and tags. Task 4: `mirror.sh: a project with a new root is snapshotted, not forced`.
5. **A release with signing off.** It must still publish every asset with checksums and attestations, and none of its steps may fail. A release with signing on must checksum the signed bytes. Task 3: `t_phases_equal_all`, plus a workflow lint of the step order.

---

### Task 1: Archive the old history (gated)

**Files:** none in the tree. Creates the private repository `robert-rocker/umbra-archive`, and bundles in `$SCRATCH/archive/`.

- [ ] **Step 1: Make the bundles.**
  ```bash
  git clone --mirror https://github.com/robert-rocker/umbra.git
  git -C umbra.git bundle create umbra-all.bundle --all
  ```
  Do the same for `umbra-bootstrapper`. Then run `git bundle verify` on each. Expected: `is okay`.
- [ ] **Step 2: Ask the person for the go-ahead.** Then create the archive:
  ```bash
  gh api user/repos -f name=umbra-archive -F private=true
  ```
  Attach it with `add_repo` (push access), then:
  ```bash
  git -C umbra.git push --mirror <archive url>
  ```
- [ ] **Step 3: Verify.** Run `git ls-remote` on both the archive and `umbra`. Expected: identical ref → sha lists.
- [ ] **Step 4: Ledger.** Record the bundle paths, the sha256 of each bundle, and the ref count. Tell the person to copy the bundles off this machine; the scratchpad is temporary.

### Task 2: Installers download from `umbra`, with the v3 cutoff

**Files:**
- Modify: `install.sh:9-55`, `install.ps1:8-25`, `cmd/umbra/setup_windows_flow.go:47`
- Test: `scripts/test-install.sh`, `cmd/umbra/setup_windows_flow_test.go`

**Interfaces:**
- Produces: the default repository `robert-rocker/umbra`, and `installScriptURL = "https://raw.githubusercontent.com/robert-rocker/umbra/main/install.sh"`.
- The cutoff rule, the same in both scripts: if `UMBRA_RELEASE_URL` is set, use it. Otherwise, if `UMBRA_REPO` is set, use it. Otherwise, if `UMBRA_VERSION` is a tag `vN.…` with `N < 3`, use `robert-rocker/umbra-bootstrapper`. Otherwise use `robert-rocker/umbra`.

- [ ] **Step 1: Write the tests in `scripts/test-install.sh`.** They resolve the download base without downloading, through an `UMBRA_DRY_BASE=1` mode that prints `base_url` and exits 0:
  - `t_pin_old_release`: `UMBRA_VERSION=v2.1.0` prints `https://github.com/robert-rocker/umbra-bootstrapper/releases/download/v2.1.0`.
  - `t_pin_new_release`: `UMBRA_VERSION=v3.0.0` prints `https://github.com/robert-rocker/umbra/releases/download/v3.0.0`.
  - `t_latest`: an empty version prints `https://github.com/robert-rocker/umbra/releases/latest/download`.
  - `t_override_wins`: `UMBRA_REPO=me/fork UMBRA_VERSION=v2.1.0` prints `https://github.com/me/fork/releases/download/v2.1.0`.
  - `t_ps1_cutoff_static`: `install.ps1` contains the same cutoff, checked statically with grep for `umbra-bootstrapper` inside a version branch, and with `[skip]` when `pwsh` is absent.
- [ ] **Step 2: Run and watch them fail.**
  ```bash
  bash scripts/test-install.sh
  ```
  Expected: the new checks FAIL.
- [ ] **Step 3: Implement the cutoff** in both scripts. Update the header comments.
- [ ] **Step 4: Go.** In `cmd/umbra`, `TestUnattendedHandoffScript` expects the `umbra` URL. Update its expected script, watch it fail, then change the constant.
- [ ] **Step 5: Run the checks.** Expected: all PASS.
  ```bash
  bash scripts/test-install.sh && go test ./cmd/umbra/
  ```
  Also run `GOOS=windows go build ./...`. Check `install.ps1` for ASCII with no BOM.
- [ ] **Step 6: Commit.** Message: `feat(install): download releases from umbra; pins below v3 from umbra-bootstrapper [skip ci]`.

### Task 3: `umbra`'s own release, with attestations and the gated signing step

**Files:**
- Modify: `.github/workflows/release.yml`, `scripts/release-dist.sh`
- Test: create `scripts/test-release.sh`, and add it to `scripts/verify.sh` as `stage_release`.

**Interfaces:**
- Produces: `RELEASE_PHASE=build|package|all` for `scripts/release-dist.sh <version> <dir>`. The default is `all`.
  - `build` leaves the binaries in `<dir>/stage/<os>_<arch>/`.
  - `package` zips and tars them, and writes `checksums.txt`.

- [ ] **Step 1: Tests** in `scripts/test-release.sh`, for the host platform only:
  - `t_phases_equal_all`: running `build`, then `package`, gives a `checksums.txt` identical to the one from `all`.
  - `t_package_after_change`: changing a staged binary between `build` and `package` changes its checksum line. This proves that checksums are computed after signing.
- [ ] **Step 2: FAIL, then implement the phases, then PASS.**
- [ ] **Step 3: Workflow.** Make `release.yml` follow the mirror overlay's (`mirror/overlay/.github/workflows/release.yml`):
  - **Trigger:** on tag `v*` only. Remove `workflow_dispatch`, the snapshot version and the "testing only" comment.
  - **Permissions:** `id-token: write` and `attestations: write`.
  - **Steps, in order:**
    1. test both modules;
    2. `RELEASE_PHASE=build`;
    3. the signing step, with `if: vars.SIGNPATH_ENABLED == 'true'`. Its body is a comment that names the SignPath action to add after approval, plus `exit 1`, so a mistaken enable fails loudly;
    4. `RELEASE_PHASE=package`;
    5. `attest-build-provenance` with `subject-checksums: ./dist/checksums.txt`;
    6. publish the release.
  - **Pinned SHAs:** reuse the overlay's.
- [ ] **Step 4: Lint.** Add a check to `scripts/test-release.sh` that `release.yml` lists the steps `RELEASE_PHASE=build`, `SIGNPATH_ENABLED` and `RELEASE_PHASE=package` in that order. Use `grep -n` to compare the order.
- [ ] **Step 5: Run.**
  ```bash
  bash scripts/test-release.sh && bash scripts/verify.sh
  ```
  Expected: PASS.
- [ ] **Step 6: Commit.** Message: `feat(release): umbra releases itself, attested, with a gated signing step [skip ci]`.

### Task 4: The Omarchy mirror survives a new root

**Files:**
- Modify: `scripts/mirror.sh:17-118`, `.github/workflows/mirror.yml` (comments)
- Test: create `scripts/test-projects-mirror.sh` from the `mirror.sh:` checks now in `scripts/test-mirror.sh:120-140`. Run it from `verify.sh`'s `stage_projects`.

**Interfaces:**
- When the split's root commits differ from the mirror's, and the split tree differs from the mirror's `main` tree, `mirror.sh` makes one commit on top of the mirror's `main` with the split's tree. It pushes without `--force`.
  - Author and committer: the same identity as the fresh root.
  - Message: `Snapshot of <path> at <monorepo sha>`.
- An identical tree pushes nothing. Every other refusal stays as it is.
- The private-history guard (`private_in`) is removed together with its pre-M2 root list: the fresh root has no private history.

- [ ] **Step 1: Tests.** Keep the two existing checks. Add:
  - `mirror.sh: a project with a new root is snapshotted, not forced`: build a monorepo with a fresh orphan root holding a changed theme. After the run, the mirror's `main` has the old tip as its first parent, has the new tree, and keeps the mirror's tags.
  - `mirror.sh: a new root with the same tree pushes nothing`.
- [ ] **Step 2: FAIL, then implement, then PASS.**
  ```bash
  bash scripts/test-projects-mirror.sh
  ```
- [ ] **Step 3: Commit.** Message: `feat(mirror): a project mirror takes a snapshot commit when the monorepo restarts its history [skip ci]`.

### Task 5: Remove the public-mirror machinery

**Files:**
- **Delete:** `mirror/` (after moving out what stays), `scripts/publish-mirror.sh`, `scripts/test-mirror.sh` (its `mirror.sh` checks already moved in Task 4), `scripts/publication-audit.sh`.
- **Create at the root**, from `mirror/overlay/`:
  - `LICENSE`, with `Copyright (c) 2026 Robert Carrillo`;
  - `SECURITY.md`.
- **Modify:**
  - `README.md`: absorb the overlay README's Install, Verify a release, Code signing policy and Privacy sections. Its one-liners point at `umbra-bootstrapper/main/…`, which stay the public URLs.
  - `scripts/verify.sh`: remove `stage_mirror` and the mirror wording in `stage_docs`. Keep `stage_no_vault_tracked`: the vault must never be committed to a public repository.
  - `scripts/privacy-scan.py`, `scripts/site-assets.sh`, `web/scripts/links.mjs`: drop their mirror and vault branches.
  - `.gitignore`, if it names `vault/`.

- [ ] **Step 1:** Delete, move and edit as listed.
- [ ] **Step 2: Search.** Expected: no output.
  ```bash
  git grep -nE 'publish-mirror|publication-audit|mirror/public|mirror/overlay|stage_mirror'
  ```
- [ ] **Step 3: Verify.** Expected: PASS.
  ```bash
  bash scripts/verify.sh && bash scripts/test-privacy.sh && bash scripts/test-hook.sh
  ```
- [ ] **Step 4: Commit.** Message: `refactor: umbra is its own public repo; the allowlist mirror and its audit go [skip ci]`.

### Task 6: The site on `umbra`'s Pages

**Files:**
- Modify: `.github/workflows/site.yml`, `web/astro.config.mjs` (if it hard-codes `/umbra-ui/`), `web/README.md`

- [ ] **Step 1: Rewrite `site.yml`.**
  - It keeps the check job.
  - A `deploy` job runs only on `workflow_dispatch` with `publish=true`, from `main`. It uses `actions/configure-pages`, `actions/upload-pages-artifact` and `actions/deploy-pages`, with `permissions: pages: write, id-token: write`, the environment `github-pages`, and `SITE_BASE: /umbra/`.
  - Pin the actions by SHA, following the repository's existing convention.
  - Remove `DEPLOY_REPO`, `SITE_DEPLOY_TOKEN` and the gh-pages push.
- [ ] **Step 2: Build and check the links.** Expected: PASS.
  ```bash
  cd web && npm ci && npm run check && SITE_BASE=/umbra/ npm run build && SITE_BASE=/umbra/ node scripts/links.mjs
  ```
- [ ] **Step 3: Search.** Expected: hits only in superseded-ADR Status lines.
  ```bash
  git grep -n 'umbra-ui'
  ```
- [ ] **Step 4: Commit.** Message: `feat(site): publish to umbra's own GitHub Pages [skip ci]`.

### Task 7: The privacy audit

**Files:**
- **Modify:** whatever the audit finds.
- **Create:** the findings list in the plan's workspace (`.superpowers/sdd/public-umbra-plan/audit.md`). It is not committed.

- [ ] **Step 1: Scan.**
  ```bash
  python3 -I scripts/privacy-scan.py tree .
  ```
  Run it over all tracked files. Then run `git grep -niE` for each of these: `umbra-ops`, `vault`, `robertcl795`, `proton`, `gmail`, `\.superpowers`, `\.claude/`, `jira\.`, `atlassian\.net`, `@[a-z0-9-]+\.(com|io|net)`, `/home/`, `C:\\Users`, and the hostnames that appear in `docs/measurements/`.
- [ ] **Step 2: Read by hand** everything that was never public:
  - `docs/` (all of it);
  - `web/src/content/`;
  - `ai/orchestrator/`, its README and its example configs;
  - `STATUS.md`, `ROADMAP.md`, `CONTEXT.md`, `CHANGELOG.md`.

  Look for work, employer and client names, Ticket keys, hostnames, private repository names, emails, and personal data.
- [ ] **Step 3: Write `audit.md`.** One row per finding: the file, the line, the class, and the fix (removed, or rewritten as "the operator's private notes"). Rewrite `Robertcl795` per the Global Constraints. Delete `docs/plans/*` files that are only private session notes, if any; list each one.
- [ ] **Step 4: Apply the fixes.** Re-run Step 1. Expected: no findings, except rows marked "kept, reviewed".
- [ ] **Step 5: Commit.** Message: `chore(privacy): the tree is fit to publish [skip ci]`.
- [ ] **Step 6: Gate.** Show the person `audit.md` and ask them to sign it off. Also ask them to run `scripts/publication-audit.sh` from the archive's last `main`, against this branch's tree, with the vault. Expected: clean. Ledger their sign-off. Do not continue without it.

### Task 8: Records, and the person's checklist

**Files:**
- **Create:** `docs/adr/0066-umbra-is-public.md`.
- **Modify:**
  - the Status lines of ADRs 0059 and 0045 (superseded or amended by 0066), and ADR 0002 (the vault deferred);
  - `docs/release/runbook.md`: rewrite §1 site and §2 mirrors, and add a section "Going public, the person's steps";
  - `docs/README.md` (the index), `README.md`, `CHANGELOG.md` (a v3.0.0 entry);
  - every doc that tells you to add `[skip ci]` or warns about Actions minutes;
  - `docs/plans/public-umbra-design.md` (Status: implemented, pending the flip).

- [ ] **Step 1: ADR 0066.** It records:
  - the decision and why;
  - approach A;
  - the fresh root and the archive;
  - the v3 cutoff;
  - the bootstrapper shim;
  - the site on Pages;
  - SignPath gated on `SIGNPATH_ENABLED`;
  - the Omarchy mirror's snapshot mode;
  - squash-merge as the default for pull requests.
- [ ] **Step 2: The person's checklist** in the runbook, in this order:
  1. Settings → General: make `umbra` public.
  2. Settings → Pages: Source "GitHub Actions".
  3. Settings → Rules → New branch ruleset on `main`:
     - require a pull request;
     - require these exact status checks, which the executor fills in from `ci.yml`'s job names after Task 5;
     - block force pushes;
     - restrict deletions;
     - bypass list: the person (Repository admin), for emergencies.
  4. Settings → General → Pull requests: allow squash merging, the default.
  5. Settings → Secrets and variables, Environments, Dependabot: delete `SITE_DEPLOY_TOKEN` if it exists, keep `MIRROR_TOKEN`, and review the rest.
  6. Tag `v3.0.0` on `main` and check the release assets.
  7. `gh workflow run site.yml --ref main -f publish=true`.
  8. SignPath application: the homepage `https://github.com/robert-rocker/umbra`, and the download URL `https://github.com/robert-rocker/umbra#code-signing-policy`.
- [ ] **Step 3: Verify.** Expected: PASS.
  ```bash
  bash scripts/verify.sh
  ```
- [ ] **Step 4: Commit.** Message: `docs: ADR 0066, umbra is public; the person's going-public checklist [skip ci]`.

### Task 9: Freeze and verify the tree

- [ ] **Step 1: The whole gate.** Expected: everything PASSES.
  - `bash scripts/verify.sh`
  - `go test ./...` and `(cd tui && go test ./...)`
  - `GOOS=windows go build ./...` in both modules
  - `scripts/release-dist.sh v3.0.0 $SCRATCH/dist`, for every platform
- [ ] **Step 2: Scratch install.** Run the new `install.sh` with `UMBRA_RELEASE_URL=file://$SCRATCH/dist` into a temporary `HOME`. Expected: `umbra version` prints `v3.0.0`.
- [ ] **Step 3: Open pull requests.** Run `gh api repos/robert-rocker/umbra/pulls?state=open` and list the open PRs for the person.
- [ ] **Step 4: Ledger.** Record the tree hash: `git rev-parse HEAD^{tree}`.

### Task 10: The fresh history, the person's settings, the release, then the bootstrapper shim (gated)

**Order, and why.** The shim fetches `umbra`'s `install.sh` from `raw.githubusercontent.com/robert-rocker/umbra/main`, which is a 404 while `umbra` is private, and `latest` resolves to `umbra`'s releases, which are a 404 until `v3.0.0` exists. The shim goes live on the stable one-liner, so it is the last install-path step: (a) the orphan root commit and the force-push of `main` (gated); (b) the person's settings: make `umbra` public, Pages source, the ruleset, secrets; (c) tag `v3.0.0` and confirm the release assets exist; (d) only then the `umbra-bootstrapper` shim commit (gated); (e) the site publish; (f) SignPath. Until (d) the bootstrapper's current installer keeps working.

**Files:** in `umbra-bootstrapper`, replace everything except `LICENSE`, the tags and the releases with:
- `install.sh`;
- `install.ps1`;
- `README.md`;
- `scripts/test-shim.sh`.

- [ ] **Step 1: The shim, tested first.** Write it in a scratch clone of `umbra-bootstrapper`; it is not pushed until Step 6.
  - `install.sh` downloads `umbra`'s installer to a temporary file and runs that, so stdin stays the caller's and only a complete script runs: `set -eu`; `f=$(mktemp)`; `trap 'rm -f "$f"' EXIT`; `curl -fsSL -o "$f" "${UMBRA_SHIM_URL:-https://raw.githubusercontent.com/robert-rocker/umbra/main/install.sh}"`; `bash "$f" "$@"`. The environment passes through unchanged.
  - `install.ps1` is ASCII with no BOM, never changes the execution policy, and runs `irm https://raw.githubusercontent.com/robert-rocker/umbra/main/install.ps1 | iex`.
  - The test `t_shim_forwards`, in `scripts/test-shim.sh`, sets `UMBRA_SHIM_URL` to a local `file://` stub that prints `$@` and `$UMBRA_VERSION`. It runs `UMBRA_VERSION=v2.1.0 bash install.sh setup --mode work` and expects `setup --mode work v2.1.0`. A second check pipes a line into the shim and expects the stub to read it from stdin.

  Watch it FAIL before the shim exists, then PASS.
- [ ] **Step 2: (a) Ask the person for the go-ahead** for the fresh root. Show them:
  - the tree hash from Task 9;
  - the signed audit;
  - the open pull requests;
  - the exact commands:
    ```bash
    git checkout --orphan fresh && git commit -m "Umbra: public, fresh history (old history: robert-rocker/umbra-archive)"
    ```
    with `GIT_AUTHOR_*` and `GIT_COMMITTER_*` set to the identity, and then:
    ```bash
    git push --force origin fresh:main
    ```
    followed by deleting every other branch and every tag.
- [ ] **Step 3: Execute, then verify.**
  - `git ls-remote origin` shows only `refs/heads/main` (plus any pull request refs).
  - `git log origin/main --format='%an <%ae> | %cn <%ce>'` prints one line, the identity.
  - `git rev-parse origin/main^{tree}` equals the Task 9 tree hash.
  - The first `mirror.yml` run on the fresh root reports "up to date" or pushes exactly one snapshot commit.
- [ ] **Step 4: (b) Hand the settings to the person:** the runbook's "Going public" steps 1 to 5 (make `umbra` public, Pages source, the ruleset, the squash-merge setting, secrets). After the flip, `[skip ci]` is no longer needed.
- [ ] **Step 5: (c) The person tags `v3.0.0`** (runbook step 6). Confirm the release lists the archives, `checksums.txt` and `umbra-ai.tar.gz`, and that `curl -fsSL https://raw.githubusercontent.com/robert-rocker/umbra/main/install.sh` and `https://github.com/robert-rocker/umbra/releases/latest/download/checksums.txt` both answer.
- [ ] **Step 6: (d) Ask the person for the go-ahead** for `umbra-bootstrapper` (attach it with push access), only now. Commit the shim and the README, which points at `umbra` and keeps the one-liners, and remove `.github/workflows/`. Push without force. Verify with `curl -fsSL https://raw.githubusercontent.com/robert-rocker/umbra-bootstrapper/main/install.sh`, which must print the shim, and with a real run in a scratch `HOME`: `curl -fsSL https://raw.githubusercontent.com/robert-rocker/umbra-bootstrapper/main/install.sh | UMBRA_NO_AI=1 bash -s -- version`.
- [ ] **Step 7: (e) and (f), the person's.** Publish the site (runbook step 8), then apply to SignPath (runbook step 9).
