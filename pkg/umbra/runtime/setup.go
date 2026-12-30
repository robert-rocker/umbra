package runtime

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"path/filepath"
	"slices"
	"strings"
	"syscall"

	"github.com/robert-rocker/umbra/internal/deploy"
	"github.com/robert-rocker/umbra/internal/domain"
	"github.com/robert-rocker/umbra/internal/setupfile"
	"github.com/robert-rocker/umbra/internal/stages"
	"github.com/robert-rocker/umbra/internal/sudo"
	"github.com/robert-rocker/umbra/internal/sysuser"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

// setupDir holds the setup state (for --resume) and the last run's report.
func setupDir(env umbra.Environment) string { return filepath.Join(env.StateDir, "setup") }

func (e *engine) Setup(m umbra.SetupManifest, opts umbra.SetupOptions, emit umbra.EventHandler) (umbra.SetupReport, error) {
	env := e.detectEnv()
	// As root on Linux the run creates a user and hands itself over (D2).
	rootRun := env.IsRoot && env.OS == umbra.OSLinux
	if rootRun {
		// A sudo grant a run that died left behind goes before anything else runs.
		if err := sysuser.RemoveStaleSetupSudo(e.opts.Root); err != nil {
			return umbra.SetupReport{}, err
		}
	}
	if err := ctx0(opts); err != nil {
		return umbra.SetupReport{}, err
	}
	var rl *runLog
	logEmit := emit
	if !opts.DryRun {
		rl = openRunLog(env.StateDir)
		defer rl.Close()
		logEmit = func(ev umbra.Event) {
			rl.WriteEvent(ev)
			if emit != nil {
				emit(ev)
			}
		}
	}
	pr, err := e.prepare(env, rootRun, m, opts, logEmit)
	if err != nil {
		return umbra.SetupReport{}, err
	}
	m, sel, plan, stored, prev := pr.m, pr.sel, pr.plan, pr.stored, pr.prev

	run := &stageRun{e: e, env: env, plan: plan, opts: umbra.ApplyOptions{DryRun: opts.DryRun}, emit: logEmit,
		user: m.User, password: opts.Secrets.UserPassword, shell: m.Shell, setup: true, prev: prev,
		aiTools: aiToolIDs(e.bundle.Tools.Tools, sel.Tools), mdSources: m.AI.MDSources,
		orchestrator: m.Agents.Orchestrator, jiraToken: opts.Secrets.JiraToken, jiraEmail: opts.Secrets.JiraEmail,
		logins: m.Logins, login: opts.Login, mode: sel.Mode, envNow: e.detectEnv, toolIDs: sel.Tools}
	ctx := opts.Context
	if ctx == nil {
		ctx = context.Background()
	}
	if opts.Context == nil && !opts.DryRun {
		// Ctrl-C, SIGTERM or SIGHUP cancels the run (and the child, through its context) instead of
		// killing this process, so the handoff's deferred revoke of the sudo grant still runs.
		var stop context.CancelFunc
		ctx, stop = signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
		defer stop()
		if !rootRun && !opts.HandoffChild {
			// An interactive user's run: a second signal after the cancel kills it as usual.
			context.AfterFunc(ctx, stop)
		}
		// A root run keeps swallowing them until the handoff has revoked its grant (stop runs on
		// return). So does the handed-off child (--handoff-child): a terminal's Ctrl+C or an SSH
		// SIGHUP reaches it first, then the parent's cancel reaches it through runuser as SIGTERM,
		// and it still stops at the next stage instead of dying mid-stage.
	}
	if !opts.DryRun && !env.IsRoot && env.OS == umbra.OSLinux && !opts.HandoffChild {
		// A root run that was killed (SIGKILL) left its grant: the person keeps passwordless sudo
		// until it goes. The child a root run hands over runs with its grant on purpose.
		if left, err := sysuser.RemoveOwnSetupSudo(ctx, e.runner, e.opts.Root, env.User); err != nil {
			run.pending = append(run.pending, staleGrantPending(left))
		}
	}
	if !opts.DryRun && !env.IsRoot && env.OS == umbra.OSLinux && needsRoot(plan, m.Shell) {
		session := &sudo.Session{Runner: e.runner}
		if err := session.Start(ctx, opts.Secrets.SudoPassword); err != nil {
			return umbra.SetupReport{}, errNeedsSudo
		}
		defer session.Stop()
		run.rootWorkDone = session.Stop
	}
	// Root runs detect and user and hands the rest to the user, unless --until stops at user.
	handoff := rootRun && !opts.DryRun && (opts.Until == "" || stageRank(opts.Until) > stageRank(umbra.StageUser))
	runner := stages.Runner{Stages: run.setupStages(), Key: setupKey(sel.Mode, m), Until: opts.Until, Emit: logEmit}
	if handoff {
		runner.Until = umbra.StageUser
		runner.QuietPastUntil = true // the child and the stages after it report their own
	}
	if !opts.DryRun {
		runner.StatePath = filepath.Join(setupDir(env), "state.json")
	}
	results, runErr := runner.Run(ctx, opts.Resume)

	if handoff && runErr == nil {
		rep, err := e.handOver(ctx, run, m, opts, sel.Mode, results, run.pending, logEmit)
		if rep.Mode == "" {
			rep.Mode = sel.Mode
		}
		if rep.LogPath == "" {
			rep.LogPath = rl.Path()
		}
		return rep, err
	}

	run.markNotOK(results)
	run.pendUnfetched(results)
	rep := umbra.SetupReport{Mode: sel.Mode, Manifest: m, Stages: results, OK: runErr == nil, Pending: run.pending, Doctor: run.doctor, LogPath: rl.Path()}
	for _, s := range results {
		if s.Timed {
			rep.Seconds += s.Seconds
		}
	}
	if opts.DryRun {
		return rep, runErr
	}
	// The first run records the Mode once the run got past its fatal stages: the configs were
	// deployed under it, and a resume must not need --mode again. A root run leaves that to the
	// user's run.
	if stored == "" && !rootRun && !run.fatal(results) {
		if err := deploy.WriteMode(env.StateDir, sel.Mode); err != nil {
			return rep, err
		}
	}
	if rec, ok := run.record(results, prev, m); ok {
		if err := writeApplied(env.StateDir, rec); err != nil {
			return rep, err
		}
	}
	if err := writeReport(filepath.Join(setupDir(env), "report.json"), rep); err != nil {
		return rep, err
	}
	return rep, runErr
}

