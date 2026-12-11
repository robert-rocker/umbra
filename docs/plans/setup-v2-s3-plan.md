# Setup v2, S3: a valid baseline and the fixed limits — Implementation Plan

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** Fix what the first real e2e runs found broken, run the first baseline, and fix the e2e limits from it (performance work first if default is over 90 s).

**Architecture:** Three engine fixes make a fresh machine finish `umbra setup` with every selected tool: the npm tools' lock sidecars ship and are deployed beside the global `mise.lock`; neovim moves to a backend that installs from the lock without the GitHub API; `runuser` is made present before the root handoff. Then the suite's baseline runs (3 distros × default ×3, minimal ×1, full ×1), its results are committed to `docs/measurements/setup.jsonl`, and the limits in `cmd/umbra-e2e` are set from the medians by one rule.

**Tech Stack:** Go (root module, stdlib only), mise 2026.12 (`mise lock`, `mise install --locked`), Docker for the suite.

**Spec:** `docs/plans/setup-v2-design.md` (D20, D32, §6.5, §8), ADR 0060 (the lock), ADR 0063 (the suite). Findings of the first runs: see "Background" below.

## Background: what the first real runs found (2026-12-10)

Runs in this session's container (Docker, through the agent proxy). Environment-only problems (the proxy's CA, blocked mirrors and hosts, uv not trusting the proxy's CA) were worked around outside the repo. Three are Umbra's:

1. **npm tools never install on a fresh machine.** `manifests/mise.lock`'s entries for `npm:@anthropic-ai/claude-code`, `npm:@github/copilot` and `npm:opencode-ai` carry `aube = { path = ".mise/locks/<tool>/<version>", digest = … }`: `mise install --locked` needs the dependency lock files at that path beside the lockfile (`aube-lock.yaml`, `package.json`). `scripts/mise-lock.sh` keeps only `mise.lock`, so they are neither committed nor deployed: `mise ERROR … dependency sidecar …/.mise/locks/npm-opencode-ai/1.19.6: No such file or directory`. Regenerated with mise 2026.12.6, the sidecars' digests equal the committed ones exactly.
2. **neovim calls the GitHub API although it is locked.** `neovim = "latest"` resolves to `vfox:jdx/vfox-neovim`, whose PreInstall hook fetches the release from the API (`Failed to fetch release v0.12.7: HTTP 403`). With the lock's own URL and checksum, both `aqua:neovim/neovim` and `github:neovim/neovim` install with no API call (tested).
3. **Fedora containers have no `runuser`** (Fedora 45 ships it in `util-linux`, not `util-linux-core`): the handoff to the person fails right after the user stage and setup ends without a report.

Partial times (Ubuntu, through the proxy): minimal 38.3 s with every stage ok (user 4.3, base 15.7, shell 8.2, tools 10.0).

## Global Constraints

- A1: the root Go module has zero third-party dependencies; `pkg/umbra` stays pure (A2).
- Installs of locked tools use `mise install --locked`, never the GitHub API (ADR 0060).
- "The thresholds are the same for every distro … the thresholds are fixed from [the first baseline]; default never goes above 90 s (D32)."
- Secrets never reach the manifest, report, events, logs, errors or process arguments.
- Every commit message ends with "[skip ci]" and the session trailers; no CI runs.
- Code and docs in English.

## Review Focus

