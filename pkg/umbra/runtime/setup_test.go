package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/internal/deploy"
	"github.com/robert-rocker/umbra/internal/domain"
	"github.com/robert-rocker/umbra/internal/providers"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

// flakyRunner fails the install of each tool in failOnce (a mise tool name) the first time it
// runs.
type flakyRunner struct {
	noopRunner
	failOnce map[string]bool
}

func (f *flakyRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	cmd := name + " " + strings.Join(args, " ")
	if tool, ok := miseInstall(cmd); ok && f.failOnce[tool] {
		delete(f.failOnce, tool)
		f.calls = append(f.calls, cmd+" (failed)")
		return "", errors.New("network unreachable")
	}
	return f.noopRunner.Run(ctx, name, args...)
}

// miseInstall is the tool a command installs: `mise install --locked <name>` when mise.lock has
// it (ADR 0060), `mise use --global <pkg>` otherwise.
func miseInstall(cmd string) (string, bool) {
	if p, ok := strings.CutPrefix(cmd, "mise install --locked "); ok {
		return p, true
	}
	return strings.CutPrefix(cmd, "mise use --global ")
}

var ubuntu = stubProbe{
	goos: "linux", goarch: "amd64",
	files: map[string]string{"/etc/os-release": "ID=ubuntu\n"},
	bins:  map[string]bool{"apt-get": true, "git": true, "mise": true},
}

// setupEngine runs setup as a user (not root) on Ubuntu.
func setupEngine(t *testing.T, r *flakyRunner) (umbra.Engine, string) {
	t.Helper()
	tmp := t.TempDir()
	state := filepath.Join(tmp, "state")
	probe := ubuntu
	probe.user = true
	probe.env = map[string]string{"USER": "robert"}
	return newTestEngine(t, probe, r, tmp, state), state
}

// newTestEngine builds a user's engine whose fish plugins come from a fake download.
func newTestEngine(t *testing.T, probe stubProbe, r providers.Runner, tmp, state string) umbra.Engine {
	t.Helper()
	// A temp /etc/shells, so the stage never reads (or edits) the host's.
	root := filepath.Join(tmp, "fsroot")
	if err := os.MkdirAll(filepath.Join(root, "etc"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "etc", "shells"), []byte("/bin/sh\n/bin/bash\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	eng, err := NewEngine(Options{Probe: probe, Runner: r, HomeDir: filepath.Join(tmp, "home"), StateDir: state, Root: root})
	if err != nil {
		t.Fatal(err)
	}
	fakeFish(t, eng.(*engine), true)
	fakeZsh(t, eng.(*engine), true)
	return eng
}

func minimal() umbra.SetupManifest {
	return umbra.SetupManifest{Version: umbra.SetupManifestVersion, Theme: umbra.ThemeUmbra, Profile: umbra.ProfileMinimal}
}

func stageStatus(rep umbra.SetupReport) map[umbra.StageName]umbra.StageStatus {
	m := map[umbra.StageName]umbra.StageStatus{}
	for _, s := range rep.Stages {
		m[s.Name] = s.Status
	}
	return m
}

// miseInstalls lists the tools the runner installed, locked or not.
func miseInstalls(calls []string) []string {
	var out []string
	for _, c := range calls {
		if p, ok := miseInstall(c); ok {
			out = append(out, p)
		}
	}
	return out
}

func TestSetupWithoutModeRefuses(t *testing.T) {
	r := &flakyRunner{}
	eng, _ := setupEngine(t, r)
	_, err := eng.Setup(minimal(), umbra.SetupOptions{}, nil)
	if !errors.Is(err, umbra.ErrNoMode) {
		t.Fatalf("err = %v, want ErrNoMode", err)
	}
	if len(r.calls) != 0 {
		t.Fatalf("ran %v without a Mode", r.calls)
	}
}

func TestSetupRecordsTheModeOnFirstRun(t *testing.T) {
	eng, state := setupEngine(t, &flakyRunner{})
	if _, err := eng.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil); err != nil {
		t.Fatal(err)
	}
	if m, err := deploy.ReadMode(state); err != nil || m != umbra.ModePersonal {
		t.Fatalf("Mode file = %q, %v; want personal", m, err)
	}
	// A later run takes the stored Mode, and refuses another one.
	if _, err := eng.Setup(minimal(), umbra.SetupOptions{}, nil); err != nil {
		t.Fatalf("second run: %v", err)
	}
	var mm umbra.ModeMismatchError
	if _, err := eng.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModeWork}, nil); !errors.As(err, &mm) {
		t.Fatalf("err = %v, want ModeMismatchError", err)
	}
}