// prepared is what Setup and PlanSetup share: the normalized manifest, the Mode, the resolved
// tools and the plan, with the last run's record.
type prepared struct {
	m      umbra.SetupManifest
	sel    umbra.Selection
	plan   umbra.Plan
	stored umbra.Mode
	prev   applied
}

// prepare resolves a manifest into a plan. It has no side effects; a corrupt applied.json is
// reported to emit (when set) and read as a first run.
func (e *engine) prepare(env umbra.Environment, rootRun bool, m umbra.SetupManifest, opts umbra.SetupOptions, emit umbra.EventHandler) (prepared, error) {
	m, err := e.normalizeManifest(m)
	if err != nil {
		return prepared{}, err
	}
	// The Mode is the user's. As root that is the manifest's user: their stored Mode when they
	// exist, none yet when they don't (root's own Mode is not theirs).
	var stored umbra.Mode
	stateDir := env.StateDir
	if rootRun {
		if m.User == nil {
			return prepared{}, &ManifestError{"user: running as root needs user.name"}
		}
		if acct, lerr := e.lookupUser(m.User.Name); lerr == nil {
			stateDir = e.envFor(acct).StateDir
			if stored, err = deploy.ReadMode(stateDir); err != nil {
				return prepared{}, err
			}
		}
	} else if stored, err = deploy.ReadMode(env.StateDir); err != nil {
		return prepared{}, err
	}
	sel := umbra.Selection{Mode: opts.Mode, Theme: m.Theme, Prompt: m.Prompt, Skip: skipShells(env.OS, m.Shell.Name)}
	if err := pickMode(stored, &sel, true); err != nil {
		return prepared{}, err
	}
	mode, ok := e.bundle.Modes[sel.Mode]
	if !ok {
		return prepared{}, fmt.Errorf("mode manifest %q not found", sel.Mode)
	}
	delta, err := domain.SetupDelta(e.bundle.Tools.Tools, m)
	if err != nil {
		return prepared{}, err
	}
	if sel.Tools, err = domain.ResolveTools(e.bundle.Tools, mode, m.Profile, delta); err != nil {
		return prepared{}, err
	}
	// python3 (component ai) is for umbra_ai.py: nothing installs it when no AI tool is chosen.
	if len(aiToolIDs(e.bundle.Tools.Tools, sel.Tools)) == 0 && !m.Agents.Orchestrator {
		sel.Skip = append(sel.Skip, "ai")
	}
	plan, err := domain.BuildPlan(env, sel, e.bundle)
	if err != nil {
		return prepared{}, err
	}
	prev, perr := readApplied(stateDir)
	if perr != nil && emit != nil {
		emit(umbra.Event{Phase: "setup", Status: "warn", Message: perr.Error() + ": treated as a first run, nothing is removed"})
	}
	return prepared{m: m, sel: sel, plan: plan, stored: stored, prev: prev}, nil
}

