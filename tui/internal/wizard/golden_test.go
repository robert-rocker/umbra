package wizard

import (
	"bytes"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/tui/internal/i18n"
	"github.com/robert-rocker/umbra/tui/internal/palette"
)

func winNamedEngine() *fakeEngine {
	eng := winEngine(true)
	eng.winState.WSLVersion = "2.6.0"
	eng.winState.SupportsNamedInstall = true
	eng.winState.AllInstalled = []string{"archlinux", "Ubuntu-24.04", "docker-desktop"}
	eng.winState.Distros = []umbra.DistroOption{
		{Family: "ubuntu", Label: "Ubuntu LTS", Online: "Ubuntu-24.04", Existing: []string{"Ubuntu-24.04"}},
		{Family: "fedora", Label: "Fedora", Online: "FedoraLinux-45"},
		{Family: "arch", Label: "Arch", Online: "archlinux", Existing: []string{"archlinux"}},
		{Family: "powershell", Label: "PowerShell 7"},
	}
	return eng
}

func goldenModelFor(t *testing.T, screen Screen, w, h int, theme umbra.ThemeVariant, prof palette.ColorProfile) Model {
	t.Helper()
	var m Model
	switch screen {
	case ScreenDistro, ScreenDistroTarget, ScreenDistroName, ScreenReview, ScreenHandoff:
		eng := winNamedEngine()
		m = New(Config{
			Engine:       eng,
			Lang:         i18n.EN,
			Theme:        theme,
			ColorProfile: prof,
			NoMotion:     true,
			Version:      "v3.0.0-rc3",
		})
		m = drive(m, m.Init()())
		m.distroIdx = 2 // Arch (installed as archlinux)
		m.distroTargetInto = true
		m.distroCustomName = "archlinux"
		if screen == ScreenHandoff {
			m.winRep = umbra.WindowsReport{Distro: "umbra-arch", LogPath: `C:\Users\dev\AppData\Local\umbra\setup-20261216T1020Z.log`}
			m.handoffRows = defaultHandoffRows("umbra-arch", true)
		}
		m.screen = screen
	default:
		eng := linuxEngine(true)
		m = New(Config{
			Engine:       eng,
			Lang:         i18n.EN,
			Theme:        theme,
			FromWindows:  true,
			DistroName:   "umbra-arch",
			ColorProfile: prof,
			NoMotion:     true,
			Version:      "v3.0.0-rc3",
			Now:          func() time.Time { return time.Date(2026, 12, 16, 10, 24, 0, 0, time.UTC) },
		})
		m = drive(m, m.Init()())
		m.modeIdx = 1 // work
		m.screen = screen
		switch screen {
		case ScreenTools:
			m.tree = newToolTree(m.cat)
		case ScreenRunning:
			m.rows = newRows()
			m.rows[0] = stageRow{name: "detect", status: "ok", seconds: 1}
			m.rows[1] = stageRow{name: "user", status: "ok", seconds: 2}
			m.rows[4] = stageRow{name: "tools", status: "running", started: m.clock().Add(-150 * time.Second)}
			m.activeStage = "tools"
			m.appendLog("10:21:04", "mise use -g just", "ok")
			m.appendLog("10:21:31", "mise use -g rust", "run")
			m.checkSlowWarning(m.clock())
		case ScreenFailed:
			m.rows = newRows()
			m.rows[0] = stageRow{name: "detect", status: "ok", seconds: 1}
			m.rows[4] = stageRow{name: "tools", status: "failed", seconds: 12}
			m.rep = umbra.SetupReport{
				OK:      false,
				LogPath: "/home/tester/.local/state/umbra/setup-20261216T1020Z.log",
				Stages: []umbra.StageResult{
					{Name: umbra.StageDetect, Status: umbra.StageOK, Seconds: 1},
					{Name: umbra.StageTools, Status: umbra.StageFailed, Seconds: 12, Failures: []string{"mise couldn't download neovim: HTTP 503"}},
				},
			}
			m.appendLog("10:21:46", "HTTP 503 from github.com", "error")
		case ScreenDone:
			m.rows = newRows()
			for i := range m.rows {
				m.rows[i].status = "ok"
				m.rows[i].seconds = 1
			}
			m.rep = umbra.SetupReport{
				OK:       true,
				Seconds:  408,
				LogPath:  "/home/tester/.local/state/umbra/setup-20261216T1020Z.log",
				Manifest: umbra.SetupManifest{Profile: umbra.ProfileDefault, Theme: theme, Shell: umbra.SetupShell{Name: umbra.ShellZsh}},
				Stages:   []umbra.StageResult{{Name: umbra.StageDetect, Status: umbra.StageOK}},
				Doctor: &umbra.DoctorReport{Mode: umbra.ModeWork, Checks: []umbra.CheckResult{
					{Name: "packages", Status: umbra.CheckPass},
					{Name: "shell", Status: umbra.CheckPass},
				}},
			}
		}
	}
	tm, _ := m.Update(tea.WindowSizeMsg{Width: w, Height: h})
	return tm.(Model)
}

