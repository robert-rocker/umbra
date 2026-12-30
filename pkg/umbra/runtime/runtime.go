// Package runtime is the thin composition root that wires OS detection,
// manifest loading (embedded or filesystem), pure domain planning, file
// deployment, and package providers into an umbra.Engine consumed by
// cmd/umbra and the localized tui/ module.
package runtime

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path/filepath"
	"strings"

	"github.com/robert-rocker/umbra/brand"
	"github.com/robert-rocker/umbra/config"
	"github.com/robert-rocker/umbra/internal/deploy"
	"github.com/robert-rocker/umbra/internal/domain"
	"github.com/robert-rocker/umbra/internal/fishplug"
	"github.com/robert-rocker/umbra/internal/platform"
	"github.com/robert-rocker/umbra/internal/providers"
	"github.com/robert-rocker/umbra/internal/stages"
	"github.com/robert-rocker/umbra/internal/sysuser"
	"github.com/robert-rocker/umbra/internal/tokens"
	"github.com/robert-rocker/umbra/manifests"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

// Options configures the runtime Engine.
type Options struct {
	// ManifestDir overrides the embedded manifests when non-empty.
	ManifestDir string
	// SourceDir overrides the embedded config/ assets when non-empty (enables native symlinks).
	SourceDir string
	// HomeDir overrides the detected home directory (for isolated testing/sandboxes).
	HomeDir string
	// StateDir overrides the detected state directory (where state.json and backups live).
	StateDir string
	// Probe overrides host OS inspection for testing. Defaults to platform.LiveProbe{}.
	Probe platform.Probe
	// Runner overrides external command execution for testing. Defaults to providers.ExecRunner{}.
	Runner providers.Runner
	// SelfPath is the running umbra binary: the user stage copies it, and umbra-tui beside it,
	// to the user it creates. Empty leaves them out.
	SelfPath string
	// AIDir is the AI directory (FindAIDir) the user stage copies to that user. Empty leaves it out.
	AIDir string
	// Root prefixes the /etc paths the user stage writes (sudoers.d, wsl.conf). Empty is the real
	// root; tests set a temp dir.
	Root string
}

type engine struct {
	opts      Options
	probe     platform.Probe
	runner    providers.Runner
	bundle    domain.Bundle
	providers map[string]providers.Provider
	// lookupUser reads a user from the system; tests replace it.
	lookupUser func(name string) (sysuser.Account, error)
	// fsys holds the manifests (the embedded ones, or ManifestDir).
	fsys fs.FS
	// fishPins and fishGet replace manifests/fish.json and the download of its tarballs; tests set them.
	fishPins []fishplug.Pin
	fishGet  func(url string) (io.ReadCloser, error)
	// zshPins and zshGet replace manifests/zsh.json and the download of its tarballs; tests set them.
	zshPins []fishplug.Pin
	zshGet  func(url string) (io.ReadCloser, error)
	// mdHTTP fetches the https sources of the person's .md files; nil means a plain client.
	mdHTTP *http.Client
	// winGet downloads the Windows font; nil means a plain GET with a timeout. Tests set it.
	winGet func(url string) ([]byte, error)
}

// NewEngine constructs a ready-to-use umbra.Engine backed by either the
// embedded manifests/configs or explicit directory overrides.
func NewEngine(opts Options) (umbra.Engine, error) {
	probe := opts.Probe
	if probe == nil {
		probe = platform.LiveProbe{}
	}
	runner := opts.Runner
	if runner == nil {
		runner = providers.ExecRunner{}
	}

	var fsys fs.FS = manifests.FS
	if strings.TrimSpace(opts.ManifestDir) != "" {
		fsys = os.DirFS(opts.ManifestDir)
	}

	raw, err := loadRawBundle(fsys)
	if err != nil {
		return nil, err
	}
	bundle, err := domain.ParseBundle(raw)
	if err != nil {
		return nil, err
	}
	lock, err := loadMiseLock(fsys)
	if err != nil {
		return nil, err
	}

	return &engine{
		opts:       opts,
		probe:      probe,
		runner:     runner,
		bundle:     bundle,
		providers:  providers.Registry(lock),
		lookupUser: sysuser.Lookup,
		fsys:       fsys,
	}, nil
}

