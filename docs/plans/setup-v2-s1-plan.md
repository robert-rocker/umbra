# `umbra setup` S1: the core and the e2e suite · Implementation Plan

Superseded by ADR 0066 for the release, mirror and site parts.

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `umbra setup --manifest` runs the engine's stages (base, tools, config) from one manifest, records per-stage times and state, resumes, and an e2e program measures it in fresh Ubuntu, Fedora and Arch containers; the operator's private routines move into `umbra`.

**Architecture:** A stage runner (`internal/stages`) runs stages with an injected clock, a fatal/non-fatal policy and a state file. The engine (`pkg/umbra/runtime`) builds its stages from today's `apply` and runs them for both `Apply` and the new `Setup`, so there is one code path (design §4.1a). The catalog gains categories, profiles and dependencies; `domain.ResolveTools` turns a profile plus the person's delta into the tool list the planner installs. The e2e program (`cmd/umbra-e2e`, `internal/e2e`) is stdlib-only Go driving Docker, Podman or `wslc` (design §4.2a).

**Tech Stack:** Go (root module, stdlib only), bash for the moved operator scripts, JSON for the manifest, catalog and results.

**Spec:** `docs/plans/setup-v2-design.md` (approved 2026-12-09). Read it with this plan.

**Later plans** (each its own document, written when S1 is approved and done):
- **S2 (B):** the stages user (with `--password-stdin`), shell (fish, fisher, plugins), ai (`.md` merge), agents (`orchestrator check` install level), logins, report; `sudo` asked once and kept alive; re-runs that show the diff and handle unticked items (design D23: mise tools uninstalled, configs restored); the TUI screens writing the manifest; `install.sh` downloading `umbra-tui` and running `umbra setup` through `/dev/tty`; the e2e cases switching to the user stage; the fish ADR.
- **S3:** performance work if the baseline shows default over 90 s (design D32); fixing the thresholds from the baseline.
- **S4 (C):** PowerShell → WSL, after signing.

## Global Constraints

- A1: the root `go.mod` gets no `require`. A2: `pkg/umbra` stays pure (no OS, filesystem, network or wall-clock I/O). A3: `tui/` consumes only `pkg/umbra.Engine`.
- The manifest never holds a password, token or credential, and never holds the Mode (design D14, D30). `setup` never changes the Mode; a first run with no Mode needs `--mode`, as `apply` does today.
- Thresholds, provisional: minimal 45 s, default 90 s, full 180 s; the same for every distro; the first baseline run only reports (D20, D32).
- Suite matrix per distro: default ×3 (median), minimal ×1, full ×1 (D27). Images: `ubuntu:24.04`, `fedora:latest`, `archlinux:latest`, fresh, as root (D19).
- Container runtimes: `docker`, `podman`, `wslc`, using only `pull`, `run --rm`, `-v` bind mounts and `-e` (D28). No `cp`.
- Every commit message contains `[skip ci]` and ends with the two attribution lines used on this branch; push only to `claude/ecstatic-fermi-0en43f`; after each push, `gh api "repos/robert-rocker/umbra/actions/runs?head_sha=$(git rev-parse HEAD)" --jq .total_count` must print `0`.
- Docs and code in English. No model names in commits, docs or code.
- Go commands run with `PATH=/usr/local/go1.24.7/bin:$PATH` in the agent's environment; `bash scripts/verify.sh` must pass before each commit that touches Go or scripts.

## Review Focus

1. **A manifest with an unknown or misspelt field** (or from a newer Umbra): expected a clear error naming the field and the file, before anything runs. Pinned in Task 6.
2. **A tool id in `tools.add` that isn't in the catalog, or that work Mode blocks**: expected a refusal naming the tool, before anything runs, never a silent skip. Pinned in Task 2.
3. **The network dropping during the tools stage**: expected the failed tool recorded, the other tools still installed, the run exiting non-zero, and `--resume` retrying only what didn't finish. Pinned in Tasks 3 and 5.
4. **`umbra setup` on an environment with no Mode and no `--mode`**: expected `ErrNoMode` before any change. Pinned in Task 5.
5. **A container runtime that can't pull or mount** (`wslc` differences, no network): expected the run reported as an environment error, distinct from a threshold failure, and the matrix continuing. Pinned in Task 7.