// TestGoldenViewMatrix verifies every redesigned screen across the full matrix:
// {80x24, 100x30, 120x40} x {umbra, lux} x {truecolor, ansi16, none} at a fixed frame.
func TestGoldenViewMatrix(t *testing.T) {
	screens := []struct {
		sc   Screen
		name string
		must string
	}{
		{ScreenDistro, "distro", "DISTRO"},
		{ScreenDistroTarget, "distroTarget", "Install into archlinux"},
		{ScreenDistroName, "distroName", "RULES"},
		{ScreenTools, "tools", "TOOLS"},
		{ScreenPrompt, "prompt", "PROMPT"},
		{ScreenReview, "review", "REVIEW"},
		{ScreenHandoff, "handoff", "HANDOFF"},
		{ScreenUser, "resume", "FROM WINDOWS"},
		{ScreenRunning, "running", "PHASES"},
		{ScreenFailed, "failed", "What happened"},
		{ScreenDone, "done", "DOCTOR"},
	}
	sizes := [][2]int{{80, 24}, {100, 30}, {120, 40}}
	themes := []umbra.ThemeVariant{umbra.ThemeUmbra, umbra.ThemeLux}
	profiles := []palette.ColorProfile{palette.ProfileTrueColor, palette.ProfileANSI16, palette.ProfileNone}

	for _, sc := range screens {
		for _, sz := range sizes {
			for _, th := range themes {
				for _, prof := range profiles {
					name := fmt.Sprintf("%s/%dx%d/%s/%s", sc.name, sz[0], sz[1], th, prof)
					t.Run(name, func(t *testing.T) {
						m := goldenModelFor(t, sc.sc, sz[0], sz[1], th, prof)
						v := m.View()
						lines := strings.Split(v.Content, "\n")
						if len(lines) != sz[1] {
							t.Fatalf("line count = %d, want %d", len(lines), sz[1])
						}
						plain := plainText(v.Content)
						if !strings.Contains(plain, "UMBRA//SETUP") {
							t.Fatalf("missing canonical header UMBRA//SETUP:\n%s", plain)
						}
						if !strings.Contains(plain, sc.must) {
							t.Fatalf("missing expected content %q:\n%s", sc.must, plain)
						}
						if prof == palette.ProfileNone {
							if strings.Contains(v.Content, "\x1b[38;") || strings.Contains(v.Content, "\x1b[48;") {
								t.Fatalf("ProfileNone emitted RGB/ANSI color codes")
							}
							if v.BackgroundColor != nil || v.ForegroundColor != nil {
								t.Fatalf("ProfileNone must not set terminal background/foreground color")
							}
						}
					})
				}
			}
		}
	}
}