func (e *engine) detectEnv() umbra.Environment {
	env := platform.Detect(e.probe)
	if strings.TrimSpace(e.opts.HomeDir) != "" {
		env.HomeDir = e.opts.HomeDir
	}
	if strings.TrimSpace(e.opts.StateDir) != "" {
		env.StateDir = e.opts.StateDir
	} else if strings.TrimSpace(e.opts.HomeDir) != "" {
		env.StateDir = filepath.Join(e.opts.HomeDir, ".local", "state", "umbra")
	}
	if strings.TrimSpace(e.opts.HomeDir) != "" {
		env.ConfigDir = filepath.Join(e.opts.HomeDir, ".config", "umbra")
	}
	if !env.IsRoot && (env.OS == umbra.OSLinux || env.OS == umbra.OSDarwin) && e.probe.LookPath("sudo") {
		_, err := e.runner.Run(context.Background(), "sudo", "-n", "true")
		env.SudoCached = err == nil
	}
	return env
}

// envFor is the environment of another user, as root sees it before handing the run over: its
// home, config and state dirs, and not root.
func (e *engine) envFor(acct sysuser.Account) umbra.Environment {
	env := platform.Detect(userPathProbe{e.probe, userPath(acct.Home)})
	env.HomeDir = acct.Home
	env.ConfigDir = filepath.Join(acct.Home, ".config", "umbra")
	env.StateDir = filepath.Join(acct.Home, ".local", "state", "umbra")
	env.IsRoot = false
	env.User = acct.Name
	return env
}

func (e *engine) Detect() (umbra.Environment, error) {
	return e.detectEnv(), nil
}

func (e *engine) Plan(sel umbra.Selection) (umbra.Plan, error) {
	env := e.detectEnv()
	if err := resolveMode(env, &sel, false); err != nil {
		return umbra.Plan{}, err
	}
	return domain.BuildPlan(env, sel, e.bundle)
}

func (e *engine) Doctor(sel umbra.Selection) (umbra.DoctorReport, error) {
	env := e.detectEnv()
	if err := resolveMode(env, &sel, true); err != nil {
		return umbra.DoctorReport{}, err
	}
	rep := domain.EvaluateDoctor(env, sel, e.bundle)
	ctx := context.Background()
	switch env.OS {
	case umbra.OSWindows:
		rep.Checks = append(rep.Checks, e.wslDoctorChecks(ctx)...)
		rep.Checks = append(rep.Checks, e.powershellDoctorChecks(ctx)...)
	case umbra.OSLinux:
		if !env.IsRoot {
			if grant := sysuser.SetupSudoLeft(e.opts.Root, env.User); grant != "" {
				rep.Checks = append(rep.Checks, umbra.CheckResult{Name: "setup-sudo", Category: "environment", Status: umbra.CheckWarn,
					Message: grant + " lets you use sudo without a password: a setup run that was killed left it",
					Hint:    "sudo rm " + grant})
			}
		}
		rep.Checks = append(rep.Checks, e.linuxFreshLoginChecks(ctx, env, true)...)
	}
	rep.Checks = append(rep.Checks, e.powerhouseDoctorChecks(env)...)
	return rep, nil
}

func (e *engine) powerhouseDoctorChecks(env umbra.Environment) []umbra.CheckResult {
	if env.HomeDir == "" {
		return nil
	}
	var checks []umbra.CheckResult
	starshipPath := filepath.Join(env.HomeDir, ".config", "starship.toml")
	customStarship := filepath.Join(env.ConfigDir, "starship.toml")
	if _, err := os.Stat(starshipPath); err == nil {
		active := string(umbra.PromptEclipse)
		if m, ok, merr := e.LoadSetupManifest(); merr == nil && ok && m.Prompt != "" {
			active = string(m.Prompt)
		}
		msg := fmt.Sprintf("starship.toml present (style: %s)", active)
		if _, cerr := os.Stat(customStarship); cerr == nil {
			msg = "custom ~/.config/umbra/starship.toml override active"
		}
		checks = append(checks, umbra.CheckResult{
			Name:     "prompt-config",
			Category: "prompt",
			Status:   umbra.CheckPass,
			Message:  msg,
		})
	}

	fishCfg := filepath.Join(env.HomeDir, ".config", "fish", "conf.d", "umbra.fish")
	zshCfg := filepath.Join(env.HomeDir, ".zshrc")
	_, hasFishCfg := os.Stat(fishCfg)
	_, hasZshCfg := os.Stat(zshCfg)
	if hasFishCfg == nil || hasZshCfg == nil {
		hintsPath := filepath.Join(env.HomeDir, ".cache", "umbra", "cmd-hints.tsv")
		_, hasHints := os.Stat(hintsPath)
		bundleOK := false
		if hasFishCfg == nil {
			if _, err := os.Stat(filepath.Join(env.HomeDir, ".config", "fish", "fish_plugins")); err == nil {
				bundleOK = true
			}
		}
		if hasZshCfg == nil {
			if _, err := os.Stat(filepath.Join(env.HomeDir, ".cache", "zsh", "plugins.zsh")); err == nil {
				bundleOK = true
			}
		}
		if hasHints == nil && bundleOK {
			checks = append(checks, umbra.CheckResult{
				Name:     "shell-intelligence",
				Category: "shell",
				Status:   umbra.CheckPass,
				Message:  "command hints cache and shell plugin bundle present",
			})
		} else {
			checks = append(checks, umbra.CheckResult{
				Name:     "shell-intelligence",
				Category: "shell",
				Status:   umbra.CheckWarn,
				Message:  "shell hints cache or plugin bundle missing",
				Hint:     "run `umbra apply` or `umbra update --tools` to refresh",
			})
		}
	}
	return checks
}