func TestSetupInstallsTheResolvedTools(t *testing.T) {
	r := &flakyRunner{}
	eng, _ := setupEngine(t, r)
	if _, err := eng.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil); err != nil {
		t.Fatal(err)
	}
	got := miseInstalls(r.calls)
	want := []string{"starship", "ripgrep", "fd", "bat", "eza", "fzf", "zoxide", "github-cli", "tealdeer", "delta", "aqua:carapace-sh/carapace-bin"}
	if !slices.Equal(got, want) {
		t.Fatalf("mise installs = %v, want %v", got, want)
	}
}

func TestSetupRefusesABadManifestBeforeRunning(t *testing.T) {
	r := &flakyRunner{}
	eng, _ := setupEngine(t, r)
	m := minimal()
	m.Tools.Add = []string{"nope"}
	if _, err := eng.Setup(m, umbra.SetupOptions{Mode: umbra.ModePersonal}, nil); err == nil || !strings.Contains(err.Error(), `unknown tool "nope"`) {
		t.Fatalf("err = %v", err)
	}
	m = minimal()
	m.Version = umbra.SetupManifestVersion + 1
	if _, err := eng.Setup(m, umbra.SetupOptions{Mode: umbra.ModePersonal}, nil); err == nil {
		t.Fatal("a newer manifest version must be refused")
	}
	if len(r.calls) != 0 {
		t.Fatalf("ran %v for a bad manifest", r.calls)
	}
}

func TestSetupWritesReportAndState(t *testing.T) {
	eng, state := setupEngine(t, &flakyRunner{})
	rep, err := eng.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil {
		t.Fatal(err)
	}
	var names []umbra.StageName
	for _, s := range rep.Stages {
		names = append(names, s.Name)
		if s.Timed != (s.Name != umbra.StageDetect && s.Name != umbra.StageLogins && s.Name != umbra.StageReport) {
			t.Errorf("%s: timed = %v", s.Name, s.Timed)
		}
	}
	if want := []umbra.StageName{umbra.StageDetect, umbra.StageUser, umbra.StageBase, umbra.StageShell, umbra.StageTools, umbra.StageConfig, umbra.StageAI, umbra.StageAgents, umbra.StageLogins, umbra.StageReport}; !slices.Equal(names, want) {
		t.Fatalf("stages = %v, want %v", names, want)
	}
	if !rep.OK || rep.Mode != umbra.ModePersonal || rep.Manifest.Profile != umbra.ProfileMinimal {
		t.Fatalf("report = %+v", rep)
	}
	raw, err := os.ReadFile(filepath.Join(state, "setup", "report.json"))
	if err != nil {
		t.Fatal(err)
	}
	var onDisk umbra.SetupReport
	if err := json.Unmarshal(raw, &onDisk); err != nil || len(onDisk.Stages) != 10 || !onDisk.OK {
		t.Fatalf("report.json = %s (%v)", raw, err)
	}
	if _, err := os.Stat(filepath.Join(state, "setup", "state.json")); err != nil {
		t.Fatal(err)
	}
}

