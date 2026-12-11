# `umbra setup` S2: from root to a ready person · Implementation Plan

- Status: done (2026-12-10). Implemented on `claude/ecstatic-fermi-0en43f`, tasks 1–13; records: [ADR 0064](../adr/0064-fish-is-the-default-shell.md) and the S2 amendment of [ADR 0062](../adr/0062-umbra-setup-manifest-and-stages.md). Open for the operator: confirm the fish pins on the first e2e run with network access ([runbook](../release/runbook.md#4-the-fish-plugin-pins)).

> **For agentic workers:** REQUIRED SUB-SKILL: Use superpowers:subagent-driven-development (recommended) or superpowers:executing-plans to implement this plan task-by-task. Steps use checkbox (`- [ ]`) syntax for tracking.

**Goal:** `umbra setup` takes a fresh machine, as root or as a person with `sudo`, through all ten stages of design §6.3: it creates the user, installs fish with fisher and its plugins, the tools, the configs, the AI CLIs with the person's `.md` files merged in, and the Orchestrator at its install level. It then guides the logins and reports. `umbra-tui` asks every question first and writes the manifest. `install.sh` ends in that TUI. The e2e suite runs the whole path from root.

**Architecture:** S1's stage runner gets six more stages, in design order: detect, user, base, shell, tools, config, ai, agents, logins, report. `Apply` keeps its four stages; only `Setup` adds user, shell, ai, agents, logins and report. Run as root, `Setup` creates the user and installs Umbra into their home. It then runs the remaining stages as a child `umbra setup --resume --events` under `runuser`, forwarding the child's events and merging its report. A temporary NOPASSWD sudoers drop-in covers the child and is removed on every exit path. Run as a person, `Setup` asks `sudo` once and keeps it alive until the shell stage ends. Re-runs compare against a record of what the last run applied. Unticked mise tools are uninstalled and unticked configs restored, using S1's `deploy.Prune`. The TUI reaches the engine only through new `Engine` methods (A3).

**Tech Stack:**
- Go: the root module, stdlib only.
- The TUI module: Bubble Tea v2 and lipgloss v2.
- Python 3.12 (`ai/tools/umbra_ai.py`, `ai/orchestrator`).
- bash (`install.sh`, `run.sh`, test scripts).
- JSON for the manifest, pins and results.

**Spec:** `docs/plans/setup-v2-design.md` (approved 2026-12-09); S1 is `docs/plans/setup-v2-s1-plan.md`, merged at `ddd1397`. Read the spec with this plan; ADRs 0062 and 0063 record S1.

**Later plans:**
- **S3:** performance work if the baseline shows default over 90 s (D32), and fixing the thresholds from the baseline.
- **S4 (C):** PowerShell → WSL, after signing.

## Global Constraints

- **A1–A3.**
  - A1: the root `go.mod` gets no `require`.
  - A2: `pkg/umbra` stays pure: types and interfaces only.
  - A3: `tui/` consumes only `pkg/umbra.Engine` and `pkg/umbra/runtime.NewEngine`. It never imports the root module's `internal/`.
- **Secrets.** A password, `sudo` password or token never reaches the manifest, the report, an event, a log line, an error message or a process argument.
  - Passwords go to `chpasswd` and `sudo -S` on stdin.
  - The JIRA token goes to the Orchestrator's `secrets.env` (mode 600) on stdin (D10, D14).
- **The Mode.** The manifest never holds the Mode (D30), and `setup` never changes it (D22). A first run with no Mode needs `--mode` or the TUI's Mode screen.
- **Stage failures (D24).** A failed detect, user, base or shell stage stops the run. A failed tool, config, AI tool or agent is recorded and reported at the end. `--resume` continues from the first unfinished stage.
- **The clock (D7).**
  - Timed: user on native Linux (untimed in WSL), base, shell, tools, config, ai, agents.
  - Untimed: detect, logins, report.
- **Re-runs (D23).**
  - An unticked mise tool is uninstalled.
  - An unticked config gets its backup restored.
  - System packages and package-manager AI CLIs stay.
  - A new shell becomes the login shell, and the old one stays installed.
- **Omarchy** keeps its login shell (design §6.3). The user and shell stages are Linux-only: they are `skipped` on macOS and Windows.
- **Pinned plugins.** fisher 4.4.8, fzf.fish v11.0 and autopair.fish 1.0.4 come from `https://codeload.github.com/<owner>/<repo>/tar.gz/refs/tags/<tag>`, with sha256 in `manifests/fish.json` (D29). No GitHub API calls.
- **Commits and pushes.**
  - Every commit message contains `[skip ci]` and ends with the two attribution lines used on this branch.
  - Push only to `claude/ecstatic-fermi-0en43f`.
  - After each push, `gh api "repos/robert-rocker/umbra/actions/runs?head_sha=$(git rev-parse HEAD)" --jq .total_count` must print `0`.
- **Language and naming.** Docs and code are in English, and no model names appear in commits, docs or code.
- **Toolchain and checks.**
  - Go commands run with `PATH=/usr/local/go1.24.7/bin:$PATH`.
  - `bash scripts/verify.sh` must pass before each commit that touches Go, Python or scripts.
  - TUI tests run with `cd tui && go test ./...`.

## Review Focus

1. **The temporary sudoers drop-in.**
   - Situation: the child run fails, panics or is killed, or a killed earlier run left the drop-in behind.
   - Expected: `/etc/sudoers.d/umbra-setup-<user>` is gone after `Setup` returns, whatever the exit path. A stale one is removed at the next start, before anything else.
   - Pinned in: Task 3.
2. **A password that leaks.**
   - Situation: a password is given with a trailing newline or CRLF, or it is empty, or `chpasswd` fails.
   - Expected: the trailing `\n` or `\r\n` is stripped and an empty password is refused before any change. The password's bytes appear in no event, report, error or argument list.
   - Pinned in: Tasks 2 and 3.
3. **A bad `user` section.**
   - Situation: as root with no `user` in the manifest, or with a name like `Root`, `root`, `1abc` or 33 characters.
   - Expected: exit 2 before any change, naming the field and the file.
   - Pinned in: Task 1.
4. **A config edited by hand since Umbra wrote it, then unticked on a re-run.**
   - Expected: nothing is deleted. The config stage records an item failure naming the file, and the other configs and stages continue.
   - Pinned in: Task 5.
5. **A re-run over a person's own `~/.claude/CLAUDE.md` or `AGENTS.md`.**
   - Expected: a second run changes nothing, with no duplicated block. Every byte outside Umbra's marked blocks is identical to the person's file.
   - Pinned in: Task 6.

---

### Task 1: The manifest v2 and the setup types

**Files:**
- Modify: `pkg/umbra/types.go` (stage names, manifest, options, report, plan, catalog types; `Engine` methods), `internal/setupfile/setupfile.go` (v1 → v2 migration, validation with file name), `pkg/umbra/runtime/setup.go` (`normalizeManifest`, `aiDelta`)
- Test: `internal/setupfile/setupfile_test.go`, `pkg/umbra/runtime/setup_test.go`

**Interfaces:**
- Produces, in `pkg/umbra`:
  - stage names: `StageUser`, `StageShell`, `StageAI`, `StageAgents`, `StageLogins`, `StageReport`, with the values `user`, `shell`, `ai`, `agents`, `logins`, `report`;
  - `SetupManifestVersion = 2`;
  - `SetupManifest` gains:
    - `User *SetupUser` (`json:"user,omitempty"`),
    - `Shell SetupShell`,
    - `AI SetupAI`,
    - `Agents SetupAgents`,
    - `Logins []string` (`json:"logins,omitempty"`);
  - `SetupUser{Name string; Create bool}`;
  - `SetupShell{Name ShellName; MakeDefault *bool}`, where `ShellName` is one of `fish`, `zsh` or `bash`. The default is `fish` with `make_default: true`;
  - `SetupAI{Tools []string; MDSources []MDSource}`, with `json:"md_sources"`. `Tools` nil means the profile's ai-category tools;
  - `MDSource{Source string; Agent string}`. `Source` is a path, an `https://` URL, `gist:<id>` or `repo:<owner>/<repo>/<path>`;
  - `SetupAgents{Orchestrator bool}`.
- Also produces, in `pkg/umbra`, the options:
  - `SetupOptions` gains `Secrets SetupSecrets`, `Login func(LoginStep) error` and `Events bool`;
  - `SetupSecrets{UserPassword, SudoPassword, JiraToken, JiraEmail string}`, every field with `json:"-"`.
- Also produces, in `pkg/umbra`, the report types:
  - `SetupReport` gains `Doctor *DoctorReport` and `Pending []string`;
  - `LoginStep{ID string; Command []string; Done bool}`.
- Also produces, in `pkg/umbra`, the plan and catalog types:
  - `SetupPlan{Stages []StagePlan}`, `StagePlan{Name StageName; Changes []SetupChange}` and `SetupChange{Kind string; Item, Detail string}`, where `Kind` is `add`, `remove` or `change`;
  - `SetupCatalog{Tools []CatalogTool; Profiles []Profile; Shells []ShellName; AITools []string}`;
  - `CatalogTool{ID, Category, Description string; Profiles []Profile; WorkSafe bool}`.
- Produces `Engine` methods:
  - `LoadSetupManifest() (SetupManifest, bool, error)`;
  - `SaveSetupManifest(SetupManifest) error`;
  - `SetupCatalog() (SetupCatalog, error)`;
  - `PlanSetup(SetupManifest, SetupOptions) (SetupPlan, error)`.
- The engine returns `errors.ErrUnsupported` from `PlanSetup` until Task 5, and the TUI's fake implements all four.
- Produces `setupfile.Load(path)`:
  - it migrates version 1 to 2 (it adds `shell: fish` and leaves `ai.tools` nil);
  - every validation error names the file and the field, e.g. `manifest.json: user.name "Root": …`.
- Produces `aiDelta(cat []domain.Tool, p umbra.Profile, d umbra.ToolDelta, ai []string) umbra.ToolDelta` in `runtime`. It turns `ai.tools` into adds and removes over the profile's ai-category tools. With `agents.orchestrator`, `Setup` adds `uv`.

- [ ] **Step 1: Write the failing tests.**
  - `TestLoadMigratesVersion1`: a v1 file loads as `Version == 2`, with `Shell.Name == "fish"` and `AI.Tools == nil`.
  - `TestLoadRejectsBadUser`:
    - the names `Root`, `root`, `1abc`, `a-b_c-` and a 33-character name are errors, each containing `user.name`;
    - `robert` and `r_2-x` are accepted;
    - the rule is `^[a-z_][a-z0-9_-]{0,31}$`, minus `root`.
  - `TestLoadRejectsUnknownShellAndLogin`: `shell.name: "tcsh"` and `logins: ["svn"]` are errors naming the field. The valid logins are `gh` plus the catalog's tools that have `login`, from Task 8; until then the list is `gh`, `claude`, `copilot` and `opencode`.
  - `TestLoadRejectsMDSourceWithUnknownAgent`: `md_sources: [{"source":"x.md","agent":"vim"}]` is an error. The valid agents are `claude` and `opencode`.
  - `TestAIDeltaReplacesTheProfilesAITools`:
    - default profile with `ai: ["claude"]` gives `remove: ["copilot"]`;
    - `ai: ["opencode"]` in work Mode makes `ResolveTools` refuse, naming `opencode`;
    - `ai: nil` changes nothing.
- [ ] **Step 2: Run** `go test ./internal/setupfile/ ./pkg/umbra/... ./cmd/umbra/`. Expected: FAIL to compile on the missing fields.
- [ ] **Step 3: Implement the types, the migration, the validation, `aiDelta` and the engine stubs.** `Setup` applies `aiDelta` before `ResolveTools`. `normalizeManifest` fills the shell defaults. `make_default` stays nil and reads as true, except on Omarchy (Task 4).
- [ ] **Step 4: Run** `go test ./... && (cd tui && go test ./...)`. Expected: PASS.
- [ ] **Step 5: Commit.** Message: `feat(setup): manifest v2 with user, shell, ai, agents and logins [skip ci]`.

---

### Task 2: `sudo` once and a Runner that takes stdin

**Files:**
- Modify:
  - `internal/providers/providers.go`: the `InputRunner` interface and `ExecRunner.RunInput`;
  - `internal/platform/detect.go`: `Probe.Geteuid() int`, and `Environment.IsRoot` and `Environment.User`;
  - `pkg/umbra/types.go`: the two `Environment` fields;
  - every `fakeProbe` in the root module.
- Create: `internal/sudo/sudo.go`, `internal/sudo/sudo_test.go`
- Modify: `pkg/umbra/runtime/setup.go` (the sudo preflight)

**Interfaces:**
- Produces `providers.InputRunner`, which is `Runner` plus `RunInput(ctx context.Context, stdin string, name string, args ...string) (string, error)`.
  - Its error text holds the command and the output, never `stdin`.
  - `providers.RunInput(r Runner, …)` fails with `"runner cannot take input"` when `r` isn't an `InputRunner`.
- Produces `sudo.Session{Runner providers.Runner; Every time.Duration; Tick func(time.Duration) <-chan time.Time}`:
  - `Start(ctx context.Context, password string) error` runs `sudo -n true`. If that fails and `password != ""`, it runs `sudo -S -p "" -v` with the password on stdin. If that fails, it returns `sudo.ErrNeedSudo`;
  - it then refreshes with `sudo -n -v` on every tick until `Stop()`.
- `Setup` before any stage, when not root and the plan has root work (packages to install, a login shell to set):
  - it starts the session with `opts.Secrets.SudoPassword`;
  - on `ErrNeedSudo` it returns `umbra setup needs sudo: run "sudo -v" first, or run it from a terminal` with no stage run;
  - it stops the session when the shell stage returns.
- Produces `Environment.SudoCached bool`: when not root and `sudo` is on `PATH`, the engine's `detectEnv` sets it from `sudo -n true`. The TUI uses it to skip the `sudo` password question (Task 9).

- [ ] **Step 1: Write the failing tests** in `internal/sudo/sudo_test.go`, with a fake `InputRunner` and a tick channel the test drives.
  - `TestStartUsesCachedCredentials`: `sudo -n true` succeeds, so `-S` never runs.
  - `TestStartSendsThePasswordOnStdinOnly`: the password `"s3cr\n"` reaches stdin as `s3cr\n`. No argument contains `s3cr`.
  - `TestStartWithoutPasswordOrCacheIsErrNeedSudo`.
  - `TestKeepAliveRefreshesUntilStop`: three ticks give three `sudo -n -v`; after `Stop`, none.
  - `TestRunInputErrorHidesStdin`, in providers: the error from a failing `sh -c 'exit 3'` with stdin `"pw"` doesn't contain `pw`.
  - `TestSetupNeedsSudoBeforeAnyChange`, in runtime: not root, `sudo -n true` fails and there's no password. The error holds `needs sudo`; the runner saw no install command, and there's no state file.
- [ ] **Step 2: Run** `go test ./internal/sudo/ ./internal/providers/ ./pkg/umbra/runtime/`. Expected: FAIL.
- [ ] **Step 3: Implement `RunInput`, the session, the preflight and the `Probe` and `Environment` fields (`IsRoot`, `User`, `SudoCached`).** `ExecRunner` sets `cmd.Stdin = strings.NewReader(stdin)`. `Environment.User` comes from `USER`, else `LOGNAME`.
- [ ] **Step 4: Run** `go test ./... && go vet ./...`. Expected: PASS.
- [ ] **Step 5: Commit.** Message: `feat(setup): sudo asked once and kept alive until the shell stage ends [skip ci]`.

---

### Task 3: The user stage and the handoff to the new user

**Files:**
- Create:
  - `internal/sysuser/sysuser.go`: the user, password, groups, sudoers, `wsl.conf` and Umbra-for-the-user work;
  - `internal/sysuser/sysuser_test.go`;
  - `pkg/umbra/runtime/stage_user.go`, `pkg/umbra/runtime/handoff.go` and their tests.
- Modify:
  - `pkg/umbra/runtime/stages.go`: the stage list for `Setup`;
  - `pkg/umbra/runtime/runtime.go`: `Options.SelfPath`, `Options.Root` (a test prefix for `/etc`) and `Options.AIDir`;
  - `cmd/umbra/setup.go`: `--password-stdin` and `--events`;
  - `cmd/umbra/setup_test.go`.

**Interfaces:**
- Produces, in `sysuser` (every function takes `providers.Runner` and a `Root string` that prefixes `/etc` paths):
  - `Ensure(ctx, r, root, family umbra.Distro, name string) (created bool, err error)`:
    - installs `sudo` when it's missing;
    - runs `useradd -m -s /bin/bash -G <sudo|wheel> <name>`, with `sudo` for the Debian family and `wheel` otherwise;
    - on Arch, writes `/etc/sudoers.d/10-umbra-wheel` (`%wheel ALL=(ALL:ALL) ALL`, mode 0440) when no `%wheel` line is active.
  - `SetPassword(ctx, r, name, password string) error`, which pipes `name:password` to `chpasswd`.
  - `SetWSLDefault(root, name string) error`, which upserts `[user]` `default=<name>` in `/etc/wsl.conf` and leaves every other line alone.
  - `GrantSetupSudo(root, name string) (revoke func() error, err error)` writes `/etc/sudoers.d/umbra-setup-<name>` (`<name> ALL=(ALL) NOPASSWD: ALL`, mode 0440). It runs `visudo -cf <file>` when `visudo` exists, and removes the file if that check fails.
  - `RemoveStaleSetupSudo(root string) error` removes every `umbra-setup-*` file.
  - `InstallFor(home string, uid, gid int, binDir, aiDir string) error`:
    - copies `umbra` and `umbra-tui` (when present) to `<home>/.local/bin`, with the `um` link;
    - copies `aiDir` to `<home>/.local/share/umbra/ai`;
    - `chown -R`s what it wrote.
- Produces the `user` stage:
  - It is `skipped` unless the OS is Linux and the process is root. As root with no `manifest.User`, `Setup` refuses before any stage (exit 2, `manifest.json: user: running as root needs user.name`).
  - It runs `Ensure`, then `SetPassword` when `created` (an empty password is an error before `Ensure`), then `SetWSLDefault` in WSL, then `InstallFor`.
  - It is timed unless WSL.
- Produces the handoff, `runtime.handoff(ctx, user, home, uid, gid, manifestPath string, mode umbra.Mode, secrets umbra.SetupSecrets, emit) (umbra.SetupReport, error)`:
  1. `RemoveStaleSetupSudo`, then `GrantSetupSudo` with `defer revoke()`.
  2. Copies the manifest to `<home>/.config/umbra/manifest.json`, chowned.
  3. Runs `runuser -u <user> -- env -i HOME=<home> USER=<user> LOGNAME=<user> PATH=<home>/.local/bin:/usr/local/bin:/usr/bin:/bin <home>/.local/bin/umbra setup --manifest <that> --resume --events --until agents --secrets-stdin [--mode <m>]` through `RunInput`. Its stdin is one JSON line, `{"jira_token":…,"jira_email":…}`; the passwords are never sent.
  4. Reads its stdout as JSON lines: `{"event":…}` is re-emitted, and `{"report":…}` is the child's report.
  5. Runs the logins and report stages in the parent through `asUser(r, user, home)`.
     - `asUser` is a `providers.Runner` that prefixes `runuser -u <user> -- env -i HOME=<home> USER=<user> PATH=<home>/.local/bin:<home>/.local/share/mise/shims:/usr/local/bin:/usr/bin:/bin` to every command, so `LoginStep.Command` reaches the TUI already wrapped.
     - The parent uses an `Environment` detected for that home, and writes the merged report to the user's state dir, chowned.
  6. Returns detect and user (from the root), base through agents (from the child), then logins and report (from the parent).
  - A child exit with no report is an error naming the child's last stderr line.
- The child sees `user` as already done: as non-root, the stage reads `<state>/setup/handoff.json`, written by the parent with the user stage's outcome, and returns it.
- `umbra setup` flags:
  - `--password-stdin` reads one line (it strips `\r?\n`, and an empty line exits 2) into `Secrets.UserPassword`;
  - `--secrets-stdin` reads one JSON line into `Secrets.JiraToken` and `Secrets.JiraEmail`, and can't be combined with `--password-stdin`;
  - `--events` prints JSON lines as above, in place of the text output;
  - `--until <stage>` stops after that stage. The stage runner gains `Runner.Until umbra.StageName`; later stages are reported `not_run` and don't count as a failure.

- [ ] **Step 1: Write the failing tests.**
  - `TestEnsureCreatesTheUserInTheFamilysGroup`: Debian gets `-G sudo`, Fedora and Arch get `-G wheel`. Arch writes `10-umbra-wheel` under the temp root. An existing user (`id -u name` succeeds) gives `created == false` and no `useradd`.
  - `TestSetPasswordUsesStdin`: stdin is `robert:pw`, and no argument contains `pw`.
  - `TestSetWSLDefaultKeepsOtherLines`: `[boot]\nsystemd=true\n` becomes `[boot]\nsystemd=true\n\n[user]\ndefault=robert\n`. A second run gives the same bytes.
  - `TestGrantSetupSudoIsRevoked`: the file exists with mode 0440; after `revoke()` it's gone.
  - `TestHandoffRevokesSudoWhenTheChildFails`: a fake runner fails `runuser`, and there's no drop-in after `handoff` returns.
  - `TestHandoffRevokesSudoWhenTheChildPanics`: the fake runner panics; the test recovers, and there's no drop-in.
  - `TestSetupRemovesAStaleDropIn`: `umbra-setup-old` exists before `Setup`; it's gone before the first runner call.
  - `TestHandoffMergesTheChildsReport`:
    - the child's JSON lines hold two events and a report with stages base through agents;
    - the parent's report has detect and user (root), base through agents (child), then logins and report (parent);
    - both events reach `emit`;
    - the child's argv has `--until agents --secrets-stdin`, and its stdin holds the JIRA token but not `pw-XYZ`.
  - `TestAsUserWrapsEveryCommand`: `asUser(r, "umbra", "/home/umbra").Run(ctx, "gh", "auth", "status")` reaches the fake as `runuser -u umbra -- env -i HOME=/home/umbra … gh auth status`.
  - `TestUntilStopsWithoutFailure`, in `internal/stages`.
  - `TestRootWithoutUserIsRefused`.
  - `TestPasswordNeverInReportOrEvents`: the JSON of the report, plus every event and the returned error, contain no `pw-XYZ`.
  - `TestPasswordStdinStripsCRLFAndRefusesEmpty`, in `cmd/umbra`.
- [ ] **Step 2: Run** `go test ./internal/sysuser/ ./internal/stages/ ./pkg/umbra/runtime/ ./cmd/umbra/`. Expected: FAIL.
- [ ] **Step 3: Implement `sysuser`, the stage and the handoff, and wire the flags.**
  - The parent `Setup` as root runs detect and user through the runner.
  - It ends with `handoff` when the user stage succeeded, and with the root's results when it failed.
  - `cmd/umbra` passes `SelfPath: os.Executable()` and `AIDir: findAIDir()`.
  - Move `findAIDir` into `runtime.FindAIDir(getenv func(string) string, exe string) string` so the TUI gets the same lookup.
- [ ] **Step 4: Run** `go test ./... && go vet ./... && GOOS=windows go vet ./...`. Expected: PASS.
- [ ] **Step 5: Commit.** Message: `feat(setup): the user stage creates the person and hands the run to them [skip ci]`.

---

### Task 4: The shell stage, fish, fisher and the plugins

**Files:**
- Create:
  - `manifests/fish.json`: the pins;
  - `scripts/fish-pins.sh`, which fills in the sha256 values (an operator step, since `codeload.github.com` is blocked here);
  - `internal/fishplug/fishplug.go` and its test;
  - `config/fish/conf.d/umbra.fish`;
  - `pkg/umbra/runtime/stage_shell.go` and its test.
- Modify:
  - `manifests/os/linux.json`: a `fish` package with component `fish` (apt `fish`, dnf `fish`, pacman `fish`); `zsh` moves to component `zsh`;
  - `manifests/configs.json`: a `fish` entry (`config/fish/conf.d/umbra.fish` → `~/.config/fish/conf.d/umbra.fish`, component `fish`); `zsh` moves to component `zsh`;
  - `manifests/modes/*.json`: `shell` becomes `fish` and `zsh` in `default_components`;
  - `manifests/mise_test.go`: a pins test.

**Interfaces:**
- Produces `manifests/fish.json` in this shape:
  ```json
  {"plugins":[{"repo":"jorgebucaran/fisher","ref":"4.4.8","url":"…","sha256":"…"},…]}
  ```
  - It holds fisher, then fzf.fish, then autopair.fish.
  - `TestFishPinsAreComplete` checks:
    - each URL starts with `https://codeload.github.com/` and ends with `/tar.gz/refs/tags/<ref>`;
    - each sha256 is 64 hex characters.
- Produces `fishplug.Install(ctx context.Context, get func(url string) (io.ReadCloser, error), pins []Pin, configDir string) error`:
  - it downloads each tarball fully and checks its sha256 before writing anything;
  - it extracts only `functions/`, `conf.d/` and `completions/` (after stripping the top directory) into `configDir`;
  - it writes `configDir/fish_plugins` with one `<repo>@<ref>` per line;
  - it refuses paths containing `..`.
- Produces `Setup`'s `Selection.Skip`, which holds the shells not chosen (`bash`: both `fish` and `zsh`). The base stage leaves `fish` and `zsh` actions to the shell stage.
- Produces the `shell` stage (fatal, timed, Linux only):
  1. Installs the chosen shell's package actions.
  2. Adds the shell's path to `/etc/shells` when it's missing.
  3. When `make_default` is set and the environment isn't Omarchy, runs `chsh -s <path> <user>`, through sudo when not root.
  4. For fish, runs `fishplug.Install` into `~/.config/fish`, as the user.
  - `bash` installs and changes nothing.
- Produces `conf.d/umbra.fish`:
  - always: `fish_add_path ~/.local/bin ~/.local/share/mise/shims`;
  - only when `status is-interactive`: `starship init fish | source` and `zoxide init fish | source`, each guarded by `type -q`.

- [ ] **Step 1: Write the failing tests.**
  - `TestInstallRefusesAChecksumMismatch`: nothing is written under `configDir`, and the error names the repo.
  - `TestInstallExtractsAndWritesFishPlugins`: an in-memory tarball holding `fisher-4.4.8/functions/fisher.fish` and `README.md` yields `functions/fisher.fish` and no README. `fish_plugins` is `jorgebucaran/fisher@4.4.8\n`.
  - `TestInstallRefusesPathTraversal`.
  - `TestShellStageSetsTheLoginShell`: the fake runner sees `chsh -s /usr/bin/fish robert`. On Omarchy, no `chsh`. With `make_default: false`, no `chsh`.
  - `TestShellStageBashChangesNothing`.
  - `TestShellStageFailureStopsTheRun`: a plugin checksum mismatch gives `shell: failed`, and tools is `not_run`.
  - `TestFishPinsAreComplete`.
- [ ] **Step 2: Run** `go test ./internal/fishplug/ ./pkg/umbra/runtime/ ./manifests/`. Expected: FAIL.
- [ ] **Step 3: Implement and write the pins.**
  - `scripts/fish-pins.sh` runs `curl -fsSL <url> | sha256sum` for each pin and rewrites `sha256` with `python3 -I`.
  - Run it here. If the proxy refuses `codeload.github.com`, propose adding that host to the environment (it's a concrete need). If the user declines, leave the sha256 values for the operator and list the step in the final report.
  - `TestFishPinsAreComplete` stays strict either way.
- [ ] **Step 4: Run** `go test ./... && bash scripts/verify.sh`. Expected: PASS. If the pins are pending, the one expected failure is `TestFishPinsAreComplete`; ledger it.
- [ ] **Step 5: Commit.** Message: `feat(setup): the shell stage makes fish the login shell with pinned fisher plugins [skip ci]`.

---

### Task 5: Re-runs, the setup plan and unticked items

**Files:**
- Create: `pkg/umbra/runtime/applied.go` and its test.
- Modify:
  - `internal/providers/mise.go` (or wherever `MiseProvider` lives): `Uninstall`;
  - `pkg/umbra/runtime/stages.go`: the tools and config stages handle removals;
  - `pkg/umbra/runtime/setup.go`: `PlanSetup` and the record;
  - `cmd/umbra/setup.go`: `--dry-run` prints the setup plan.

**Interfaces:**
- Produces `<state>/setup/applied.json`, written after every non-dry run that got past its fatal stages:
  ```go
  type applied struct {
      Tools []string
      Configs []string
      Shell umbra.ShellName
      AITools []string
  }
  ```
  - `Tools` holds the mise tool ids that installed OK.
  - `Configs` holds the ledger ids.
- Produces `MiseProvider.Uninstall(ctx, r, env, id string) error`, which runs `mise unuse --global <id>`.
- Produces the tools stage on a re-run: it uninstalls `prev.Tools − now`, each as an item, with `Counts["removed"]`.
- Produces the config stage on a re-run:
  - it calls `deploy.Prune(stateDir, keep=planned config ids, false)`;
  - a refusal ("edited since Umbra wrote it") is an item failure naming the file, and the stage carries on;
  - `Counts["restored"]` is reported.
- Produces `PlanSetup(m, opts) (umbra.SetupPlan, error)`:
  - per stage, the `add` items (the plan's non-NoOp actions), the `remove` items (the unticked tools and configs) and the `change` items (the login shell);
  - no side effects.
- `umbra setup --dry-run` prints `PlanSetup` as `<stage>: + item`, `- item` and `~ item` lines.

- [ ] **Step 1: Write the failing tests.**
  - `TestRerunUninstallsUntickedMiseTools`: `prev.Tools` is `[fd, bat]` and the manifest removes `bat`. The runner sees `mise unuse --global bat` and nothing for `fd`.
  - `TestRerunRestoresUntickedConfigs`: the zsh config was deployed over a backup and the shell changes to fish. Afterwards `~/.zshrc` holds the backup bytes, and `zsh` is still not uninstalled.
  - `TestRerunKeepsAnEditedConfig`: the deployed file was edited. The config stage is `partial`, its failure names the file, the file is unchanged, and the ai stage still runs.
  - `TestPlanSetupShowsAddsRemovesAndShellChange`.
  - `TestPlanSetupWritesNothing`: the state dir is unchanged, and the runner made no calls.
- [ ] **Step 2: Run** `go test ./pkg/umbra/runtime/ ./internal/providers/ ./cmd/umbra/`. Expected: FAIL.
- [ ] **Step 3: Implement.** The record is read at the start of `Setup`. A missing record means a first run with nothing to remove.
- [ ] **Step 4: Run** `go test ./... && go vet ./...`. Expected: PASS.
- [ ] **Step 5: Commit.** Message: `feat(setup): re-runs show the plan and undo unticked tools and configs (D23) [skip ci]`.

---

### Task 6: The ai stage and the merge of the person's `.md` files

**Files:**
- Modify:
  - `ai/tools/umbra_ai.py`: an `opencode` agent, `setup --md <agent>=<file>` (repeatable) and an `md <agent> <file>…` subcommand;
  - `ai/tools/smoke.sh`: new checks;
  - `manifests/os/linux.json`: `python3` (apt `python3`, dnf `python3`, pacman `python`), component `ai`;
  - `manifests/modes/*.json`: `ai` joins `default_components`.
- Create: `pkg/umbra/runtime/stage_ai.go` and its test.

**Interfaces:**
- `umbra_ai.py`:
  - `ALL_AGENTS` gains `opencode`, and `TARGETS["opencode"] = []`. Work Mode keeps refusing it through `WORK_AGENTS`.
  - Produces `merge_md(path: str, name: str, body: str) -> bool`:
    - it upserts the block `<!-- umbra:<name>:start -->\n<body>\n<!-- umbra:<name>:end -->`;
    - every other byte is unchanged;
    - it appends with one blank line between when the block is missing;
    - it returns `False` when nothing changed.
  - Where each agent's blocks go:
    - Claude: `~/.claude/CLAUDE.md`, with the block named `md:<basename of source>`;
    - opencode: `~/.config/opencode/AGENTS.md`, with the block `standard` (the files in `adapters/claude/rules/`, concatenated in name order) plus one `md:<basename>` block per source.
- Produces the `ai` stage (timed, per-item failures):
  - It is `skipped` when there are no AI tools.
  - It fetches `https://` sources with Go's `net/http` into the state dir. `gist:` and `repo:` sources wait for the logins stage.
  - It runs `python3 -I <AIDir>/tools/umbra_ai.py setup --agents <selected ∩ {claude,copilot,opencode}> --yes --md <agent>=<file>…`.
  - A failure is recorded per agent.
  - `Setup` puts `ai` in `Selection.Skip` when there are no AI tools and no agents, so `python3` is installed only when needed.

- [ ] **Step 1: Write the failing tests.**
  - In `smoke.sh` (`check` style, temp `HOME`):
    - "md merge keeps the person's CLAUDE.md": a pre-seeded `# mine\nkeep me\n` keeps those lines byte for byte before the block;
    - "md merge is idempotent": a second run gives an identical file;
    - "opencode AGENTS.md gets the standard block, person's text kept";
    - "work mode refuses opencode".
  - In Go, `TestAIStageCallsUmbraAIWithTheSourcesAndAgents`: a local source and an https source, served by `httptest`, become two `--md` arguments.
  - `TestAIStagePrivateSourcesWait`: `gist:abc` doesn't fetch in the ai stage.
  - `TestAIStageSkippedWithoutAITools`.
- [ ] **Step 2: Run** `bash ai/tools/smoke.sh` and `go test ./pkg/umbra/runtime/`. Expected: FAIL.
- [ ] **Step 3: Implement both sides.**
- [ ] **Step 4: Run** `bash scripts/verify.sh`. Expected: every stage PASS.
- [ ] **Step 5: Commit.** Message: `feat(setup): the ai stage merges the person's .md files through marked blocks (D9) [skip ci]`.

---

### Task 7: The agents stage and the Orchestrator's install level

**Files:**
- Modify:
  - `ai/orchestrator/src/umbra_orchestrator/cli.py`: `check(level)`, the `--level` flag and `secrets set`;
  - `ai/orchestrator/src/umbra_orchestrator/settings.py`: `write_secret`;
  - `ai/orchestrator/tests/test_cli.py`.
- Create: `pkg/umbra/runtime/stage_agents.go` and its test.

**Interfaces:**
- Produces `check(level: str = "full") -> dict`:
  - with `level == "install"`, a missing config, secrets or projects goes to `report["pending"]` (the same messages). Only a missing or invalid Mode, or a database error, is a problem;
  - `ok = not problems`;
  - the CLI is `check --level {install,full}`, with `full` the default and today's behavior unchanged.
- Produces `secrets set NAME`, where `NAME` is `JIRA_TOKEN` or `JIRA_EMAIL`:
  - it reads one line from stdin and upserts `NAME=value` in `settings.secrets_path()`;
  - the file is created with mode 600, and re-set to 600 when it exists;
  - other lines are unchanged.
- Produces the `agents` stage (timed, per-item failures):
  - It is `skipped` unless `agents.orchestrator`.
  - It runs `uv sync --frozen --directory <AIDir>`, then `uv run --frozen --directory <AIDir> --package umbra-orchestrator umbra-orchestrator check --level install --json`. It is `ok` when `ok` is true, and the `pending` entries go to `SetupReport.Pending`.
  - With `Secrets.JiraToken` or `Secrets.JiraEmail`, it runs `… umbra-orchestrator secrets set JIRA_TOKEN` (or `JIRA_EMAIL`) with the value on stdin.
  - Without a token, `Pending` gets `Orchestrator: add the JIRA token later with "umbra orchestrator secrets set JIRA_TOKEN"`.

- [ ] **Step 1: Write the failing tests.**
  - pytest:
    - `test_check_install_level_reports_missing_config_as_pending`: `ok` is true, and `pending` is non-empty;
    - `test_check_install_level_without_mode_fails`;
    - `test_check_full_level_unchanged`;
    - `test_secrets_set_writes_mode_600_and_keeps_other_lines`;
    - `test_secrets_set_value_not_in_argv`: the CLI reads stdin; `main(["secrets","set","JIRA_TOKEN"])` with stdin `t0k\n` writes `JIRA_TOKEN=t0k`.
  - Go:
    - `TestAgentsStageSyncsThenChecksAtInstallLevel`;
    - `TestAgentsStageSendsTheTokenOnStdin`;
    - `TestAgentsStagePendingWithoutToken`.
- [ ] **Step 2: Run** `cd ai && uv run --frozen pytest orchestrator/tests/test_cli.py -q` and `go test ./pkg/umbra/runtime/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `bash scripts/verify.sh`. Expected: PASS.
- [ ] **Step 5: Commit.** Message: `feat(setup): the agents stage syncs the Orchestrator and checks its install level (D10, D31) [skip ci]`.

---

### Task 8: The logins and report stages

**Files:**
- Modify:
  - `manifests/tools.json`: `login` and `login_check` on `gh`, `claude`, `copilot` and `opencode`;
  - `internal/domain/manifest.go`: the fields;
  - `manifests/mise_test.go`.
- Create: `pkg/umbra/runtime/stage_logins.go`, `pkg/umbra/runtime/stage_report.go` and their tests.
- Modify: `cmd/umbra/setup.go` (`printSetupReport`: pending and doctor).

**Interfaces:**
- Catalog fields: `login []string` (the command the person runs) and `login_check []string` (exit 0 means signed in; empty means always ask).
  - `gh`: `["gh","auth","login","--web","--git-protocol","https"]`, checked with `["gh","auth","status"]`.
  - `claude`, `copilot` and `opencode`: look up each CLI's current sign-in command with Context7 or the CLI's `--help`, record the source in the commit message, and leave `login_check` empty where the CLI has no status command.
  - `TestLoginsAreKnownTools` checks that every `logins` value in a test manifest names a catalog tool with `login`.
- Produces the `logins` stage (untimed, never fails the run; after a handoff it runs in the parent through `asUser`, Task 3):
  - For each id in `manifest.Logins`, in order, it skips the id when `login_check` succeeds.
  - Otherwise, with `opts.Login != nil` it calls `opts.Login(LoginStep{…})`; with nil, it appends `log in: <command>` to `Pending`.
  - After `gh` is signed in, it fetches each `gist:<id>` with `gh gist view <id> --raw` and each `repo:<o>/<r>/<path>` with `gh api repos/<o>/<r>/contents/<path> -H "Accept: application/vnd.github.raw"`, then merges them with `umbra_ai.py md <agent> <file>`.
  - An unfetched source goes to `Pending`.
- Produces the `report` stage (untimed, never fails the run): it sets `SetupReport.Doctor` from `domain.EvaluateDoctor`, and lists in `Counts` the stages that weren't `ok`.

- [ ] **Step 1: Write the failing tests.**
  - `TestLoginsUnattendedArePending`.
  - `TestLoginsCallTheCallbackInOrderAndSkipSignedIn`: `gh auth status` succeeds, so only claude is asked.
  - `TestPrivateSourcesFetchedAfterGhLogin`.
  - `TestPrivateSourcesPendingWhenGhNotSignedIn`.
  - `TestReportStageAttachesDoctor`.
  - `TestPrintSetupReportShowsPending`, in `cmd/umbra`.
- [ ] **Step 2: Run** `go test ./pkg/umbra/runtime/ ./cmd/umbra/ ./manifests/`. Expected: FAIL.
- [ ] **Step 3: Implement.**
- [ ] **Step 4: Run** `go test ./... && bash scripts/verify.sh`. Expected: PASS.
- [ ] **Step 5: Commit.** Message: `feat(setup): guided logins, private .md sources after gh, and the report stage [skip ci]`.

---

### Task 9: The TUI asks everything first and writes the manifest

**Files:**
- Modify:
  - `tui/internal/wizard/wizard.go`: the model holds a `umbra.SetupManifest`, a `umbra.SetupSecrets` and the screen list;
  - `tui/internal/i18n/i18n.go`: EN and ES strings for every new screen.
- Create: `tui/internal/wizard/screens.go` (one `update` and `view` pair per screen) and `tui/internal/wizard/screens_test.go`.
- Modify: `tui/internal/wizard/wizard_test.go` (`fakeEngine` gains the Task 1 methods).

**Interfaces:**
- Screens, in order: User* → Mode* → Shell → Profile → Tools → Theme → AI tools → AI .md sources → Agents → gh → Review.
  - `*`: User only when `Environment.IsRoot` on Linux with no manifest user; Mode only when `Engine.Mode()` has none.
- Each screen writes only its manifest fields.
  - User writes `User` and `Secrets.UserPassword`: masked input, typed twice, and it must match.
  - Agents writes `Agents.Orchestrator` and, unless skipped, `Secrets.JiraToken` (masked) and `Secrets.JiraEmail`.
  - gh adds or removes `gh` in `Logins`. Selecting AI tools adds their ids to `Logins`.
  - When not root, Review asks the `sudo` password (masked) into `Secrets.SudoPassword`, unless `sudo -n true` works. The model gets that answer from `Engine.Detect`, so the engine reports it as `Environment.SudoCached bool`; add that field and set it in the preflight probe.
- Start: `LoadSetupManifest`. When it exists, it's the starting selection, and Review shows `PlanSetup`'s diff: `+`, `-` and `~` (D23).
- Tools lists `SetupCatalog().Tools`, ticked from the profile plus the deltas and filtered by Mode. Ticks become `Tools.Add` and `Tools.Remove` relative to the profile.
- Review confirms with `SaveSetupManifest`, then moves to Running (Task 10).

- [ ] **Step 1: Write the failing tests** (`teatest` is not used; drive `Update` with key messages as `wizard_test.go` does).
  - `TestFlowAsRootStartsWithUser`.
  - `TestFlowWithModeSkipsModeScreen`.
  - `TestPasswordsMustMatch`.
  - `TestToolsScreenWritesDeltasNotTheProfile`: unticking `zellij` in default gives `Remove == ["zellij"]` and `Add == nil`.
  - `TestWorkModeHidesNonWorkSafeTools`: no opencode.
  - `TestAgentsCredentialsSkippable`: `JiraToken == ""`, and the manifest has no token field.
  - `TestRerunPreloadsManifestAndReviewShowsDiff`.
  - `TestReviewSavesManifestWithoutSecrets`: the saved JSON contains no password or token.
  - `TestSpanishStrings`: every new key exists in both languages.
- [ ] **Step 2: Run** `cd tui && go test ./...`. Expected: FAIL.
- [ ] **Step 3: Implement the screens and the engine methods.**
  - `LoadSetupManifest` and `SaveSetupManifest` use `setupfile` with `DefaultPath`; `SetupCatalog` reads the bundle; `SudoCached` comes from detect.
  - Keep each screen under about 80 lines in `screens.go`. Split the file by screen group when it passes about 500 lines.
- [ ] **Step 4: Run** `cd tui && go test ./... && go vet ./...` and `go test ./...` at the root. Expected: PASS.
- [ ] **Step 5: Commit.** Message: `feat(tui): the setup questions write the manifest; re-runs show the diff [skip ci]`.

---

### Task 10: The TUI runs the stages, the logins and the report; `umbra setup` opens it

**Files:**
- Modify:
  - `tui/internal/wizard/wizard.go` and `screens.go`: the Running, Logins and Report screens;
  - `tui/cmd/umbra-tui/main.go`: a `setup` subcommand, and `/dev/tty` input when stdin isn't a terminal;
  - `cmd/umbra/setup.go`: open the TUI when there's a TTY;
  - `cmd/umbra/setup_test.go`.

**Interfaces:**
- Running:
  - It calls `Engine.Setup(manifest, SetupOptions{Mode, Secrets, Login: …}, emit)` in a `tea.Cmd`.
  - Events reach the model through a channel that a re-armed `waitForEvent` command reads.
  - It shows each stage with its status and seconds.
- Logins: `opts.Login` sends a `loginMsg{step, reply chan error}` to the model. The model runs `tea.ExecProcess(exec.Command(step.Command[0], step.Command[1:]...))` and answers on `reply` when that process exits.
- Report: the stage table, the total time, `Pending` and the doctor result. `q` exits with code 1 when `!rep.OK`.
- `umbra-tui setup [--resume]` is the wizard above. With no subcommand, `umbra-tui` behaves as today, and the `--skip-*` flags stay.
- `umbra setup`, with no `--manifest`, no `--events`, no `--json`, `/dev/tty` openable and `umbra-tui` next to its own binary or on `PATH`:
  - on Unix, it runs `syscall.Exec(tui, ["umbra-tui","setup", passthrough flags…])`;
  - on Windows, it runs the TUI as a child and returns its exit code.
- Produces `openTUI(lookPath func(string) (string, error), ttyOK func() bool) (string, bool)`, which `runSetup` uses and the tests cover.

- [ ] **Step 1: Write the failing tests.**
  - `TestRunningShowsStagesFromEvents`.
  - `TestLoginStepRunsAndReplies`: an `ExecProcess` stand-in is injected into the model through `Config.Exec`.
  - `TestReportShowsPending`.
  - `TestSetupOpensTheTUIWithATTY`.
  - `TestSetupStaysUnattendedWithManifestFlag`.
  - `TestSetupWithoutTTYOrManifestSaysWhatsMissing`: exit 2, and the message names both `--manifest` and the TUI.
- [ ] **Step 2: Run** `cd tui && go test ./...` and `go test ./cmd/umbra/`. Expected: FAIL.
- [ ] **Step 3: Implement.** On Linux and macOS, `umbra-tui` opens `/dev/tty` with `os.OpenFile("/dev/tty", os.O_RDWR, 0)` and passes `tea.WithInput(tty)` when `os.Stdin` isn't a character device.
- [ ] **Step 4: Run** both suites and `GOOS=windows go vet ./...` in both modules. Expected: PASS.
- [ ] **Step 5: Commit.** Message: `feat(tui): run, logins and report screens; umbra setup opens the TUI with a terminal [skip ci]`.

---

### Task 11: `install.sh` installs `umbra-tui` and ends in `umbra setup`

**Files:**
- Modify: `install.sh`.
- Create: `scripts/test-install.sh`.
- Modify: `scripts/verify.sh`, to add an `install` stage.

**Interfaces:**
- `install.sh`:
  - It fetches and verifies `umbra-tui_<os>_<arch>.tar.gz` with the other assets, unless `UMBRA_NO_TUI=1`, and installs `umbra-tui` next to `umbra`.
  - With no arguments, it runs `exec "${BIN_DIR}/umbra" setup </dev/tty` when `/dev/tty` is readable. Otherwise it prints `umbra: no terminal; run "umbra setup --manifest <file>"` and exits 0.
  - With arguments, it behaves as today.
- `scripts/test-install.sh`:
  - It builds a fake release in a temp dir: tarballs with a stub `umbra` (a shell script that writes its arguments to `$HOME/args`), a stub `umbra-tui`, and `checksums.txt`.
  - It runs `install.sh` with `UMBRA_RELEASE_URL=file://…` and `HOME=<tmp>`.

- [ ] **Step 1: Write the failing checks** in `scripts/test-install.sh`:
  - "umbra-tui installed";
  - "a tampered umbra-tui is refused";
  - "args pass through": `install.sh version` gives `args == version`;
  - "no terminal: exits 0 with the hint": run under `setsid` with stdin from `/dev/null`, so `/dev/tty` can't be opened.
- [ ] **Step 2: Run** `bash scripts/test-install.sh`. Expected: FAIL on "umbra-tui installed".
- [ ] **Step 3: Implement** both scripts and the `verify.sh` stage, and keep `shellcheck` clean.
- [ ] **Step 4: Run** `bash scripts/verify.sh`. Expected: every stage PASS, including `install`.
- [ ] **Step 5: Commit.** Message: `feat(install): fetch umbra-tui and end in umbra setup through /dev/tty [skip ci]`.

---

### Task 12: The e2e suite runs the user stage from root

**Files:**
- Modify:
  - `cmd/umbra-e2e/run.sh`;
  - `cmd/umbra-e2e/manifests/*.json`: v2, with `user: {name: "umbra", create: true}`, fish, the AI tools in default (claude, copilot) and full (with opencode), `agents.orchestrator` in default and full, and `logins` empty;
  - `internal/e2e/results.go`: `Result.Checks`;
  - `internal/e2e/evaluate.go`: findings for failed checks;
  - `cmd/umbra-e2e/main.go`: reads `<name>.checks.json`;
  - the tests.

**Interfaces:**
- `run.sh`:
  - It pre-seeds `/etc/skel/.claude/CLAUDE.md` and `/etc/skel/.config/opencode/AGENTS.md` with `# person\nkeep-this-line\n`.
  - It runs `printf 'e2e-pass\n' | umbra setup --manifest … --mode personal --password-stdin --json`.
  - As `runuser -l umbra -c …`, it writes `/umbra/out/$NAME.checks.json` with:
    - `login_shell`, from `getent passwd umbra`, field 7;
    - `missing_tools`: each selected tool's `command`, checked with `command -v` in a login shell. The harness passes the list in env `TOOLS`;
    - `doctor_ok`: `umbra doctor --json`, then `.ok`;
    - `claude_md_kept` and `agents_md_kept`: `grep -qx keep-this-line`;
    - `orchestrator_ok`: `umbra orchestrator check --level install --json`, then `.ok`. It is only checked when the profile has agents.
- Produces `Result.Checks *Checks`, holding `LoginShell string`, `MissingTools []string`, `DoctorOK`, `ClaudeMDKept`, `AgentsMDKept` and `OrchestratorOK *bool`.
- `Evaluate` adds one finding per failed check, naming the distro, profile, run and check: login shell not ending in `/fish`, any missing tool, or a false bool.
- Checks fail even in a baseline run: the baseline relaxes thresholds only.

- [ ] **Step 1: Write the failing tests.**
  - `TestEvaluateReportsFailedChecks`.
  - `TestEvaluateBaselineStillFailsChecks`.
  - `TestManifestsAreV2WithUser`: each file in `cmd/umbra-e2e/manifests` loads with `setupfile.Load` and has `User.Name == "umbra"`.
  - `TestToolsEnvListsTheSelectedCommands`.
- [ ] **Step 2: Run** `go test ./internal/e2e/ ./cmd/umbra-e2e/`. Expected: FAIL.
- [ ] **Step 3: Implement.** `bash -n` and `shellcheck` must be clean on `run.sh`.
- [ ] **Step 4: Run** `go test ./... && bash scripts/verify.sh`. Expected: PASS. The suite itself runs only on the operator's machine (Podman or `wslc`); don't run it here.
- [ ] **Step 5: Commit.** Message: `feat(e2e): run setup from root through the user stage and check the person's environment [skip ci]`.

---

### Task 13: Records and docs

**Files:**
- Create: `docs/adr/0064-fish-is-the-default-shell.md`.
- Modify:
  - `docs/adr/0004-shells-zsh-first-fish-theme-only.md`: status, superseded by 0064;
  - `docs/adr/0044-packages-shell-make-default.md`: status, shell part superseded by 0064;
  - `docs/adr/0062-umbra-setup-manifest-and-stages.md`: an "S2 amendment" section;
  - `docs/README.md`: the index;
  - `docs/testing.md`: the new tests and the `install` stage;
  - `CHANGELOG.md`;
  - `docs/release/runbook.md`: a fish pins section, if they're pending;
  - `web/src/content/docs/…`: the setup and manifest pages; run `npm run gen`.
  - `docs/plans/setup-v2-s2-plan.md`: mark it done.

- [ ] **Step 1: ADR 0064** covers D16, D21 and D29:
  - context: zsh first, under ADR 0004 and 0044;
  - decision: fish is the default login shell, zsh is optional and bash is kept on decline, with fisher and the pinned plugins and `fish_plugins` for `fisher update`;
  - consequences: the shell stage is fatal, Omarchy keeps its shell, and the operator refreshes the pins with `scripts/fish-pins.sh`.
- [ ] **Step 2: ADR 0062's S2 amendment** records:
  - the ten stages and their timing;
  - the root handoff and the temporary sudoers drop-in;
  - `sudo` once;
  - the manifest v2 fields and the v1 migration;
  - `applied.json` and D23;
  - logins through a callback, or pending.
- [ ] **Step 3: Run** `cd web && npm run gen && npm run check` and `node web/scripts/links.mjs`. Then run `bash scripts/verify.sh` and `bash scripts/test-privacy.sh`. Expected: 0 problems, and every stage PASS.
- [ ] **Step 4: Commit.** Message: `docs: ADR 0064 fish first, ADR 0062 S2 amendment, testing and changelog [skip ci]`. Push, and check that 0 runs started.
