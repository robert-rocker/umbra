// Package spotlight implements the centered "Apple Spotlight"-like interactive
// cheatsheet modal for `umbra-tui spotlight` / `umbra cheat` (ADR 0070).
package spotlight

import (
	"context"
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/tui/internal/palette"
)

var categories = []struct {
	id    umbra.CheatCategory
	label string
}{
	{id: umbra.CheatAll, label: "ALL"},
	{id: umbra.CheatUmbra, label: "UMBRA"},
	{id: umbra.CheatTools, label: "TOOLS"},
	{id: umbra.CheatKeys, label: "KEYS"},
	{id: umbra.CheatTLDR, label: "TLDR"},
	{id: umbra.CheatCustom, label: "CUSTOM"},
}

// Config configures the Spotlight modal.
type Config struct {
	Engine       umbra.Engine
	Query        string
	Category     umbra.CheatCategory
	Theme        umbra.ThemeVariant
	ColorProfile palette.ColorProfile
	Online       bool
}

type onlineResultMsg struct {
	entry umbra.CheatEntry
	err   error
}

// Model is the Bubble Tea v2 model for the centered Spotlight cheatsheet modal.
type Model struct {
	eng     umbra.Engine
	styles  palette.Styles
	width   int
	height  int
	query   string
	catIdx  int
	all     []umbra.CheatEntry
	matches []umbra.CheatEntry
	cursor  int
	scroll  int

	onlineEntry *umbra.CheatEntry
	onlineErr   string
	loading     bool
	statusNote  string

	picked   string
	aborted  bool
	exitCode int
	err      error
}

// New constructs a Spotlight modal initialized from the engine's offline index.
func New(cfg Config) Model {
	theme := cfg.Theme
	if theme == "" {
		theme = umbra.ThemeUmbra
	}
	prof := cfg.ColorProfile
	if prof == "" {
		prof = palette.ProfileTrueColor
	}
	catIdx := 0
	for i, c := range categories {
		if c.id == cfg.Category {
			catIdx = i
			break
		}
	}
	m := Model{
		eng:    cfg.Engine,
		styles: palette.ForProfile(theme, prof),
		width:  100,
		height: 30,
		query:  cfg.Query,
		catIdx: catIdx,
	}
	if m.eng != nil {
		if entries, err := m.eng.Cheats(umbra.CheatOptions{Category: umbra.CheatAll}); err == nil {
			m.all = entries
		} else {
			m.err = err
		}
	}
	m.refilter()
	if cfg.Online && strings.TrimSpace(cfg.Query) != "" {
		m.loading = true
	}
	return m
}

// Init kicks off an explicit online cheat.sh query only when Config.Online was true.
func (m Model) Init() tea.Cmd {
	if m.loading && m.eng != nil && strings.TrimSpace(m.query) != "" {
		return m.fetchOnline(m.query)
	}
	return nil
}

// Picked returns the command chosen on Enter (empty if aborted).
func (m Model) Picked() string { return m.picked }

// Aborted reports whether the user closed Spotlight with Esc / Ctrl+C.
func (m Model) Aborted() bool { return m.aborted }

// ExitCode returns 0 on selection, 130 on abort, or 1 on fatal error.
func (m Model) ExitCode() int { return m.exitCode }

// Err returns any fatal initialization error.
func (m Model) Err() error { return m.err }

func (m Model) fetchOnline(q string) tea.Cmd {
	eng := m.eng
	return func() tea.Msg {
		entry, err := eng.CheatLookup(context.Background(), q, true)
		return onlineResultMsg{entry: entry, err: err}
	}
}

func (m *Model) refilter() {
	cat := categories[m.catIdx].id
	if m.eng != nil {
		if got, err := m.eng.Cheats(umbra.CheatOptions{Query: m.query, Category: cat}); err == nil {
			m.matches = got
		} else {
			m.matches = nil
		}
	} else {
		m.matches = nil
	}
	if m.cursor >= len(m.matches) {
		m.cursor = max(0, len(m.matches)-1)
	}
	if m.scroll > m.cursor {
		m.scroll = m.cursor
	}
}

