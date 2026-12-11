# 0066 · umbra is public: one source repo, a fresh history

- Status: Accepted (design approved by the person, 2026-12-11); implemented, pending the person's going-public steps ([runbook](../release/runbook.md#6-going-public-the-persons-steps))
- Date: 2026-12-11
- Supersedes: [0059](0059-public-mirror-umbra-bootstrapper.md) (the allowlist mirror to `umbra-bootstrapper`); [0045](0045-private-monorepo-public-mirrors.md) in the parts that keep the root private and publish `umbra-bootstrapper` from it (the Omarchy theme mirror stays)
- Notes: [0002](0002-vault-private-separate-repo.md) (the vault stays a separate private backup; its redesign is deferred)
- Relates to: [0038](0038-umbra-setup-release-verification.md), [0052](0052-one-monorepo-umbra.md), [0061](0061-operator-routines-move-into-umbra.md)
- Design: [public-umbra-design.md](../plans/public-umbra-design.md) · Plan: [public-umbra-plan.md](../plans/public-umbra-plan.md)

## Context

`umbra` was private. Most of its machinery existed only because of that: an allowlist mirror to `umbra-bootstrapper` with one commit per publication, a publication audit that needed the operator's private notes, releases built in another repository, a deploy repository so GitHub Pages could serve the site, and a rule to keep Actions minutes. The private history also held material that must not go public (a personal e-mail address, work names).

## Decision

1. **`umbra` is public, and the one source repository.** Code, TUI, releases, site, signing and documentation live here. Approach A of the design: everything in `umbra`. B (the TUI in the bootstrapper repository as its own module) was rejected because almost every change touched the engine and the TUI together; C (releases pushed into the bootstrapper repository) because it needs a cross-repository token.
2. **A fresh root and an archive.** `main` restarts from one orphan commit holding the audited tree, authored and committed by `Robert Carrillo <32170285+robert-rocker@users.noreply.github.com>`. The old history is kept privately: a `git bundle` of each repository, and the private repository `robert-rocker/umbra-archive` holding every branch and tag. It is never published. The force-push, and every deletion of a branch or tag, needs the person's go-ahead at that moment.
3. **The audit.** The tree passed the privacy scan and a hand read of everything that was never public. The final publication audit with the vault is replaced by one check: nothing of the vault is in public `umbra`. The bundles and `umbra-archive` are the backup. The vault stays a separate private backup (ADR 0002); its redesign is deferred.
4. **The v3 cutoff.** `umbra`'s first release is `v3.0.0`. `install.sh` and `install.ps1` download `latest` and `v3` or later from `robert-rocker/umbra`; a pin below `v3` (`v0.*` to `v2.*`) from `robert-rocker/umbra-bootstrapper`, where those releases stay. `UMBRA_REPO` and `UMBRA_RELEASE_URL` always win over the cutoff. Checksums are verified for every release; attestations only where the release has them.
5. **`umbra-bootstrapper` is a shim.** It keeps its history and releases. One new commit replaces its code with an `install.sh` and an `install.ps1` that hand over to `umbra`'s, and a short README, so the stable one-liner URLs keep working. That commit is the person's go-ahead, not part of this repository, and it is made last: after `umbra` is public and the `v3.0.0` release exists, because the shim fetches `umbra`'s `install.sh` and `latest` needs that release.
6. **The site on Pages.** `site.yml` builds with `SITE_BASE=/umbra/` and deploys to `umbra`'s own GitHub Pages with GitHub's Pages actions, on demand (`publish=true` from `main`). The `umbra-ui` deploy repository and its token are gone.
7. **Releases, signing, provenance.** `release.yml` builds the assets with `scripts/release-dist.sh`, attests their provenance (public repositories only) and publishes them. SignPath signs `umbra.exe` and `umbra-tui.exe` before zipping, only when the repository variable `SIGNPATH_ENABLED` is `true`; otherwise the step is skipped. Checksums and attestations come after signing. The SignPath application points at `umbra`: homepage `https://github.com/robert-rocker/umbra`, download URL `https://github.com/robert-rocker/umbra#code-signing-policy`.
8. **The Omarchy mirror, in snapshot mode.** `omarchy-umbra-theme` stays: `omarchy theme install` needs a repository whose root is the theme. The fresh root breaks the fast-forward continuity `scripts/mirror.sh` kept, so for a project whose split has a new root the script adds one snapshot commit on top of the mirror's `main` with the new tree. It never forces; the mirror's history and tags stay. Consequences: every later change to a project becomes one snapshot commit on the mirror's `main` (per-commit history is not published), and a theme tag lands only on a mirror `main` commit with the same tree, otherwise `mirror.sh` refuses with "push main first". Tags `omarchy-umbra-theme/v*` are re-created on the new history only when a new theme release is cut.
9. **`main` is the stable line.** A ruleset on `main` (the person's setting) requires a pull request and the `ci.yml` checks, and blocks force-push and deletion; the person keeps an administrator bypass for emergencies. Pull requests are squash-merged by the person, so `main` shows `robert-rocker` as committer; commits made in sessions keep their `Co-Authored-By` trailer. `[skip ci]` and the Actions-minutes rationing were only for the private period: after the flip the minutes are free.

## Consequences

- The allowlist mirror, its audit, the `umbra-ui` deploy path and their secrets are removed from the tree. Superseded records keep their bodies; their Status lines point here.
- A public repository's attestations and free CI minutes work as ADR 0038 assumed.
- Anything committed from now on is public. The privacy scan and the pre-commit hook stay and matter more: the scan reads work, employer and client names from `UM_PRIVACY_WORK_TERMS` (`a|b`), never committed, and prints `work-term: not checked (UM_PRIVACY_WORK_TERMS unset)` when it is unset.
- The repository settings (visibility, Pages, the ruleset, secrets, variables) are the person's, from the checklist in the [runbook](../release/runbook.md#6-going-public-the-persons-steps).

## Revisit when

- The vault is redesigned (its own design session), or anything of it is found in public `umbra`.
- SignPath approves the application, or refuses it.
- The Omarchy theme needs its per-commit history on the mirror, or Omarchy stops requiring a repository whose root is the theme.
- The bootstrapper's shim stops being needed because no pin below `v3` is in use.
