package wizard

import (
	"encoding/json"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/tui/internal/i18n"
)

var testCatalog = umbra.SetupCatalog{
	Profiles: []umbra.Profile{umbra.ProfileMinimal, umbra.ProfileDefault, umbra.ProfileFull},
	Shells:   []umbra.ShellName{umbra.ShellFish, umbra.ShellZsh, umbra.ShellBash},
	Tools: []umbra.CatalogTool{
		{ID: "fzf", Category: "search", Profiles: []umbra.Profile{"minimal", "default", "full"}, WorkSafe: true},
		{ID: "zellij", Category: "terminal", Profiles: []umbra.Profile{"default", "full"}, WorkSafe: true},
		{ID: "lazydocker", Category: "containers", Profiles: []umbra.Profile{"full"}, WorkSafe: false},
		{ID: "gh", Category: "prompt-shell", Profiles: []umbra.Profile{"minimal", "default", "full"}, WorkSafe: true, Login: true},
		{ID: "opencode", Category: "ai", Profiles: []umbra.Profile{"full"}, WorkSafe: false, Login: true},
		{ID: "claude", Category: "ai", Profiles: []umbra.Profile{"default", "full"}, WorkSafe: true, Login: true},
		{ID: "aider", Category: "ai", Profiles: []umbra.Profile{"full"}, WorkSafe: true},
	},
	AITools: []string{"opencode", "claude", "aider"},
}

func linuxEngine(root bool) *fakeEngine {
	return &fakeEngine{
		env:     umbra.Environment{OS: umbra.OSLinux, Target: umbra.TargetLinuxNative, IsRoot: root, PackageManager: "apt"},
		catalog: testCatalog,
	}
}

// drive feeds one message and runs the command it returns, feeding the result back (once per
// level), so a test sees the model as the program would.
func drive(m Model, msg tea.Msg) Model {
	tm, cmd := m.Update(msg)
	m = tm.(Model)
	for i := 0; cmd != nil && i < 4; i++ {
		out := cmd()
		if _, quit := out.(tea.QuitMsg); quit || out == nil {
			break
		}
		tm, cmd = m.Update(out)
		m = tm.(Model)
	}
	return m
}

func boot(t *testing.T, eng *fakeEngine) Model {
	t.Helper()
	m := New(Config{Engine: eng, Lang: i18n.EN})
	return drive(m, m.Init()())
}

func key(code rune) tea.KeyPressMsg { return tea.KeyPressMsg{Code: code} }

func typeText(m Model, s string) Model {
	for _, r := range s {
		m = drive(m, tea.KeyPressMsg{Code: r, Text: string(r)})
	}
	return m
}

func enter(m Model) Model { return drive(m, key(tea.KeyEnter)) }
func space(m Model) Model { return drive(m, tea.KeyPressMsg{Code: ' ', Text: " "}) }
func down(m Model, n int) Model {
	for range n {
		m = drive(m, key(tea.KeyDown))
	}
	return m
}

// until presses Enter until the screen is reached.
func until(t *testing.T, m Model, s Screen) Model {
	t.Helper()
	for i := 0; i < 20 && m.Screen() != s; i++ {
		m = enter(m)
	}
	if m.Screen() != s {
		t.Fatalf("never reached screen %v, stuck on %v\n%s", s, m.Screen(), m.View().Content)
	}
	return m
}

func TestFlowAsRootStartsWithUser(t *testing.T) {
	eng := linuxEngine(true)
	m := boot(t, eng)
	if m.Screen() != ScreenUser {
		t.Fatalf("root on Linux with no user: screen = %v, want the user screen", m.Screen())
	}
	m = typeText(m, "ana")
	m = enter(m)
	m = typeText(m, "s3cret-pw")
	m = enter(m)
	m = typeText(m, "s3cret-pw")
	m = enter(m)
	if m.Screen() != ScreenMode {
		t.Fatalf("after the user: screen = %v, want the Mode screen (no Mode is stored)", m.Screen())
	}
	if m.man.User == nil || m.man.User.Name != "ana" || !m.man.User.Create || m.sec.UserPassword != "s3cret-pw" {
		t.Fatalf("user = %+v, password set = %v", m.man.User, m.sec.UserPassword != "")
	}
	m = enter(m) // personal
	if m.Screen() != ScreenShell {
		t.Fatalf("after the Mode: screen = %v, want the shell screen", m.Screen())
	}
	if strings.Contains(m.View().Content, "s3cret-pw") {
		t.Fatal("a view shows the password")
	}
}

func TestFlowNotRootSkipsUser(t *testing.T) {
	m := boot(t, linuxEngine(false))
	if m.Screen() != ScreenMode {
		t.Fatalf("not root: screen = %v, want the Mode screen", m.Screen())
	}
	eng := linuxEngine(true)
	eng.manifest = umbra.SetupManifest{User: &umbra.SetupUser{Name: "ana", Create: true}}
	eng.hasManifest = true
	if m := boot(t, eng); m.Screen() != ScreenMode {
		t.Fatalf("manifest with a user: screen = %v, want no user screen", m.Screen())
	}
}

