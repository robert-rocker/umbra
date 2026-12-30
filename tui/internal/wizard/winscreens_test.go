package wizard

// The Windows screens. The file name avoids the _windows suffix: these tests run on every OS.

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/tui/internal/i18n"
)

// winEngine is a Windows host: WSL on or off, and the three families with none installed.
func winEngine(wslOn bool) *fakeEngine {
	return &fakeEngine{
		env: umbra.Environment{OS: umbra.OSWindows, Target: umbra.TargetWindows, Arch: "amd64"},
		winState: umbra.WindowsState{
			WSLEnabled: wslOn,
			Theme:      umbra.ThemeUmbra,
			Distros: []umbra.DistroOption{
				{Family: "ubuntu", Label: "Ubuntu LTS", Online: "Ubuntu-24.04"},
				{Family: "fedora", Label: "Fedora", Online: "FedoraLinux-42"},
				{Family: "arch", Label: "Arch Linux", Online: "archlinux"},
			},
		},
	}
}

// runToDone runs a command the way the program does (a batch's commands concurrently, each
// message back into Update, the commands it returns too) until the Done screen.
func runToDone(t *testing.T, m Model, cmd tea.Cmd) Model {
	t.Helper()
	out := make(chan tea.Msg, 64)
	launch := func(c tea.Cmd) {
		if c != nil {
			go func() { out <- c() }()
		}
	}
	launch(cmd)
	deadline := time.After(5 * time.Second)
	for m.Screen() != ScreenDone {
		select {
		case msg := <-out:
			switch msg := msg.(type) {
			case nil, tickMsg:
				continue
			case tea.BatchMsg:
				for _, c := range msg {
					launch(c)
				}
				continue
			}
			tm, c := m.Update(msg)
			m = tm.(Model)
			launch(c)
		case <-deadline:
			t.Fatalf("never reached Done, stuck on %v\n%s", m.Screen(), m.View().Content)
		}
	}
	return m
}

// review answers the questions with Enter up to the Review screen.
func review(t *testing.T, eng *fakeEngine) Model {
	t.Helper()
	return until(t, boot(t, eng), ScreenReview)
}

// start presses Enter on the Review screen and returns the model and the run's command.
func start(t *testing.T, m Model) (Model, tea.Cmd) {
	t.Helper()
	tm, cmd := m.Update(key(tea.KeyEnter))
	m = tm.(Model)
	if m.Screen() != ScreenRunning || cmd == nil {
		t.Fatalf("Enter on the review: screen=%v cmd=%v, want Running", m.Screen(), cmd != nil)
	}
	return m, cmd
}

func TestWindowsScreensOrder(t *testing.T) {
	eng := winEngine(false)
	m := boot(t, eng)
	var seen []Screen
	for i := 0; i < 10 && m.Screen() != ScreenReview; i++ {
		seen = append(seen, m.Screen())
		m = enter(m)
	}
	seen = append(seen, m.Screen())
	want := []Screen{ScreenWSL, ScreenDistro, ScreenTheme, ScreenPrompt, ScreenTerminal, ScreenReview}
	if !slices.Equal(seen, want) {
		t.Fatalf("screens = %v, want %v", seen, want)
	}
	if got := m.flow(); !slices.Equal(got, want) {
		t.Fatalf("flow = %v, want %v", got, want)
	}
	// Esc walks back, and the Linux questions are never asked.
	if b := drive(m, key(tea.KeyEscape)); b.Screen() != ScreenTerminal {
		t.Fatalf("esc on the review: %v", b.Screen())
	}
	m, cmd := start(t, m)
	m = runToDone(t, m, cmd)
	if len(eng.winGot) != 1 || eng.winGot[0] != (umbra.WindowsManifest{Family: "ubuntu", Theme: umbra.ThemeUmbra, Prompt: umbra.PromptEclipse, Terminal: true}) {
		t.Fatalf("WindowsSetup got %+v", eng.winGot)
	}
	if eng.saves != 0 {
		t.Fatal("the Linux manifest was saved on Windows")
	}
}

