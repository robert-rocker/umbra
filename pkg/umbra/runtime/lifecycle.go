package runtime

import (
	"context"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"sort"
	"strings"

	"github.com/robert-rocker/umbra/internal/deploy"
	"github.com/robert-rocker/umbra/internal/domain"
	"github.com/robert-rocker/umbra/internal/fishplug"
	"github.com/robert-rocker/umbra/internal/providers"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

func (e *engine) loadOrDefaultManifest() (umbra.SetupManifest, error) {
	m, ok, err := e.LoadSetupManifest()
	if err != nil {
		return umbra.SetupManifest{}, err
	}
	if ok {
		if m.Profile == "" {
			m.Profile = umbra.ProfileDefault
		}
		if m.Theme == "" {
			m.Theme = umbra.ThemeUmbra
		}
		if m.Prompt == "" {
			m.Prompt = umbra.PromptEclipse
		}
		if m.Shell.Name == "" {
			m.Shell.Name = umbra.ShellFish
		}
		return m, nil
	}
	return umbra.SetupManifest{
		Version: umbra.SetupManifestVersion,
		Theme:   umbra.ThemeUmbra,
		Prompt:  umbra.PromptEclipse,
		Profile: umbra.ProfileDefault,
		Shell:   umbra.SetupShell{Name: umbra.ShellFish},
	}, nil
}

func (e *engine) effectiveMode(env umbra.Environment, allowDefault bool) (umbra.Mode, error) {
	stored, err := deploy.ReadMode(env.StateDir)
	if err != nil {
		return "", err
	}
	if stored != "" {
		return stored, nil
	}
	if allowDefault {
		return umbra.ModePersonal, nil
	}
	return "", umbra.ErrNoMode
}

func (e *engine) ListTools() ([]umbra.ToolInfo, error) {
	env := e.detectEnv()
	mode, err := e.effectiveMode(env, true)
	if err != nil {
		return nil, err
	}
	mm, ok := e.bundle.Modes[mode]
	if !ok {
		return nil, fmt.Errorf("unknown mode %q", mode)
	}
	m, err := e.loadOrDefaultManifest()
	if err != nil {
		return nil, err
	}
	resolved, _ := domain.ResolveTools(e.bundle.Tools, mm, m.Profile, m.Tools)
	selectedSet := make(map[string]bool, len(resolved))
	for _, id := range resolved {
		selectedSet[id] = true
	}

	out := make([]umbra.ToolInfo, 0, len(e.bundle.Tools.Tools))
	for _, t := range e.bundle.Tools.Tools {
		dec := domain.EvaluateTool(mm, t)
		blockedReason := ""
		if !dec.Allowed {
			blockedReason = dec.Reason
		}
		installed := false
		if t.Command != "" {
			installed = e.probe.LookPath(t.Command)
		}
		out = append(out, umbra.ToolInfo{
			ID:             t.ID,
			Component:      t.Component,
			MisePkg:        t.MisePkg,
			Command:        t.Command,
			Description:    t.Description,
			WorkSafe:       t.WorkSafe,
			Selected:       selectedSet[t.ID],
			Installed:      installed,
			ProfileDefault: slices.Contains(t.Profiles, string(m.Profile)),
			DependsOn:      slices.Clone(t.Requires),
			BlockedReason:  blockedReason,
		})
	}
	return out, nil
}

func (e *engine) MutateTools(add, remove []string, dryRun bool, emit umbra.EventHandler) (umbra.ToolMutationResult, error) {
	env := e.detectEnv()
	mode, err := e.effectiveMode(env, true)
	if err != nil {
		return umbra.ToolMutationResult{}, err
	}
	mm, ok := e.bundle.Modes[mode]
	if !ok {
		return umbra.ToolMutationResult{}, fmt.Errorf("unknown mode %q", mode)
	}
	m, err := e.loadOrDefaultManifest()
	if err != nil {
		return umbra.ToolMutationResult{}, err
	}

	// Build updated delta relative to profile.
	addSet := map[string]bool{}
	remSet := map[string]bool{}
	for _, id := range m.Tools.Add {
		addSet[id] = true
	}
	for _, id := range m.Tools.Remove {
		remSet[id] = true
	}
	for _, id := range add {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		delete(remSet, id)
		addSet[id] = true
	}
	for _, id := range remove {
		id = strings.TrimSpace(id)
		if id == "" {
			continue
		}
		delete(addSet, id)
		remSet[id] = true
	}

	var nextDelta umbra.ToolDelta
	for id := range addSet {
		spec, ok := e.toolSpec(id)
		if !ok || !slices.Contains(spec.Profiles, string(m.Profile)) {
			nextDelta.Add = append(nextDelta.Add, id)
		}
	}
	for id := range remSet {
		spec, ok := e.toolSpec(id)
		if !ok || slices.Contains(spec.Profiles, string(m.Profile)) {
			nextDelta.Remove = append(nextDelta.Remove, id)
		}
	}
	sort.Strings(nextDelta.Add)
	sort.Strings(nextDelta.Remove)

	// Validate unknown IDs, Mode work_safe policy (Rule A5), and dependency closure.
	resolved, err := domain.ResolveTools(e.bundle.Tools, mm, m.Profile, nextDelta)
	if err != nil {
		return umbra.ToolMutationResult{}, err
	}
	m.Tools = nextDelta

	res := umbra.ToolMutationResult{
		Added:    slices.Clone(add),
		Removed:  slices.Clone(remove),
		DryRun:   dryRun,
		Manifest: m,
	}
	send := func(phase, id, status, msg string) {
		if emit != nil {
			emit(umbra.Event{Phase: phase, ActionID: id, Status: status, Message: msg})
		}
	}

	if dryRun {
		for _, id := range add {
			send("tools", "add:"+id, "dry-run", id)
			res.Installed = append(res.Installed, id)
		}
		for _, id := range remove {
			send("tools", "remove:"+id, "dry-run", id)
			res.Uninstalled = append(res.Uninstalled, id)
		}
		return res, nil
	}

	if err := e.SaveSetupManifest(m); err != nil {
		return res, err
	}

	prov := e.providers["mise"]
	ctx := context.Background()
	if len(add) > 0 && prov != nil {
		// Install resolved tools that were added or pulled in via dependency closure.
		for _, id := range resolved {
			spec, ok := e.toolSpec(id)
			if !ok {
				continue
			}
			if !slices.Contains(add, id) && spec.Command != "" && e.probe.LookPath(spec.Command) {
				continue
			}
			send("tools", "add:"+id, "start", spec.MisePkg)
			if err := prov.Install(ctx, e.runner, env, spec.MisePkg); err != nil {
				send("tools", "add:"+id, "fail", err.Error())
				return res, fmt.Errorf("install %s: %w", id, err)
			}
			send("tools", "add:"+id, "ok", spec.MisePkg)
			res.Installed = append(res.Installed, id)
		}
	}
	if len(remove) > 0 {
		mp, hasMP := prov.(providers.MiseProvider)
		if hasMP {
			for _, id := range remove {
				spec, ok := e.toolSpec(id)
				if !ok {
					continue
				}
				name, _ := providers.MiseTarget(spec.MisePkg)
				send("tools", "remove:"+id, "start", name)
				if err := mp.Uninstall(ctx, e.runner, env, name); err != nil {
					send("tools", "remove:"+id, "fail", err.Error())
					return res, fmt.Errorf("uninstall %s: %w", id, err)
				}
				send("tools", "remove:"+id, "ok", name)
				res.Uninstalled = append(res.Uninstalled, id)
			}
		}
	}

	e.refreshShellArtifacts(ctx, e.runner, env.HomeDir)
	return res, nil
}

func (e *engine) Clean(opts umbra.CleanOptions) (umbra.CleanResult, error) {
	env := e.detectEnv()
	res := umbra.CleanResult{DryRun: opts.DryRun}
	ctx := context.Background()

	// 1. Prune unused mise installs (and clear caches when requested).
	if e.probe.LookPath("mise") {
		if opts.DryRun {
			res.MisePruned = true
		} else {
			if _, err := e.runner.Run(ctx, "mise", "prune", "--yes"); err == nil {
				res.MisePruned = true
			}
		}
	}
	if opts.Cache {
		res.CacheCleared = true
		if !opts.DryRun {
			if e.probe.LookPath("mise") {
				_, _ = e.runner.Run(ctx, "mise", "cache", "clear")
			}
			_ = os.RemoveAll(filepath.Join(env.HomeDir, ".cache", "umbra", "shell"))
			matches, _ := filepath.Glob(filepath.Join(env.HomeDir, ".cache", "zsh", "zcompdump*"))
			for _, p := range matches {
				_ = os.Remove(p)
			}
			e.refreshShellArtifacts(ctx, e.runner, env.HomeDir)
		}
	}

	// 2. Keep only the 5 newest setup logs under <stateDir>/setup/*.log.
	logDir := filepath.Join(env.StateDir, "setup")
	if entries, err := os.ReadDir(logDir); err == nil {
		type logFile struct {
			name string
			path string
			info fs.FileInfo
		}
		var logs []logFile
		for _, de := range entries {
			if de.IsDir() || !strings.HasSuffix(de.Name(), ".log") {
				continue
			}
			info, err := de.Info()
			if err != nil {
				continue
			}
			logs = append(logs, logFile{
				name: de.Name(),
				path: filepath.Join(logDir, de.Name()),
				info: info,
			})
		}
		sort.Slice(logs, func(i, j int) bool {
			if !logs[i].info.ModTime().Equal(logs[j].info.ModTime()) {
				return logs[i].info.ModTime().After(logs[j].info.ModTime())
			}
			return logs[i].name > logs[j].name
		})
		for _, lf := range logs[min(5, len(logs)):] {
			res.LogsRemoved = append(res.LogsRemoved, lf.path)
			res.BytesFreed += lf.info.Size()
			if !opts.DryRun {
				_ = os.Remove(lf.path)
			}
		}
	}

	// 3. Prune orphaned backup files in <stateDir>/backups/ not referenced by state.json.
	activeBackups := map[string]bool{}
	if st, err := deploy.LoadState(env.StateDir); err == nil {
		for _, entry := range st.Entries {
			if entry.BackupPath != "" {
				if abs, err := filepath.Abs(entry.BackupPath); err == nil {
					activeBackups[abs] = true
				}
				activeBackups[entry.BackupPath] = true
			}
		}
	}
	backupDir := filepath.Join(env.StateDir, "backups")
	if entries, err := os.ReadDir(backupDir); err == nil {
		for _, de := range entries {
			if de.IsDir() {
				continue
			}
			full := filepath.Join(backupDir, de.Name())
			abs, _ := filepath.Abs(full)
			if activeBackups[full] || activeBackups[abs] {
				continue
			}
			if info, err := de.Info(); err == nil {
				res.BytesFreed += info.Size()
			}
			res.BackupsRemoved = append(res.BackupsRemoved, full)
			if !opts.DryRun {
				_ = os.Remove(full)
			}
		}
	}

	return res, nil
}

func (e *engine) UpdateTools(ctx context.Context, opts umbra.UpdateOptions, emit umbra.EventHandler) (umbra.UpdateToolsResult, error) {
	env := e.detectEnv()
	modeName := "locked"
	if opts.Latest {
		modeName = "latest"
	}
	res := umbra.UpdateToolsResult{
		Mode:      modeName,
		CheckOnly: opts.Check,
		DryRun:    opts.DryRun,
	}
	send := func(phase, id, status, msg string) {
		if emit != nil {
			emit(umbra.Event{Phase: phase, ActionID: id, Status: status, Message: msg})
		}
	}

	if opts.Check {
		if e.probe.LookPath("mise") {
			if out, err := e.runner.Run(ctx, "mise", "outdated"); err == nil {
				for _, line := range strings.Split(strings.TrimSpace(out), "\n") {
					if l := strings.TrimSpace(line); l != "" {
						res.Outdated = append(res.Outdated, l)
					}
				}
			} else {
				res.Warnings = append(res.Warnings, fmt.Sprintf("mise outdated: %v", err))
			}
		}
		return res, nil
	}

	if opts.DryRun {
		send("update", "mise", "dry-run", modeName)
		res.MiseUpdated = e.probe.LookPath("mise")
		return res, nil
	}

	mode, err := e.effectiveMode(env, true)
	if err != nil {
		return res, err
	}
	mm := e.bundle.Modes[mode]
	m, err := e.loadOrDefaultManifest()
	if err != nil {
		return res, err
	}

	// Before `fisher update`, which would install what fish_plugins still lists.
	if pruned, err := fishplug.Prune(filepath.Join(env.HomeDir, ".config", "fish")); err != nil {
		res.Warnings = append(res.Warnings, fmt.Sprintf("fish plugins: %v", err))
	} else {
		for _, p := range pruned {
			send("update", p, "ok", "removed: Umbra no longer ships it")
		}
	}

	if opts.Latest {
		if e.probe.LookPath("mise") {
			send("update", "mise", "start", "mise upgrade")
			if _, err := e.runner.Run(ctx, "mise", "upgrade"); err != nil {
				send("update", "mise", "fail", err.Error())
				res.Warnings = append(res.Warnings, fmt.Sprintf("mise upgrade: %v", err))
			} else {
				res.MiseUpdated = true
				send("update", "mise", "ok", "mise upgrade")
			}
		}
		// Floating plugin update when the shell manager is present.
		if m.Shell.Name == umbra.ShellZsh && e.probe.LookPath("zsh") {
			script := `a="${XDG_DATA_HOME:-$HOME/.local/share}/antidote/mattmc3/antidote/antidote.zsh"; [ -r "$a" ] && source "$a" && antidote update`
			if _, err := e.runner.Run(ctx, "zsh", "-c", script); err != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("antidote update: %v", err))
			}
		} else if e.probe.LookPath("fish") {
			if _, err := e.runner.Run(ctx, "fish", "-c", "type -q fisher; and fisher update"); err != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("fisher update: %v", err))
			}
		}
	} else {
		// Reproducible locked update from embedded mise.lock + pinned Fish/Zsh bundles.
		resolved, rerr := domain.ResolveTools(e.bundle.Tools, mm, m.Profile, m.Tools)
		if rerr != nil {
			res.Warnings = append(res.Warnings, rerr.Error())
		} else if prov := e.providers["mise"]; prov != nil && e.probe.LookPath("mise") {
			for _, id := range resolved {
				spec, ok := e.toolSpec(id)
				if !ok {
					continue
				}
				send("update", id, "start", spec.MisePkg)
				if err := prov.Install(ctx, e.runner, env, spec.MisePkg); err != nil {
					send("update", id, "fail", err.Error())
					res.Warnings = append(res.Warnings, fmt.Sprintf("%s: %v", id, err))
				} else {
					res.MiseUpdated = true
					send("update", id, "ok", spec.MisePkg)
				}
			}
			_, _ = e.runner.Run(ctx, "mise", "prune", "--yes")
		}
		if m.Shell.Name == umbra.ShellZsh || env.OS == umbra.OSDarwin {
			if n, err := e.installZshPlugins(ctx, env.HomeDir); err != nil {
				res.Warnings = append(res.Warnings, fmt.Sprintf("zsh plugins: %v", err))
			} else {
				res.ShellPlugins = n
			}
		}
	}

	if e.probe.LookPath("tldr") {
		if _, err := e.runner.Run(ctx, "tldr", "--update"); err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("tldr --update (offline?): %v", err))
		} else {
			res.TLDRUpdated = true
		}
	}

	e.refreshShellArtifacts(ctx, e.runner, env.HomeDir)
	return res, nil
}