func TestFlowWithModeSkipsModeScreen(t *testing.T) {
	eng := linuxEngine(false)
	eng.mode = umbra.ModeWork
	m := boot(t, eng)
	if m.Screen() != ScreenShell || m.Selection().Mode != umbra.ModeWork {
		t.Fatalf("with a recorded Mode: screen=%v mode=%q; want the shell screen and work", m.Screen(), m.Selection().Mode)
	}
	if strings.Contains(string(mustJSON(m.finalManifest())), "work") {
		t.Fatal("the manifest holds the Mode")
	}
}

func mustJSON(v any) []byte {
	raw, _ := json.Marshal(v)
	return raw
}

func TestPasswordsMustMatch(t *testing.T) {
	m := boot(t, linuxEngine(true))
	m = enter(typeText(m, "ana"))
	m = enter(typeText(m, "one"))
	m = enter(typeText(m, "two"))
	if m.Screen() != ScreenUser || m.man.User != nil || m.sec.UserPassword != "" {
		t.Fatalf("mismatching passwords moved on: screen=%v user=%+v", m.Screen(), m.man.User)
	}
	if !strings.Contains(m.View().Content, "do not match") {
		t.Fatalf("no mismatch message:\n%s", m.View().Content)
	}
	// The typo can be in either one: both are typed again, from the first.
	if m.field != 1 || m.inputs.pw != "" || m.inputs.confirm != "" {
		t.Fatalf("after a mismatch: field=%d inputs=%+v, want the empty password field", m.field, m.inputs)
	}
	m = enter(typeText(m, "one"))
	m = enter(typeText(m, "one"))
	if m.Screen() != ScreenMode || m.sec.UserPassword != "one" {
		t.Fatalf("matching passwords: screen=%v", m.Screen())
	}
}

func TestUserFieldsStepBack(t *testing.T) {
	shiftTab := tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	for name, back := range map[string]tea.KeyPressMsg{"shift+tab": shiftTab, "up": key(tea.KeyUp), "esc": key(tea.KeyEscape)} {
		m := boot(t, linuxEngine(true))
		m = enter(typeText(m, "ana"))
		m = enter(typeText(m, "one"))
		m = drive(typeText(m, "tw"), back)
		if m.field != 1 || m.inputs.pw != "one" || m.inputs.confirm != "" {
			t.Fatalf("%s from confirm: field=%d inputs=%+v", name, m.field, m.inputs)
		}
		m = drive(m, back)
		if m.field != 0 || m.inputs.name != "ana" {
			t.Fatalf("%s from password: field=%d inputs=%+v", name, m.field, m.inputs)
		}
		if m = drive(m, back); m.Screen() != ScreenUser || m.field != 0 {
			t.Fatalf("%s on the first field of the first screen: screen=%v field=%d", name, m.Screen(), m.field)
		}
	}

	// Only the password is asked: it is the first field, and Esc on it leaves to GitHub.
	m := enter(until(t, boot(t, rootRerun()), ScreenGH))
	m = drive(enter(typeText(m, "pw")), shiftTab)
	if m = drive(m, shiftTab); m.field != 1 {
		t.Fatalf("stepped back to a name that is not editable: field=%d", m.field)
	}
	if m = drive(m, key(tea.KeyEscape)); m.Screen() != ScreenGH {
		t.Fatalf("esc on the first editable field: screen=%v, want GitHub", m.Screen())
	}
}