// TestConsistentPanelColumns verifies that every screen at a given breakpoint size draws its
// left and right panels at the exact same column indices from layoutFor(w, h).
func TestConsistentPanelColumns(t *testing.T) {
	screens := []Screen{
		ScreenDistro, ScreenDistroTarget, ScreenDistroName, ScreenTools,
		ScreenReview, ScreenHandoff, ScreenUser, ScreenRunning, ScreenFailed, ScreenDone,
	}
	for _, sz := range [][2]int{{80, 24}, {100, 30}, {120, 40}} {
		lay := layoutFor(sz[0], sz[1])
		for _, sc := range screens {
			m := goldenModelFor(t, sc, sz[0], sz[1], umbra.ThemeUmbra, palette.ProfileNone)
			lines := strings.Split(plainText(m.View().Content), "\n")
			topRow := []rune(lines[lay.PanelY]) // panel top border row from layoutFor
			if len(topRow) < lay.R.X+lay.R.W {
				t.Fatalf("size %dx%d screen %v: row %d too short (%d < %d)", sz[0], sz[1], sc, lay.PanelY, len(topRow), lay.R.X+lay.R.W)
			}
			if topRow[lay.L.X] != '┏' || topRow[lay.L.X+lay.L.W-1] != '┓' {
				t.Errorf("size %dx%d screen %v: left panel corners at %d/%d got %q/%q",
					sz[0], sz[1], sc, lay.L.X, lay.L.X+lay.L.W-1, topRow[lay.L.X], topRow[lay.L.X+lay.L.W-1])
			}
			if topRow[lay.R.X] != '┌' || topRow[lay.R.X+lay.R.W-1] != '┐' {
				t.Errorf("size %dx%d screen %v: right panel corners at %d/%d got %q/%q",
					sz[0], sz[1], sc, lay.R.X, lay.R.X+lay.R.W-1, topRow[lay.R.X], topRow[lay.R.X+lay.R.W-1])
			}
		}
	}
}

// TestWindowsToLinuxHeaderAndRailContinuity verifies that the last Windows frame (Handoff)
// and the first Linux frame (Account resumed from Windows) share identical header and rail rows.
func TestWindowsToLinuxHeaderAndRailContinuity(t *testing.T) {
	win := goldenModelFor(t, ScreenHandoff, 100, 30, umbra.ThemeUmbra, palette.ProfileTrueColor)
	lin := goldenModelFor(t, ScreenUser, 100, 30, umbra.ThemeUmbra, palette.ProfileTrueColor)

	winLines := strings.Split(plainText(win.View().Content), "\n")
	linLines := strings.Split(plainText(lin.View().Content), "\n")

	// Row 0 is clean bg top margin; Row 2 (tall header at 100x30) holds the single unified header + rail.
	hdrIdx := 2
	if !strings.HasPrefix(winLines[hdrIdx], "  ◢◤ UMBRA//SETUP") || !strings.HasPrefix(linLines[hdrIdx], "  ◢◤ UMBRA//SETUP") {
		t.Fatalf("header wordmark mismatch:\nwin: %q\nlin: %q", winLines[hdrIdx], linLines[hdrIdx])
	}
	if !strings.Contains(winLines[hdrIdx], "WINDOWS") || !strings.Contains(winLines[hdrIdx], "LINUX") {
		t.Fatalf("Windows handoff header missing WINDOWS/LINUX: %q", winLines[hdrIdx])
	}
	if !strings.Contains(linLines[hdrIdx], "WINDOWS ✓") || !strings.Contains(linLines[hdrIdx], "LINUX ◆ Account") {
		t.Fatalf("Linux resume header missing WINDOWS ✓ / LINUX ◆ Account: %q", linLines[hdrIdx])
	}
	if !strings.Contains(plainText(lin.View().Content), "Resumed from Windows setup.") {
		t.Fatalf("Linux resume screen missing banner:\n%s", plainText(lin.View().Content))
	}
	// Theme carried from Windows must skip ScreenTheme in Linux flow.
	if slices.Contains(lin.flow(), ScreenTheme) {
		t.Fatalf("Linux flow resumed from Windows with --theme should skip ScreenTheme: %v", lin.flow())
	}
}