func TestSetupDryRunWritesNothing(t *testing.T) {
	r := &flakyRunner{}
	eng, state := setupEngine(t, r)
	rep, err := eng.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModePersonal, DryRun: true}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("dry run: %+v, %v", rep, err)
	}
	if len(r.calls) != 0 {
		t.Fatalf("dry run ran %v", r.calls)
	}
	if _, err := os.Stat(state); !os.IsNotExist(err) {
		t.Fatalf("dry run wrote under %s", state)
	}
}

func TestToolFailureIsPartialAndResumeRerunsTheToolsStage(t *testing.T) {
	r := &flakyRunner{failOnce: map[string]bool{"fd": true}}
	eng, _ := setupEngine(t, r)
	rep, err := eng.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err == nil || rep.OK {
		t.Fatalf("want a failed report, got %+v, %v", rep, err)
	}
	st := stageStatus(rep)
	if st[umbra.StageTools] != umbra.StagePartial || st[umbra.StageConfig] != umbra.StageOK || st[umbra.StageBase] != umbra.StageOK {
		t.Fatalf("statuses = %v, want tools partial, base and config ok", st)
	}
	for _, s := range rep.Stages {
		if s.Name == umbra.StageTools && (len(s.Failures) != 1 || !strings.Contains(s.Failures[0], "fd")) {
			t.Fatalf("tools failures = %v, want one naming fd", s.Failures)
		}
	}
	// The Mode is recorded: the configs were deployed under it, so a resume needs no --mode.
	r.calls = nil
	rep, err = eng.Setup(minimal(), umbra.SetupOptions{Resume: true}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("resume: %+v, %v", rep, err)
	}
	st = stageStatus(rep)
	if st[umbra.StageBase] != umbra.StageSkipped || st[umbra.StageConfig] != umbra.StageSkipped || st[umbra.StageTools] != umbra.StageOK {
		t.Fatalf("resume statuses = %v", st)
	}
	if !slices.Contains(miseInstalls(r.calls), "fd") {
		t.Fatalf("resume did not install fd: %v", r.calls)
	}
	// Resume works per stage (D24): the whole tools stage reruns, not only fd.
	if len(miseInstalls(r.calls)) < 2 {
		t.Fatalf("resume ran %v, want the whole tools stage", miseInstalls(r.calls))
	}
	for _, c := range r.calls {
		if strings.Contains(c, "apt-get install") {
			t.Fatalf("resume reinstalled packages: %v", c)
		}
	}
}