// TestOneEnterStartsTheRun presses Enter on the review before the plan is there: the run starts
// on its own when it arrives, and after the password when it needs one.
func TestOneEnterStartsTheRun(t *testing.T) {
	step := func(m Model, msg tea.Msg) (Model, tea.Cmd) {
		tm, cmd := m.Update(msg)
		return tm.(Model), cmd
	}
	atReview := func(eng *fakeEngine) (Model, tea.Cmd) {
		m, plan := step(until(t, boot(t, eng), ScreenGH), key(tea.KeyEnter))
		if m.Screen() != ScreenReview || !m.planning {
			t.Fatalf("screen=%v planning=%v", m.Screen(), m.planning)
		}
		return m, plan
	}

	for _, dry := range []bool{false, true} {
		eng := linuxEngine(false)
		eng.env.SudoCached = true
		m, plan := atReview(eng)
		if dry {
			m, _ = step(m, key(tea.KeyRight))
		}
		m, cmd := step(m, key(tea.KeyEnter))
		if cmd != nil || !m.startQueued || !strings.Contains(m.View().Content, "Preparing plan") {
			t.Fatalf("Enter while planning: queued=%v\n%s", m.startQueued, m.View().Content)
		}
		m, save := step(m, plan())
		if save == nil || !m.saving {
			t.Fatal("the plan arrived and the run did not start")
		}
		if _, again := step(m, key(tea.KeyEnter)); again != nil {
			t.Fatal("Enter while saving saved again")
		}
		if m = drive(m, save()); m.Screen() != ScreenRunning || eng.saves != 1 || m.dryRun != dry {
			t.Fatalf("screen=%v saves=%d dry=%v", m.Screen(), eng.saves, m.dryRun)
		}
	}

	for name, c := range map[string]struct {
		eng    *fakeEngine
		screen Screen
		times  int
	}{
		"sudo": {func() *fakeEngine {
			e := linuxEngine(false)
			e.setupPlan = umbra.SetupPlan{NeedsRoot: true}
			return e
		}(), ScreenSudo, 1},
		"new user": {rootRerun(), ScreenUser, 2},
	} {
		m, plan := atReview(c.eng)
		m, _ = step(m, key(tea.KeyEnter))
		if m, _ = step(m, plan()); m.Screen() != c.screen {
			t.Fatalf("%s: screen=%v, want the password", name, m.Screen())
		}
		for range c.times {
			m = enter(typeText(m, "pw-1"))
		}
		if m.Screen() != ScreenRunning || c.eng.saves != 1 {
			t.Fatalf("%s: after the password: screen=%v saves=%d", name, m.Screen(), c.eng.saves)
		}
	}

	// Leaving the review takes the request back, and the plan of the first visit is not the second's.
	m, stale := atReview(linuxEngine(false))
	m, _ = step(m, key(tea.KeyEnter))
	m, _ = step(m, key(tea.KeyEscape))
	m, _ = step(m, key(tea.KeyEnter))
	if m, cmd := step(m, stale()); cmd != nil || !m.planning || m.startQueued {
		t.Fatalf("an old plan was taken: planning=%v queued=%v", m.planning, m.startQueued)
	}
}

func TestPromptFromWindowsIsNotAskedAgain(t *testing.T) {
	boot := func(cfg Config) Model {
		cfg.Engine, cfg.Lang = linuxEngine(true), i18n.EN
		m := New(cfg)
		return drive(m, m.Init()())
	}
	m := boot(Config{FromWindows: true, Theme: umbra.ThemeVoid, Prompt: umbra.PromptZen, DistroName: "umbra-arch"})
	if slices.Contains(m.flow(), ScreenPrompt) || slices.Contains(m.flow(), ScreenTheme) {
		t.Fatalf("flow = %v", m.flow())
	}
	tm, _ := m.Update(tea.WindowSizeMsg{Width: 100, Height: 30})
	if v := plainText(tm.(Model).View().Content); !strings.Contains(v, "prompt     zen") {
		t.Fatalf("the prompt is not among what came from Windows:\n%s", v)
	}
	if got := m.finalManifest().Prompt; got != umbra.PromptZen {
		t.Fatalf("manifest prompt = %q", got)
	}
	m.screen = ScreenReview
	if v := m.View().Content; !strings.Contains(v, "Prompt: zen") {
		t.Fatalf("the review does not show the prompt:\n%s", v)
	}
	// Asked when Windows did not say, or when --prompt is a plain Linux run's preselection.
	for _, cfg := range []Config{{FromWindows: true, Theme: umbra.ThemeVoid}, {Prompt: umbra.PromptZen}} {
		if m := boot(cfg); !slices.Contains(m.flow(), ScreenPrompt) {
			t.Fatalf("%+v: flow = %v", cfg, m.flow())
		}
	}
}

func TestUserNameIsValidated(t *testing.T) {
	m := boot(t, linuxEngine(true))
	m = enter(typeText(m, "Bad Name"))
	if m.field != 0 || !strings.Contains(m.View().Content, "must match") {
		t.Fatalf("an invalid name was accepted:\n%s", m.View().Content)
	}
}

func TestToolsScreenWritesDeltasNotTheProfile(t *testing.T) {
	m := boot(t, linuxEngine(false))
	m = until(t, m, ScreenTools)
	m = down(m, 3) // search, fzf, terminal, zellij
	m = space(m)
	m = enter(m)
	if !slices.Equal(m.man.Tools.Remove, []string{"zellij"}) || m.man.Tools.Add != nil {
		t.Fatalf("tools = %+v, want Remove [zellij] and no Add", m.man.Tools)
	}
	if m.man.Profile != umbra.ProfileDefault {
		t.Fatalf("profile = %q", m.man.Profile)
	}
}

func TestToolsTickedOutsideTheProfileAreAdds(t *testing.T) {
	m := boot(t, linuxEngine(false))
	m = until(t, m, ScreenTools)
	m = space(down(m, 5)) // containers -> lazydocker (full-only)
	m = enter(m)
	if !slices.Equal(m.man.Tools.Add, []string{"lazydocker"}) || m.man.Tools.Remove != nil {
		t.Fatalf("tools = %+v, want Add [lazydocker]", m.man.Tools)
	}
}