func TestValidateDistroNameAndSuggest(t *testing.T) {
	existing := []string{"archlinux", "Ubuntu-24.04"}

	if r := validateDistroName("umbra-arch", existing); !distroNameValid(r) {
		t.Fatalf("umbra-arch should be valid: %+v", r)
	}
	if r := validateDistroName("ArchLinux", existing); distroNameValid(r) || r[2].OK {
		t.Fatalf("case-insensitive duplicate must fail uniqueness: %+v", r)
	}
	if r := validateDistroName("-bad", existing); distroNameValid(r) || r[1].OK {
		t.Fatalf("leading dash must fail start rule: %+v", r)
	}
	if r := validateDistroName("bad space", existing); distroNameValid(r) || r[0].OK {
		t.Fatalf("space must fail charset rule: %+v", r)
	}
	if got := suggestDistroName("arch", existing); got != "umbra-arch" {
		t.Fatalf("suggest = %q, want umbra-arch", got)
	}
	if got := suggestDistroName("arch", append(existing, "umbra-arch")); got != "umbra-arch-2" {
		t.Fatalf("suggest collision = %q, want umbra-arch-2", got)
	}
}

func TestDistroTargetAndNameFlow(t *testing.T) {
	eng := winNamedEngine()
	m := boot(t, eng)
	m = down(m, 2) // Arch (existing: archlinux)
	m = enter(m)
	if m.Screen() != ScreenDistroTarget {
		t.Fatalf("expected ScreenDistroTarget, got %v", m.Screen())
	}
	// Choose "Create a new Arch distro"
	m = down(m, 1)
	m = enter(m)
	if m.Screen() != ScreenDistroName {
		t.Fatalf("expected ScreenDistroName, got %v", m.Screen())
	}
	// Clear suggested name, type existing "archlinux" -> blocked
	m.distroCustomName = "archlinux"
	m = enter(m)
	if m.Screen() != ScreenDistroName || !strings.Contains(m.View().Content, "already exists") {
		t.Fatalf("duplicate name was accepted: screen=%v\n%s", m.Screen(), m.View().Content)
	}
	// Tab fills suggestion "umbra-arch", Enter advances to Theme
	m = drive(m, key(tea.KeyTab))
	if m.distroCustomName != "umbra-arch" {
		t.Fatalf("tab suggestion = %q, want umbra-arch", m.distroCustomName)
	}
	m = enter(m)
	if m.Screen() != ScreenTheme {
		t.Fatalf("expected ScreenTheme, got %v", m.Screen())
	}
	man := m.windowsManifest()
	if man.DistroMode != "new" || man.DistroName != "umbra-arch" {
		t.Fatalf("windowsManifest = %+v, want new/umbra-arch", man)
	}
}

func TestToolTreeFoldFilterAndShortcuts(t *testing.T) {
	m := boot(t, linuxEngine(false))
	m = until(t, m, ScreenTools)
	// Fold first category ("search") with left arrow.
	m = drive(m, key(tea.KeyLeft))
	if m.tree.open["search"] {
		t.Fatal("left arrow did not fold search category")
	}
	// Unfold with right arrow.
	m = drive(m, key(tea.KeyRight))
	if !m.tree.open["search"] {
		t.Fatal("right arrow did not unfold search category")
	}
	// Filter for "zellij"
	m = drive(m, press('/', "/"))
	m = typeText(m, "zellij")
	rows := m.tree.rows(m.cat, m.ticks, m.man.Profile, m.mode())
	if len(rows) != 2 || rows[1].Tool.ID != "zellij" {
		t.Fatalf("filtered rows = %+v", rows)
	}
	// Esc clears filter
	m = drive(m, key(tea.KeyEscape))
	if m.tree.filtering || m.tree.filter != "" {
		t.Fatalf("esc did not clear filter: filtering=%v filter=%q", m.tree.filtering, m.tree.filter)
	}
	// 'n' selects none, 'a' selects all, 'r' resets to default profile.
	m = drive(m, press('n', "n"))
	if sel, _, _, _ := toolSummary(m.cat, m.ticks, m.man.Profile, m.mode()); sel != 0 {
		t.Fatalf("after n: sel=%d, want 0", sel)
	}
	m = drive(m, press('a', "a"))
	if sel, total, _, _ := toolSummary(m.cat, m.ticks, m.man.Profile, m.mode()); sel != total {
		t.Fatalf("after a: sel=%d total=%d", sel, total)
	}
	m = drive(m, press('r', "r"))
	if _, _, add, rm := toolSummary(m.cat, m.ticks, m.man.Profile, m.mode()); add != 0 || rm != 0 {
		t.Fatalf("after r: add=%d rm=%d, want 0/0", add, rm)
	}
}