1. A person who already has neovim from an earlier Umbra (`neovim` in `~/.config/mise/config.toml`) re-runs setup: they end with one nvim, not two (Task 2 tests the old entry is removed once the new one installs, and that a failed install leaves the old one).
2. A global `~/.config/mise/.mise/locks/<tool>/<version>/` that already exists (an earlier run, or the person's own `mise lock`): it is replaced with Umbra's files for that tool and version only; other tools' sidecar directories are untouched (Task 1).
3. A manifest directory on disk (not the embedded one) without the sidecar files: the engine fails at load with an error naming the missing path, not at install time on the person's machine (Task 1).
4. A Debian or Arch system without `runuser` (minimal images): the same ensure step installs `util-linux` there too (Task 3).
5. A run that is not root (no handoff): no `runuser` check, no package install (Task 3).

---

### Task 1: The npm tools' lock sidecars ship with the lock and are deployed beside it

**Files:**
- Modify: `internal/providers/miselock.go` (sidecars), `internal/providers/providers.go:265-296` (`installLocked`)
- Modify: `pkg/umbra/runtime/runtime.go:371-382` (`loadMiseLock`)
- Modify: `manifests/embed.go` (embed `all:.mise`), `scripts/mise-lock.sh`
- Create: `manifests/.mise/locks/npm-anthropic-ai-claude-code/2.1.337/{aube-lock.yaml,package.json}`, the same for `npm-github-copilot/1.0.123` and `npm-opencode-ai/1.19.6` — generated with `mise lock` (mise 2026.12.6) from a scratch `mise.toml` holding the three npm tools at those versions; their digests must equal the `aube` digests already in `manifests/mise.lock` (they did on 2026-12-10).
- Test: `internal/providers/miselock_test.go`, `internal/providers/providers_test.go`, `manifests/mise_test.go`

**Interfaces:**
- Produces: `func LoadMiseLock(fsys fs.FS, path string) (*MiseLock, error)` — parses `path` in `fsys` and reads every file under each `aube` entry's `path` directory (relative to the lockfile's directory) into the lock; errors when an `aube` directory is missing or empty, naming it. `ParseMiseLock` stays for callers without sidecars.
- Produces: `func (l *MiseLock) Sidecars(tool string) map[string][]byte` — the tool's sidecar files keyed by slash path relative to the lockfile's directory (e.g. `.mise/locks/npm-opencode-ai/1.19.6/aube-lock.yaml`); nil for a tool without an `aube` entry.

- [ ] **Step 1: Write the failing tests**
  - `TestLoadMiseLockReadsSidecars` (miselock_test.go): an `fstest.MapFS` with a `mise.lock` whose `[[tools."npm:x"]]` has `aube = { path = ".mise/locks/npm-x/1.0.0", digest = "sha256:00" }` and the files `.mise/locks/npm-x/1.0.0/aube-lock.yaml` (`"a"`) and `package.json` (`"p"`): `Sidecars("npm:x")` has exactly those two keys with those bytes; `Sidecars("other")` is nil.
  - `TestLoadMiseLockMissingSidecarFails`: the same lock without the files: the error contains `.mise/locks/npm-x/1.0.0`.
  - `TestInstallLockedWritesSidecars` (providers_test.go): with that lock and a temp `MISE_CONFIG_DIR`, `Install(…, "npm:x")` leaves `<dir>/.mise/locks/npm-x/1.0.0/aube-lock.yaml` with `"a"` before the recorded `mise install --locked npm:x` call; a pre-existing `<dir>/.mise/locks/npm-x/1.0.0/stale` file is gone; a pre-existing `<dir>/.mise/locks/npm-y/2.0.0/aube-lock.yaml` is untouched.
  - `TestMiseLockSidecarsAreShipped` (manifests/mise_test.go): `providers.LoadMiseLock(manifests.FS, "mise.lock")` succeeds, and every tool whose lock block has an `aube` entry has at least `aube-lock.yaml` and `package.json` in `Sidecars`.
- [ ] **Step 2: Run them to see them fail**
  Run: `go test ./internal/providers ./manifests -run 'Sidecar|LoadMiseLock'`
  Expected: FAIL (undefined `LoadMiseLock` / `Sidecars`).