func TestWorkModeHidesNonWorkSafeTools(t *testing.T) {
	eng := linuxEngine(false)
	eng.mode = umbra.ModeWork
	m := boot(t, eng)
	m = until(t, m, ScreenTools)
	v := m.View().Content
	if !strings.Contains(v, "locked · work mode") || !strings.Contains(v, "zellij") {
		t.Fatalf("work Mode tools screen should lock non-work-safe tools:\n%s", v)
	}
	// Attempting to toggle locked lazydocker must not add it.
	m = space(down(m, 5))
	m = enter(m)
	if slices.Contains(m.man.Tools.Add, "lazydocker") {
		t.Fatalf("locked tool lazydocker was toggled on in work mode: %+v", m.man.Tools)
	}
	m = until(t, m, ScreenAITools)
	v = m.View().Content
	if strings.Contains(v, "opencode") || !strings.Contains(v, "claude") {
		t.Fatalf("work Mode AI screen shows opencode:\n%s", v)
	}
	m = enter(m)
	for _, id := range m.man.AI.Tools {
		if id == "opencode" {
			t.Fatal("opencode in the AI tools")
		}
	}
	// In personal Mode opencode is offered.
	p := until(t, boot(t, linuxEngine(false)), ScreenAITools)
	if !strings.Contains(p.View().Content, "opencode") {
		t.Fatal("personal Mode hides opencode")
	}
}

func TestAIToolsAddLoginsOnlyForToolsWithALogin(t *testing.T) {
	m := boot(t, linuxEngine(false))
	m = until(t, m, ScreenAITools)
	// default profile: claude is ticked. Tick aider (no login) and opencode (login).
	m = space(down(m, 0)) // opencode
	m = space(down(m, 2)) // aider
	m = enter(m)
	if !slices.Equal(m.man.AI.Tools, []string{"opencode", "claude", "aider"}) {
		t.Fatalf("ai tools = %v", m.man.AI.Tools)
	}
	if !slices.Equal(m.man.Logins, []string{"opencode", "claude"}) {
		t.Fatalf("logins = %v, want only the ones with a login (gh comes later)", m.man.Logins)
	}
	m = until(t, m, ScreenGH) // gh defaults to yes
	m = enter(m)
	if !slices.Equal(m.man.Logins, []string{"gh", "opencode", "claude"}) {
		t.Fatalf("logins = %v", m.man.Logins)
	}
}

func TestGHToggleRemovesTheLogin(t *testing.T) {
	m := boot(t, linuxEngine(false))
	m = until(t, m, ScreenGH)
	m = space(m)
	m = enter(m)
	if slices.Contains(m.man.Logins, "gh") {
		t.Fatalf("logins = %v, gh was switched off", m.man.Logins)
	}
}

func TestSourcesAcceptTheEngineFormsAndRefuseTheRest(t *testing.T) {
	m := boot(t, linuxEngine(false))
	m = until(t, m, ScreenAISources)
	for _, bad := range []string{"http://insecure.example/a.md", "gist:", "gist:a/b", "repo:owner/repo", "repo:o/r/", "https://"} {
		m = typeText(m, bad)
		m = enter(m)
		if len(m.man.AI.MDSources) != 0 || !strings.Contains(m.View().Content, "Not a valid source") || m.screen != ScreenAISources {
			t.Fatalf("%q was accepted: %+v", bad, m.man.AI.MDSources)
		}
		for range bad {
			m = drive(m, key(tea.KeyBackspace))
		}
	}
	for _, good := range []string{"https://example.com/a.md", "~/notes/AGENTS.md", "gist:abc123", "repo:me/rules/docs/a.md"} {
		m = enter(typeText(m, good))
	}
	m = drive(m, key(tea.KeyTab)) // opencode for the next one
	m = enter(typeText(m, "/etc/opencode.md"))
	want := []umbra.MDSource{
		{Source: "https://example.com/a.md", Agent: "claude"},
		{Source: "~/notes/AGENTS.md", Agent: "claude"},
		{Source: "gist:abc123", Agent: "claude"},
		{Source: "repo:me/rules/docs/a.md", Agent: "claude"},
		{Source: "/etc/opencode.md", Agent: "opencode"},
	}
	if !reflect.DeepEqual(m.man.AI.MDSources, want) {
		t.Fatalf("sources = %+v", m.man.AI.MDSources)
	}
	m = enter(m) // an empty line continues
	if m.Screen() != ScreenAgents {
		t.Fatalf("screen = %v, want agents", m.Screen())
	}
}

func TestAgentsCredentialsSkippable(t *testing.T) {
	m := boot(t, linuxEngine(false))
	m = until(t, m, ScreenAgents)
	m = space(m) // orchestrator on
	m = enter(m)
	if !m.man.Agents.Orchestrator {
		t.Fatal("the orchestrator was not switched on")
	}
	m = enter(m) // JIRA email left empty
	m = enter(m) // JIRA token left empty
	if m.Screen() != ScreenGH || m.sec.JiraToken != "" || m.sec.JiraEmail != "" {
		t.Fatalf("skipped credentials: screen=%v secrets=%+v", m.Screen(), m.sec)
	}
	if raw := string(mustJSON(m.man)); strings.Contains(strings.ToLower(raw), "token") || strings.Contains(strings.ToLower(raw), "jira") {
		t.Fatalf("the manifest has a credential field: %s", raw)
	}
}

