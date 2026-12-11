package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/internal/domain"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

func writeRecord(t *testing.T, state string, a applied) {
	t.Helper()
	if err := writeApplied(state, a); err != nil {
		t.Fatal(err)
	}
}

func unuseCalls(calls []string) []string {
	var out []string
	for _, c := range calls {
		if strings.Contains(c, "unuse --global") {
			out = append(out, strings.TrimSpace(c))
		}
	}
	return out
}

// declareTools writes the global mise config the tests share, with these tools under [tools].
func declareTools(t *testing.T, ids ...string) {
	t.Helper()
	path := filepath.Join(os.Getenv("MISE_CONFIG_DIR"), "config.toml")
	body := "[tools]\n"
	for _, id := range ids {
		body += id + " = \"latest\"\n"
	}
	if err := os.WriteFile(path, []byte(body), 0o644); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(path) })
}

// unuseFails fails every `mise unuse`.
type unuseFails struct{ flakyRunner }

func (u *unuseFails) Run(ctx context.Context, name string, args ...string) (string, error) {
	if len(args) > 0 && args[0] == "unuse" {
		u.calls = append(u.calls, name+" "+strings.Join(args, " "))
		return "", errors.New("boom")
	}
	return u.flakyRunner.Run(ctx, name, args...)
}

func TestRerunDropsAToolAlreadyGoneFromTheMiseConfig(t *testing.T) {
	r := &flakyRunner{}
	eng, state := setupEngine(t, r)
	declareTools(t, "fd")
	writeRecord(t, state, applied{Tools: []string{"fd", "bat"}})
	m := minimal()
	m.Tools.Remove = []string{"bat"}
	var events []umbra.Event
	rep, err := eng.Setup(m, umbra.SetupOptions{Mode: umbra.ModePersonal}, func(ev umbra.Event) { events = append(events, ev) })
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	if got := unuseCalls(r.calls); len(got) != 0 {
		t.Fatalf("unused %v for a tool that is not declared", got)
	}
	for _, s := range rep.Stages {
		if s.Name == umbra.StageTools && s.Counts["removed"] != 1 {
			t.Fatalf("tools counts = %v, want removed 1", s.Counts)
		}
	}
	if !slices.ContainsFunc(events, func(ev umbra.Event) bool {
		return ev.ActionID == "remove:bat" && ev.Status == "ok" && strings.Contains(ev.Message, "not in the global mise config")
	}) {
		t.Fatalf("no ok event for bat: %+v", events)
	}
	if rec, _ := readApplied(state); slices.Contains(rec.Tools, "bat") {
		t.Fatalf("record still has bat: %+v", rec)
	}
}