// Apply runs the same stages: its counts still come back, and a failing tool no longer stops
// the configs.
func TestApplyStillReportsCounts(t *testing.T) {
	r := &flakyRunner{}
	eng, _ := setupEngine(t, r)
	sel := umbra.Selection{Mode: umbra.ModePersonal}
	plan, err := eng.Plan(sel)
	if err != nil {
		t.Fatal(err)
	}
	var pkgs, tools int
	for _, a := range plan.Actions {
		switch {
		case a.NoOp:
		case a.Kind == umbra.ActionInstallPackage:
			pkgs++
		case a.Kind == umbra.ActionInstallTool:
			tools++
		}
	}
	res, err := eng.Apply(sel, umbra.ApplyOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if res.PackagesInstalled != pkgs || res.ToolsInstalled != tools || res.ConfigsChanged == 0 || pkgs == 0 || tools == 0 {
		t.Fatalf("result = %+v, want %d packages, %d tools, configs changed", res, pkgs, tools)
	}
}

func TestApplyGoesOnPastAFailingTool(t *testing.T) {
	r := &flakyRunner{failOnce: map[string]bool{"fd": true}}
	eng, _ := setupEngine(t, r)
	res, err := eng.Apply(umbra.Selection{Mode: umbra.ModePersonal}, umbra.ApplyOptions{}, nil)
	if err == nil || !strings.Contains(err.Error(), "fd") {
		t.Fatalf("err = %v, want it to name fd", err)
	}
	if res.ConfigsChanged == 0 {
		t.Fatalf("configs were not deployed after a tool failure: %+v", res)
	}
}

// --home-dir moves the config dir too, so `umbra setup` finds that home's manifest.
func TestHomeDirOverridesConfigDir(t *testing.T) {
	home := t.TempDir()
	eng, err := NewEngine(Options{Probe: ubuntu, Runner: &flakyRunner{}, HomeDir: home})
	if err != nil {
		t.Fatal(err)
	}
	env, _ := eng.Detect()
	if want := filepath.Join(home, ".config", "umbra"); env.ConfigDir != want {
		t.Fatalf("ConfigDir = %q, want %q", env.ConfigDir, want)
	}
}

// Configs deployed means the Mode is recorded, even when a tool failed (D30): the first apply
// with a failing tool records its Mode, and a later apply under another Mode is refused.
func TestApplyWithAFailingToolStillRecordsTheMode(t *testing.T) {
	r := &flakyRunner{failOnce: map[string]bool{"fd": true}}
	eng, state := setupEngine(t, r)
	if _, err := eng.Apply(umbra.Selection{Mode: umbra.ModeWork}, umbra.ApplyOptions{}, nil); err == nil {
		t.Fatal("want the fd failure")
	}
	if got := strings.TrimSpace(readModeFile(t, state)); got != "work" {
		t.Fatalf("mode file = %q, want work", got)
	}
	var mm umbra.ModeMismatchError
	if _, err := eng.Apply(umbra.Selection{Mode: umbra.ModePersonal}, umbra.ApplyOptions{}, nil); !errors.As(err, &mm) {
		t.Fatalf("err = %v, want a ModeMismatchError", err)
	}
}

// A Mode change whose configs were deployed records the new Mode even when a tool failed.
func TestChangeModeWithAFailingToolStillRecordsTheNewMode(t *testing.T) {
	r := &flakyRunner{}
	eng, state := setupEngine(t, r)
	if _, err := eng.Apply(umbra.Selection{Mode: umbra.ModePersonal}, umbra.ApplyOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	r.failOnce = map[string]bool{"fd": true}
	ch, err := eng.ChangeMode(umbra.Selection{Mode: umbra.ModeWork}, umbra.ApplyOptions{}, nil)
	if err == nil || !strings.Contains(err.Error(), "fd") {
		t.Fatalf("err = %v, want it to name fd", err)
	}
	if got := strings.TrimSpace(readModeFile(t, state)); got != "work" {
		t.Fatalf("mode file = %q, want work", got)
	}
	if !ch.Applied {
		t.Fatalf("ChangeMode result not marked applied: %+v", ch)
	}
}

// A resume after the manifest changed applies the new manifest: no stage is skipped.
func TestResumeAfterAManifestChangeRunsEveryStage(t *testing.T) {
	r := &flakyRunner{failOnce: map[string]bool{"fd": true}}
	eng, _ := setupEngine(t, r)
	if _, err := eng.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil); err == nil {
		t.Fatal("want the fd failure")
	}
	changed := minimal()
	changed.Theme = umbra.ThemeLux
	rep, err := eng.Setup(changed, umbra.SetupOptions{Resume: true}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("resume: %+v, %v", rep, err)
	}
	if st := stageStatus(rep); st[umbra.StageConfig] != umbra.StageOK || st[umbra.StageBase] != umbra.StageOK {
		t.Fatalf("statuses = %v, want base and config run again", st)
	}
}

// With mise.lock, installs write the global mise config and lockfile. A test must never reach
// the developer's own (XDG_CONFIG_HOME/mise here): TestMain points mise at a scratch directory.
func TestTestsNeverTouchTheRealMiseConfig(t *testing.T) {
	real := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", real)
	eng, _ := setupEngine(t, &flakyRunner{})
	if _, err := eng.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(real, "mise")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("the test wrote %s: %v", filepath.Join(real, "mise"), err)
	}
}