func (e *engine) Diff(sel umbra.Selection) (umbra.DiffReport, error) {
	env := e.detectEnv()
	if err := resolveMode(env, &sel, true); err != nil {
		return umbra.DiffReport{}, err
	}
	plan, err := domain.BuildPlan(env, sel, e.bundle)
	if err != nil {
		return umbra.DiffReport{}, err
	}
	items, err := e.buildDeployItems(env, plan, false)
	if err != nil {
		return umbra.DiffReport{}, err
	}
	entries, err := deploy.Diff(env.StateDir, items)
	if err != nil {
		return umbra.DiffReport{}, err
	}
	return umbra.DiffReport{
		Environment: env,
		Selection:   plan.Selection,
		Entries:     entries,
	}, nil
}

func (e *engine) Apply(sel umbra.Selection, opts umbra.ApplyOptions, emit umbra.EventHandler) (umbra.ApplyResult, error) {
	env := e.detectEnv()
	stored, err := deploy.ReadMode(env.StateDir)
	if err != nil {
		return umbra.ApplyResult{}, err
	}
	if err := resolveMode(env, &sel, true); err != nil {
		return umbra.ApplyResult{}, err
	}
	res, err := e.apply(env, sel, opts, emit)
	if err != nil && !isItemFailures(err) {
		return res, err
	}
	// The first apply of an environment records its Mode (ADR 0055). Item failures still
	// deployed the configs under it, so they record it too.
	if stored == "" && !opts.DryRun {
		if werr := deploy.WriteMode(env.StateDir, sel.Mode); werr != nil {
			return res, werr
		}
	}
	return res, err
}

// itemFailures is apply's error when every stage ran but some items failed: the configs were
// deployed, so the Mode is recorded all the same.
type itemFailures struct{ msg string }

func (f *itemFailures) Error() string { return f.msg }

func isItemFailures(err error) bool {
	var f *itemFailures
	return errors.As(err, &f)
}

// apply runs a plan with no Mode checks; Apply and ChangeMode check first. It runs the same
// stages as Setup, with no state file.
func (e *engine) apply(env umbra.Environment, sel umbra.Selection, opts umbra.ApplyOptions, emit umbra.EventHandler) (umbra.ApplyResult, error) {
	if opts.SkipTools {
		sel.SkipTools = true
	}
	plan, err := domain.BuildPlan(env, sel, e.bundle)
	if err != nil {
		return umbra.ApplyResult{}, err
	}
	run := &stageRun{e: e, env: env, plan: plan, opts: opts, emit: emit}
	results, err := stages.Runner{Stages: run.stages()}.Run(context.Background(), false)
	res := applyResult(plan, opts.DryRun, results)
	if err != nil && !run.fatal(results) {
		// Item failures: say which, as the first failing tool used to.
		err = &itemFailures{"apply: " + strings.Join(failures(results), "; ")}
	}
	return res, err
}

