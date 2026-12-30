package wizard

import (
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/tui/internal/i18n"
	"github.com/robert-rocker/umbra/tui/internal/palette"
)

var ansiCSI = regexp.MustCompile(`\x1b\[[0-9;]*[a-zA-Z]`)

func plainText(s string) string { return ansiCSI.ReplaceAllString(s, "") }

func TestFullWindowChromeAndBigUmbraLogo(t *testing.T) {
	eng := linuxEngine(false)
	m := New(Config{Engine: eng, Lang: i18n.EN})

	// Before detection completes on a real-sized terminal, the centered Umbra ASCII splash renders.
	tm, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	m = tm.(Model)
	splash := m.View()
	if splash.BackgroundColor == nil || splash.ForegroundColor == nil {
		t.Fatal("expected OSC 11 BackgroundColor and ForegroundColor to be set")
	}
	plainSplash := plainText(splash.Content)
	if !strings.Contains(plainSplash, "▄▄██████████▄▄") || !strings.Contains(plainSplash, "██╗   ██╗") {
		t.Fatalf("expected full-size Umbra Eclipse + ANSI Shadow ASCII logo on splash:\n%s", plainSplash)
	}

	// After detection, wide terminals show the split Corona layout with LIVE PREVIEW + big Umbra logo.
	m = drive(m, m.Init()())
	v := plainText(m.View().Content)
	if !strings.Contains(v, "LIVE PREVIEW") || !strings.Contains(v, "▄▄██████████▄▄") {
		t.Fatalf("expected LIVE PREVIEW with big Umbra ASCII logo:\n%s", v)
	}

	// Pressing 't' live-cycles theme from umbra -> void -> lux.
	if got := m.Selection().Theme; got != umbra.ThemeUmbra {
		t.Fatalf("initial theme = %v, want umbra", got)
	}
	m = drive(m, press('t', "t"))
	if got := m.Selection().Theme; got != umbra.ThemeVoid {
		t.Fatalf("after 1st t = %v, want void", got)
	}
	m = drive(m, press('t', "t"))
	if got := m.Selection().Theme; got != umbra.ThemeLux {
		t.Fatalf("after 2nd t = %v, want lux", got)
	}
}

func TestWindowsPreviewShowsFastfetchWindowsLogo(t *testing.T) {
	eng := winEngine(false)
	m := boot(t, eng)
	tm, _ := m.Update(tea.WindowSizeMsg{Width: 120, Height: 36})
	m = tm.(Model)
	v := m.View().Content
	if !strings.Contains(v, "/////////////////") {
		t.Fatalf("expected fastfetch Windows 11 logo in LIVE PREVIEW:\n%s", v)
	}
}

// everyScreen are all the screens, each with the state that fills it most.
var everyScreen = []Screen{
	ScreenWSL, ScreenDistro, ScreenDistroTarget, ScreenDistroName, ScreenTerminal, ScreenUser, ScreenMode, ScreenShell,
	ScreenProfile, ScreenTools, ScreenTheme, ScreenPrompt, ScreenAITools, ScreenAISources, ScreenAgents, ScreenGH,
	ScreenSudo, ScreenReview, ScreenHandoff, ScreenRunning, ScreenFailed, ScreenDone,
}

func assertExactSize(t *testing.T, name, content string, w, h int) {
	t.Helper()
	lines := strings.Split(content, "\n")
	if len(lines) != h {
		t.Errorf("%s: %d rows, want %d", name, len(lines), h)
	}
	for i, l := range lines {
		if got := lipgloss.Width(l); got != w {
			t.Errorf("%s: row %d is %d columns, want %d: %q", name, i, got, w, plainText(l))
		}
		if strings.ContainsAny(l, "\r\t\x00") {
			t.Errorf("%s: row %d has a control character: %q", name, i, l)
		}
	}
}

func TestEveryScreenIsExactlyTheTerminalSize(t *testing.T) {
	for s := range screenSpecs {
		if !slices.Contains(everyScreen, s) {
			t.Fatalf("screen %v is not in everyScreen", s)
		}
	}
	long := strings.Repeat("a long line\twith a tab\r\nand a second one ", 6)
	variants := map[string]func(*Model){
		"plain": func(*Model) {},
		"full": func(m *Model) { // everything a screen can show at once
			m.field = 0
			switch m.screen {
			case ScreenUser:
				m.field = 2
				m.inputs.pw, m.inputs.confirm = strings.Repeat("x", 90), strings.Repeat("x", 90)
			case ScreenAgents:
				m.field = 2
				m.inputs.email = strings.Repeat("日本", 40)
			}
			m.inputs.name = strings.Repeat("n", 90)
			m.inputs.src = "https://example.com/" + strings.Repeat("path/", 30)
			for range 12 {
				m.man.AI.MDSources = append(m.man.AI.MDSources, umbra.MDSource{Agent: "claude", Source: m.inputs.src})
			}
			m.msg, m.distroName = long, strings.Repeat("distro-", 12)
			m.hasManifest, m.saveErr = true, errors.New(long)
			for i := range 25 {
				m.plan.Stages = append(m.plan.Stages, umbra.StagePlan{Name: umbra.StageTools, Changes: []umbra.SetupChange{{Kind: "add", Item: fmt.Sprintf("tool-%d", i), Detail: long}}})
				m.rep.Pending = append(m.rep.Pending, long)
				m.appendLog("10:00:00", "日本語 "+long, "ok")
			}
			m.banner = &bannerMsg{line1: long, line2: long, line2Info: long}
			m.stopping, m.loggingIn = true, "gh"
		},
		"error": func(m *Model) { m.err = errors.New(long) },
	}
	for _, sc := range everyScreen {
		for _, sz := range [][2]int{{80, 24}, {90, 26}, {100, 28}, {120, 32}, {120, 34}, {60, 16}} {
			for vn, vary := range variants {
				for _, lang := range []i18n.Lang{i18n.EN, i18n.ES} {
					m := goldenModelFor(t, sc, sz[0], sz[1], umbra.ThemeUmbra, palette.ProfileTrueColor)
					m.tr = i18n.For(lang)
					vary(&m)
					name := fmt.Sprintf("screen %v %dx%d %s %s", sc, sz[0], sz[1], vn, lang)
					assertExactSize(t, name, m.View().Content, sz[0], sz[1])
					if sc == ScreenPrompt {
						for i := range m.prompts() {
							m.promptIdx = i
							assertExactSize(t, name, m.View().Content, sz[0], sz[1])
						}
					}
					m.showFullLog = true
					assertExactSize(t, name+" log", m.View().Content, sz[0], sz[1])
				}
			}
		}
	}
}