func TestAIDeltaReplacesTheProfilesAITools(t *testing.T) {
	eng, _ := setupEngine(t, &flakyRunner{})
	e := eng.(*engine)
	cat := e.bundle.Tools.Tools
	d := domain.AIDelta(cat, umbra.ProfileDefault, umbra.ToolDelta{}, []string{"claude"})
	if !slices.Equal(d.Remove, []string{"copilot"}) || len(d.Add) != 0 {
		t.Fatalf("delta = %+v, want remove [copilot]", d)
	}
	if d := domain.AIDelta(cat, umbra.ProfileDefault, umbra.ToolDelta{}, nil); len(d.Add)+len(d.Remove) != 0 {
		t.Fatalf("nil ai changed %+v", d)
	}
	// opencode is personal-only: in work Mode the resolver refuses it by name.
	m := minimal()
	m.Profile = umbra.ProfileDefault
	m.AI.Tools = []string{"opencode"}
	if _, err := eng.Setup(m, umbra.SetupOptions{Mode: umbra.ModeWork, DryRun: true}, nil); err == nil || !strings.Contains(err.Error(), "opencode") {
		t.Fatalf("err = %v, want a refusal naming opencode", err)
	}
}

func TestSetupManifestFileRoundTrip(t *testing.T) {
	eng, _ := setupEngine(t, &flakyRunner{})
	if m, ok, err := eng.LoadSetupManifest(); err != nil || ok || m.Version != 0 {
		t.Fatalf("missing file: %+v %v %v, want zero, false, nil", m, ok, err)
	}
	want := minimal()
	want.User = &umbra.SetupUser{Name: "robert", Create: true}
	want.Logins = []string{"gh"}
	if err := eng.SaveSetupManifest(want); err != nil {
		t.Fatal(err)
	}
	got, ok, err := eng.LoadSetupManifest()
	if err != nil || !ok {
		t.Fatalf("load: %v %v", ok, err)
	}
	if got.Profile != want.Profile || got.User == nil || got.User.Name != "robert" || got.Shell.Name != umbra.ShellFish || len(got.Logins) != 1 {
		t.Fatalf("got %+v", got)
	}
}

func TestSaveSetupManifestRefusesAnInvalidOne(t *testing.T) {
	eng, _ := setupEngine(t, &flakyRunner{})
	bad := minimal()
	bad.User = &umbra.SetupUser{Name: "root"}
	if err := eng.SaveSetupManifest(bad); err == nil || !strings.Contains(err.Error(), "user.name") {
		t.Fatalf("err = %v", err)
	}
	if _, ok, err := eng.LoadSetupManifest(); ok || err != nil {
		t.Fatalf("a refused save wrote a file: %v %v", ok, err)
	}
}

func TestSetupCatalogListsTheTools(t *testing.T) {
	eng, _ := setupEngine(t, &flakyRunner{})
	c, err := eng.SetupCatalog()
	if err != nil {
		t.Fatal(err)
	}
	var found bool
	for _, tl := range c.Tools {
		if tl.ID == "opencode" {
			found = true
			if tl.Category != "ai" || tl.WorkSafe || !slices.Equal(tl.Profiles, []umbra.Profile{umbra.ProfileFull}) || tl.Description == "" {
				t.Fatalf("opencode = %+v", tl)
			}
		}
	}
	if !found || !slices.Equal(c.AITools, []string{"opencode", "claude", "copilot"}) || len(c.Shells) != 3 || len(c.Profiles) != 3 {
		t.Fatalf("catalog = %+v", c)
	}
}

func TestSetupCatalogMarksTheToolsWithALogin(t *testing.T) {
	eng, _ := setupEngine(t, &flakyRunner{})
	c, err := eng.SetupCatalog()
	if err != nil {
		t.Fatal(err)
	}
	login := map[string]bool{}
	for _, tl := range c.Tools {
		login[tl.ID] = tl.Login
	}
	if !login["gh"] || !login["claude"] || !login["opencode"] || login["fzf"] {
		t.Fatalf("login flags = gh:%v claude:%v opencode:%v fzf:%v", login["gh"], login["claude"], login["opencode"], login["fzf"])
	}
}