// handOver runs the handoff after root's stages: detect and user, which it passes on with the
// resolved Mode and root's pending items.
func (e *engine) handOver(ctx context.Context, run *stageRun, m umbra.SetupManifest, opts umbra.SetupOptions, mode umbra.Mode,
	results []umbra.StageResult, pending []string, emit umbra.EventHandler) (umbra.SetupReport, error) {
	var root []umbra.StageResult
	for _, s := range results {
		if stageRank(s.Name) <= stageRank(umbra.StageUser) {
			root = append(root, s)
		}
	}
	acct, err := e.lookupUser(m.User.Name)
	if err != nil {
		return umbra.SetupReport{Manifest: m, Stages: root, Pending: pending}, fmt.Errorf("look up user %s: %w", m.User.Name, err)
	}
	return e.handoff(ctx, handoffIn{acct: acct, manifest: m, mode: mode, until: opts.Until, resume: opts.Resume, secrets: opts.Secrets,
		stages: root, pending: pending, run: run}, emit)
}

// staleGrantPending is the pending line for a setup grant a killed root run left behind.
func staleGrantPending(path string) string {
	return fmt.Sprintf("%s, left by a setup run that was killed, lets you use sudo without a password: remove it with sudo rm %s", path, path)
}

// ManifestError is a manifest Setup refuses before any stage: cmd/umbra exits 2 for it, as for
// a manifest that does not load, and puts the manifest's path before the message.
type ManifestError struct{ Msg string }

func (e *ManifestError) Error() string { return e.Msg }

var errNeedsSudo = errors.New(`umbra setup needs sudo: run "sudo -v" first, or run it from a terminal`)

// needsRoot reports whether the plan has work that runs as root: a package to install, or a
// login shell to set (Omarchy keeps its own).
func needsRoot(plan umbra.Plan, shell umbra.SetupShell) bool {
	if plan.Environment.OS == umbra.OSLinux && shell.Name != umbra.ShellBash && shell.Name != "" && (shell.MakeDefault == nil || *shell.MakeDefault) && !plan.Environment.IsOmarchy {
		return true
	}
	return slices.ContainsFunc(plan.Actions, func(a umbra.Action) bool {
		return a.Kind == umbra.ActionInstallPackage && !a.NoOp
	})
}

// skipShells are the shell components setup leaves out: every shell but the chosen one. Only
// Linux has a shell stage: elsewhere nothing is left out, and macOS keeps its zsh package and
// ~/.zshrc.
func skipShells(os umbra.OS, chosen umbra.ShellName) []string {
	if os != umbra.OSLinux {
		return nil
	}
	var skip []string
	for _, s := range []umbra.ShellName{umbra.ShellFish, umbra.ShellZsh, umbra.ShellBash} {
		if s != chosen {
			skip = append(skip, string(s))
		}
	}
	return skip
}