func (e *engine) Uninstall(emit umbra.EventHandler) (umbra.UninstallResult, error) {
	env := e.detectEnv()
	res, err := deploy.Uninstall(env.StateDir)
	if err != nil {
		return res, err
	}
	if env.Target == umbra.TargetWindows {
		pwshProfile := e.expandDest(env, `%USERPROFILE%\Documents\PowerShell\Microsoft.PowerShell_profile.ps1`)
		if removed, err := deploy.RemoveMarkedBlock(pwshProfile, deploy.DefaultMarkerStart, deploy.DefaultMarkerEnd); err == nil && removed {
			res.CleanedHooks = append(res.CleanedHooks, pwshProfile)
		}
	}
	if env.OS == umbra.OSLinux {
		bashrc := e.expandDest(env, "~/.bashrc")
		if removed, err := deploy.RemoveMarkedBlock(bashrc, deploy.DefaultMarkerStart, deploy.DefaultMarkerEnd); err == nil && removed {
			res.CleanedHooks = append(res.CleanedHooks, bashrc)
		}
	}
	if emit != nil {
		emit(umbra.Event{
			Phase:   "uninstall",
			Status:  "ok",
			Message: fmt.Sprintf("removed %d file(s), restored %d backup(s)", len(res.Removed), len(res.Restored)),
		})
	}
	return res, nil
}

func (e *engine) buildDeployItems(env umbra.Environment, plan umbra.Plan, preferSymlink bool) ([]deploy.Item, error) {
	cfgByID := make(map[string]domain.ConfigSpec, len(e.bundle.Configs.Configs))
	for _, c := range e.bundle.Configs.Configs {
		cfgByID["cfg:"+c.ID] = c
	}

	themeKey := string(plan.Selection.Theme)
	themeName := "umbra"
	if themeKey != "" && themeKey != "umbra" {
		themeName = "umbra-" + themeKey
	}

	var items []deploy.Item
	for _, act := range plan.Actions {
		if act.Kind != umbra.ActionLinkConfig || act.NoOp {
			continue
		}
		spec, ok := cfgByID[act.ID]
		if !ok {
			continue
		}
		if spec.ID == "starship" {
			rendered, srcLabel, err := e.renderStarshipConfig(env, plan.Selection)
			if err != nil {
				return nil, fmt.Errorf("render config %s: %w", spec.ID, err)
			}
			items = append(items, deploy.Item{
				ID:          act.ID,
				Component:   act.Component,
				SourceLabel: srcLabel,
				Content:     []byte(rendered),
				DestPath:    e.expandDest(env, act.Target),
			})
			continue
		}
		if spec.ID == "zsh-colors" || spec.ID == "fish-colors" || spec.ID == "btop-theme" {
			rendered, err := renderTokenConfig(spec.ID, themeKey)
			if err != nil {
				return nil, fmt.Errorf("render config %s: %w", spec.ID, err)
			}
			items = append(items, deploy.Item{
				ID:          act.ID,
				Component:   act.Component,
				SourceLabel: spec.Source,
				Content:     []byte(rendered),
				DestPath:    e.expandDest(env, act.Target),
			})
			continue
		}
		raw, err := e.readConfigAsset(spec.Source)
		if err != nil {
			return nil, fmt.Errorf("load config %s: %w", spec.Source, err)
		}
		rendered := renderConfigPlaceholders(string(raw), themeKey, themeName)
		hasPlaceholders := rendered != string(raw)

		var srcDisk string
		if strings.TrimSpace(e.opts.SourceDir) != "" && !hasPlaceholders {
			candidate := filepath.Join(e.opts.SourceDir, filepath.FromSlash(spec.Source))
			if abs, err := filepath.Abs(candidate); err == nil {
				if _, err := os.Stat(abs); err == nil {
					srcDisk = abs
				}
			}
		}

		items = append(items, deploy.Item{
			ID:            act.ID,
			Component:     act.Component,
			SourceLabel:   spec.Source,
			SourcePath:    srcDisk,
			Content:       []byte(rendered),
			DestPath:      e.expandDest(env, act.Target),
			PreferSymlink: preferSymlink && srcDisk != "",
		})
	}

	// Omarchy additive Lua override file (managed via the same ledger so uninstall removes it cleanly).
	for _, act := range plan.Actions {
		if act.ID == "os:omarchy-lua-layer" && act.Kind == umbra.ActionConfigureOS && !act.NoOp {
			raw, err := e.readConfigAsset("config/omarchy/umbra.lua")
			if err != nil {
				return nil, err
			}
			rendered := renderConfigPlaceholders(string(raw), themeKey, themeName)
			items = append(items, deploy.Item{
				ID:          act.ID,
				Component:   act.Component,
				SourceLabel: "config/omarchy/umbra.lua",
				Content:     []byte(rendered),
				DestPath:    e.expandDest(env, act.Target),
			})
		}
	}

	return items, nil
}