func TestAgentsLaterAsksNothingMore(t *testing.T) {
	m := until(t, boot(t, linuxEngine(false)), ScreenAgents)
	m = enter(drive(m, key(tea.KeyUp)))
	if m.Screen() != ScreenGH || m.man.Agents != (umbra.SetupAgents{Orchestrator: true, Later: true}) {
		t.Fatalf("screen=%v agents=%+v", m.Screen(), m.man.Agents)
	}
	// Coming back shows the choice, and another one replaces it.
	m = drive(m, key(tea.KeyEscape))
	if m.cur != agentsLater {
		t.Fatalf("cursor = %d, want the choice made", m.cur)
	}
	m = enter(drive(m, key(tea.KeyUp)))
	if m.field != 1 || m.man.Agents != (umbra.SetupAgents{Orchestrator: true}) {
		t.Fatalf("field=%d agents=%+v", m.field, m.man.Agents)
	}
	if m = drive(m, key(tea.KeyEscape)); m.Screen() != ScreenAgents || m.field != 0 {
		t.Fatalf("esc on the email: screen=%v field=%d", m.Screen(), m.field)
	}
}

func TestAgentsOffAsksNoCredentials(t *testing.T) {
	m := boot(t, linuxEngine(false))
	m = until(t, m, ScreenAgents)
	m = enter(m)
	if m.Screen() != ScreenGH || m.man.Agents.Orchestrator {
		t.Fatalf("screen=%v orchestrator=%v", m.Screen(), m.man.Agents.Orchestrator)
	}
}

func TestRerunPreloadsManifestAndReviewShowsDiff(t *testing.T) {
	eng := linuxEngine(false)
	eng.mode = umbra.ModePersonal
	eng.env.SudoCached = true
	eng.hasManifest = true
	eng.manifest = umbra.SetupManifest{
		Version: 2, Theme: umbra.ThemeLux, Profile: umbra.ProfileFull,
		Tools:  umbra.ToolDelta{Remove: []string{"zellij"}},
		Shell:  umbra.SetupShell{Name: umbra.ShellZsh},
		AI:     umbra.SetupAI{Tools: []string{"aider"}, MDSources: []umbra.MDSource{{Source: "gist:abc", Agent: "claude"}}},
		Agents: umbra.SetupAgents{Orchestrator: true},
		Logins: []string{"gh"},
	}
	eng.setupPlan = umbra.SetupPlan{Stages: []umbra.StagePlan{
		{Name: umbra.StageTools, Changes: []umbra.SetupChange{{Kind: "add", Item: "fzf"}, {Kind: "remove", Item: "zellij"}}},
		{Name: umbra.StageShell, Changes: []umbra.SetupChange{{Kind: "change", Item: "login shell", Detail: "fish -> zsh"}}},
	}}
	m := boot(t, eng)
	if m.Selection().Theme != umbra.ThemeLux || m.man.Shell.Name != umbra.ShellZsh || m.cur != 1 {
		t.Fatalf("not preloaded: theme=%q shell=%q cursor=%d", m.Selection().Theme, m.man.Shell.Name, m.cur)
	}
	m = until(t, m, ScreenTools)
	v := plainText(m.View().Content)
	if !strings.Contains(v, "[ ] zellij") || !strings.Contains(v, "[■] fzf") || !strings.Contains(v, "[■] lazydocker") {
		t.Fatalf("tools not preloaded (full profile minus zellij):\n%s", v)
	}
	m = until(t, m, ScreenAITools)
	if v := m.View().Content; !strings.Contains(v, "[x] aider") || !strings.Contains(v, "[ ] claude") {
		t.Fatalf("AI tools not preloaded:\n%s", v)
	}
	m = until(t, m, ScreenReview)
	v = m.View().Content
	for _, want := range []string{"+ fzf", "- zellij", "~ login shell"} {
		if !strings.Contains(v, want) {
			t.Fatalf("review lacks %q:\n%s", want, v)
		}
	}
	if eng.planned.Profile != umbra.ProfileFull || eng.planned.Theme != umbra.ThemeLux {
		t.Fatalf("PlanSetup got %+v", eng.planned)
	}
}

func TestFirstRunReviewShowsASummary(t *testing.T) {
	eng := linuxEngine(false)
	m := until(t, boot(t, eng), ScreenReview)
	v := m.View().Content
	if !strings.Contains(v, "Profile default") || strings.Contains(v, "+ ") {
		t.Fatalf("first run review:\n%s", v)
	}
}