---

### Task 1: Move the operator's private routines into `umbra`

**Files:**
- Create: `scripts/publication-audit.sh`, `scripts/privacy-scan.py` and `scripts/site-assets.sh`, each copied from the operator's private routines
- Modify: `scripts/publish-mirror.sh:4-13,38,104-114`, `scripts/test-mirror.sh` (the stand-in audits), `README.md:68`, `brand/README.md:221,227`, `docs/testing.md` (scripts table), `docs/release/launch.md:16`
- Create: `docs/adr/0061-operator-routines-move-into-umbra.md`; Modify: `docs/adr/0027-operator-routines-private-repo.md` (status: superseded by 0061), `docs/README.md` (index)

**Interfaces:**
- Produces: `scripts/publication-audit.sh <repo>…` (same contract as today: exit 1 on findings); `publish-mirror.sh` reads the audit from `PUBLICATION_AUDIT` (default `$ROOT/scripts/publication-audit.sh`). `UMBRA_OPS` is gone.

- [ ] **Step 1: Point `test-mirror.sh`'s stand-ins at `PUBLICATION_AUDIT`** (`PUBLICATION_AUDIT=$T/ops-pass/publication-audit.sh` in place of `UMBRA_OPS=$T/ops-pass`, and likewise for `ops-fail` and `none`), and add the check `check "the audit lives in umbra" "[ -x $T/src/scripts/publication-audit.sh ]"`.
- [ ] **Step 2: Run** `bash scripts/test-mirror.sh` — expected: FAIL on "the audit lives in umbra" and on the refusals (the script still reads `UMBRA_OPS`).
- [ ] **Step 3: Copy the three scripts** with `cp -p` from the operator's private routines. In `publication-audit.sh` make `ROOT=${UMBRA_ROOT:-$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)}`, and run Python as `py=$(command -v python3 || command -v python) || { echo "publication-audit: needs python3 or python" >&2; exit 2; }` then `"$py" -I - …`. In `site-assets.sh` fix its path to the umbrella the same way. Update the header comments ("Moved into umbra, ADR 0061").
- [ ] **Step 4: In `publish-mirror.sh`** replace `UMBRA_OPS` with `PUBLICATION_AUDIT=${PUBLICATION_AUDIT:-$ROOT/scripts/publication-audit.sh}`, test `[ -x "$PUBLICATION_AUDIT" ]`, and update the usage text and the die messages.
- [ ] **Step 5: Run** `bash scripts/test-mirror.sh` and `bash scripts/verify.sh` — expected: `mirror: 0 failure(s)` and every stage PASS.
- [ ] **Step 6: Docs.** Replace the mentions of the private routines' paths listed above with `scripts/`. ADR 0061: context (a private repository held operator routines, ADR 0027; the migration is finished), decision (the design's §9 table), consequences (the operator archives that repository; `publish-mirror.sh` needs no sibling clone).
- [ ] **Step 7: Commit** `chore(scripts): operator routines move into scripts/ (ADR 0061) [skip ci]`, push, check 0 runs.

---

### Task 2: The catalog: categories, profiles, dependencies, and `ResolveTools`

**Files:**
- Modify: `pkg/umbra/types.go` (add `Profile`), `internal/domain/manifest.go` (`ToolSpec`), `manifests/tools.json`, `manifests/mise.toml`
- Create: `internal/domain/profiles.go`, `internal/domain/profiles_test.go`
- Modify: `manifests/mise_test.go`

**Interfaces:**
- Produces (pure, `pkg/umbra`): `type Profile string`; `ProfileMinimal = "minimal"`, `ProfileDefault = "default"`, `ProfileFull = "full"`; `func ParseProfile(raw string) (Profile, error)` (empty → `ProfileDefault`).
- Produces (pure, `pkg/umbra`): `type ToolDelta struct { Add []string \`json:"add,omitempty"\`; Remove []string \`json:"remove,omitempty"\` }`.
- Produces (`internal/domain`): `ToolSpec` gains `Category string \`json:"category"\``, `Profiles []string \`json:"profiles"\``, `Requires []string \`json:"requires,omitempty"\``, `Native map[string]string \`json:"native,omitempty"\`` (package manager → native package the tool needs), `DescriptionES string \`json:"description_es"\``.
- Produces (`internal/domain`): `func ResolveTools(cat ToolCatalog, mode ModeManifest, profile umbra.Profile, delta umbra.ToolDelta) ([]string, error)`: the profile's ids, plus `Add`, minus `Remove`, closed over `Requires`, in catalog order. Errors: unknown id (`unknown tool %q`), blocked by the Mode (`tool %q is not allowed in %s Mode`), and removing a tool another selected tool requires (`%q is required by %q`).