func TestOrchestratorAddsUvOnce(t *testing.T) {
	eng, _ := setupEngine(t, &flakyRunner{})
	cat := eng.(*engine).bundle.Tools.Tools
	count := func(d umbra.ToolDelta) int { return strings.Count(strings.Join(d.Add, ","), "uv") }
	m := minimal() // minimal has no uv
	m.Agents.Orchestrator = true
	d, err := domain.SetupDelta(cat, m)
	if err != nil || count(d) != 1 {
		t.Fatalf("minimal: %+v %v", d, err)
	}
	m.Tools.Add = []string{"uv"}
	if d, _ = domain.SetupDelta(cat, m); count(d) != 1 {
		t.Fatalf("uv already added: %+v", d)
	}
	m = minimal()
	m.Profile = umbra.ProfileDefault
	m.Agents.Orchestrator = true
	m.Tools.Remove = []string{"uv"}
	if d, _ = domain.SetupDelta(cat, m); count(d) != 0 || slices.Contains(d.Remove, "uv") {
		t.Fatalf("uv is in the profile and must not be removed: %+v", d)
	}
}

func TestSetupRefusesANonAITool(t *testing.T) {
	r := &flakyRunner{}
	eng, _ := setupEngine(t, r)
	for _, id := range []string{"git", "nope"} {
		m := minimal()
		m.AI.Tools = []string{id}
		if _, err := eng.Setup(m, umbra.SetupOptions{Mode: umbra.ModePersonal}, nil); err == nil || !strings.Contains(err.Error(), "ai.tools") || !strings.Contains(err.Error(), id) {
			t.Fatalf("%s: err = %v", id, err)
		}
	}
	if len(r.calls) != 0 {
		t.Fatalf("ran %v", r.calls)
	}
}

// sudoRunner is a runner whose `sudo -n true` fails: sudo has no cached credentials.
type sudoRunner struct{ flakyRunner }

func (s *sudoRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	if name == "sudo" && strings.Join(args, " ") == "-n true" {
		s.calls = append(s.calls, "sudo -n true (failed)")
		return "", errors.New("a password is required")
	}
	return s.flakyRunner.Run(ctx, name, args...)
}

func TestSetupNeedsSudoBeforeAnyChange(t *testing.T) {
	r := &sudoRunner{}
	tmp := t.TempDir()
	state := filepath.Join(tmp, "state")
	probe := ubuntu
	probe.user = true
	probe.bins = map[string]bool{"apt-get": true, "git": true, "mise": true, "sudo": true}
	// A temp /etc/shells, so the stage never reads (or edits) the host's.
	root := filepath.Join(tmp, "fsroot")
	if err := os.MkdirAll(filepath.Join(root, "etc"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "etc", "shells"), []byte("/bin/sh\n/bin/bash\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	eng, err := NewEngine(Options{Probe: probe, Runner: r, HomeDir: filepath.Join(tmp, "home"), StateDir: state, Root: root})
	if err != nil {
		t.Fatal(err)
	}
	_, err = eng.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModeWork}, nil)
	if err == nil || !strings.Contains(err.Error(), "needs sudo") {
		t.Fatalf("err = %v, want needs sudo", err)
	}
	for _, c := range r.calls {
		if strings.Contains(c, "install") {
			t.Fatalf("ran %q before sudo was ready", c)
		}
	}
	if _, err := os.Stat(filepath.Join(state, "setup", "state.json")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("state file written: %v", err)
	}
}

func TestSetupDryRunNeverStartsSudo(t *testing.T) {
	r := &sudoRunner{}
	tmp := t.TempDir()
	probe := ubuntu
	probe.user = true
	eng, err := NewEngine(Options{Probe: probe, Runner: r, HomeDir: filepath.Join(tmp, "home"), StateDir: filepath.Join(tmp, "state")})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModeWork, DryRun: true}, nil); err != nil {
		t.Fatal(err)
	}
}