func TestWindowsChoicesReachTheManifest(t *testing.T) {
	eng := winEngine(true)
	m := boot(t, eng)
	m = enter(down(m, 2)) // arch
	m = enter(down(m, 1)) // void
	if m.Screen() != ScreenPrompt {
		t.Fatalf("screen = %v, want prompt", m.Screen())
	}
	m = enter(down(m, 1)) // zen
	if m.Screen() != ScreenTerminal {
		t.Fatalf("screen = %v", m.Screen())
	}
	m = enter(space(m)) // the terminal off
	m, cmd := start(t, m)
	runToDone(t, m, cmd)
	if want := (umbra.WindowsManifest{Family: "arch", Theme: umbra.ThemeVoid, Prompt: umbra.PromptZen, Terminal: false}); len(eng.winGot) != 1 || eng.winGot[0] != want {
		t.Fatalf("WindowsSetup got %+v, want %+v", eng.winGot, want)
	}

	// --theme preselects the Theme screen.
	eng = winEngine(true)
	mm := New(Config{Engine: eng, Lang: i18n.EN, Theme: umbra.ThemeLux})
	mm = drive(mm, mm.Init()())
	mm = until(t, mm, ScreenTheme)
	if themeOptions[mm.themeIdx] != umbra.ThemeLux {
		t.Fatalf("theme = %v, want lux", themeOptions[mm.themeIdx])
	}
}

func TestWSLScreenOnlyWhenOff(t *testing.T) {
	m := boot(t, winEngine(true))
	if m.Screen() != ScreenDistro || slices.Contains(m.flow(), ScreenWSL) {
		t.Fatalf("WSL on: screen = %v, flow = %v; want the distro screen first and no WSL screen", m.Screen(), m.flow())
	}
	m = boot(t, winEngine(false))
	if m.Screen() != ScreenWSL {
		t.Fatalf("WSL off: screen = %v, want the WSL screen", m.Screen())
	}
	v := m.View().Content
	for _, s := range []string{"administrator", "restart", "continues after"} {
		if !strings.Contains(v, s) {
			t.Errorf("the WSL screen does not say %q:\n%s", s, v)
		}
	}
	// The Linux flow never shows it.
	if l := boot(t, linuxEngine(false)); slices.Contains(l.flow(), ScreenWSL) || slices.Contains(l.flow(), ScreenDistro) {
		t.Fatalf("the Linux flow has Windows screens: %v", l.flow())
	}
}

func TestDistroScreenMarksExisting(t *testing.T) {
	eng := winEngine(true)
	eng.winState.Distros[1].Existing = []string{"FedoraLinux-42"} // fedora
	m := boot(t, eng)
	v := m.View().Content
	for _, s := range []string{"Ubuntu LTS: the most common", "Fedora: recent and upstream", "Arch: rolling, minimal"} {
		if !strings.Contains(v, s) {
			t.Errorf("the distro screen lacks %q:\n%s", s, v)
		}
	}
	if strings.Count(v, "installed: use it") != 1 {
		t.Fatalf("want one distro marked installed:\n%s", v)
	}
	// Each card shows its logo.
	for _, d := range []string{"ubuntu", "fedora", "arch"} {
		first := strings.TrimSpace(strings.SplitN(logo(d), "\n", 2)[0])
		if !strings.Contains(v, first) {
			t.Errorf("the %s logo is not on the screen", d)
		}
	}
	// The marker belongs to Fedora: with WSL on and no distro installed, nothing is marked.
	if v := boot(t, winEngine(true)).View().Content; strings.Contains(v, "installed: use it") {
		t.Fatalf("a distro is marked with none installed:\n%s", v)
	}
	m = enter(down(m, 1))
	if m.Screen() != ScreenTheme {
		t.Fatalf("screen = %v", m.Screen())
	}
	m = until(t, m, ScreenReview)
	if !strings.Contains(m.View().Content, "fedora") {
		t.Fatalf("the review does not name the distro:\n%s", m.View().Content)
	}
}