- [ ] **Step 3: Implement** `LoadMiseLock` and `Sidecars` (read the `aube` inline table's `path` from each tool block; walk that directory in `fsys`); in `installLocked`, after the lockfile is written and before `mise install --locked`, replace `<dir>/<aube path>` with the tool's sidecars (remove the directory, write the files 0644, dirs 0755); `loadMiseLock` in runtime calls `LoadMiseLock(fsys, "mise.lock")`; embed `all:.mise` in `manifests/embed.go`; add the three sidecar directories; `scripts/mise-lock.sh` also copies `$work/.mise/locks` to `manifests/.mise/locks` (replacing it) and restores the old one when the test rejects the new lock.
- [ ] **Step 4: Run** `go test ./...` → PASS; `GOOS=windows go vet ./...` → clean.
- [ ] **Step 5: Commit** `fix(mise): ship and deploy the npm tools' lock sidecars [skip ci]`

### Task 2: neovim installs from the lock with no GitHub API call

**Files:**
- Modify: `manifests/tools.json` (neovim: `"mise_pkg": "aqua:neovim/neovim"`, new `"mise_replaces": ["neovim"]`), `manifests/mise.toml` (`"aqua:neovim/neovim" = "latest"` in neovim's place), `manifests/mise.lock` (the neovim block and its five platform tables renamed to `tools."aqua:neovim/neovim"`, `backend = "aqua:neovim/neovim"`; versions, URLs and checksums unchanged)
- Modify: `internal/domain/manifest.go` (`ToolSpec.MiseReplaces []string \`json:"mise_replaces,omitempty"\``), `pkg/umbra/runtime/stages.go` (tools stage)
- Test: `manifests/mise_test.go`, `pkg/umbra/runtime/stages_test.go` (or the tools-stage test file in use)

**Interfaces:**
- Consumes: `MiseProvider.Declared`, `MiseProvider.Uninstall` (unchanged).
- Produces: `ToolSpec.MiseReplaces` — older mise names of the same tool; after the tool installs successfully, each declared one is uninstalled (an item `replace:<id>` in the tools stage).

- [ ] **Step 1: Write the failing tests**
  - `TestNoToolUsesAVfoxBackend` (manifests/mise_test.go): no lock block has a `backend` starting `vfox:` (vfox plugins run their own download code and may call the API).
  - `TestReplacedMiseNameIsRemovedAfterInstall`: a catalog tool `{ID: "neovim", MisePkg: "aqua:neovim/neovim", MiseReplaces: ["neovim"]}`, a global `config.toml` containing `neovim = "latest"`, a fake runner where the install succeeds: the recorded calls end with `mise unuse --global neovim`.
  - `TestReplacedMiseNameStaysWhenInstallFails`: the same with the install failing: no `unuse` call.
  - `TestReplacedMiseNameNotDeclaredIsSkipped`: `config.toml` without `neovim`: no `unuse` call.
- [ ] **Step 2: Run** `go test ./manifests ./pkg/umbra/runtime -run 'Vfox|Replaced'` → FAIL.
- [ ] **Step 3: Implement** the catalog, `mise.toml` and lock changes and the replace step (dry run sends `dry-run` and calls nothing; a failed `unuse` is a stage failure `replace <id>: …`, not fatal).
- [ ] **Step 4: Verify** `go test ./...` → PASS, and once by hand in a container: `mise install --locked aqua:neovim/neovim` with the global lock entry and no route to `api.github.com` installs `nvim` (a test run of the suite in Task 4 covers it again).
- [ ] **Step 5: Commit** `fix(tools): neovim from aqua, installed from the lock with no GitHub API [skip ci]`

### Task 3: `runuser` is present before the handoff

**Files:**
- Modify: `internal/sysuser/sysuser.go` (new `EnsureRunuser`), `pkg/umbra/runtime/stage_user.go` (call it after `Ensure`/`EnsureSudo`, before the stage returns)
- Test: `internal/sysuser/sysuser_test.go`, `pkg/umbra/runtime/stage_user_test.go`

**Interfaces:**
- Produces: `func EnsureRunuser(ctx context.Context, r providers.Runner, family umbra.Distro) error` — nothing when `r.LookPath("runuser")`; otherwise installs `util-linux` with the family's package manager (apt, pacman, dnf; the same mapping as `installSudo`); an error names `runuser`.

- [ ] **Step 1: Write the failing tests**
  - `TestEnsureRunuserInstallsUtilLinux`: table over Fedora/Ubuntu/Arch, `LookPath("runuser")` false: the one recorded install is `util-linux` with dnf/apt/pacman.
  - `TestEnsureRunuserPresentDoesNothing`: `LookPath` true: no calls.
  - `TestUserStageEnsuresRunuserForTheHandoff`: the user stage run as root with a person to hand off to, `runuser` missing: `util-linux` is installed in that stage; the same stage when not root records no install.
- [ ] **Step 2: Run** `go test ./internal/sysuser ./pkg/umbra/runtime -run Runuser` → FAIL.
- [ ] **Step 3: Implement** `EnsureRunuser` and call it from the user stage only when this run hands off (root with a person).
- [ ] **Step 4: Run** `go test ./...` → PASS.
- [ ] **Step 5: Commit** `fix(setup): install util-linux when runuser is missing before the handoff [skip ci]`

### Task 4: The first baseline

Operator-style, in this session's container (the person chose it, 2026-12-10). Not code.

- [ ] **Step 1:** Build the release from HEAD: `RELEASE_PLATFORMS=linux/amd64 scripts/release-dist.sh v0.0.0-e2e <scratch>/dist`.
- [ ] **Step 2:** Prepare the environment outside the repo, as on 2026-12-10: Docker running; the three images rebuilt locally under the suite's tags with the proxy's CA bundle trusted, Fedora's repos on `dl.fedoraproject.org`, the proxy in dnf's and pacman's own config and in `/etc/skel/.curlrc`, uv set to the system's certificates in `/etc/skel/.config/uv/uv.toml` (`native-tls = true`), and a `docker` wrapper first on `PATH` that skips `pull`. Ask the person to allow any host the runs show blocked (`static.rust-lang.org` and `get.helm.sh` for full were blocked on 2026-12-10).
- [ ] **Step 3:** Smoke: `go run ./cmd/umbra-e2e --dist … --baseline --repeat 1 --results <scratch>/smoke.jsonl`. Expected: every stage `ok` on all three distros and every check passing. Anything else is either an environment problem (fix outside the repo, rerun) or an Umbra bug (stop: it gets its own task, TDD, before the baseline).
- [ ] **Step 4:** Baseline: `go run ./cmd/umbra-e2e --dist … --baseline` (results appended to `docs/measurements/setup.jsonl`). Expected: no `failed`, `check` or `env` findings; the table of medians.
- [ ] **Step 5:** Commit the 15 result lines: `test(e2e): the first setup baseline [skip ci]`. The commit message lists the medians per distro and profile and says the runs went through an HTTPS-intercepting proxy, so the times are an upper bound.

### Task 5 (only if a default median is over 90 s): performance work

D32's order. Each step is its own commit with its test, and the baseline's default runs are repeated after each (Task 4, Step 4, with `--profiles default` if the suite gains it; otherwise the whole run) until every default median is ≤ 90 s.

1. **Build tools only when a selected tool needs them.** `manifests/os/linux.json`'s `build-tools` gets `"needed_by": ["rust"]`; the planner leaves it out when no selected tool is in that list. Test: `TestBuildToolsOnlyWithRust` — a default selection plans no `build-essential`/`base-devel`/`@development-tools`; adding `rust` plans it.
2. **One `mise install --locked` for all the locked tools of the stage**, so mise downloads in parallel. When it fails, each tool is retried alone, so failures stay per item. Test: `TestLockedToolsInstallInOneCall` (one install call with every locked tool) and `TestOneCallFailureFallsBackPerTool` (a failing batch → one call per tool, per-item failures reported).
3. The third item of D32 (the agents' environment prepared during the logins) does not change the measured time — logins are outside the clock — and is not done here.

If default is still over 90 s after both, stop and report to the person with the per-stage times: D32 says default never goes above 90 s, and only they can change that.

### Task 6: The limits, fixed from the baseline

**Files:**
- Modify: `cmd/umbra-e2e/main.go` (the `--limits` default), `cmd/umbra-e2e/main_test.go`, `.github/workflows/e2e.yml` (only if it passes `--limits`)
- Modify: `docs/adr/0063-e2e-setup-suite.md` (Status: baseline done; the limits and how they were derived), `docs/plans/setup-v2-design.md` (§6.5 "provisional" column → fixed values; Status line: S3 done), `docs/testing.md` (the limits), `CHANGELOG.md`

**Rule:** a profile's limit is the largest median over the three distros × 1.25, rounded up to the next 5 s; default's limit is capped at 90 s (D32). The same limit for every distro.

- [ ] **Step 1: Write the failing test** `TestDefaultLimitsAreTheBaselines` (main_test.go): the parsed default of `--limits` equals the three values the rule gives from the committed baseline lines (written into the test as literals, with a comment naming the baseline commit).
- [ ] **Step 2: Run** `go test ./cmd/umbra-e2e -run DefaultLimits` → FAIL.
- [ ] **Step 3:** Change the default; update the records.
- [ ] **Step 4: Run** `go test ./...`, `scripts/verify.sh` → PASS; then the suite once without `--baseline` on one distro (`--distros ubuntu`): Expected: verdict `ok` for each profile.
- [ ] **Step 5: Commit** `feat(e2e): the limits fixed from the first baseline [skip ci]`