func TestMotionStopsAtRestAndCurtainRenders(t *testing.T) {
	m := goldenModelFor(t, ScreenDistro, 100, 30, umbra.ThemeUmbra, palette.ProfileTrueColor)
	if m.needsMotion() {
		t.Fatal("NoMotion model must never request ticks")
	}
	// With motion enabled on a static screen at rest, once sweep finishes, needsMotion is false.
	m.staticMotion = false
	m.sweepFrame = 0
	m.trans = screenTrans{}
	if m.needsMotion() {
		t.Fatal("static screen at rest must not schedule ticks")
	}
	// WriteCurtain writes bg-filled main buffer frame when Windows hands off to WSL.
	hm := goldenModelFor(t, ScreenHandoff, 80, 24, umbra.ThemeUmbra, palette.ProfileTrueColor)
	if !hm.WantsCurtain() {
		t.Fatal("expected WantsCurtain true for WSL handoff")
	}
	var buf bytes.Buffer
	hm.WriteCurtain(&buf)
	if !strings.Contains(buf.String(), "\x1b[2J\x1b[H") {
		t.Fatalf("WriteCurtain output missing screen clear: %q", buf.String())
	}
}

// TestResponsiveLogoScalingAcrossTilingSizes verifies compact (1/4), standard (1/2 H & 1/2 V),
// and 2x fullscreen logo tiers with exact vertical/horizontal bounds.
func TestResponsiveLogoScalingAcrossTilingSizes(t *testing.T) {
	// 1/4 screen (compact): small Arch logo (7 rows).
	q := palette.ResponsiveDistroLogoLines("arch", 29, 16)
	if len(q) != 7 {
		t.Fatalf("1/4 screen arch logo rows = %d, want 7 (small)", len(q))
	}
	// 1/2 screen vertical (~110x54, right panel ~46x46): full Arch logo (19 rows).
	hv := palette.ResponsiveDistroLogoLines("arch", 46, 46)
	if len(hv) != 19 {
		t.Fatalf("1/2 vertical arch logo rows = %d, want 19 (full)", len(hv))
	}
	// 1/2 screen horizontal (~220x26, right panel ~90x18): height-constrained -> small (7 rows).
	hh := palette.ResponsiveDistroLogoLines("arch", 90, 18)
	if len(hh) != 7 {
		t.Fatalf("1/2 horizontal short arch logo rows = %d, want 7 (fits height)", len(hh))
	}
	// Fullscreen (~220x58, right panel ~90x50): 2x scaled Arch logo (38 rows).
	fs := palette.ResponsiveDistroLogoLines("arch", 90, 50)
	if len(fs) != 38 {
		t.Fatalf("fullscreen arch logo rows = %d, want 38 (2x scaled)", len(fs))
	}
	// Render fullscreen Distro screen and verify exact line count & centered output.
	m := goldenModelFor(t, ScreenDistro, 220, 58, umbra.ThemeUmbra, palette.ProfileTrueColor)
	if lines := strings.Split(m.View().Content, "\n"); len(lines) != 58 {
		t.Fatalf("fullscreen Distro line count = %d, want 58", len(lines))
	}
}
