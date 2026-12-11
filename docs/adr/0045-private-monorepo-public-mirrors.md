# 0045 · A private monorepo with public mirrors until v1

- Status: Accepted (Q-R1 "Vamos con A", 2026-11-07; implemented at M2 on the operator's "realiza M2"); amended by [0059](0059-public-mirror-umbra-bootstrapper.md) (`umbra-bootstrapper` is published by the operator as one commit per publication); superseded in part by [0066](0066-umbra-is-public.md) (the root is public and releases itself; the Omarchy theme mirror stays, in snapshot mode)
- Date: 2026-11-07
- Replaces: the removed 0014 (umbrella with submodules) and 0041 (umbra-ai private until scoped); amends direction §5 and §9.2 (the monorepo was to be public)
- Relates to: [0015](0015-licenses-for-public-repos.md), [0018](0018-umbra-ai-distribution.md), [0019](0019-omarchy-theme-via-theme-install.md), [0038](0038-umbra-setup-release-verification.md)

## Context

The direction made the monorepo public, built from the bootstrapper repo (§9.2: "Hagamoslo"). On 2026-11-07 the operator decided to keep Core and umbra ai private until v1: "Mantengamos todo privado hasta V1". Between the two options in `core.md` §9, the operator chose A: "Vamos con A."

Three things still need public repos:

- the one-liner needs a public raw URL (`umbra-bootstrapper/main/install.sh`);
- Omarchy installs the theme from its public repo (ADR 0019);
- release attestations work on public repos only (ADR 0038).

Before M2, the root held three submodules (the removed ADR 0014). That ADR made umbra-ai private until its scope was defined (the removed ADR 0041).

## Decision

- **`umbra` is the private monorepo until v1.** M2 imported the three projects with `git subtree add`, without squashing, so their full history is kept:

  | Path | Project |
  |---|---|
  | `bootstrapper/` | umbra-bootstrapper |
  | `ai/` | umbra-ai |
  | `themes/omarchy/umbra/` | omarchy-umbra-theme |

  There are no submodules left. `projects.tsv` lists the projects.
- **The project repos are mirrors.** `.github/workflows/mirror.yml` runs `git subtree split --prefix=<path>` and pushes the result. The split gives the same commit ids the repos already had, so every push is a fast-forward. It runs:
  - on each push to `main`;
  - on a root tag `<repo>/vX.Y.Z`, which becomes tag `vX.Y.Z` on the mirror, where the repo's own `release.yml` runs.

  Nobody commits to a mirror by hand. A hand commit makes the next mirror push fail, because it is no longer a fast-forward. Issues and PRs filed on a mirror are handled in the monorepo.
- **Visibility.** `umbra-bootstrapper` and `omarchy-umbra-theme` stay public. `umbra-ai` stays private, with its MIT license and its fresh history (published 2026-11-03; the older history is a bundle in the operator's private notes). The one-liner URL and the `omarchy theme install` URL do not change.
- **Each project still works on its own.** The bootstrapper carries byte-identical generated copies of the theme outputs it deploys, under `bootstrapper/themes/`, and `themes/generate.py --check` covers both copies (from 0014). `scripts/container-checkout.sh` makes each project its own git repo in container tests, as a clone of its mirror would be.
- **At v1.0.0** the monorepo goes public after a history audit for work-mode material and private terms. The mirrors are then archived with a pointer, or kept while their URLs still have users.

## Consequences

- CI is one checkout with no token for other repos. `SUBMODULES_TOKEN` is no longer needed.
- The secret `MIRROR_TOKEN` (fine-grained, `contents: write` on the three mirrors only) has to be set before the first push to `main` after M2. Without it the mirror job fails and publishes nothing.
- Each project's own workflows run only in its mirror. The monorepo's `ci.yml` runs `scripts/verify.sh`, which includes each project's `scripts/verify.sh`.
- A change that spans projects is now one commit.
- Public docs must not link into the private monorepo before v1.
- Releases: tag `umbra-bootstrapper/vX.Y.Z` in the monorepo instead of `vX.Y.Z` in the bootstrapper repo (`docs/setup-tui/release.md`).

## Revisit when

- v1.0.0 ships.
- An outside contributor needs the core source before then.
- A mirror needs commits that do not come from the monorepo.

## Incident (2026-11-07): private history in a public mirror

See [0066](0066-umbra-is-public.md): the history cut (`PRE_M2_BASE`, `MIRROR_NO_CUT`) described below is gone with the old history; `scripts/mirror.sh` now adds a snapshot commit when a project's split has a new root. The text is kept as the record of the incident.

The first successful mirror run, after PR #1 merged, pushed the root's private pre-M2 history to the public `omarchy-umbra-theme`: commit `c6346d5`, 92 new commits, with the root's first commit `30b3307` as a second root. Before M2, `main` held the theme as a submodule pointing at `cfcc11b`, the same commit M2 imported. `git subtree split` on the merge of PR #1 took that submodule entry as the subtree and kept the root's commits as they were. The bootstrapper and umbra-ai were not affected: their submodules pointed at older commits than the ones imported. The simulation before M2 had split the branch, not the merge into `main`, so it missed the case.

Changes:

- `scripts/mirror.sh` replaces the workflow's inline loop. It splits on a history cut at the last pre-M2 commit (`PRE_M2_BASE`), using local `git replace --graft`, and removes the grafts before any push.
- Before pushing anything, it checks every project: the new tip must fast-forward the mirror's `main`, keep exactly the mirror's root commits, and reach no root of the pre-M2 history. If one project fails, nothing is pushed.
- It was tested against local copies of the mirrors:
  - the current state publishes the expected commits (`353286f`, `abcd46f`, `cfcc11b`);
  - a mirror that still holds the leak is refused;
  - the old split (`MIRROR_NO_CUT=1`) is refused.
- The operator disables the workflow, resets the theme's `main` to `cfcc11b`, and decides whether to ask GitHub to purge the unreachable commits.