// normalizeManifest checks the version, fills the defaults (version 2, default profile, umbra
// theme, fish) and validates the setup-v2 fields, the logins against the catalog.
func (e *engine) normalizeManifest(m umbra.SetupManifest) (umbra.SetupManifest, error) {
	if m.Version > umbra.SetupManifestVersion {
		return m, fmt.Errorf("setup manifest version %d is newer than this umbra reads (%d): update umbra", m.Version, umbra.SetupManifestVersion)
	}
	if m.Version < 0 {
		return m, fmt.Errorf("setup manifest version %d is not valid", m.Version)
	}
	m.Version = umbra.SetupManifestVersion
	p, err := umbra.ParseProfile(string(m.Profile))
	if err != nil {
		return m, err
	}
	m.Profile = p
	t, err := umbra.ParseThemeVariant(string(m.Theme))
	if err != nil {
		return m, err
	}
	m.Theme = t
	ps, err := umbra.ParsePromptStyle(string(m.Prompt))
	if err != nil {
		return m, err
	}
	m.Prompt = ps
	if m.Shell.Name == "" {
		m.Shell.Name = umbra.ShellFish
	}
	if err := setupfile.Validate(m); err != nil {
		return m, err
	}
	for _, id := range m.Logins {
		if i := slices.IndexFunc(e.bundle.Tools.Tools, func(t domain.ToolSpec) bool { return t.ID == id }); i < 0 || len(e.bundle.Tools.Tools[i].Login) == 0 {
			return m, fmt.Errorf("logins %q: not a tool with a login in the catalog (%s)", id, strings.Join(e.loginIDs(), ", "))
		}
	}
	return m, nil
}

// loginIDs are the catalog tools a person can sign in to.
func (e *engine) loginIDs() []string {
	var ids []string
	for _, t := range e.bundle.Tools.Tools {
		if len(t.Login) > 0 {
			ids = append(ids, t.ID)
		}
	}
	return ids
}

func (e *engine) LoadSetupManifest() (umbra.SetupManifest, bool, error) {
	path := setupfile.DefaultPath(e.detectEnv())
	m, err := setupfile.Load(path)
	if errors.Is(err, os.ErrNotExist) {
		return umbra.SetupManifest{}, false, nil
	}
	if err != nil {
		return umbra.SetupManifest{}, false, err
	}
	return m, true, nil
}

func (e *engine) SaveSetupManifest(m umbra.SetupManifest) error {
	m, err := e.normalizeManifest(m)
	if err != nil {
		return err
	}
	return setupfile.Save(setupfile.DefaultPath(e.detectEnv()), m)
}

func (e *engine) SetupCatalog() (umbra.SetupCatalog, error) {
	c := umbra.SetupCatalog{
		Profiles: []umbra.Profile{umbra.ProfileMinimal, umbra.ProfileDefault, umbra.ProfileFull},
		Shells:   []umbra.ShellName{umbra.ShellFish, umbra.ShellZsh, umbra.ShellBash},
		Prompts:  umbra.AllPromptStyles(),
	}
	for _, t := range e.bundle.Tools.Tools {
		ct := umbra.CatalogTool{ID: t.ID, Category: t.Category, Description: t.Description, WorkSafe: t.WorkSafe, Login: len(t.Login) > 0}
		for _, p := range t.Profiles {
			ct.Profiles = append(ct.Profiles, umbra.Profile(p))
		}
		c.Tools = append(c.Tools, ct)
		if t.Category == "ai" {
			c.AITools = append(c.AITools, t.ID)
		}
	}
	return c, nil
}

