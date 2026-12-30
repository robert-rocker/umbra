package runtime

import (
	"context"
	"fmt"
	"slices"

	"github.com/robert-rocker/umbra/internal/deploy"
	"github.com/robert-rocker/umbra/internal/domain"
	"github.com/robert-rocker/umbra/internal/providers"
	"github.com/robert-rocker/umbra/internal/stages"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

// stage adapts a function to stages.Stage.
type stage struct {
	name         umbra.StageName
	fatal, timed bool
	// always makes a resume run it again (see stages.Rerunner).
	always bool
	run    func(ctx context.Context) stages.Outcome
}

func (s stage) Name() umbra.StageName                  { return s.name }
func (s stage) Fatal() bool                            { return s.fatal }
func (s stage) Timed() bool                            { return s.timed }
func (s stage) Always() bool                           { return s.always }
func (s stage) Run(ctx context.Context) stages.Outcome { return s.run(ctx) }

// stageRun carries one run's plan to its stages. Apply and Setup both build it.
type stageRun struct {
	e    *engine
	env  umbra.Environment
	plan umbra.Plan
	opts umbra.ApplyOptions
	emit umbra.EventHandler
	// rootWorkDone, when set, runs once the last stage that needs root has returned.
	rootWorkDone func()
	// shell is the manifest's shell choice, for the shell stage.
	shell umbra.SetupShell
	// setup is true for Setup's stages: the shell stage installs fish and zsh, so base leaves them.
	setup bool
	// user is the manifest's user (nil: none) and password its new password, for the user stage.
	user     *umbra.SetupUser
	password string
	// pending are what a stage could not do and a later run, or the person, must.
	pending []string
	// runner runs the stages' commands; nil means the engine's.
	runner providers.Runner
	// prev is what the last setup run recorded (zero on a first run), for the removals.
	prev applied
	// toolsRec and cfgsRec are what this run's tools and config stages record; the *Set flags say
	// the stage got far enough to have an answer (otherwise the previous record stands).
	toolsRec, cfgsRec       []string
	toolsRecSet, cfgsRecSet bool
	// aiTools are the resolved ai-category tools, mdSources the person's .md files, for the ai
	// stage; aiRec is what it records (aiRecSet: it got far enough to have an answer).
	aiTools   []string
	mdSources []umbra.MDSource
	aiRec     []string
	aiRecSet  bool
	// orchestrator is whether the manifest wants the Orchestrator; jiraToken and jiraEmail are the
	// secrets for its agents stage (never stored, never printed).
	orchestrator         bool
	orchestratorLater    bool // its files only: the sync and the secrets are left to the person
	jiraToken, jiraEmail string
	// logins are the manifest's logins; login is the caller's hook that runs one (nil: they stay
	// pending). aiDir, when set, is the AI directory the logins stage's umbra_ai.py is in (a run
	// handed to a user uses theirs); a run handed to a user writes what it fetched through their runner.
	logins []string
	login  func(umbra.LoginStep) error
	aiDir  string
	// tools are the resolved tool ids this run installs: a login for any other is not offered.
	toolIDs []string
	// mode and envNow are for the report stage's doctor (envNow looks at the machine as it is by
	// then; nil keeps env); doctor is what it found.
	mode   umbra.Mode
	envNow func() umbra.Environment
	doctor *umbra.DoctorReport
}

// cmds is the runner the stages' commands go through.
func (r *stageRun) cmds() providers.Runner {
	if r.runner != nil {
		return r.runner
	}
	return r.e.runner
}

func (r *stageRun) send(phase, id, status, msg string) {
	if r.emit != nil {
		r.emit(umbra.Event{Phase: phase, ActionID: id, Status: status, Message: msg})
	}
}

// stages: detect (the plan, untimed), base (native packages; a failure stops the run), tools
// (mise; a failing tool is an item failure), config (configs and OS hooks).
func (r *stageRun) stages() []stages.Stage {
	return []stages.Stage{
		stage{name: umbra.StageDetect, fatal: true, run: r.detect},
		stage{name: umbra.StageBase, fatal: true, timed: true, run: r.base},
		stage{name: umbra.StageTools, timed: true, run: r.tools},
		stage{name: umbra.StageConfig, timed: true, run: r.config},
	}
}

// setupStages are Setup's stages: Apply's, with the user stage after detect and the shell stage
// after base (D13). The user
// stage is timed except in WSL, where creating the user is pre-clock work (D7).
func (r *stageRun) setupStages() []stages.Stage {
	return []stages.Stage{
		stage{name: umbra.StageDetect, fatal: true, run: r.detect},
		stage{name: umbra.StageUser, fatal: true, timed: !r.env.IsWSL, run: r.userStage},
		stage{name: umbra.StageBase, fatal: true, timed: true, run: r.base},
		stage{name: umbra.StageShell, fatal: true, timed: true, run: r.shellThenRelease},
		stage{name: umbra.StageTools, timed: true, run: r.tools},
		stage{name: umbra.StageConfig, timed: true, run: r.config},
		stage{name: umbra.StageAI, timed: true, run: r.aiStage},
		stage{name: umbra.StageAgents, timed: true, run: r.agentsStage},
		stage{name: umbra.StageLogins, always: true, run: r.loginsStage},
		stage{name: umbra.StageReport, always: true, run: r.reportStage},
	}
}

// stageOrder is the order of every stage a setup can have (D13), for merging the reports of a
// run handed from root to the user.
var stageOrder = []umbra.StageName{
	umbra.StageDetect, umbra.StageUser, umbra.StageBase, umbra.StageShell, umbra.StageTools,
	umbra.StageConfig, umbra.StageAI, umbra.StageAgents, umbra.StageLogins, umbra.StageReport,
}

func stageRank(n umbra.StageName) int { return slices.Index(stageOrder, n) }

// fatal reports whether a fatal stage failed, which stopped the run.
func (r *stageRun) fatal(results []umbra.StageResult) bool {
	isFatal := map[umbra.StageName]bool{}
	for _, s := range r.setupStages() {
		isFatal[s.Name()] = s.Fatal()
	}
	for _, res := range results {
		if res.Status == umbra.StageFailed && isFatal[res.Name] {
			return true
		}
	}
	return false
}

// detect reports what was detected and planned: the plan is built before the stages run, so a
// resumed run has it too.
func (r *stageRun) detect(context.Context) stages.Outcome {
	n := 0
	for _, a := range r.plan.Actions {
		if !a.NoOp {
			n++
		}
	}
	return stages.Outcome{Counts: map[string]int{"actions": n, "warnings": len(r.plan.Warnings)}}
}

func (r *stageRun) base(ctx context.Context) stages.Outcome {
	out := stages.Outcome{Counts: map[string]int{"packages": 0}}
	if r.opts.SkipPackages {
		return out
	}
	for _, act := range r.plan.Actions {
		if act.Kind != umbra.ActionInstallPackage || act.NoOp {
			continue
		}
		if r.setup && r.env.OS == umbra.OSLinux && (act.Component == "fish" || act.Component == "zsh") {
			continue // the shell stage installs the chosen shell
		}
		r.send("packages", act.ID, "start", act.Target)
		if r.opts.DryRun {
			out.Counts["packages"]++
			r.send("packages", act.ID, "dry-run", act.Target)
			continue
		}
		prov, ok := r.e.providers[act.Provider]
		if !ok {
			out.Err = fmt.Errorf("unknown package provider %q for %s", act.Provider, act.ID)
			return out
		}
		if err := prov.Install(ctx, r.cmds(), r.env, act.Target); err != nil {
			r.send("packages", act.ID, "fail", err.Error())
			out.Err = err
			return out
		}
		out.Counts["packages"]++
		r.send("packages", act.ID, "ok", act.Target)
	}
	return out
}

func (r *stageRun) tools(ctx context.Context) stages.Outcome {
	out := stages.Outcome{Counts: map[string]int{"tools": 0}}
	if r.opts.SkipTools || r.plan.Selection.SkipTools {
		return out
	}
	miseProv := r.e.providers["mise"]
	replace := r.replacedNames()
	var installed []string
	for _, act := range r.plan.Actions {
		// A tool already on PATH still installs when an older mise name it replaces is declared:
		// that name's shim is what puts it there, and the migration must run (install, then unuse).
		if act.Kind != umbra.ActionInstallTool || (act.NoOp && len(replace[toolID(act.ID)]) == 0) {
			continue
		}
		r.send("tools", act.ID, "start", act.Target)
		if r.opts.DryRun {
			out.Counts["tools"]++
			r.send("tools", act.ID, "dry-run", act.Target)
			r.replaceMiseNames(ctx, &out, toolID(act.ID), replace[toolID(act.ID)])
			continue
		}
		if err := miseProv.Install(ctx, r.cmds(), r.env, act.Target); err != nil {
			r.send("tools", act.ID, "fail", err.Error())
			if act.Target == "mise" {
				// Without mise no tool can install: the stage fails as a whole.
				out.Err = fmt.Errorf("mise: %w", err)
				return out
			}
			out.Failures = append(out.Failures, fmt.Sprintf("%s: %v", toolID(act.ID), err))
			continue
		}
		out.Counts["tools"]++
		if act.Target != "mise" {
			installed = append(installed, toolID(act.ID))
		}
		r.send("tools", act.ID, "ok", act.Target)
		r.replaceMiseNames(ctx, &out, toolID(act.ID), replace[toolID(act.ID)])
	}
	r.removeTools(ctx, &out, installed)
	return out
}

// replacedNames snapshots, before any install writes the global config, which older mise names
// of the planned tools are declared there as exact [tools] keys (keyed by tool id). NoOp installs
// (the tool is already on PATH) count too: the old name's shim is often why it is on PATH.
func (r *stageRun) replacedNames() map[string][]string {
	mp, ok := r.e.providers["mise"].(providers.MiseProvider)
	if !ok {
		return nil
	}
	snap := map[string][]string{}
	for _, act := range r.plan.Actions {
		if act.Kind != umbra.ActionInstallTool {
			continue
		}
		id := toolID(act.ID)
		spec, ok := r.e.toolSpec(id)
		if !ok {
			continue
		}
		for _, old := range spec.MiseReplaces {
			if declared, known := mp.DeclaredKey(r.env, old); known && declared {
				snap[id] = append(snap[id], old)
			}
		}
	}
	return snap
}

// replaceMiseNames unuses the older mise names a freshly installed catalog tool replaces (the ones
// the snapshot found declared), each as a `replace:<id>` item. A failed unuse is a stage failure,
// not fatal.
func (r *stageRun) replaceMiseNames(ctx context.Context, out *stages.Outcome, id string, olds []string) {
	for _, old := range olds {
		r.send("tools", "replace:"+id, "start", old)
		if r.opts.DryRun {
			r.send("tools", "replace:"+id, "dry-run", old)
			continue
		}
		mp, ok := r.e.providers["mise"].(providers.MiseProvider)
		if !ok {
			continue
		}
		if err := mp.Uninstall(ctx, r.cmds(), r.env, old); err != nil {
			r.send("tools", "replace:"+id, "fail", err.Error())
			out.Failures = append(out.Failures, fmt.Sprintf("replace %s: %v", id, err))
			continue
		}
		r.send("tools", "replace:"+id, "ok", old)
	}
}

func toolSpecOf(cat []domain.ToolSpec, id string) (domain.ToolSpec, bool) {
	i := slices.IndexFunc(cat, func(s domain.ToolSpec) bool { return s.ID == id })
	if i < 0 {
		return domain.ToolSpec{}, false
	}
	return cat[i], true
}

// removeTools uninstalls the mise tools the last run recorded and this plan no longer has (D23),
// each as an item, and works out what this run records: the tools it installed, the recorded ones
// still selected, and the ones whose removal failed (the next run retries them).
func (r *stageRun) removeTools(ctx context.Context, out *stages.Outcome, installed []string) {
	now := plannedToolIDs(r.plan)
	rec := slices.Clone(installed)
	for _, id := range r.prev.Tools {
		if slices.Contains(now, id) && !slices.Contains(rec, id) {
			rec = append(rec, id)
		}
	}
	removed := 0
	for _, id := range unticked(r.e.bundle.Tools.Tools, r.prev.Tools, r.plan) {
		pkg, _ := misePkgOf(r.e.bundle.Tools.Tools, id)
		name, _ := providers.MiseTarget(pkg)
		r.send("tools", "remove:"+id, "start", name)
		if r.opts.DryRun {
			removed++
			r.send("tools", "remove:"+id, "dry-run", name)
			continue
		}
		if mp, ok := r.e.providers["mise"].(providers.MiseProvider); ok {
			if declared, known := mp.Declared(r.env, name); known && !declared {
				// Already gone from the global config: nothing to undo.
				removed++
				r.send("tools", "remove:"+id, "ok", name+" (not in the global mise config)")
				continue
			}
		}
		un, ok := r.e.providers["mise"].(interface {
			Uninstall(context.Context, providers.Runner, umbra.Environment, string) error
		})
		var err error
		if !ok {
			err = fmt.Errorf("the mise provider cannot uninstall")
		} else {
			err = un.Uninstall(ctx, r.cmds(), r.env, name)
		}
		if err != nil {
			r.send("tools", "remove:"+id, "fail", err.Error())
			out.Failures = append(out.Failures, fmt.Sprintf("remove %s: %v", id, err))
			rec = append(rec, id)
			continue
		}
		removed++
		r.send("tools", "remove:"+id, "ok", name)
	}
	if removed > 0 {
		out.Counts["removed"] = removed
	}
	r.toolsRec, r.toolsRecSet = rec, true
}

func (r *stageRun) config(ctx context.Context) stages.Outcome {
	out := stages.Outcome{Counts: map[string]int{}}
	items, err := r.e.buildDeployItems(r.env, r.plan, r.opts.PreferSymlink)
	if err != nil {
		out.Err = err
		return out
	}
	r.send("configs", "", "start", fmt.Sprintf("reconciling %d config file(s)", len(items)))
	dres, err := deploy.Apply(r.env.StateDir, r.plan.Selection.Theme, items, deploy.Options{
		DryRun: r.opts.DryRun,
		Force:  r.opts.Force,
	})
	if err != nil {
		r.send("configs", "", "fail", err.Error())
		out.Err = err
		return out
	}
	out.Counts["configs_changed"] = dres.Changed
	out.Counts["configs_unchanged"] = dres.Unchanged
	out.Counts["configs_backed_up"] = dres.BackedUp
	r.restoreConfigs(&out)
	r.send("configs", "", "ok", fmt.Sprintf("%d changed, %d unchanged", dres.Changed, dres.Unchanged))

	// OS hooks (Windows PowerShell marked profile block). The Omarchy Lua layer is a deploy item.
	out.Counts["os_hooks"] = 0
	for _, act := range r.plan.Actions {
		if act.Kind != umbra.ActionConfigureOS || act.NoOp {
			continue
		}
		switch act.ID {
		case "os:powershell-profile":
			dest := r.e.expandDest(r.env, act.Target)
			if r.opts.DryRun {
				out.Counts["os_hooks"]++
				r.send("os", act.ID, "dry-run", dest)
				continue
			}
			blockBytes, err := r.e.readConfigAsset("config/powershell/profile.ps1")
			if err == nil {
				var changed bool
				changed, err = deploy.UpsertMarkedBlock(dest, deploy.DefaultMarkerStart, deploy.DefaultMarkerEnd, string(blockBytes))
				if changed {
					out.Counts["os_hooks"]++
				}
			}
			if err != nil {
				r.send("os", act.ID, "fail", err.Error())
				out.Failures = append(out.Failures, fmt.Sprintf("%s: %v", act.ID, err))
				continue
			}
			r.send("os", act.ID, "ok", dest)
		case "os:bash-bashrc":
			dest := r.e.expandDest(r.env, act.Target)
			if r.opts.DryRun {
				out.Counts["os_hooks"]++
				r.send("os", act.ID, "dry-run", dest)
				continue
			}
			changed, err := deploy.UpsertMarkedBlock(dest, deploy.DefaultMarkerStart, deploy.DefaultMarkerEnd,
				`[ -f "$HOME/.bashrc.d/umbra.bash" ] && . "$HOME/.bashrc.d/umbra.bash"`)
			if err != nil {
				r.send("os", act.ID, "fail", err.Error())
				out.Failures = append(out.Failures, fmt.Sprintf("%s: %v", act.ID, err))
				continue
			}
			if changed {
				out.Counts["os_hooks"]++
			}
			r.send("os", act.ID, "ok", dest)
		}
	}
	if !r.opts.DryRun {
		if r.setup && r.env.OS == umbra.OSDarwin {
			if n, err := r.e.installZshPlugins(ctx, r.env.HomeDir); err != nil {
				r.send("shell", "zsh-plugins", "fail", err.Error())
				out.Failures = append(out.Failures, fmt.Sprintf("zsh plugins: %v", err))
			} else {
				out.Counts["plugins"] = n
			}
		}
		r.e.refreshShellArtifacts(ctx, r.cmds(), r.env.HomeDir)
	}
	return out
}

// restoreConfigs puts back the pre-Umbra files of the configs the last run recorded and this
// plan no longer deploys (D23). Each id is pruned on its own: a file edited by hand fails only
// its item, and stays recorded for the next run.
func (r *stageRun) restoreConfigs(out *stages.Outcome) {
	rec := plannedConfigIDs(r.plan)
	restored := 0
	for _, id := range untickedConfigs(r.prev.Configs, r.plan) {
		res, err := pruneOne(r.env.StateDir, id, r.opts.DryRun)
		if err != nil {
			r.send("configs", id, "fail", err.Error())
			out.Failures = append(out.Failures, fmt.Sprintf("restore %s: %v", id, err))
			rec = append(rec, id)
			continue
		}
		restored += len(res.Restored)
		r.send("configs", id, "ok", fmt.Sprintf("%d restored, %d removed", len(res.Restored), len(res.Removed)))
	}
	if restored > 0 {
		out.Counts["restored"] = restored
	}
	r.cfgsRec, r.cfgsRecSet = rec, true
}

// toolID turns "tool:mise:fd" into "fd".
func toolID(actionID string) string {
	const p = "tool:mise:"
	if len(actionID) > len(p) && actionID[:len(p)] == p {
		return actionID[len(p):]
	}
	return actionID
}

// applyResult maps the stages' counts onto an ApplyResult.
func applyResult(plan umbra.Plan, dryRun bool, results []umbra.StageResult) umbra.ApplyResult {
	res := umbra.ApplyResult{Plan: plan, DryRun: dryRun}
	for _, s := range results {
		c := s.Counts
		res.PackagesInstalled += c["packages"]
		res.ToolsInstalled += c["tools"]
		res.ConfigsChanged += c["configs_changed"]
		res.ConfigsUnchanged += c["configs_unchanged"]
		res.ConfigsBackedUp += c["configs_backed_up"]
		res.OSHooksChanged += c["os_hooks"]
	}
	return res
}

// failures lists every stage's failures, each prefixed with its stage.
func failures(results []umbra.StageResult) []string {
	var out []string
	for _, s := range results {
		for _, f := range s.Failures {
			out = append(out, fmt.Sprintf("%s: %s", s.Name, f))
		}
	}
	return out
}

// record is what a finished run leaves in applied.json. It is false when the run did not get
// past its fatal stages or never reached the tools stage. A stage that did not run keeps what
// the last run recorded.
func (r *stageRun) record(results []umbra.StageResult, prev applied, m umbra.SetupManifest) (applied, bool) {
	if r.fatal(results) {
		return applied{}, false
	}
	status := map[umbra.StageName]umbra.StageStatus{}
	for _, res := range results {
		status[res.Name] = res.Status
	}
	if s := status[umbra.StageTools]; s == "" || s == umbra.StageNotRun {
		return applied{}, false
	}
	rec := applied{Tools: prev.Tools, Configs: prev.Configs, Shell: m.Shell.Name, AITools: prev.AITools}
	if r.toolsRecSet {
		rec.Tools = r.toolsRec
	}
	if r.cfgsRecSet {
		rec.Configs = r.cfgsRec
	}
	if r.aiRecSet {
		rec.AITools = r.aiRec
	}
	return rec, true
}