func (e *engine) readConfigAsset(source string) ([]byte, error) {
	if strings.TrimSpace(e.opts.SourceDir) != "" {
		diskPath := filepath.Join(e.opts.SourceDir, filepath.FromSlash(source))
		if data, err := os.ReadFile(diskPath); err == nil {
			return data, nil
		}
	}
	trimmed := strings.TrimPrefix(source, "config/")
	return fs.ReadFile(config.FS, trimmed)
}

func (e *engine) expandDest(env umbra.Environment, pattern string) string {
	var appData, localAppData, xdgConfig string
	if strings.TrimSpace(e.opts.HomeDir) == "" {
		appData = e.probe.Getenv("APPDATA")
		localAppData = e.probe.Getenv("LOCALAPPDATA")
		xdgConfig = e.probe.Getenv("XDG_CONFIG_HOME")
	}
	return deploy.ExpandPath(pattern, env.HomeDir, appData, localAppData, xdgConfig)
}

func renderConfigPlaceholders(src, themeKey, themeName string) string {
	batTheme := "Umbra"
	deltaDark := "true"
	switch themeKey {
	case string(umbra.ThemeVoid):
		batTheme = "Umbra-Void"
	case string(umbra.ThemeLux):
		batTheme = "Umbra-Lux"
		deltaDark = "false"
	}
	r := strings.NewReplacer(
		"{{THEME_KEY}}", themeKey,
		"{{THEME_NAME}}", themeName,
		"{{BAT_THEME}}", batTheme,
		"{{DELTA_DARK}}", deltaDark,
	)
	return r.Replace(src)
}

func renderTokenConfig(id, themeKey string) (string, error) {
	tm, err := tokens.Parse(brand.TokensJSON)
	if err != nil {
		return "", err
	}
	if themeKey == "" {
		themeKey = string(umbra.ThemeUmbra)
	}
	variants := tm.OrderedVariants()
	var picked *tokens.Variant
	for i := range variants {
		if variants[i].Key == themeKey {
			picked = &variants[i]
			break
		}
	}
	if picked == nil && len(variants) > 0 {
		picked = &variants[0]
	}
	if picked == nil {
		return "", fmt.Errorf("no theme variant found for %q", themeKey)
	}
	switch id {
	case "zsh-colors":
		return tokens.RenderZsh(tm, *picked), nil
	case "fish-colors":
		return tokens.RenderFish(tm, *picked), nil
	case "btop-theme":
		return tokens.RenderBtop(tm, *picked), nil
	default:
		return "", fmt.Errorf("unknown token config %q", id)
	}
}

// renderStarshipConfig returns the user's custom ~/.config/umbra/starship.toml verbatim when
// present, or compiles the selected theme variant and prompt style from brand tokens (ADR 0069).
func (e *engine) renderStarshipConfig(env umbra.Environment, sel umbra.Selection) (string, string, error) {
	customPath := filepath.Join(env.ConfigDir, "starship.toml")
	if raw, err := os.ReadFile(customPath); err == nil {
		return string(raw), customPath, nil
	}
	promptStyle := sel.Prompt
	if promptStyle == "" {
		if m, ok, err := e.LoadSetupManifest(); err == nil && ok && m.Prompt != "" {
			promptStyle = m.Prompt
		} else {
			promptStyle = umbra.PromptEclipse
		}
	}
	themeKey := string(sel.Theme)
	if themeKey == "" {
		themeKey = string(umbra.ThemeUmbra)
	}
	tm, err := tokens.Parse(brand.TokensJSON)
	if err != nil {
		return "", "", err
	}
	return tokens.RenderStarshipStyle(tm, themeKey, string(promptStyle)), "config/starship/starship.toml", nil
}

// loadMiseLock reads mise.lock beside the manifests (ADR 0060). A manifest directory without
// one installs every tool as before, resolving versions online.
func loadMiseLock(fsys fs.FS) (*providers.MiseLock, error) {
	if _, err := fs.Stat(fsys, "mise.lock"); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	l, err := providers.LoadMiseLock(fsys, "mise.lock")
	if err != nil {
		return nil, fmt.Errorf("read mise.lock: %w", err)
	}
	return l, nil
}