func TestRerunFailedUnuseOfADeclaredToolStaysRecorded(t *testing.T) {
	r := &unuseFails{}
	tmp := t.TempDir()
	state := filepath.Join(tmp, "state")
	probe := ubuntu
	probe.user = true
	probe.env = map[string]string{"USER": "robert"}
	eng := newTestEngine(t, probe, r, tmp, state)
	declareTools(t, "fd", "bat")
	writeRecord(t, state, applied{Tools: []string{"fd", "bat"}})
	m := minimal()
	m.Tools.Remove = []string{"bat"}
	rep, err := eng.Setup(m, umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err == nil || rep.OK {
		t.Fatalf("want a failed report, got %+v, %v", rep, err)
	}
	var tools umbra.StageResult
	for _, s := range rep.Stages {
		if s.Name == umbra.StageTools {
			tools = s
		}
	}
	if tools.Status != umbra.StagePartial || len(tools.Failures) != 1 || !strings.Contains(tools.Failures[0], "bat") {
		t.Fatalf("tools = %+v", tools)
	}
	if rec, _ := readApplied(state); !slices.Contains(rec.Tools, "bat") {
		t.Fatalf("bat dropped from the record: %+v", rec)
	}
}

func TestRerunUninstallsUntickedMiseTools(t *testing.T) {
	r := &flakyRunner{}
	eng, state := setupEngine(t, r)
	declareTools(t, "fd", "bat")
	writeRecord(t, state, applied{Tools: []string{"fd", "bat"}})
	m := minimal()
	m.Tools.Remove = []string{"bat"}
	rep, err := eng.Setup(m, umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	if got := unuseCalls(r.calls); !slices.Equal(got, []string{"mise unuse --global bat"}) {
		t.Fatalf("unuse calls = %v", got)
	}
	for _, s := range rep.Stages {
		if s.Name == umbra.StageTools && s.Counts["removed"] != 1 {
			t.Fatalf("tools counts = %v, want removed 1", s.Counts)
		}
	}
	rec, err := readApplied(state)
	if err != nil || slices.Contains(rec.Tools, "bat") || !slices.Contains(rec.Tools, "fd") || rec.Shell != umbra.ShellFish {
		t.Fatalf("record = %+v, %v", rec, err)
	}
	// A second run has nothing left to remove.
	r.calls = nil
	if _, err := eng.Setup(m, umbra.SetupOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	if got := unuseCalls(r.calls); len(got) != 0 {
		t.Fatalf("second run unused %v", got)
	}
}

func TestFirstRunRemovesNothingAndCorruptRecordIsAFirstRun(t *testing.T) {
	r := &flakyRunner{}
	eng, state := setupEngine(t, r)
	if err := os.MkdirAll(filepath.Join(state, "setup"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(appliedPath(state), []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	var warned bool
	emit := func(ev umbra.Event) { warned = warned || ev.Status == "warn" }
	if _, err := eng.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModePersonal}, emit); err != nil {
		t.Fatal(err)
	}
	if !warned || len(unuseCalls(r.calls)) != 0 {
		t.Fatalf("warned = %v, unuse = %v", warned, unuseCalls(r.calls))
	}
	if _, err := readApplied(state); err != nil {
		t.Fatalf("the record was not rewritten: %v", err)
	}
}

func TestDryRunWritesNoRecord(t *testing.T) {
	eng, state := setupEngine(t, &flakyRunner{})
	if _, err := eng.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModePersonal, DryRun: true}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(appliedPath(state)); !os.IsNotExist(err) {
		t.Fatalf("dry run wrote the record: %v", err)
	}
}

// twoShells runs setup for zsh over a user's own ~/.zshrc, then for fish.
func twoShells(t *testing.T) (eng umbra.Engine, r *flakyRunner, home, state string) {
	t.Helper()
	r = &flakyRunner{}
	eng, state = setupEngine(t, r)
	home = filepath.Join(filepath.Dir(state), "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, ".zshrc"), []byte("# mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if rep, err := eng.Setup(withShell(umbra.ShellZsh, nil), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil); err != nil || !rep.OK {
		t.Fatalf("zsh run: %+v, %v", rep, err)
	}
	if b, _ := os.ReadFile(filepath.Join(home, ".zshrc")); string(b) == "# mine\n" {
		t.Fatal("the zsh config was not deployed")
	}
	return eng, r, home, state
}

func TestRerunRestoresUntickedConfigs(t *testing.T) {
	eng, r, home, _ := twoShells(t)
	r.calls = nil
	rep, err := eng.Setup(withShell(umbra.ShellFish, nil), umbra.SetupOptions{}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("fish run: %+v, %v", rep, err)
	}
	if b, _ := os.ReadFile(filepath.Join(home, ".zshrc")); string(b) != "# mine\n" {
		t.Fatalf("~/.zshrc = %q, want the backup", b)
	}
	for _, c := range r.calls {
		if strings.Contains(c, "zsh") && (strings.Contains(c, "remove") || strings.Contains(c, "purge")) {
			t.Fatalf("zsh was uninstalled: %q", c)
		}
	}
	for _, s := range rep.Stages {
		if s.Name == umbra.StageConfig && s.Counts["restored"] != 1 {
			t.Fatalf("config counts = %v, want restored 1", s.Counts)
		}
	}
}

func TestRerunKeepsAnEditedConfig(t *testing.T) {
	eng, _, home, _ := twoShells(t)
	zshrc := filepath.Join(home, ".zshrc")
	if err := os.WriteFile(zshrc, []byte("# edited by hand\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := eng.Setup(withShell(umbra.ShellFish, nil), umbra.SetupOptions{}, nil)
	if err == nil || rep.OK {
		t.Fatalf("want a failed report, got %+v, %v", rep, err)
	}
	var cfg *umbra.StageResult
	for i := range rep.Stages {
		if rep.Stages[i].Name == umbra.StageConfig {
			cfg = &rep.Stages[i]
		}
	}
	if cfg == nil || cfg.Status != umbra.StagePartial || len(cfg.Failures) != 1 || !strings.Contains(cfg.Failures[0], zshrc) {
		t.Fatalf("config stage = %+v, want partial naming %s", cfg, zshrc)
	}
	if b, _ := os.ReadFile(zshrc); string(b) != "# edited by hand\n" {
		t.Fatalf("the edited file changed: %q", b)
	}
	// The fish config is deployed all the same.
	if _, err := os.Stat(filepath.Join(home, ".config", "fish", "conf.d", "umbra.fish")); err != nil {
		t.Fatalf("fish config: %v", err)
	}
}

func changes(p umbra.SetupPlan, stage umbra.StageName) []umbra.SetupChange {
	for _, s := range p.Stages {
		if s.Name == stage {
			return s.Changes
		}
	}
	return nil
}

func TestPlanSetupShowsAddsRemovesAndShellChange(t *testing.T) {
	eng, r, home, _ := twoShells(t)
	_ = r
	m := withShell(umbra.ShellFish, nil)
	m.Tools.Add = []string{"just"}
	plan, err := eng.PlanSetup(m, umbra.SetupOptions{})
	if err != nil {
		t.Fatal(err)
	}
	has := func(st umbra.StageName, kind, item string) bool {
		return slices.ContainsFunc(changes(plan, st), func(c umbra.SetupChange) bool { return c.Kind == kind && c.Item == item })
	}
	if !has(umbra.StageTools, "add", "just") {
		t.Errorf("tools = %+v, want + just", changes(plan, umbra.StageTools))
	}
	if !has(umbra.StageConfig, "remove", filepath.Join(home, ".zshrc")) {
		t.Errorf("config = %+v, want - ~/.zshrc", changes(plan, umbra.StageConfig))
	}
	sh := changes(plan, umbra.StageShell)
	if !slices.ContainsFunc(sh, func(c umbra.SetupChange) bool {
		return c.Kind == "change" && c.Item == "login shell" && c.Detail == "zsh -> fish"
	}) {
		t.Errorf("shell = %+v, want ~ login shell zsh -> fish", sh)
	}
	// Unticking a recorded tool shows as a remove.
	m.Tools.Remove = []string{"bat"}
	plan, err = eng.PlanSetup(m, umbra.SetupOptions{})
	if err != nil || !has(umbra.StageTools, "remove", "bat") {
		t.Errorf("tools = %+v, %v, want - bat", changes(plan, umbra.StageTools), err)
	}
}

func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	_ = filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err == nil && !d.IsDir() {
			b, _ := os.ReadFile(p)
			out[p] = string(b)
		}
		return nil
	})
	return out
}

func TestPlanSetupWritesNothing(t *testing.T) {
	eng, r, home, state := twoShells(t)
	before, homeBefore, calls := snapshot(t, state), snapshot(t, home), len(r.calls)
	if _, err := eng.PlanSetup(withShell(umbra.ShellFish, nil), umbra.SetupOptions{}); err != nil {
		t.Fatal(err)
	}
	if !maps_equal(before, snapshot(t, state)) || !maps_equal(homeBefore, snapshot(t, home)) {
		t.Fatal("PlanSetup changed the state or the home")
	}
	if len(r.calls) != calls {
		t.Fatalf("PlanSetup ran %v", r.calls[calls:])
	}
}

func maps_equal(a, b map[string]string) bool {
	if len(a) != len(b) {
		return false
	}
	for k, v := range a {
		if w, ok := b[k]; !ok || w != v {
			return false
		}
	}
	return true
}

func TestPlanSetupNeedsRootOnARerunWithTheSameShell(t *testing.T) {
	eng, _, _, _ := twoShells(t) // the recorded shell is zsh
	plan, err := eng.PlanSetup(withShell(umbra.ShellZsh, nil), umbra.SetupOptions{})
	if err != nil {
		t.Fatal(err)
	}
	if !plan.NeedsRoot {
		t.Fatalf("same shell: NeedsRoot = false; Setup still runs chsh as root")
	}
}

func TestValidUserNameIsTheManifestRule(t *testing.T) {
	for _, bad := range []string{"", "root", "ana-", "Bad Name", "1ana", strings.Repeat("a", 33)} {
		if err := ValidUserName(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
	for _, good := range []string{"ana", "ana_", "_svc", "a-b"} {
		if err := ValidUserName(good); err != nil {
			t.Errorf("%q: %v", good, err)
		}
	}
	if err := ValidUserName("root"); err == nil || strings.Contains(err.Error(), "user.name") == false {
		t.Errorf("message = %v", err)
	}
}

// replacedNeovim makes neovim the catalog's renamed tool: aqua:neovim/neovim, which replaces the
// older mise name "neovim".
func replacedNeovim(t *testing.T, eng umbra.Engine) {
	t.Helper()
	cat := eng.(*engine).bundle.Tools.Tools
	i := slices.IndexFunc(cat, func(s domain.ToolSpec) bool { return s.ID == "neovim" })
	if i < 0 {
		t.Fatal("no neovim in the catalog")
	}
	cat[i].MisePkg = "aqua:neovim/neovim"
	cat[i].MiseReplaces = []string{"neovim"}
}

func setupNeovim(eng umbra.Engine, opts umbra.SetupOptions, onEvent func(umbra.Event)) (umbra.SetupReport, error) {
	m := minimal()
	m.Tools.Add = []string{"neovim"}
	return eng.Setup(m, opts, onEvent)
}

func TestReplacedMiseNameIsRemovedAfterInstall(t *testing.T) {
	r := &flakyRunner{}
	eng, _ := setupEngine(t, r)
	replacedNeovim(t, eng)
	declareTools(t, "neovim")
	rep, err := setupNeovim(eng, umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	if got := unuseCalls(r.calls); !slices.Equal(got, []string{"mise unuse --global neovim"}) {
		t.Fatalf("unuse calls = %v", got)
	}
	var installAt, unuseAt = -1, -1
	for i, c := range r.calls {
		if strings.Contains(c, "aqua:neovim/neovim") {
			installAt = i
		}
		if strings.Contains(c, "unuse --global neovim") {
			unuseAt = i
		}
	}
	if installAt < 0 || unuseAt < installAt {
		t.Fatalf("install at %d, unuse at %d: %v", installAt, unuseAt, r.calls)
	}
}

func TestReplacedMiseNameStaysWhenInstallFails(t *testing.T) {
	r := &flakyRunner{failOnce: map[string]bool{"aqua:neovim/neovim": true}}
	eng, _ := setupEngine(t, r)
	replacedNeovim(t, eng)
	declareTools(t, "neovim")
	rep, _ := setupNeovim(eng, umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if rep.OK {
		t.Fatalf("setup succeeded although the neovim install failed: %+v", rep)
	}
	if got := unuseCalls(r.calls); len(got) != 0 {
		t.Fatalf("unused %v although the install failed", got)
	}
}

// configSetWrites models `mise config set --global tools.<key> <v>`: it appends the key to the
// global config.toml, as the real install does before the replace check.
type configSetWrites struct{ flakyRunner }

func (c *configSetWrites) Run(ctx context.Context, name string, args ...string) (string, error) {
	if len(args) >= 4 && args[0] == "config" && args[1] == "set" {
		key := strings.TrimPrefix(args[3], "tools.")
		path := filepath.Join(os.Getenv("MISE_CONFIG_DIR"), "config.toml")
		f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY|os.O_CREATE, 0o644)
		if err != nil {
			return "", err
		}
		_, _ = f.WriteString(key + " = \"latest\"\n")
		_ = f.Close()
	}
	return c.flakyRunner.Run(ctx, name, args...)
}

func TestReplacedMiseNameNotDeclaredIsSkipped(t *testing.T) {
	r := &configSetWrites{}
	tmp := t.TempDir()
	probe := ubuntu
	probe.user = true
	probe.env = map[string]string{"USER": "robert"}
	eng := newTestEngine(t, probe, r, tmp, filepath.Join(tmp, "state"))
	replacedNeovim(t, eng)
	declareTools(t, "fd")
	rep, err := setupNeovim(eng, umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	if got := unuseCalls(r.calls); len(got) != 0 {
		t.Fatalf("unused %v for a name that is not declared", got)
	}
	raw, _ := os.ReadFile(filepath.Join(os.Getenv("MISE_CONFIG_DIR"), "config.toml"))
	if !strings.Contains(string(raw), `"aqua:neovim/neovim"`) {
		t.Fatalf("the fake install did not write the new key: %s", raw)
	}
}

func TestReplacedMiseNameNotDeclaredDryRunIsSilent(t *testing.T) {
	r := &flakyRunner{}
	eng, _ := setupEngine(t, r)
	replacedNeovim(t, eng)
	declareTools(t, "aqua:neovim/neovim")
	var events []umbra.Event
	if _, err := setupNeovim(eng, umbra.SetupOptions{Mode: umbra.ModePersonal, DryRun: true}, func(ev umbra.Event) { events = append(events, ev) }); err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(events, func(ev umbra.Event) bool { return ev.ActionID == "replace:neovim" }) {
		t.Fatalf("replace events for an undeclared name: %+v", events)
	}
}

func TestReplacedMiseNameFailedUnuseIsAStageFailure(t *testing.T) {
	r := &unuseFails{}
	tmp := t.TempDir()
	state := filepath.Join(tmp, "state")
	probe := ubuntu
	probe.user = true
	probe.env = map[string]string{"USER": "robert"}
	eng := newTestEngine(t, probe, r, tmp, state)
	replacedNeovim(t, eng)
	declareTools(t, "neovim")
	rep, _ := setupNeovim(eng, umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	var tools umbra.StageResult
	for _, s := range rep.Stages {
		if s.Name == umbra.StageTools {
			tools = s
		}
	}
	if len(tools.Failures) != 1 || !strings.HasPrefix(tools.Failures[0], "replace neovim:") {
		t.Fatalf("tools = %+v", tools)
	}
}

func TestReplacedMiseNameDryRunCallsNothing(t *testing.T) {
	r := &flakyRunner{}
	eng, _ := setupEngine(t, r)
	replacedNeovim(t, eng)
	declareTools(t, "neovim")
	var events []umbra.Event
	if _, err := setupNeovim(eng, umbra.SetupOptions{Mode: umbra.ModePersonal, DryRun: true}, func(ev umbra.Event) { events = append(events, ev) }); err != nil {
		t.Fatal(err)
	}
	if got := unuseCalls(r.calls); len(got) != 0 {
		t.Fatalf("dry run unused %v", got)
	}
	if !slices.ContainsFunc(events, func(ev umbra.Event) bool { return ev.ActionID == "replace:neovim" && ev.Status == "dry-run" }) {
		t.Fatalf("no dry-run replace event: %+v", events)
	}
}

// TestReplacedMiseNameMigratesWhenToolIsAlreadyOnPath: the old `neovim` entry's shim puts nvim on
// PATH, so the planner calls the tool installed; the declared old name still makes it install the
// new package and unuse the old one.
func TestReplacedMiseNameMigratesWhenToolIsAlreadyOnPath(t *testing.T) {
	nvimOnPath := func(r *flakyRunner) umbra.Engine {
		tmp := t.TempDir()
		probe := ubuntu
		probe.user = true
		probe.env = map[string]string{"USER": "robert"}
		probe.bins = map[string]bool{"apt-get": true, "git": true, "mise": true, "nvim": true}
		eng := newTestEngine(t, probe, r, tmp, filepath.Join(tmp, "state"))
		replacedNeovim(t, eng)
		return eng
	}
	t.Run("declared old name migrates", func(t *testing.T) {
		r := &flakyRunner{}
		eng := nvimOnPath(r)
		declareTools(t, "neovim")
		rep, err := setupNeovim(eng, umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
		if err != nil || !rep.OK {
			t.Fatalf("setup: %+v, %v", rep, err)
		}
		installAt, unuseAt := -1, -1
		for i, c := range r.calls {
			if strings.Contains(c, "aqua:neovim/neovim") {
				installAt = i
			}
			if strings.Contains(c, "unuse --global neovim") {
				unuseAt = i
			}
		}
		if installAt < 0 || unuseAt < installAt {
			t.Fatalf("install at %d, unuse at %d: %v", installAt, unuseAt, r.calls)
		}
	})
	t.Run("no declared old name stays NoOp", func(t *testing.T) {
		r := &flakyRunner{}
		eng := nvimOnPath(r)
		declareTools(t, "fd")
		rep, err := setupNeovim(eng, umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
		if err != nil || !rep.OK {
			t.Fatalf("setup: %+v, %v", rep, err)
		}
		for _, c := range r.calls {
			if strings.Contains(c, "neovim") {
				t.Fatalf("touched neovim although nothing old is declared: %v", r.calls)
			}
		}
	})
}
