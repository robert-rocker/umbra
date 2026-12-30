package wizard

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/robert-rocker/umbra/tui/internal/palette"
)

// Marks a screen puts at the start of a body line, for when the panel is too short for it all.
// They are never drawn.
const (
	// markFocus is a line that stays visible: the selected option or the field being typed into.
	markFocus = "\x00f"
	// markPin starts the tail that stays at the bottom: the error message and the buttons.
	markPin = "\x00p"
)

func stripMarks(s string) string {
	return strings.NewReplacer(markFocus, "", markPin, "").Replace(s)
}

type fitRow struct {
	text  string
	focus bool
}

// fitBody lays a screen's body out in at most h rows of w columns. Long lines wrap. When there
// are too many rows the blank ones go first; what still does not fit scrolls, with the focused
// rows in view and the pinned tail at the bottom. It returns the rows and how far down the
// person can scroll.
func fitBody(st palette.Styles, body string, w, h, scroll int) ([]string, int) {
	var top, tail []fitRow
	pinned := false
	for _, l := range strings.Split(body, "\n") {
		if strings.HasPrefix(l, markPin) {
			pinned, l = true, strings.TrimPrefix(l, markPin)
		}
		focus := strings.HasPrefix(l, markFocus)
		for _, clean := range palette.CleanLines([]string{strings.TrimPrefix(l, markFocus)}) {
			for _, part := range palette.WrapLine(clean, w) {
				if pinned {
					tail = append(tail, fitRow{part, focus})
				} else {
					top = append(top, fitRow{part, focus})
				}
			}
		}
	}

	over := len(top) + len(tail) - h
	top, over = dropBlanks(top, over)
	tail, over = dropBlanks(tail, over)
	if over <= 0 {
		return rowTexts(append(top, tail...)), 0
	}

	view := h - len(tail)
	if view < 1 { // a tail taller than the panel: its end, where the buttons are
		return rowTexts(tail[len(tail)-h:]), 0
	}
	lo, maxLo := 0, len(top)-view
	first, last := -1, -1
	for i, r := range top {
		if r.focus {
			if first < 0 {
				first = i
			}
			last = i
		}
	}
	if last >= view {
		lo = min(last-view+1, first)
	}
	most := max(0, maxLo-lo)
	lo += min(max(0, scroll), most)
	shown := append([]fitRow(nil), top[lo:lo+view]...)
	// The "more" rows replace a row at the cut, never one in focus.
	if lo > 0 && !shown[0].focus {
		shown[0].text = st.Muted.Render(fmt.Sprintf("↑ %d more", lo+1))
	}
	if rest := len(top) - lo - view; rest > 0 && view > 1 && !shown[view-1].focus {
		shown[view-1].text = st.Muted.Render(fmt.Sprintf("↓ %d more", rest+1))
	}
	return rowTexts(append(shown, tail...)), most
}

func dropBlanks(rows []fitRow, over int) ([]fitRow, int) {
	for i := len(rows) - 1; i >= 0 && over > 0; i-- {
		if strings.TrimSpace(ansi.Strip(rows[i].text)) == "" {
			rows = append(rows[:i], rows[i+1:]...)
			over--
		}
	}
	return rows, over
}

func rowTexts(rows []fitRow) []string {
	out := make([]string, len(rows))
	for i, r := range rows {
		out[i] = r.text
	}
	return out
}

// fitRowTo makes one chrome row exactly w columns wide on pad's background.
func fitRowTo(s string, w int, pad lipgloss.Style) string {
	s = strings.Join(palette.CleanLines([]string{s}), " ")
	if lipgloss.Width(s) > w {
		s = ansi.Truncate(s, w, "")
	}
	if vis := lipgloss.Width(s); vis < w {
		s += pad.Render(strings.Repeat(" ", w-vis))
	}
	return s
}

// bodyRows are the main panel's rows for a screen's body, and how far they can scroll.
func (m Model) bodyRows(st palette.Styles, lay Layout, body string) ([]string, int) {
	if m.err != nil {
		body = st.Error.Render("Error: "+m.err.Error()) + "\n\n" + body
	}
	rows, more := fitBody(st, "\n"+strings.TrimRight(body, "\n"), lay.L.W-5, lay.L.H-2, m.scroll)
	gutter := st.SurfaceBg.Render("  ")
	for i := range rows {
		rows[i] = gutter + rows[i]
	}
	return rows, more
}

// bodyScroll is how far the body of a screen without a list can scroll; 0 when it all fits.
func (m Model) bodyScroll() int {
	if m.width < 60 || m.height < 16 {
		return 0
	}
	st := palette.ForProfile(themeOptions[m.themeIdx], m.colorProfile)
	var b strings.Builder
	switch m.screen { // the ones that use scrollKey
	case ScreenReview:
		m.viewReview(&b, st)
	case ScreenFailed:
		m.viewFailed(&b, st)
	case ScreenDone:
		m.viewDone(&b, st)
	default:
		return 0
	}
	_, more := m.bodyRows(st, m.activeLayout(), b.String())
	return more
}

// scrollKey moves the body of a screen that has no list of its own.
func (m Model) scrollKey(key string) (Model, bool) {
	switch key {
	case "up", "k":
		m.scroll = max(0, m.scroll-1)
	case "down", "j":
		m.scroll = min(m.scroll+1, m.bodyScroll())
	default:
		return m, false
	}
	return m, true
}

// scrollKeys is the footer hint for scrollKey, when there is something to scroll.
func (m Model) scrollKeys() []footerKV {
	if m.bodyScroll() > 0 {
		return []footerKV{{"↑↓", "scroll"}}
	}
	return nil
}