- [ ] **Step 1: Write the failing tests** in `internal/domain/profiles_test.go` against the real embedded catalog (`manifests.FS`):
  - `TestProfilesNest`: minimal ⊂ default ⊂ full, and full equals every catalog id.
  - `TestMinimalProfile`: exactly `starship, ripgrep, fd, bat, eza, fzf, zoxide, gh` (catalog order; fish and fisher join minimal in S2, as the shell stage, not as catalog tools).
  - `TestDefaultAddsDevAndAI`: as sets, default = minimal ∪ {`just, lazygit, fastfetch, neovim, zellij, node, pnpm, uv, claude, copilot`}. `claude` and `copilot` go at the end of `tools.json`, after `opencode`.
  - `TestResolveAddsRequires`: personal, minimal, `Add: ["claude"]` → result contains `node` before `claude`.
  - `TestResolveRefusesUnknownTool`: `Add: ["nope"]` → error containing `unknown tool "nope"`.
  - `TestResolveRefusesWorkBlockedTool`: work Mode, `Add: ["opencode"]` → error containing `not allowed in work Mode`.
  - `TestResolveRefusesRemovingARequirement`: default, `Remove: ["node"]` → error containing `"node" is required by`.
  - `TestEveryToolHasCategoryProfilesAndBothDescriptions`: non-empty `category` in {`prompt-shell`, `dev`, `kubernetes`, `ai`}, `profiles` ⊆ {minimal, default, full} and containing `full`, `description` and `description_es` non-empty.
  - In `pkg/umbra/types_test.go`: `TestParseProfile` (`""` → default, `"FULL"` → full, `"max"` → error).