// The controls at the bottom are never cut off, whatever is above them.
func TestShortPanelsKeepTheControls(t *testing.T) {
	at := func(sc Screen, w, h int, f func(*Model)) string {
		m := goldenModelFor(t, sc, w, h, umbra.ThemeUmbra, palette.ProfileTrueColor)
		f(&m)
		return plainText(m.View().Content)
	}
	for _, sz := range [][2]int{{80, 24}, {90, 26}, {120, 34}} {
		v := at(ScreenUser, sz[0], sz[1], func(m *Model) {
			m.field, m.msg = 2, "PROBLEM"
			m.inputs = inputs{name: "ana", pw: "abc", confirm: "abcdefg"}
		})
		if !strings.Contains(v, "*******") || !strings.Contains(v, "PROBLEM") {
			t.Errorf("%v: the confirm field or its message is cut:\n%s", sz, v)
		}
		many := func(m *Model) {
			for i := range 40 {
				m.plan.Stages = append(m.plan.Stages, umbra.StagePlan{Name: "tools", Changes: []umbra.SetupChange{{Kind: "add", Item: fmt.Sprintf("t%d", i)}}})
			}
			m.win, m.hasManifest = false, true
		}
		if v := at(ScreenReview, sz[0], sz[1], many); !strings.Contains(v, "[ Install ]") || !strings.Contains(v, "[ Back ]") {
			t.Errorf("%v: the review's buttons are cut:\n%s", sz, v)
		}
		if v := at(ScreenReview, sz[0], sz[1], func(*Model) {}); !strings.Contains(v, "[ Install ]") {
			t.Errorf("%v: the Windows review's buttons are cut:\n%s", sz, v)
		}
		m := goldenModelFor(t, ScreenReview, sz[0], sz[1], umbra.ThemeUmbra, palette.ProfileTrueColor)
		many(&m)
		if m.bodyScroll() == 0 {
			t.Fatalf("%v: nothing to scroll", sz)
		}
		for range 100 {
			m = drive(m, key(tea.KeyDown))
		}
		if v := plainText(m.View().Content); !strings.Contains(v, "...") || !strings.Contains(v, "[ Install ]") {
			t.Errorf("%v: the end of the diff cannot be reached:\n%s", sz, v)
		}
	}
}

// The rail keeps clear of the wordmark on its left and the step count on its right.
func TestHeaderRailNeverCollides(t *testing.T) {
	for _, sc := range everyScreen {
		for _, sz := range [][2]int{{60, 16}, {80, 24}, {100, 28}, {120, 32}} {
			m := goldenModelFor(t, sc, sz[0], sz[1], umbra.ThemeUmbra, palette.ProfileNone)
			row := plainText(m.renderUnifiedHeaderRow(palette.ForProfile(umbra.ThemeUmbra, palette.ProfileNone), sz[0]))
			if lipgloss.Width(row) != sz[0] || !strings.Contains(row, "UMBRA//SETUP  ") {
				t.Errorf("screen %v %v: %q", sc, sz, row)
			}
			if _, count := m.railGroups(); count != "" && !strings.Contains(row, "  "+count+"  ") && !strings.Contains(row, " · "+count+" · ") && !strings.Contains(row, "  "+count+" · ") && !strings.Contains(row, " · "+count+"  ") {
				t.Errorf("screen %v %v: the count %q is missing: %q", sc, sz, count, row)
			}
		}
	}
}

func TestPanelRowsKeepTheirBackgroundAndBorder(t *testing.T) {
	st := palette.ForProfile(umbra.ThemeUmbra, palette.ProfileTrueColor)
	red := lipgloss.NewStyle().Foreground(lipgloss.Color("#ff0000"))
	box := st.PanelKindBox(palette.PanelMain, "T", []string{red.Render("a") + " plain", "x\ny\tz\r", "\ue0b6 pill \U000f024b", strings.Repeat("日", 30)}, 20, 8, 0, false)
	surface, _, _ := strings.Cut(st.SurfaceBg.Render("x"), "x")
	rows := strings.Split(box, "\n")
	for i, r := range rows {
		if lipgloss.Width(r) != 20 {
			t.Errorf("row %d is %d wide: %q", i, lipgloss.Width(r), r)
		}
	}
	if !strings.Contains(rows[1], "\x1b[m"+surface+" plain") {
		t.Errorf("text after a styled span lost the surface: %q", rows[1])
	}
	if p := plainText(rows[3]); !strings.Contains(p, "y    z") {
		t.Errorf("a line break in a line did not start a row: %q", p)
	}
	if strings.ContainsAny(box, "\ue0b6\U000f024b") {
		t.Error("a private use glyph reached the terminal")
	}
}
