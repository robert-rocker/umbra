# 0052 · One monorepo: `umbra` absorbs `umbra-ai`

- Status: Accepted (design session 2026-12-07; M0 approved: "Aprobado, empieza M1")
- Date: 2026-12-07
- Supersedes: the [two-monorepos plan](../plans/two-monorepos.md); decision 6 of [0050](0050-universal-cross-os-architecture.md) in part (the frozen `umbra-ai` copies were removed; `umbra-ai` now comes back as `ai/`, with its history)
- Amends: [0050](0050-universal-cross-os-architecture.md) rule A1 (one time-boxed exception) and its plan to retire the `umbra-bootstrapper` mirror
- Relates to: [0045](0045-private-monorepo-public-mirrors.md), [0053](0053-agents-run-as-headless-clis.md), [0054](0054-orchestrator-python-langgraph-sqlite.md), [0055](0055-one-mode-per-environment.md), [0057](0057-adrs-in-one-place.md)
- Plan: [consolidation.md](../plans/consolidation.md)
- Amended by: [0066](0066-umbra-is-public.md) (`umbra` is public; the public-mirror part of §7 is superseded)
- Implemented by: [0059](0059-public-mirror-umbra-bootstrapper.md) (§7, M5)
- Amended by: [0058](0058-one-binary-umbra.md) (§5 done in M4: one binary, and glamour left the core, so A1 has no exception)

## Context

On 2026-11-28 the operator approved splitting Umbra into two monorepos, Umbra-AI and Umbra-UI. On 2026-12-03 ADR 0050 slimmed `umbra` into the cross-OS environment engine and removed the frozen `umbra-ai` copies. On 2026-12-07 the operator asked for the opposite direction: one monorepo that holds the environment engine, the themes, the Reminder Bridge, the Orchestrator and one TUI over all of them, "para que el orquestador sea una pieza natural".

The split had left everything twice:

- two binaries called `umbra`: the engine (`cmd/umbra`) and the `um` core in `umbra-ai`;
- two `doctor` commands and two Charm TUIs;
- ADRs in two repos: 9 identical files, 5 diverged and one number clash (0050);
- the Mode in three places (see [0055](0055-one-mode-per-environment.md)).

The operator chose `umbra` as the survivor (option B in the session) over `umbra-ai`. `umbra` holds issues #6–#28, the CI matrix, `release.yml`, the site, the archtest rules and the product's name.

## Decision

1. **`umbra` is the one monorepo.** `umbra-ai` is imported with its history into `ai/` (M1) and archived once nothing points at it (M7). The layout:

   ```
   umbra/
     go.mod  cmd/umbra  internal/  pkg/umbra      engine; zero-dep core (A1)
     tui/                                          the one Go module with Charm (A3)
     config/ manifests/ brand/ themes/ web/        unchanged
     ai/
       standard/ adapters/ profiles/ routing/ evals/ tools/   the AI-Standard, same relative paths
       bridge/                                     the Reminder Bridge and AnyType tools
       context/  orchestrator/                     uv projects
       pyproject.toml                              uv workspace
     CONTEXT.md  docs/adr/  docs/plans/
     scripts/verify.sh                             one entry point: Go and uv
   ```

2. **The Hub POC is not imported.** `apps/`, `packages/`, `e2e/`, pnpm, Turborepo and `docker-compose.yml` stay behind the tag `hub-poc-final` in `umbra-ai`. The monorepo is Go and Python only.
3. **One ADR directory, `docs/adr/`** ([0057](0057-adrs-in-one-place.md)). Imported ADRs follow these rules:
   - identical files are kept once;
   - for the five that diverged (0018, 0035, 0046, 0047, 0048), the newer `umbra-ai` version wins;
   - 0049 keeps its number;
   - `umbra-ai`'s 0050 (Google auth and device pairing) becomes **0051**, and links to it are rewritten.
4. **One glossary**, `CONTEXT.md` at the root, with sections and no context map.
5. **One binary, `umbra`** (alias `um`). `um ai`, `um mode` and `um doctor` move into `cmd/umbra` (M4), and the two doctors become one. Glamour stays for now, as an explicit exception to A1: `internal/archtest` allowlists exactly `charm.land/glamour/v2` and the modules it requires, nothing else. The exception is reviewed when M4 closes.
6. **One TUI**, the `tui/` module. It gets an Orchestrator inbox after Streamlit ([0054](0054-orchestrator-python-langgraph-sqlite.md)).
7. **Private monorepo, one public mirror with releases.** `umbra` stays private. `umbra-bootstrapper` keeps its name, its tags and the one-liner's URL, and becomes the filtered public mirror: engine, themes, AI-Standard and Orchestrator. A work machine installs from its releases and never holds personal GitHub credentials. Company settings (JIRA URL, Active Projects, tokens) live only in `~/.config/umbra/`, never in the repo. The operator's publication audit passes before each push to the mirror.

## Consequences

- The bootstrapper's `UM_AI_DIR` contract changes from a clone of `umbra-ai` to `<umbra clone>/ai`. Coupling 2 of the two-monorepos plan is kept by keeping the AI-Standard's relative paths.
- The README one-liner points at the private `umbra` today and fails for anyone else. It is fixed at M5, when it points at `umbra-bootstrapper`'s releases.
- The operator's private routines keep finding the monorepo as `../umbra` or `UMBRA_ROOT`.
- A1 has a known exception until M4 closes. The archtest names it, so it cannot grow unnoticed.
- `scripts/verify.sh` gains a uv stage, and Python comes back into verification (0050 had removed it for themes only).

## Revisit when

- Filtering the public mirror costs more than keeping separate repos.
- The AI part needs a release cadence or visibility the engine cannot share.
- M4 closes: glamour leaves the core, or the A1 exception is renewed with a reason.