- [ ] **Step 2: Run** `go test ./internal/domain/ ./pkg/umbra/` — expected: FAIL (undefined: `ResolveTools`, `ParseProfile`).
- [ ] **Step 3: Implement** `Profile`, `ParseProfile`, `ToolDelta`, the `ToolSpec` fields and `ResolveTools`.
- [ ] **Step 4: Update `manifests/tools.json`.** Every tool gets `category`, `profiles`, `description_es`. Profiles: minimal tools (above) → `["minimal","default","full"]`; the default additions → `["default","full"]`; `rust, kubectl, helm, k3d, opencode` → `["full"]`. Categories: prompt-shell = starship, ripgrep, fd, bat, eza, fzf, zoxide, gh, fastfetch, zellij; dev = just, lazygit, neovim, node, pnpm, uv, rust; kubernetes = kubectl, helm, k3d; ai = claude, copilot, opencode. Add `{"id":"claude","mise_pkg":"npm:@anthropic-ai/claude-code","category":"ai","command":"claude","requires":["node"],"work_safe":true,…}` and `{"id":"copilot","mise_pkg":"npm:@github/copilot","category":"ai","command":"copilot","requires":["node"],"work_safe":true,…}`; give `pnpm` `"requires":["node"]`. Keep `component` as it is (the planner still reads it).
- [ ] **Step 5: Add the two tools to `manifests/mise.toml`** by hand (`"npm:@anthropic-ai/claude-code" = "latest"`, `"npm:@github/copilot" = "latest"`, in the file's existing style). `TestMiseTomlMatchesTheToolCatalog` must pass; `TestMiseLockIsComplete` must still skip while the lock has no tools, and must accept an `npm:` tool locked by version only (no per-platform URL), since mise installs those through npm.
- [ ] **Step 6: Run** `go test ./...` and `bash scripts/verify.sh` — expected: PASS.
- [ ] **Step 7: Commit** `feat(catalog): categories, profiles and requires; claude and copilot join the catalog [skip ci]`, push, check 0 runs.

---

### Task 3: The stage runner

**Files:**
- Modify: `pkg/umbra/types.go` (stage types)
- Create: `internal/stages/runner.go`, `internal/stages/state.go`, `internal/stages/runner_test.go`

**Interfaces:**
- Produces (pure, `pkg/umbra`):
  - `type StageName string` with `StageDetect = "detect"`, `StageBase = "base"`, `StageTools = "tools"`, `StageConfig = "config"` (S2 adds the rest).
  - `type StageStatus string` with `StageOK = "ok"`, `StagePartial = "partial"` (some items failed), `StageFailed = "failed"`, `StageSkipped = "skipped"` (already done, on resume), `StageNotRun = "not_run"` (after a fatal failure).
  - `type StageResult struct { Name StageName \`json:"name"\`; Status StageStatus \`json:"status"\`; Seconds float64 \`json:"seconds"\`; Timed bool \`json:"timed"\`; Counts map[string]int \`json:"counts,omitempty"\`; Failures []string \`json:"failures,omitempty"\` }`.
- Produces (`internal/stages`):
  - `type Outcome struct { Counts map[string]int; Failures []string; Err error }`: `Err` is a failure of the whole stage; `Failures` are per-item (one string per item: `"<id>: <error>"`).
  - `type Stage interface { Name() umbra.StageName; Fatal() bool; Timed() bool; Run(ctx context.Context) Outcome }`.
  - `type Runner struct { Stages []Stage; Now func() time.Time; StatePath string }` (`StatePath == ""`: no state file).
  - `func (r Runner) Run(ctx context.Context, resume bool) ([]umbra.StageResult, error)`: runs in order; a stage whose `Run` returns `Err` is `failed`, and if `Fatal()` every later stage is `not_run` and `Run` returns that error; a stage with only `Failures` is `partial` and the run continues; `Run` returns a non-nil error (`setup: N item(s) failed`) at the end when any stage is `partial` or non-fatally `failed`. With `resume`, stages recorded `ok` in the state file are `skipped` and not run.
  - State file JSON: `{"version":1,"stages":{"base":"ok","tools":"partial",…}}`, written atomically after each stage.

- [ ] **Step 1: Write the failing tests** in `internal/stages/runner_test.go` with a fake clock (each `Now()` call advances 1.5 s) and fake stages:
  - `TestRunTimesEachStage`: two ok stages → statuses `ok`, `Seconds == 1.5` each.
  - `TestFatalFailureStopsTheRun`: stages A (fatal, Err), B → A `failed`, B `not_run`, error returned, B never called.
  - `TestItemFailuresDoNotStopTheRun`: A with `Failures: ["fd: network"]`, B ok → A `partial` with that failure, B `ok`, error `setup: 1 item(s) failed`.
  - `TestResumeSkipsFinishedStages`: first run A ok, B partial; second run with `resume` → A `skipped` (not called), B called again.
  - `TestStateFileRecordsEachStage`: after a run, the state file parses and holds each stage's status.
  - `TestNoStateFileWhenPathEmpty`: `StatePath: ""` → no file written, resume has nothing to skip.
- [ ] **Step 2: Run** `go test ./internal/stages/` — expected: FAIL (package doesn't exist).
- [ ] **Step 3: Implement** the types in `pkg/umbra/types.go` and `Runner` in `internal/stages/runner.go` and `state.go` (atomic write: temp file + rename, as `internal/deploy` does).
- [ ] **Step 4: Run** `go test ./internal/stages/ ./pkg/umbra/` — expected: PASS.
- [ ] **Step 5: Commit** `feat(stages): a stage runner with times, a fatal policy and resume [skip ci]`, push, check 0 runs.

---

### Task 4: The planner installs an explicit tool list

**Files:**
- Modify: `pkg/umbra/types.go:114-120` (`Selection`), `internal/domain/planner.go`, `internal/domain/domain_test.go`

**Interfaces:**
- Consumes: `ResolveTools` (Task 2).
- Produces: `Selection.Tools []string \`json:"tools,omitempty"\``. When `Tools != nil`, `BuildPlan` plans an install action for exactly those tool ids (in that order, each still filtered by `Targets`), and none of the component-selected tools; when nil, behaviour is unchanged.

- [ ] **Step 1: Write the failing tests** in `domain_test.go`:
  - `TestPlanWithExplicitTools`: personal, `Tools: ["fd","bat"]` → the plan's `install_tool` actions are exactly `fd`, `bat`.
  - `TestPlanWithoutToolsIsUnchanged`: the existing component-based case gives the same actions as before (assert on the current golden ids).
- [ ] **Step 2: Run** `go test ./internal/domain/` — expected: FAIL.
- [ ] **Step 3: Implement** the branch in `BuildPlan`.
- [ ] **Step 4: Run** `go test ./...` — expected: PASS.
- [ ] **Step 5: Commit** `feat(planner): Selection.Tools installs an explicit tool list [skip ci]`, push, check 0 runs.

---

### Task 5: One code path: `Apply` and `Setup` run the stages

**Files:**
- Modify: `pkg/umbra/types.go` (`SetupManifest`, `SetupOptions`, `SetupReport`, `Engine.Setup`)
- Create: `pkg/umbra/runtime/stages.go` (the concrete stages), `pkg/umbra/runtime/setup.go`, `pkg/umbra/runtime/setup_test.go`
- Modify: `pkg/umbra/runtime/runtime.go:145-284` (`Apply`/`apply` build and run the stages), `tui/internal/wizard/wizard_test.go` (the fake engine gains `Setup`)

**Interfaces:**
- Consumes: `stages.Runner`, `stages.Stage` (Task 3); `domain.ResolveTools` (Task 2); `Selection.Tools` (Task 4).
- Produces (pure, `pkg/umbra`):
  - `const SetupManifestVersion = 1`
  - `type SetupManifest struct { Version int \`json:"version"\`; Theme ThemeVariant \`json:"theme"\`; Lang string \`json:"lang,omitempty"\`; Profile Profile \`json:"profile"\`; Tools ToolDelta \`json:"tools"\` }` (S2 adds user, shell, ai, agents, gh, logins).
  - `type SetupOptions struct { Mode Mode; DryRun, Resume bool }` (`Mode` only for a first run with no stored Mode).
  - `type SetupReport struct { Mode Mode \`json:"mode"\`; Manifest SetupManifest \`json:"manifest"\`; Stages []StageResult \`json:"stages"\`; Seconds float64 \`json:"seconds"\`; OK bool \`json:"ok"\` }`: `Seconds` sums the `Timed` stages.
  - `Engine.Setup(m SetupManifest, opts SetupOptions, emit EventHandler) (SetupReport, error)`.
- Produces (`runtime`): the stages `detect` (not timed, fatal), `base` (timed, fatal: the `install_package` actions), `tools` (timed, non-fatal per tool: `install_tool`), `config` (timed, non-fatal per item: configs and OS hooks). `apply` builds them from the plan and runs a `stages.Runner` with `StatePath: ""`; it maps `Counts` back onto `ApplyResult` (`packages`, `tools`, `configs_changed`, `configs_unchanged`, `configs_backed_up`, `os_hooks`). `Setup` resolves the Mode as `Apply` does (stored, else `opts.Mode`, else `ErrNoMode`; a mismatch is `ModeMismatchError`), builds `Selection{Mode, Theme: m.Theme, Tools: ResolveTools(…)}`, runs the stages with `StatePath: <StateDir>/setup/state.json`, writes the report to `<StateDir>/setup/report.json`, and records the Mode on a first run like `Apply`.

- [ ] **Step 1: Write the failing tests** in `setup_test.go`, using the fake runner and probe the existing runtime tests use (`runtime_test.go`), with a temp home and state dir:
  - `TestSetupWithoutModeRefuses`: no stored Mode, `opts.Mode` empty → `errors.Is(err, umbra.ErrNoMode)`, and the fake runner ran no command.
  - `TestSetupRecordsTheModeOnFirstRun`: `opts.Mode = personal` → the Mode file reads `personal`.
  - `TestSetupInstallsTheResolvedTools`: minimal profile → the fake runner saw a mise install for each minimal tool and no other tool.
  - `TestSetupWritesReportAndState`: `report.json` and `state.json` exist under `<StateDir>/setup/`; the report has stages `detect, base, tools, config` in that order, `detect.Timed == false`, the others true.
  - `TestToolFailureIsPartialAndResumeRetriesIt`: the fake runner fails `fd` once → tools `partial` with a failure naming `fd`, config still `ok`, error returned, `OK == false`; a second `Setup` with `Resume: true` → base and config `skipped`, tools runs and installs `fd`.
  - `TestApplyStillReportsCounts`: an existing apply test's `ApplyResult` counts are unchanged (pick the current one in `runtime_test.go` that asserts counts, and keep it passing untouched).
- [ ] **Step 2: Run** `go test ./pkg/umbra/runtime/` — expected: FAIL.
- [ ] **Step 3: Implement** the types, the stages, `Setup`, and refactor `apply` onto the runner. Add `Setup` to the TUI's fake engine (returns a zero report).
- [ ] **Step 4: Run** `go test ./...`, `(cd tui && go test ./...)` and `bash scripts/verify.sh` — expected: PASS.
- [ ] **Step 5: Commit** `feat(engine): Apply and Setup run the same stages; Setup records state and a report [skip ci]`, push, check 0 runs.

---

### Task 6: The manifest file and `umbra setup`

**Files:**
- Create: `internal/setupfile/setupfile.go`, `internal/setupfile/setupfile_test.go`
- Create: `cmd/umbra/setup.go`, `cmd/umbra/setup_test.go`
- Modify: `cmd/umbra/main.go:40-66` (dispatch), `cmd/umbra/main.go:442-466` (usage), `cmd/umbra/completion.go` (the new command and flags)

**Interfaces:**
- Consumes: `umbra.SetupManifest`, `Engine.Setup` (Task 5).
- Produces (`internal/setupfile`): `func Load(path string) (umbra.SetupManifest, error)`: strict JSON (`DisallowUnknownFields`; errors name the file and the field), `version` must equal `SetupManifestVersion` (a higher one: `"%s: manifest version %d is newer than this umbra understands (%d)"`), profile and theme validated with `ParseProfile`/`ParseThemeVariant`. `func Save(path string, m umbra.SetupManifest) error`: atomic, mode 0644, parent dirs created. `func DefaultPath(env umbra.Environment) string` = `<ConfigDir>/manifest.json`.
- Produces (CLI): `umbra setup [--manifest file] [--mode personal|work] [--resume] [--dry-run] [--json]`. Without `--manifest` it reads `DefaultPath`; when that file is missing it exits 2 with `umbra setup: no manifest at <path>: write one (docs/plans/setup-v2-design.md §6.2) or pass --manifest`. `--json` prints the `SetupReport`. Exit 0 when `report.OK`, 1 otherwise, 2 for usage errors.

- [ ] **Step 1: Write the failing tests:**
  - `setupfile_test.go`: `TestLoadRejectsUnknownField` (`{"version":1,"profle":"full"}` → error containing `profle` and the path); `TestLoadRejectsNewerVersion` (`version: 2` → error containing `newer than this umbra understands`); `TestLoadDefaultsProfile` (no `profile` → `default`); `TestSaveRoundTrips`.
  - `setup_test.go` (with the test engine factory `main_test.go` uses): `TestSetupWithoutManifestExplains` (exit 2, stderr contains `no manifest at`); `TestSetupJSONPrintsTheReport` (temp manifest, `--mode personal --json` → stdout parses as `umbra.SetupReport` with four stages); `TestSetupExitCodeFollowsReport` (a failing tool → exit 1).
- [ ] **Step 2: Run** `go test ./internal/setupfile/ ./cmd/umbra/` — expected: FAIL.
- [ ] **Step 3: Implement** `setupfile` and `runSetup(args []string, stdout, stderr io.Writer, newEng engineFactory) int`; the human output prints one line per stage (`name  status  12.3s`, failures indented under it) and the timed total.
- [ ] **Step 4: Run** `go test ./...` and `bash scripts/verify.sh` — expected: PASS.
- [ ] **Step 5: Commit** `feat(cli): umbra setup runs a manifest [skip ci]`, push, check 0 runs.

---

### Task 7: The e2e program

**Files:**
- Create: `internal/e2e/runtime.go`, `internal/e2e/matrix.go`, `internal/e2e/evaluate.go`, `internal/e2e/results.go`, and their `_test.go` files
- Create: `cmd/umbra-e2e/main.go`, `cmd/umbra-e2e/manifests/{minimal,default,full}.json`, `cmd/umbra-e2e/run.sh` (the script run inside each container)
- Create: `docs/measurements/setup.jsonl` (empty), `.github/workflows/e2e.yml` (`workflow_dispatch` only)

**Interfaces:**
- Consumes: the `umbra setup --json` report (Task 6), `scripts/release-dist.sh`.
- Produces (`internal/e2e`):
  - `type Runtime interface { Name() string; Pull(image string) error; Run(spec RunSpec) (stdout []byte, err error) }`; `type RunSpec struct { Image string; Mounts map[string]string /* host → container */; Env map[string]string; Cmd []string }`; `func CLIRuntime(bin string, exec func(name string, args ...string) ([]byte, error)) Runtime` building `run --rm -v host:ctr -e K=V image cmd…` (args sorted for determinism); `func FindRuntime(want string, lookPath func(string) (string, error)) (Runtime, error)` (`want` = `auto|docker|podman|wslc`; auto tries podman, docker, wslc in that order).
  - `type Case struct { Distro, Image string; Profile umbra.Profile; Run int }`; `func Matrix(distros []string, defaultRepeats int) []Case` (per distro: default ×`defaultRepeats`, then minimal, then full; distro → image: ubuntu → `ubuntu:24.04`, fedora → `fedora:latest`, arch → `archlinux:latest`).
  - `type Result struct { Date, Commit, Runtime, Distro string; Profile umbra.Profile; Run int; EnvError string \`json:"env_error,omitempty"\`; Report *umbra.SetupReport \`json:"report,omitempty"\` }`; `func Append(path string, rs []Result) error` (JSON lines).
  - `type Finding struct { Distro string; Profile umbra.Profile; Seconds, Limit float64; Kind string /* "over", "failed", "env" */ }`; `func Evaluate(rs []Result, limits map[umbra.Profile]float64, baseline bool) []Finding`: per distro and profile, the median of `Report.Seconds`; `over` when the median exceeds the limit (never in `baseline`); `failed` when any report has `OK == false`; `env` for each `EnvError`.
- Produces (CLI): `go run ./cmd/umbra-e2e --dist DIR [--runtime auto] [--distros ubuntu,fedora,arch] [--repeat 3] [--results docs/measurements/setup.jsonl] [--baseline] [--limits minimal=45,default=90,full=180]`. Exit 0 with no findings, 1 otherwise; prints a table (distro, profile, median s, limit, verdict).
- `run.sh` (inside the container, as root): installs `curl` and `ca-certificates` only when missing (the WSL images ship them; the container images may not) — outside the clock; runs `UMBRA_RELEASE_URL=file:///umbra/dist bash /umbra/install.sh version`; then `umbra setup --manifest /umbra/manifests/$PROFILE.json --mode personal --json > /umbra/out/$NAME.json`. S1 runs as root; S2 switches to the user stage.

- [ ] **Step 1: Write the failing tests:**
  - `runtime_test.go`: `TestCLIRuntimeBuildsTheCommonSubset` (fake exec records args: exactly `run --rm -v /h:/umbra -e A=1 ubuntu:24.04 bash /umbra/run.sh`; no `cp`, no `--platform`); `TestFindRuntimeAutoOrder` (lookPath finds only `wslc` → `wslc`; finds `docker` and `podman` → `podman`); `TestFindRuntimeNone` (error naming the three).
  - `matrix_test.go`: `TestMatrixPerDistro` (one distro, repeat 3 → five cases: default 1–3, minimal 1, full 1; images as above).
  - `evaluate_test.go`: `TestMedianAgainstLimit` (default runs 80, 95, 85 → median 85, no finding at limit 90); `TestOverLimit` (95, 96, 97 → `over`); `TestBaselineNeverOver` (same with `baseline` → no `over`); `TestFailedReport` (`OK: false` → `failed`); `TestEnvErrorIsItsOwnKind` (`EnvError: "pull failed"` → `env`, and the other cases of the matrix still evaluated).
  - `results_test.go`: `TestAppendWritesJSONLines` (two results → two lines that parse back).
- [ ] **Step 2: Run** `go test ./internal/e2e/` — expected: FAIL.
- [ ] **Step 3: Implement** the package, `cmd/umbra-e2e/main.go` (for each case: `Pull`, then `Run` with mounts `--dist`→`/umbra/dist`, `cmd/umbra-e2e/manifests`→`/umbra/manifests`, `run.sh`→`/umbra/run.sh`, `install.sh`→`/umbra/install.sh`, a temp dir→`/umbra/out`; a pull or run error becomes `EnvError`; then read the report), the three manifests (`{"version":1,"theme":"umbra","profile":"<p>","tools":{}}`), `run.sh`, and the workflow (inputs: `distros`, `baseline`; builds the dist with `RELEASE_PLATFORMS=linux/amd64 scripts/release-dist.sh v0.0.0-e2e dist`, runs the program with docker, uploads the results file as an artifact).
- [ ] **Step 4: Run** `go test ./...` and `bash scripts/verify.sh` — expected: PASS.
- [ ] **Step 5: Smoke run here** (Docker is installed in the agent's environment): `RELEASE_PLATFORMS=linux/amd64 scripts/release-dist.sh v0.0.0-e2e $SCRATCH/dist && go run ./cmd/umbra-e2e --dist $SCRATCH/dist --distros ubuntu --repeat 1 --baseline --results $SCRATCH/e2e.jsonl`. Expected while the lock is empty: base and config `ok`, tools `partial` (the GitHub API is blocked here), the program exits 1 with `failed` and no `env` finding. Record the base and config times in the task's report; do not append them to `docs/measurements/`.
- [ ] **Step 6: Commit** `feat(e2e): the setup suite across Ubuntu, Fedora and Arch [skip ci]`, push, check 0 runs.

---

### Task 8: Records

**Files:**
- Create: `docs/adr/0062-umbra-setup-manifest-and-stages.md`, `docs/adr/0063-e2e-setup-suite.md`
- Modify: `docs/README.md` (index), `docs/testing.md` (suites, scripts, the e2e program), `CHANGELOG.md`, `docs/plans/setup-v2-design.md` (status: S1 done, with the commit), `README.md` (one line on `umbra setup`)

- [ ] **Step 1: Write ADR 0062** (design D4, D12–D15, D22–D25, D30; approach 4.1a; the S1 scope and what S2 adds) and **ADR 0063** (D19, D20, D27, D28, D32; approach 4.2a; the results file; supersedes nothing; ADR 0061 covers the private routines).
- [ ] **Step 2: Update** `docs/testing.md` (a row for `go run ./cmd/umbra-e2e`, its requirements: a container runtime, a complete `mise.lock`; the e2e workflow in the CI table), the docs index, `CHANGELOG.md` (one `Setup (2026-12-…)` entry), the README line.
- [ ] **Step 3: Run** `bash scripts/verify.sh` — expected: PASS (the docs stage checks links and installer URLs).
- [ ] **Step 4: Commit** `docs: ADRs 0062-0063, testing, changelog for umbra setup S1 [skip ci]`, push, check 0 runs.

---

### Task 9: Operator steps (not for the agent)

The agent stops after Task 8 and gives the operator these steps, in Spanish, each command in its own block:

1. **Generate the lock** (needs `api.github.com`; from WSL Ubuntu or Linux, not Git Bash):
   - install mise if missing: `curl https://mise.run | sh` and add `~/.local/bin` to `PATH`;
   - in the clone, on the branch: `git fetch origin && git checkout claude/ecstatic-fermi-0en43f && git pull`;
   - `bash scripts/mise-lock.sh` (it keeps the lock only if `go test -run TestMise ./manifests` passes);
   - `git add manifests/mise.lock && git commit -m "chore(tools): first mise.lock [skip ci]" && git push`.
2. **Baseline run** (Podman or `wslc` in WSL): build the dist (`RELEASE_PLATFORMS=linux/amd64 scripts/release-dist.sh v0.0.0-e2e dist`), then `go run ./cmd/umbra-e2e --dist dist --baseline`; commit `docs/measurements/setup.jsonl` with `[skip ci]`.
3. **Archive the private routines repository** on GitHub (Settings → Archive), once Task 1 is merged.

With the baseline in the repo, S3 fixes the thresholds (and does the performance work if default is over 90 s); S2's plan is written next.
