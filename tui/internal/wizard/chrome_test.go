package wizard

import (
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/tui/internal/i18n"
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