// Update handles keyboard navigation, live search, category cycling, OSC-52 copy, and opt-in cheat.sh lookup.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		return m, nil

	case onlineResultMsg:
		m.loading = false
		if msg.err != nil {
			m.onlineErr = msg.err.Error()
			m.onlineEntry = nil
			m.statusNote = "cheat.sh lookup failed"
		} else {
			e := msg.entry
			m.onlineEntry = &e
			m.onlineErr = ""
			m.statusNote = "online: cheat.sh"
		}
		return m, nil

	case tea.KeyPressMsg:
		m.statusNote = ""
		switch msg.String() {
		case "esc", "ctrl+c":
			m.aborted = true
			m.exitCode = 130
			return m, tea.Quit

		case "enter":
			if m.onlineEntry != nil && len(m.matches) == 0 {
				m.picked = pickCommand(*m.onlineEntry)
			} else if m.cursor >= 0 && m.cursor < len(m.matches) {
				m.picked = pickCommand(m.matches[m.cursor])
			} else {
				m.picked = strings.TrimSpace(m.query)
			}
			m.exitCode = 0
			return m, tea.Quit

		case "up", "ctrl+p", "ctrl+k":
			if m.cursor > 0 {
				m.cursor--
				m.onlineEntry = nil
				m.onlineErr = ""
			}
			return m, nil

		case "down", "ctrl+n", "ctrl+j":
			if m.cursor < len(m.matches)-1 {
				m.cursor++
				m.onlineEntry = nil
				m.onlineErr = ""
			}
			return m, nil

		case "tab":
			m.catIdx = (m.catIdx + 1) % len(categories)
			m.cursor = 0
			m.scroll = 0
			m.onlineEntry = nil
			m.onlineErr = ""
			m.refilter()
			return m, nil

		case "shift+tab":
			m.catIdx = (m.catIdx - 1 + len(categories)) % len(categories)
			m.cursor = 0
			m.scroll = 0
			m.onlineEntry = nil
			m.onlineErr = ""
			m.refilter()
			return m, nil

		case "ctrl+y":
			var cmdText string
			if m.onlineEntry != nil && len(m.matches) == 0 {
				cmdText = pickCommand(*m.onlineEntry)
			} else if m.cursor >= 0 && m.cursor < len(m.matches) {
				cmdText = pickCommand(m.matches[m.cursor])
			} else {
				cmdText = strings.TrimSpace(m.query)
			}
			if cmdText != "" {
				m.statusNote = "Copied!"
				return m, tea.SetClipboard(cmdText)
			}
			return m, nil

		case "ctrl+o":
			q := strings.TrimSpace(m.query)
			if q == "" && m.cursor >= 0 && m.cursor < len(m.matches) {
				q = m.matches[m.cursor].Title
			}
			if q == "" || m.eng == nil {
				m.statusNote = "type a command before Ctrl+O"
				return m, nil
			}
			m.loading = true
			m.onlineErr = ""
			m.statusNote = "fetching cheat.sh…"
			return m, m.fetchOnline(q)

		case "ctrl+u":
			m.query = ""
			m.cursor = 0
			m.scroll = 0
			m.onlineEntry = nil
			m.onlineErr = ""
			m.refilter()
			return m, nil

		case "backspace":
			if r := []rune(m.query); len(r) > 0 {
				m.query = string(r[:len(r)-1])
				m.cursor = 0
				m.scroll = 0
				m.onlineEntry = nil
				m.onlineErr = ""
				m.refilter()
			}
			return m, nil

		default:
			if msg.Text != "" {
				m.query += msg.Text
				m.cursor = 0
				m.scroll = 0
				m.onlineEntry = nil
				m.onlineErr = ""
				m.refilter()
			}
			return m, nil
		}
	}
	return m, nil
}

func pickCommand(e umbra.CheatEntry) string {
	if strings.TrimSpace(e.Command) != "" {
		return e.Command
	}
	return e.Title
}