func TestSudoScreenOnlyWhenTheNonRootPlanNeedsRoot(t *testing.T) {
	base := umbra.SetupPlan{NeedsRoot: true, Stages: []umbra.StagePlan{{Name: umbra.StageBase, Changes: []umbra.SetupChange{{Kind: "add", Item: "git"}}}}}
	emptyButRoot := umbra.SetupPlan{NeedsRoot: true} // a re-run with the same login shell: Setup still needs root
	toolsOnly := umbra.SetupPlan{Stages: []umbra.StagePlan{{Name: umbra.StageTools, Changes: []umbra.SetupChange{{Kind: "add", Item: "fzf"}}}}}
	cases := []struct {
		name   string
		mut    func(*fakeEngine)
		plan   umbra.SetupPlan
		screen Screen
	}{
		{"needs root, no sudo cache", func(*fakeEngine) {}, base, ScreenSudo},
		{"sudo cached", func(f *fakeEngine) { f.env.SudoCached = true }, base, ScreenReview},
		{"already root", func(f *fakeEngine) {
			f.env.IsRoot = true
			f.manifest.User = &umbra.SetupUser{Name: "a"}
			f.hasManifest = true
		}, base, ScreenReview},
		{"needs root with an empty plan", func(*fakeEngine) {}, emptyButRoot, ScreenSudo},
		{"nothing needs root", func(*fakeEngine) {}, toolsOnly, ScreenReview},
		{"macOS", func(f *fakeEngine) { f.env.OS = umbra.OSDarwin }, base, ScreenReview},
	}
	for _, c := range cases {
		eng := linuxEngine(false)
		c.mut(eng)
		eng.setupPlan = c.plan
		m := until(t, boot(t, eng), ScreenGH)
		m = enter(m)
		if m.Screen() != c.screen {
			t.Errorf("%s: screen = %v, want %v", c.name, m.Screen(), c.screen)
		}
	}
}

func TestSudoPasswordIsMaskedAndRequired(t *testing.T) {
	eng := linuxEngine(false)
	eng.setupPlan = umbra.SetupPlan{NeedsRoot: true, Stages: []umbra.StagePlan{{Name: umbra.StageBase, Changes: []umbra.SetupChange{{Kind: "add", Item: "git"}}}}}
	m := enter(until(t, boot(t, eng), ScreenGH))
	m = enter(m)
	if m.Screen() != ScreenSudo || !strings.Contains(m.View().Content, "Enter the sudo password") {
		t.Fatalf("an empty sudo password moved on: %v", m.Screen())
	}
	m = typeText(m, "hunter2")
	if strings.Contains(m.View().Content, "hunter2") {
		t.Fatal("the sudo password is on screen")
	}
	m = enter(m)
	if m.Screen() != ScreenReview || m.sec.SudoPassword != "hunter2" {
		t.Fatalf("screen=%v", m.Screen())
	}
	if strings.Contains(m.View().Content, "hunter2") {
		t.Fatal("the review shows the sudo password")
	}
}

func TestReviewSavesManifestWithoutSecrets(t *testing.T) {
	secrets := []string{"user-pw-8271", "jira-tok-5530", "me@corp.example", "sudo-pw-1934"}
	for _, root := range []bool{true, false} {
		eng := linuxEngine(root)
		if !root {
			eng.setupPlan = umbra.SetupPlan{NeedsRoot: true, Stages: []umbra.StagePlan{{Name: umbra.StageBase, Changes: []umbra.SetupChange{{Kind: "add", Item: "git"}}}}}
		}
		m := boot(t, eng)
		if root {
			m = enter(typeText(m, "ana"))
			m = enter(typeText(m, secrets[0]))
			m = enter(typeText(m, secrets[0]))
		}
		m = until(t, m, ScreenAgents)
		m = enter(space(m))
		m = enter(typeText(m, secrets[2]))
		m = enter(typeText(m, secrets[1]))
		if strings.Contains(m.View().Content, secrets[1]) {
			t.Fatal("the JIRA token is shown")
		}
		m = enter(m) // gh -> sudo or review
		if !root {
			m = enter(typeText(m, secrets[3]))
		}
		if m.Screen() != ScreenReview {
			t.Fatalf("root=%v: screen = %v", root, m.Screen())
		}
		m = enter(m)
		if m.Screen() != ScreenRunning || eng.saves != 1 {
			t.Fatalf("root=%v: screen=%v saves=%d", root, m.Screen(), eng.saves)
		}
		for _, s := range secrets {
			if strings.Contains(string(eng.saved), s) {
				t.Fatalf("root=%v: the saved manifest holds %q: %s", root, s, eng.saved)
			}
			if strings.Contains(m.View().Content, s) {
				t.Fatalf("root=%v: a view shows %q", root, s)
			}
		}
		var back umbra.SetupManifest
		if err := json.Unmarshal(eng.saved, &back); err != nil || back.Version != umbra.SetupManifestVersion || !back.Agents.Orchestrator {
			t.Fatalf("saved manifest = %s (%v)", eng.saved, err)
		}
		if root && (m.sec.UserPassword != secrets[0] || m.sec.JiraToken != secrets[1] || m.sec.JiraEmail != secrets[2]) {
			t.Fatalf("the model lost its secrets: %+v", m.sec)
		}
		if !root && m.sec.SudoPassword != secrets[3] {
			t.Fatal("the model lost the sudo password")
		}
	}
}