func loadRawBundle(fsys fs.FS) (domain.RawBundle, error) {
	raw := domain.RawBundle{
		Modes:       make(map[string][]byte),
		OSManifests: make(map[string][]byte),
	}

	profileEntries, err := fs.ReadDir(fsys, "modes")
	if err != nil {
		return domain.RawBundle{}, fmt.Errorf("read profiles manifests: %w", err)
	}
	for _, entry := range profileEntries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := fs.ReadFile(fsys, "modes/"+entry.Name())
		if err != nil {
			return domain.RawBundle{}, fmt.Errorf("read profile %s: %w", entry.Name(), err)
		}
		key := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		raw.Modes[key] = data
	}

	osEntries, err := fs.ReadDir(fsys, "os")
	if err != nil {
		return domain.RawBundle{}, fmt.Errorf("read os manifests: %w", err)
	}
	for _, entry := range osEntries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := fs.ReadFile(fsys, "os/"+entry.Name())
		if err != nil {
			return domain.RawBundle{}, fmt.Errorf("read os manifest %s: %w", entry.Name(), err)
		}
		key := strings.TrimSuffix(entry.Name(), filepath.Ext(entry.Name()))
		raw.OSManifests[key] = data
	}

	toolsData, err := fs.ReadFile(fsys, "tools.json")
	if err != nil {
		return domain.RawBundle{}, fmt.Errorf("read tools.json: %w", err)
	}
	raw.ToolsJSON = toolsData

	configsData, err := fs.ReadFile(fsys, "configs.json")
	if err != nil {
		return domain.RawBundle{}, fmt.Errorf("read configs.json: %w", err)
	}
	raw.ConfigsJSON = configsData

	return raw, nil
}

// aiTool is the AI-Standard's entry point, relative to the AI directory.
var aiTool = filepath.Join("tools", "umbra_ai.py")

// FindAIDir returns the AI directory, or "" when there is none: UM_AI_DIR when set (and ""
// when it has no AI-Standard), else the `ai/` directory of the checkout exe was built in (a
// `go build -o build/umbra` from the repo), else the one install.sh unpacked from a release:
// %LOCALAPPDATA%\umbra\ai when LOCALAPPDATA is set (Windows), else $XDG_DATA_HOME/umbra/ai
// (default ~/.local/share/umbra/ai). exe may be "".
func FindAIDir(getenv func(string) string, exe string) string {
	if dir := getenv("UM_AI_DIR"); dir != "" {
		if !isFile(filepath.Join(dir, aiTool)) {
			return ""
		}
		return dir
	}
	if exe != "" {
		if real, err := filepath.EvalSymlinks(exe); err == nil {
			for d := filepath.Dir(real); ; d = filepath.Dir(d) {
				if isFile(filepath.Join(d, "ai", aiTool)) {
					return filepath.Join(d, "ai")
				}
				if filepath.Dir(d) == d {
					break
				}
			}
		}
	}
	for _, dir := range installedAIDirs(getenv) {
		if isFile(filepath.Join(dir, aiTool)) {
			return dir
		}
	}
	return ""
}

// installedAIDirs are where install.sh (or install.ps1) unpacks a release's AI directory.
func installedAIDirs(getenv func(string) string) []string {
	var dirs []string
	if d := getenv("LOCALAPPDATA"); d != "" {
		dirs = append(dirs, filepath.Join(d, "umbra", "ai"))
	}
	data := getenv("XDG_DATA_HOME")
	if data == "" {
		home := getenv("HOME")
		if home == "" {
			home = getenv("USERPROFILE")
		}
		if home == "" {
			return dirs
		}
		data = filepath.Join(home, ".local", "share")
	}
	return append(dirs, filepath.Join(data, "umbra", "ai"))
}

func isFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && st.Mode().IsRegular()
}

// userPath is the directories asUser puts on PATH: where the user's own tools are.
func userPath(home string) []string {
	return []string{home + "/.local/bin", home + "/.local/share/mise/shims", "/usr/local/bin", "/usr/bin", "/bin"}
}

// userPathProbe is a Probe whose LookPath searches the user's PATH, not the running process's
// (root's, in a handed-off run).
type userPathProbe struct {
	platform.Probe
	dirs []string
}

func (p userPathProbe) LookPath(cmd string) bool {
	for _, d := range p.dirs {
		if st, err := os.Stat(filepath.Join(d, cmd)); err == nil && !st.IsDir() && st.Mode()&0o111 != 0 {
			return true
		}
	}
	return false
}

// toolSpec looks up a tool specification by ID in the engine's loaded catalog.
func (e *engine) toolSpec(id string) (domain.ToolSpec, bool) {
	return toolSpecOf(e.bundle.Tools.Tools, id)
}