func TestDoneExitCodeRestart(t *testing.T) {
	// WSL was enabled: restart, exit 10.
	eng := winEngine(false)
	eng.winRep = umbra.WindowsReport{RestartNeeded: true, Phases: []umbra.WindowsPhase{
		{Name: "wsl_enable", Status: "ok", Message: "WSL is enabled: restart Windows; Umbra continues after you sign in"},
	}}
	m, cmd := start(t, review(t, eng))
	m = runToDone(t, m, cmd)
	if m.ExitCode() != 10 || m.Failed() {
		t.Fatalf("restart: exit code = %d, failed = %v", m.ExitCode(), m.Failed())
	}
	if v := m.View().Content; !strings.Contains(v, "Restart Windows") {
		t.Fatalf("the done screen does not ask for the restart:\n%s", v)
	}

	// Done: exit 0 to hand off; the font, the hints and a failed terminal phase are shown.
	eng = winEngine(true)
	eng.winRep = umbra.WindowsReport{Distro: "Ubuntu-24.04", Font: "JetBrainsMono Nerd Font",
		Hints: []string{`settings.json sets the color scheme "tokyonight" for every profile`},
		Phases: []umbra.WindowsPhase{
			{Name: "wsl_enable", Status: "skipped", Message: "already enabled"},
			{Name: "distro_install", Status: "ok", Message: "Ubuntu-24.04 installed"},
			{Name: "terminal", Status: "fail", Message: "LOCALAPPDATA is not set"},
		}}
	m, cmd = start(t, review(t, eng))
	m = runToDone(t, m, cmd)
	if m.ExitCode() != 0 || m.Failed() {
		t.Fatalf("done: exit code = %d, failed = %v", m.ExitCode(), m.Failed())
	}
	v := m.View().Content
	for _, s := range []string{"JetBrainsMono Nerd Font", "tokyonight", "Umbra did not change your Windows Terminal settings", "LOCALAPPDATA is not set", "Ubuntu-24.04"} {
		if !strings.Contains(v, s) {
			t.Errorf("the done screen lacks %q:\n%s", s, v)
		}
	}

	// A fatal phase: the error is shown, exit 1.
	eng = winEngine(true)
	eng.winErr = errors.New("install Ubuntu-24.04: wsl.exe exited with code 1")
	eng.winRep = umbra.WindowsReport{Phases: []umbra.WindowsPhase{{Name: "distro_install", Status: "fail", Message: "install Ubuntu-24.04: wsl.exe exited with code 1"}}}
	m, cmd = start(t, review(t, eng))
	m = runToDone(t, m, cmd)
	if m.ExitCode() != 1 || !m.Failed() || !strings.Contains(m.View().Content, "wsl.exe exited with code 1") {
		t.Fatalf("fatal: exit code = %d, failed = %v\n%s", m.ExitCode(), m.Failed(), m.View().Content)
	}

	// Enter leaves the done screen.
	if _, cmd := m.Update(key(tea.KeyEnter)); cmd == nil {
		t.Fatal("Enter on the done screen does not quit")
	}
}

func TestResumeSkipsQuestions(t *testing.T) {
	for _, flag := range []bool{true, false} { // with --resume and without: the saved state decides
		eng := winEngine(true)
		eng.winState.Resuming = true
		eng.winState.Theme = umbra.ThemeVoid
		eng.winRep = umbra.WindowsReport{Distro: "Ubuntu-24.04"}
		eng.winEvs = []umbra.Event{
			{Phase: "windows", ActionID: "wsl_enable", Status: "start"},
			{Phase: "windows", ActionID: "wsl_enable", Status: "skipped", Message: "enabled before the restart"},
		}
		m := New(Config{Engine: eng, Lang: i18n.EN, Resume: flag})
		tm, cmd := m.Update(m.Init()())
		m = tm.(Model)
		if m.Screen() != ScreenRunning || cmd == nil {
			t.Fatalf("resume=%v: screen = %v, want Running", flag, m.Screen())
		}
		m = runToDone(t, m, cmd)
		if len(eng.winGot) != 1 || eng.winGot[0].Family != "" {
			t.Fatalf("resume=%v: WindowsSetup got %+v, want the saved answers (no family)", flag, eng.winGot)
		}
		if m.ExitCode() != 0 {
			t.Fatalf("resume=%v: exit code %d", flag, m.ExitCode())
		}
	}
	// --resume without a pending restart asks the questions.
	eng := winEngine(true)
	m := New(Config{Engine: eng, Lang: i18n.EN, Resume: true})
	if m = drive(m, m.Init()()); m.Screen() != ScreenDistro {
		t.Fatalf("nothing to resume: screen = %v", m.Screen())
	}
}

func TestWindowsRunningShowsThePhases(t *testing.T) {
	m := New(Config{Engine: winEngine(true), Lang: i18n.EN})
	m = drive(m, m.Init()())
	m.screen, m.rows = ScreenRunning, newWinRows()
	m.noteEvent(umbra.Event{Phase: "windows", ActionID: "distro_install", Status: "start"}, time.Now())
	m.noteEvent(umbra.Event{Phase: "stage", ActionID: "distro_install", Status: "ok"}, time.Now())
	v := m.View().Content
	if !strings.Contains(v, "distro_install") || !strings.Contains(v, "running") || !strings.Contains(v, "wsl_enable") {
		t.Fatalf("running screen:\n%s", v)
	}
}

