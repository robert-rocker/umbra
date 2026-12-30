package spotlight

import (
	"context"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/tui/internal/palette"
)

type fakeCheatEngine struct {
	umbra.Engine
	entries      []umbra.CheatEntry
	onlineCalled bool
	lastQuery    string
}

func (f *fakeCheatEngine) Cheats(opts umbra.CheatOptions) ([]umbra.CheatEntry, error) {
	q := strings.ToLower(strings.TrimSpace(opts.Query))
	var out []umbra.CheatEntry
	for _, e := range f.entries {
		if opts.Category != "" && opts.Category != umbra.CheatAll && e.Category != opts.Category {
			continue
		}
		if q == "" || strings.Contains(strings.ToLower(e.Title), q) || strings.Contains(strings.ToLower(e.Summary), q) {
			out = append(out, e)
		}
	}
	return out, nil
}

func (f *fakeCheatEngine) CheatLookup(_ context.Context, query string, online bool) (umbra.CheatEntry, error) {
	f.onlineCalled = online
	f.lastQuery = query
	return umbra.CheatEntry{
		ID:       "online-" + query,
		Title:    query,
		Category: umbra.CheatOnline,
		Summary:  "Live cheat.sh",
		Command:  query + " --help",
		Body:     "example from cheat.sh",
		Source:   "cheat.sh",
	}, nil
}

func sampleEngine() *fakeCheatEngine {
	return &fakeCheatEngine{
		entries: []umbra.CheatEntry{
			{ID: "u1", Title: "umbra doctor", Category: umbra.CheatUmbra, Summary: "Check health", Command: "umbra doctor"},
			{ID: "t1", Title: "fzf", Category: umbra.CheatTools, Summary: "Fuzzy finder", Command: "fzf"},
			{ID: "k1", Title: "Ctrl+R", Category: umbra.CheatKeys, Summary: "History search", Command: "Ctrl+R"},
		},
	}
}

func TestSpotlightFilterCategoryEnterAndEsc(t *testing.T) {
	eng := sampleEngine()
	m := New(Config{Engine: eng, Theme: umbra.ThemeUmbra, ColorProfile: palette.ProfileTrueColor})

	// Typing narrows results to fzf and Enter picks its command.
	tm, _ := m.Update(tea.KeyPressMsg{Code: 'f', Text: "f"})
	m = tm.(Model)
	tm, _ = m.Update(tea.KeyPressMsg{Code: 'z', Text: "z"})
	m = tm.(Model)
	if len(m.matches) != 1 || m.matches[0].Title != "fzf" {
		t.Fatalf("expected fzf match, got %+v", m.matches)
	}
	tm, _ = m.Update(tea.KeyPressMsg{Code: tea.KeyEnter})
	m = tm.(Model)
	if m.Picked() != "fzf" || m.ExitCode() != 0 || m.Aborted() {
		t.Fatalf("unexpected enter state: picked=%q code=%d aborted=%v", m.Picked(), m.ExitCode(), m.Aborted())
	}

	// Tab cycles category from ALL -> UMBRA.
	m2 := New(Config{Engine: eng})
	tm, _ = m2.Update(tea.KeyPressMsg{Code: tea.KeyTab})
	m2 = tm.(Model)
	if len(m2.matches) != 1 || m2.matches[0].Category != umbra.CheatUmbra {
		t.Fatalf("expected UMBRA category filter, got %+v", m2.matches)
	}

	// Esc aborts with exit code 130.
	tm, _ = m2.Update(tea.KeyPressMsg{Code: tea.KeyEscape})
	m2 = tm.(Model)
	if !m2.Aborted() || m2.ExitCode() != 130 || m2.Picked() != "" {
		t.Fatalf("unexpected esc state: aborted=%v code=%d picked=%q", m2.Aborted(), m2.ExitCode(), m2.Picked())
	}
}

func TestSpotlightOnlineLookupAndThemes(t *testing.T) {
	eng := sampleEngine()
	m := New(Config{Engine: eng, Query: "tar", Theme: umbra.ThemeLux, ColorProfile: palette.ProfileNone})
	tm, cmd := m.Update(tea.KeyPressMsg{Code: 'o', Mod: tea.ModCtrl})
	m = tm.(Model)
	if cmd == nil {
		t.Fatal("expected Ctrl+O to trigger async online lookup command")
	}
	res := cmd()
	tm, _ = m.Update(res)
	m = tm.(Model)
	if !eng.onlineCalled || eng.lastQuery != "tar" {
		t.Fatalf("expected online lookup for tar, got called=%v q=%q", eng.onlineCalled, eng.lastQuery)
	}
	view := m.View().Content
	if !strings.Contains(view, "UMBRA SPOTLIGHT") || !strings.Contains(view, "example from cheat.sh") {
		t.Fatalf("unexpected rendered spotlight view:\n%s", view)
	}

	// Renders across umbra, void, and lux without panics.
	for _, theme := range []umbra.ThemeVariant{umbra.ThemeUmbra, umbra.ThemeVoid, umbra.ThemeLux} {
		mv := New(Config{Engine: eng, Theme: theme, ColorProfile: palette.ProfileTrueColor})
		if !strings.Contains(mv.View().Content, "UMBRA SPOTLIGHT") {
			t.Fatalf("theme %s missing title", theme)
		}
	}
}