func TestEscGoesBack(t *testing.T) {
	m := until(t, boot(t, linuxEngine(false)), ScreenProfile)
	m = drive(m, key(tea.KeyEscape))
	if m.Screen() != ScreenShell {
		t.Fatalf("esc from profile: %v", m.Screen())
	}
}

func TestSpanishStrings(t *testing.T) {
	en, es := reflect.ValueOf(i18n.For(i18n.EN)), reflect.ValueOf(i18n.For(i18n.ES))
	for i := 0; i < en.NumField(); i++ {
		name := en.Type().Field(i).Name
		if en.Field(i).String() == "" || es.Field(i).String() == "" {
			t.Errorf("%s is empty in a language", name)
		}
		if name != "Tagline" && name != "No" && name != "PersonalLabel" && name != "WorkLabel" && en.Field(i).String() == es.Field(i).String() {
			t.Errorf("%s is not translated", name)
		}
	}
	m := New(Config{Lang: i18n.ES})
	m.screen = ScreenSudo
	if !strings.Contains(m.View().Content, "Contraseña de sudo") {
		t.Fatal("the sudo screen is not Spanish")
	}
}

func TestUserNameUsesTheEnginesRule(t *testing.T) {
	for _, bad := range []string{"root", "ana-", "Bad Name"} {
		m := enter(typeText(boot(t, linuxEngine(true)), bad))
		if m.Screen() != ScreenUser || m.field != 0 || !strings.Contains(m.View().Content, "must match") {
			t.Errorf("%q was accepted", bad)
		}
	}
	m := enter(typeText(boot(t, linuxEngine(true)), "ana_"))
	if m.field != 1 {
		t.Fatal("ana_ was refused")
	}
}

func walkBackTo(t *testing.T, m Model, s Screen) Model {
	t.Helper()
	for i := 0; i < 20 && m.Screen() != s; i++ {
		m = drive(m, key(tea.KeyEscape))
	}
	if m.Screen() != s {
		t.Fatalf("esc never reached %v", s)
	}
	return m
}

func TestInputsDoNotLeakBetweenScreens(t *testing.T) {
	// The user name does not prefill the sources field.
	m := boot(t, linuxEngine(true))
	m = enter(typeText(m, "ana"))
	m = enter(typeText(m, "user-pw-1"))
	m = enter(typeText(m, "user-pw-1"))
	m = until(t, m, ScreenAISources)
	if m.inputs.src != "" || strings.Contains(m.View().Content, "ana") {
		t.Fatalf("sources input = %q", m.inputs.src)
	}
	if m = enter(m); len(m.man.AI.MDSources) != 0 {
		t.Fatalf("Enter added %+v as a source", m.man.AI.MDSources)
	}
	for _, s := range []string{"user-pw-1"} {
		if strings.Contains(m.View().Content, s) {
			t.Fatalf("a view shows %q", s)
		}
	}

	// A sudo password typed and abandoned with Esc shows nowhere on the way back.
	eng := linuxEngine(false)
	eng.setupPlan = umbra.SetupPlan{NeedsRoot: true}
	m = enter(until(t, boot(t, eng), ScreenGH))
	if m.Screen() != ScreenSudo {
		t.Fatalf("screen = %v", m.Screen())
	}
	m = typeText(m, "sudo-pw-77")
	m = walkBackTo(t, m, ScreenAISources)
	if v := m.View().Content; strings.Contains(v, "sudo-pw-77") || m.inputs.src != "" {
		t.Fatalf("the abandoned sudo password is on the sources screen:\n%s", v)
	}
	m = until(t, m, ScreenSudo)
	if m.inputs.sudo != "" {
		t.Fatal("the sudo field kept the abandoned password")
	}
}

func TestReviewShowsTheModeAndDryRun(t *testing.T) {
	eng := linuxEngine(false)
	eng.mode = umbra.ModeWork
	m := until(t, boot(t, eng), ScreenReview)
	v := m.View().Content
	if !strings.Contains(v, "Mode: work") || !strings.Contains(v, "umbra mode set personal|work") || !strings.Contains(v, "Dry run: no") {
		t.Fatalf("review:\n%s", v)
	}
	m = drive(m, press('d', "d"))
	if !strings.Contains(m.View().Content, "Dry run: yes") {
		t.Fatal("d does not show the dry run")
	}
	// Not locked: the Mode is shown without the hint.
	m = until(t, boot(t, linuxEngine(false)), ScreenReview)
	if v := m.View().Content; !strings.Contains(v, "Mode: personal") || strings.Contains(v, "umbra mode set") {
		t.Fatalf("review:\n%s", v)
	}
}

