# 0059 · `umbra-bootstrapper` is the public mirror: an allowlist, one commit per publication

- Status: Superseded by [0066](0066-umbra-is-public.md) (2026-12-11): `umbra` is public and releases itself; the allowlist mirror and its audit are gone. Before: Accepted (M5 approved: "Aprobado, empieza M5", 2026-12-08); the first publication is the operator's
- Date: 2026-12-08
- Implements: [0052](0052-one-monorepo-umbra.md) §7
- Amends: [0045](0045-private-monorepo-public-mirrors.md) (`umbra-bootstrapper` is published by the operator, not by `mirror.yml`, and without the private history); [0050](0050-universal-cross-os-architecture.md) (the one-liner installs from the mirror's releases)
- Relates to: [0038](0038-umbra-setup-release-verification.md), [0054](0054-orchestrator-python-langgraph-sqlite.md), [0058](0058-one-binary-umbra.md)
- Plan: [consolidation.md](../plans/consolidation.md) M5

## Context

`umbra` stays private. A work machine must install the engine, the AI-Standard and the Orchestrator from a release, without personal GitHub credentials. The one-liner's URL, `umbra-bootstrapper/main/install.sh`, is public and has users; the repository holds the v1 Bash bootstrapper and its releases. The subtree mirror of [0045](0045-private-monorepo-public-mirrors.md) published private history once (the incident of 2026-11-07), and the operator's publication audit needs the operator's private notes, which CI does not have.

## Decision

1. **An allowlist.** `mirror/public.txt` names what is public: the engine (`cmd/`, `internal/`, `pkg/`, `manifests/`, `config/`), `themes/`, `brand/`, `tui/`, the installers, `scripts/release-dist.sh`, and in `ai/` the AI-Standard, `context/`, `orchestrator/` and the user docs. Anything not named stays private: ADRs, plans, the site, the changelog, the glossary, `ai/docs/plans/`. `mirror/overlay/` adds the mirror's own README, license, security policy and workflows.
2. **One commit per publication.** `scripts/publish-mirror.sh` builds HEAD's public tree and makes it one new commit on top of the mirror's `main`. The private history never leaves; the mirror keeps its own history, its `v1.0.0` tag and releases; every push fast-forwards.
3. **The operator publishes, after the audit.** The script runs on the operator's machine. It refuses to push unless the operator's publication audit passes on a repository holding only the new commit (same tree, identity and message). The identity is the operator's GitHub noreply address. Without `--push` it only shows what would change; `--push` asks first; `--tag vX.Y.Z` tags the commit.
4. **Releases come from the mirror.** A tag runs the mirror's `release.yml`: tests, `scripts/release-dist.sh` (static `umbra` and `umbra-tui` per platform, `umbra-ai.tar.gz` with the tracked files of `ai/`, `checksums.txt`), build provenance, a GitHub release.
5. **The one-liner installs the release.** `install.sh` checks every asset against `checksums.txt` before it installs anything, installs `umbra` and links `um`, and unpacks the AI directory to `~/.local/share/umbra/ai`, keeping the `.venv` uv made there. `umbra ai` and the new `umbra orchestrator` find it there, after `UM_AI_DIR` and a clone around the binary. `install.ps1` installs the binary only.
6. **No company detail in the code.** The JIRA project key has no default; examples and tests use `PROJ`.

## Consequences

- The old one-liner now installs v2: the Bash bootstrapper's flags (`--profile`, the menu) are gone, and `v1.0.0` keeps them.
- `mirror.yml` still publishes `omarchy-umbra-theme`; `umbra-bootstrapper` left `projects.tsv` long ago.
- Each publication is a manual step, and the mirror's commits carry no history worth reading: the private repository is where the history is.
- In a container without the operator's private notes the audit runs without Gate P and the work markers, and the container's own hostname can match words in the text. Only the operator's run counts.

## Revisit when

- `umbra` goes public (v1 of the whole): the mirror is then archived with a pointer, or kept for its URL.
- A second public consumer needs a different subset.