// View renders the centered Spotlight modal sized gracefully for terminals >= 80x24.
func (m Model) View() tea.View {
	st := m.styles
	modalW := min(max(72, m.width-6), 104)
	modalH := min(max(18, m.height-4), 28)
	innerW := modalW - 4
	bodyH := max(8, modalH-9)

	// Search input bar.
	input := st.InputBox("> "+m.query, innerW, "accent", true)

	// Category filter chips.
	var chips []string
	for i, c := range categories {
		if i == m.catIdx {
			chips = append(chips, st.Badge.Render(c.label))
		} else {
			chips = append(chips, st.Muted.Render(" "+c.label+" "))
		}
	}
	chipLine := strings.Join(chips, " ")
	if m.statusNote != "" {
		gap := max(1, innerW-lipgloss.Width(chipLine)-lipgloss.Width(m.statusNote))
		chipLine += st.SurfaceBg.Render(strings.Repeat(" ", gap)) + st.InfoStyle.Render(m.statusNote)
	}

	// Split list (left) and preview (right).
	leftW := max(26, innerW*42/100)
	rightW := max(24, innerW-leftW-1)
	if m.cursor < m.scroll {
		m.scroll = m.cursor
	}
	if m.cursor >= m.scroll+bodyH {
		m.scroll = m.cursor - bodyH + 1
	}

	leftLines := make([]string, 0, bodyH)
	if len(m.matches) == 0 {
		leftLines = append(leftLines, st.Muted.Render(" No offline matches."))
		if strings.TrimSpace(m.query) != "" {
			leftLines = append(leftLines, st.InfoStyle.Render(" Press Ctrl+O for cheat.sh"))
		}
	} else {
		for row := 0; row < bodyH && m.scroll+row < len(m.matches); row++ {
			idx := m.scroll + row
			e := m.matches[idx]
			tag := strings.ToUpper(string(e.Category))
			labelW := max(8, leftW-len(tag)-4)
			title := truncateRunes(e.Title, labelW)
			pad := max(1, leftW-lipgloss.Width(title)-len(tag)-3)
			if idx == m.cursor {
				leftLines = append(leftLines, st.SelectedBg.Render(fmt.Sprintf("▸ %s%s%s ", title, strings.Repeat(" ", pad), tag)))
			} else {
				leftLines = append(leftLines, st.Normal.Render("  "+title)+st.SurfaceBg.Render(strings.Repeat(" ", pad))+st.Muted.Render(tag+" "))
			}
		}
	}
	for len(leftLines) < bodyH {
		leftLines = append(leftLines, "")
	}

	rightLines := m.renderPreview(rightW, bodyH)
	div := st.Rule.Render("│")
	split := make([]string, 0, bodyH)
	for i := 0; i < bodyH; i++ {
		l := padWidth(leftLines[i], leftW, st.SurfaceBg)
		r := padWidth(rightLines[i], rightW, st.SurfaceBg)
		split = append(split, l+div+r)
	}

	footer := strings.Join([]string{
		st.FooterKey.Render("↑↓") + st.FooterDesc.Render(" select"),
		st.FooterKey.Render("Tab") + st.FooterDesc.Render(" category"),
		st.FooterKey.Render("Enter") + st.FooterDesc.Render(" insert"),
		st.FooterKey.Render("Ctrl+Y") + st.FooterDesc.Render(" copy"),
		st.FooterKey.Render("Ctrl+O") + st.FooterDesc.Render(" cheat.sh"),
		st.FooterKey.Render("Esc") + st.FooterDesc.Render(" close"),
	}, st.SurfaceBg.Render(" · "))

	lines := make([]string, 0, modalH)
	lines = append(lines, input...)
	lines = append(lines, chipLine)
	lines = append(lines, st.Rule.Render(strings.Repeat("─", innerW)))
	lines = append(lines, split...)
	lines = append(lines, st.Rule.Render(strings.Repeat("─", innerW)))
	lines = append(lines, footer)

	box := st.PanelKindBox(palette.PanelMain, "UMBRA SPOTLIGHT", lines, modalW, modalH, 0, false)
	placed := lipgloss.Place(max(modalW, m.width), max(modalH, m.height), lipgloss.Center, lipgloss.Center, box)
	v := tea.NewView(placed)
	v.AltScreen = true
	return v
}

func (m Model) renderPreview(w, h int) []string {
	st := m.styles
	var e *umbra.CheatEntry
	if m.onlineEntry != nil {
		e = m.onlineEntry
	} else if m.cursor >= 0 && m.cursor < len(m.matches) {
		e = &m.matches[m.cursor]
	}

	var out []string
	if m.loading {
		out = append(out, st.InfoStyle.Render(" Loading cheat.sh…"))
	} else if m.onlineErr != "" {
		out = append(out, st.Error.Render(" cheat.sh error:"))
		out = append(out, wrapText(" "+m.onlineErr, w, st.Muted)...)
	} else if e == nil {
		out = append(out, st.Muted.Render(" Select an entry or press Ctrl+O"))
	} else {
		head := " " + e.Title
		if e.Source != "" {
			head += " (" + e.Source + ")"
		}
		out = append(out, st.Title.Render(truncateRunes(head, w)))
		if e.Summary != "" {
			out = append(out, wrapText(" "+e.Summary, w, st.Muted)...)
		}
		if e.Command != "" {
			out = append(out, "")
			out = append(out, st.Selected.Render(truncateRunes(" $ "+e.Command, w)))
		}
		if e.Body != "" {
			out = append(out, "")
			for _, ln := range strings.Split(e.Body, "\n") {
				out = append(out, wrapText(" "+ln, w, st.Normal)...)
			}
		}
	}
	if len(out) > h {
		out = out[:h]
	}
	for len(out) < h {
		out = append(out, "")
	}
	return out
}

func truncateRunes(s string, maxW int) string {
	if maxW <= 0 {
		return ""
	}
	r := []rune(s)
	if len(r) <= maxW {
		return s
	}
	if maxW == 1 {
		return "…"
	}
	return string(r[:maxW-1]) + "…"
}

func wrapText(s string, maxW int, style lipgloss.Style) []string {
	if maxW < 8 {
		return []string{style.Render(s)}
	}
	r := []rune(s)
	var out []string
	for len(r) > 0 {
		n := min(len(r), maxW-1)
		out = append(out, style.Render(string(r[:n])))
		r = r[n:]
	}
	return out
}

func padWidth(s string, w int, padStyle lipgloss.Style) string {
	vis := lipgloss.Width(s)
	if vis < w {
		return s + padStyle.Render(strings.Repeat(" ", w-vis))
	}
	if vis > w {
		return lipgloss.NewStyle().MaxWidth(w).Render(s)
	}
	return s
}