func TestLogosEmbedded(t *testing.T) {
	for _, d := range []string{"ubuntu", "fedora", "arch"} {
		l := logo(d)
		if strings.TrimSpace(l) == "" {
			t.Errorf("the %s logo is empty", d)
		}
		if strings.Contains(l, "\x1b") {
			t.Errorf("the %s logo holds an escape sequence", d)
		}
		for i, line := range strings.Split(l, "\n") {
			if line != strings.TrimRight(line, " \t") {
				t.Errorf("%s line %d has trailing spaces", d, i+1)
			}
		}
	}
	lic, err := logos.ReadFile("logos/LICENSE-fastfetch")
	if err != nil || !strings.Contains(string(lic), "MIT License") {
		t.Fatalf("license: %v", err)
	}
}

// Ctrl+C (or q) during the Windows run stops the handoff: the phases finish (they cannot be
// stopped midway), the outcome is shown, and the exit code is 130, so umbra.exe does not start
// the Linux setup (final-review I1).
func TestWindowsStopDoesNotHandOff(t *testing.T) {
	for _, k := range []tea.Msg{Interrupted{}, key('q'), tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}} {
		m, _ := start(t, review(t, winEngine(true)))
		tm, _ := m.Update(k)
		m = tm.(Model)
		if !m.stopping {
			t.Fatalf("%v: not stopping", k)
		}
		tm, _ = m.Update(windowsDoneMsg{rep: umbra.WindowsReport{Distro: "Ubuntu-24.04"}})
		m = tm.(Model)
		if m.Screen() != ScreenDone || m.ExitCode() != 130 {
			t.Fatalf("%v: screen = %v, exit code = %d, want Done and 130", k, m.Screen(), m.ExitCode())
		}
		if v := m.View().Content; !strings.Contains(v, "the Linux setup was not started") {
			t.Fatalf("%v: the done screen does not say it stopped:\n%s", k, v)
		}
		if tm, _ := m.Update(key(tea.KeyEnter)); tm.(Model).ExitCode() != 130 {
			t.Fatalf("%v: Enter changed the exit code", k)
		}
	}

	// A stop during a run that needs a restart, or that failed, keeps that outcome.
	m, _ := start(t, review(t, winEngine(false)))
	tm, _ := m.Update(Interrupted{})
	tm, _ = tm.(Model).Update(windowsDoneMsg{rep: umbra.WindowsReport{RestartNeeded: true}})
	if c := tm.(Model).ExitCode(); c != ExitRestart {
		t.Fatalf("restart: exit code %d", c)
	}
	m, _ = start(t, review(t, winEngine(true)))
	tm, _ = m.Update(Interrupted{})
	tm, _ = tm.(Model).Update(windowsDoneMsg{err: errors.New("boom")})
	if c := tm.(Model).ExitCode(); c != 1 {
		t.Fatalf("failed: exit code %d", c)
	}
}

// The font line says why the font fell back (final-review I4).
func TestDoneShowsFontReason(t *testing.T) {
	eng := winEngine(true)
	eng.winRep = umbra.WindowsReport{Distro: "Ubuntu-24.04", Font: "Cascadia Mono", FontReason: "the font is not pinned yet"}
	m, cmd := start(t, review(t, eng))
	m = runToDone(t, m, cmd)
	if v := m.View().Content; !strings.Contains(v, "Terminal font: Cascadia Mono (the font is not pinned yet)") {
		t.Fatalf("the font line lacks the reason:\n%s", v)
	}
	eng = winEngine(true)
	eng.winRep = umbra.WindowsReport{Distro: "Ubuntu-24.04", Font: "JetBrainsMono Nerd Font"}
	m, cmd = start(t, review(t, eng))
	m = runToDone(t, m, cmd)
	if v := m.View().Content; !strings.Contains(v, "Terminal font: JetBrainsMono Nerd Font") || strings.Contains(v, "Nerd Font (") {
		t.Fatalf("the font line:\n%s", v)
	}
}

// --windows-manifest (from umbra.exe's --manifest) reaches WindowsSetup, which saves it for
// the handoff after a restart (final-review I5).
func TestWindowsManifestPathReachesSetup(t *testing.T) {
	eng := winEngine(false)
	m := New(Config{Engine: eng, Lang: i18n.EN, WindowsManifest: `C:\Users\me\m.json`})
	m = until(t, drive(m, m.Init()()), ScreenReview)
	m, cmd := start(t, m)
	runToDone(t, m, cmd)
	if len(eng.winGot) != 1 || eng.winGot[0].ManifestPath != `C:\Users\me\m.json` || eng.winGot[0].Family != "ubuntu" {
		t.Fatalf("WindowsSetup got %+v", eng.winGot)
	}
}