// PlanSetup is what Setup would change, stage by stage: the adds (the plan's actions that are not
// no-ops), the removes (the recorded tools and configs that are unticked now) and the login shell
// change. It runs nothing and writes nothing; it only reads the state.
func (e *engine) PlanSetup(m umbra.SetupManifest, opts umbra.SetupOptions) (umbra.SetupPlan, error) {
	env := e.detectEnv()
	rootRun := env.IsRoot && env.OS == umbra.OSLinux
	pr, err := e.prepare(env, rootRun, m, opts, nil)
	if err != nil {
		return umbra.SetupPlan{}, err
	}
	plan, prev := pr.plan, pr.prev
	by := map[umbra.StageName]*umbra.StagePlan{}
	out := umbra.SetupPlan{Stages: make([]umbra.StagePlan, 4)}
	for i, n := range []umbra.StageName{umbra.StageBase, umbra.StageShell, umbra.StageTools, umbra.StageConfig} {
		out.Stages[i] = umbra.StagePlan{Name: n, Changes: []umbra.SetupChange{}}
		by[n] = &out.Stages[i]
	}
	add := func(n umbra.StageName, item, detail string) {
		by[n].Changes = append(by[n].Changes, umbra.SetupChange{Kind: "add", Item: item, Detail: detail})
	}
	for _, a := range plan.Actions {
		if a.NoOp {
			continue
		}
		switch a.Kind {
		case umbra.ActionInstallPackage:
			n := umbra.StageBase
			if env.OS == umbra.OSLinux && (a.Component == "fish" || a.Component == "zsh") {
				n = umbra.StageShell
			}
			add(n, a.Target, a.Summary)
		case umbra.ActionInstallTool:
			item := a.Target
			if a.ID != "tool:mise:bootstrap" {
				item = toolID(a.ID)
			}
			if !plan.Selection.SkipTools {
				add(umbra.StageTools, item, a.Summary)
			}
		case umbra.ActionLinkConfig, umbra.ActionConfigureOS:
			add(umbra.StageConfig, a.Target, a.Summary)
		}
	}
	if !plan.Selection.SkipTools {
		for _, id := range unticked(e.bundle.Tools.Tools, prev.Tools, plan) {
			by[umbra.StageTools].Changes = append(by[umbra.StageTools].Changes, umbra.SetupChange{Kind: "remove", Item: id})
		}
	}
	dests := map[string]string{}
	if st, err := deploy.LoadState(env.StateDir); err == nil {
		for id, ent := range st.Entries {
			dests[id] = ent.Dest
		}
	}
	for _, id := range untickedConfigs(prev.Configs, plan) {
		item := id
		if d := dests[id]; d != "" {
			item = d
		}
		by[umbra.StageConfig].Changes = append(by[umbra.StageConfig].Changes, umbra.SetupChange{Kind: "remove", Item: item, Detail: "restores the backup"})
	}
	if env.OS == umbra.OSLinux && pr.m.Shell.Name != umbra.ShellBash && (pr.m.Shell.MakeDefault == nil || *pr.m.Shell.MakeDefault) && !env.IsOmarchy && prev.Shell != pr.m.Shell.Name {
		detail := string(pr.m.Shell.Name)
		if prev.Shell != "" {
			detail = string(prev.Shell) + " -> " + detail
		}
		by[umbra.StageShell].Changes = append(by[umbra.StageShell].Changes, umbra.SetupChange{Kind: "change", Item: "login shell", Detail: detail})
	}
	out.NeedsRoot = needsRoot(plan, pr.m.Shell)
	if rootRun && pr.m.User != nil && pr.m.User.Create {
		_, lerr := e.lookupUser(pr.m.User.Name)
		out.NewUser = lerr != nil
	}
	return out, nil
}

// ValidUserName checks a Linux user name against the manifest's rule: the one setup and the
// TUI both apply.
func ValidUserName(name string) error { return setupfile.ValidUserName(name) }

// ValidUserPassword checks a new user's password as chpasswd takes it: not empty, one line. The
// user stage and the TUI both apply it; the error never holds the password.
func ValidUserPassword(pw string) error { return sysuser.CheckPassword(pw) }

func writeReport(path string, rep umbra.SetupReport) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return fmt.Errorf("create setup dir: %w", err)
	}
	raw, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(raw, '\n'), 0o644); err != nil {
		return fmt.Errorf("write setup report: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("commit setup report: %w", err)
	}
	return nil
}

// setupKey names what a run applies, the Mode and the normalized manifest, so a resume after
// either changed runs every stage again.
func setupKey(mode umbra.Mode, m umbra.SetupManifest) string {
	raw, err := json.Marshal(struct {
		Mode     umbra.Mode          `json:"mode"`
		Manifest umbra.SetupManifest `json:"manifest"`
	}{mode, m})
	if err != nil {
		return ""
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

// ctx0 is the error of a run cancelled before it started.
func ctx0(opts umbra.SetupOptions) error {
	if opts.Context != nil {
		return opts.Context.Err()
	}
	return nil
}