func TestWorkRerunKeepsTheIdsTheModeHides(t *testing.T) {
	eng := linuxEngine(false)
	eng.mode = umbra.ModeWork
	eng.hasManifest = true
	eng.manifest = umbra.SetupManifest{
		Version: 2, Profile: umbra.ProfileDefault, Shell: umbra.SetupShell{Name: umbra.ShellFish},
		Tools: umbra.ToolDelta{Add: []string{"lazydocker"}},
		AI:    umbra.SetupAI{Tools: []string{"opencode", "claude"}},
	}
	m := until(t, boot(t, eng), ScreenReview)
	if !slices.Equal(m.man.Tools.Add, []string{"lazydocker"}) {
		t.Fatalf("tools = %+v, the hidden add was dropped", m.man.Tools)
	}
	if !slices.Equal(m.man.AI.Tools, []string{"claude", "opencode"}) && !slices.Equal(m.man.AI.Tools, []string{"opencode", "claude"}) {
		t.Fatalf("ai tools = %v, the hidden opencode was dropped", m.man.AI.Tools)
	}
	if slices.Contains(m.man.Logins, "opencode") {
		t.Fatalf("logins = %v: a hidden tool must not get a new login", m.man.Logins)
	}
}

func TestEveryStringIsUsed(t *testing.T) {
	src := ""
	for _, f := range []string{"wizard.go", "specs.go", "screens.go", "screens_input.go", "screens_review.go", "screens_redesign.go", "chrome.go", "run.go"} {
		b, err := os.ReadFile(f)
		if err != nil {
			t.Fatal(err)
		}
		src += string(b)
	}
	ty := reflect.TypeOf(i18n.Strings{})
	for i := 0; i < ty.NumField(); i++ {
		if n := ty.Field(i).Name; !strings.Contains(src, "tr."+n) {
			t.Errorf("i18n string %s is never used", n)
		}
	}
}

// rootRerun is root re-running with a saved manifest that names ana, whom the system does not
// have yet: the plan says the run creates her.
func rootRerun() *fakeEngine {
	eng := linuxEngine(true)
	eng.mode = umbra.ModePersonal
	eng.manifest = umbra.SetupManifest{User: &umbra.SetupUser{Name: "ana", Create: true}}
	eng.hasManifest = true
	eng.setupPlan = umbra.SetupPlan{NewUser: true}
	return eng
}

func TestRootRerunAsksThePasswordOfAUserThatDoesNotExistYet(t *testing.T) {
	m := enter(until(t, boot(t, rootRerun()), ScreenGH))
	if m.Screen() != ScreenUser || m.field != 1 {
		t.Fatalf("screen=%v field=%d, want the user screen's password field", m.Screen(), m.field)
	}
	if !strings.Contains(m.View().Content, "ana") {
		t.Fatalf("the screen does not name the user:\n%s", m.View().Content)
	}
	m = enter(typeText(m, "pw-4410"))
	m = enter(typeText(m, "pw-4410"))
	if m.Screen() != ScreenReview || m.sec.UserPassword != "pw-4410" {
		t.Fatalf("screen=%v, password set=%v", m.Screen(), m.sec.UserPassword != "")
	}
	if u := m.finalManifest().User; u == nil || u.Name != "ana" || !u.Create {
		t.Fatalf("user = %+v", u)
	}

	// The user exists: nothing to ask.
	eng := rootRerun()
	eng.setupPlan.NewUser = false
	if m := enter(until(t, boot(t, eng), ScreenGH)); m.Screen() != ScreenReview {
		t.Fatalf("existing user: screen = %v, want the review", m.Screen())
	}
}

func TestTurningDryRunOffAtTheReviewAsksWhatTheRunNeeds(t *testing.T) {
	needsRoot := umbra.SetupPlan{NeedsRoot: true}
	for _, c := range []struct {
		name   string
		eng    *fakeEngine
		screen Screen
	}{
		{"sudo", func() *fakeEngine { e := linuxEngine(false); e.setupPlan = needsRoot; return e }(), ScreenSudo},
		{"new user's password", rootRerun(), ScreenUser},
	} {
		m := New(Config{Engine: c.eng, Lang: i18n.EN, DryRun: true})
		m = drive(m, m.Init()())
		m = enter(until(t, m, ScreenGH))
		if m.Screen() != ScreenReview {
			t.Fatalf("%s: a dry run asked: screen = %v", c.name, m.Screen())
		}
		m = drive(m, press('d', "d"))
		if m.dryRun || m.Screen() != c.screen {
			t.Errorf("%s: dry run off: dry=%v screen=%v, want %v", c.name, m.dryRun, m.Screen(), c.screen)
		}
	}
}

func TestAMultiLinePasswordIsRefused(t *testing.T) {
	m := enter(typeText(boot(t, linuxEngine(true)), "ana"))
	m = drive(m, tea.KeyPressMsg{Text: "a\nb"})
	if m.inputs.pw != "" {
		t.Fatalf("typed a line break into the password: %q", m.inputs.pw)
	}
	m.inputs.pw = "first\nsecond" // however it got there
	m = enter(m)
	if m.field != 1 || !strings.Contains(m.View().Content, "one line") {
		t.Fatalf("a multi-line password moved on: field=%d\n%s", m.field, m.View().Content)
	}
}
