package wizard

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/robert-rocker/umbra/tui/internal/palette"
)

var spinnerFrames = []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}

// screenTrans tracks the 3-frame (360 ms) blend transition between two screens.
type screenTrans struct {
	from  Screen
	to    Screen
	frame int // 1..3 while active, 0 at rest
}

func (t screenTrans) active() bool { return t.frame > 0 && t.frame <= 3 }

// bannerMsg holds a non-blocking status banner rendered in the 2-line slot above the footer.
type bannerMsg struct {
	level     palette.StatusLevel
	line1     string
	line2     string
	line2Info string // optional cyan info command appended after line2 (e.g. wsl --export ...)
}

// transitionDoneMsg marks completion of a screen transition.
type transitionDoneMsg struct{}

// motionDisabled respects NO_COLOR and UMBRA_NO_MOTION for accessible/static terminals.
func motionDisabled() bool {
	return os.Getenv("NO_COLOR") != "" || os.Getenv("UMBRA_NO_MOTION") == "1"
}

// noMotion reports whether animations should render their final frame immediately.
func (m Model) noMotion() bool {
	return m.staticMotion || motionDisabled() || m.colorProfile == palette.ProfileNone
}

// needsMotion reports whether the single 120 ms tick should be scheduled. It never runs at rest.
func (m Model) needsMotion() bool {
	if m.noMotion() {
		return false
	}
	if !m.detected {
		return true
	}
	if m.trans.active() || m.focusAnim > 0 || m.foldAnim > 0 {
		return true
	}
	if m.sweepFrame > 0 && m.sweepFrame <= palette.ShineFrames {
		return true
	}
	if m.screen == ScreenRunning || m.screen == ScreenHandoff {
		return true
	}
	return false
}

// snapTransitions ends any running transition at its final frame (called on keypress).
func (m *Model) snapTransitions() {
	m.trans = screenTrans{}
	m.focusAnim = 0
	m.foldAnim = 0
	m.tree.animCat = ""
	m.tree.animRows = 0
	m.tree.animDir = 0
}

// animTick drives all motion at one unified 120 ms cadence.
func animTick() tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m Model) panelTitle() string {
	if sp, ok := screenSpecs[m.screen]; ok {
		if sp.titleFn != nil {
			return sp.titleFn(m)
		}
		if sp.title != "" {
			return sp.title
		}
	}
	return "SETUP"
}

func (m Model) sidePanelTitle() string {
	if sp, ok := screenSpecs[m.screen]; ok {
		if sp.sideTitFn != nil {
			return sp.sideTitFn(m)
		}
		if sp.sideTitle != "" {
			return sp.sideTitle
		}
	}
	return "LIVE PREVIEW"
}

func screenChip(s Screen) string {
	if sp, ok := screenSpecs[s]; ok && sp.chip != "" {
		return sp.chip
	}
	return "Setup"
}

// renderSplash draws the centered 17-line Umbra Eclipse + ANSI Shadow ASCII logo on a full-bleed
// canvas while host/WSL state detection initializes.
func (m Model) renderSplash(st palette.Styles) string {
	w, h := m.width, m.height
	bgLine := func(s string) string {
		vis := lipgloss.Width(s)
		if vis < w {
			s += st.Canvas.Render(strings.Repeat(" ", w-vis))
		}
		return s
	}

	shineFrame := m.sweepFrame
	if m.noMotion() {
		shineFrame = 0
	}
	banner := st.ResponsiveWordmark("bg", w-4, h-8, shineFrame)
	var content []string
	content = append(content, banner...)
	content = append(content, "")
	content = append(content, st.Subtitle.Render(m.tr.Tagline))
	content = append(content, "")
	barW := min(44, max(16, w-10))
	content = append(content, st.Bar(0, 0, barW, m.frame, !m.noMotion()))

	topPad := max(0, (h-len(content))/2)
	rows := make([]string, 0, h)
	for i := 0; i < topPad && len(rows) < h; i++ {
		rows = append(rows, bgLine(""))
	}
	for _, line := range content {
		if len(rows) >= h {
			break
		}
		lw := lipgloss.Width(line)
		leftPad := max(0, (w-lw)/2)
		rows = append(rows, bgLine(st.Canvas.Render(strings.Repeat(" ", leftPad))+line))
	}
	for len(rows) < h {
		rows = append(rows, bgLine(""))
	}
	return strings.Join(rows, "\n")
}

// renderFullWindow paints the unified chrome skeleton with ONE organic breathing header:
//   - Row 0: clean bg top margin (never overlaps Windows Terminal tabs)
//   - Tall (H >= 28): Rows 1..3 = 3-row surface header band (wordmark + centered rail + context/step/version), Row 4 = bg gap
//   - Compact (H < 28): Row 1 = 1-row surface unified header, Row 2 = bg gap
//   - Panels: Rows PanelY..H-4 (L main/error, R side) from layoutFor(w, h)
//   - Rows H-3..H-2: 2-line status banner slot on bg
//   - Row H-1: Footer on surface
func (m Model) renderFullWindow(st palette.Styles, body string) string {
	lay := m.activeLayout()
	w := lay.Width

	padBg := func(s string) string { return fitRowTo(s, w, st.Canvas) }
	padSurf := func(s string) string { return fitRowTo(s, w, st.SurfaceBg) }

	// Transition blend applies to panel contents while the single header stays anchored.
	bodySt := st
	if m.trans.active() && !m.noMotion() {
		bodySt = st.Blend(float64(m.trans.frame) / 3.0)
	}

	hdrRows := m.headerRows(st, lay)

	// Panels at exact breakpoint columns.
	bodyLines, _ := m.bodyRows(bodySt, lay, body)

	leftKind := palette.PanelMain
	rightKind := palette.PanelSide
	if m.screen == ScreenFailed || (m.screen == ScreenDone && m.Failed()) {
		leftKind = palette.PanelError
	} else if m.focusSide {
		leftKind = palette.PanelSide
		rightKind = palette.PanelMain
	}
	anim := !m.noMotion() && m.needsMotion()
	leftPanel := bodySt.PanelKindBox(leftKind, m.panelTitle(), bodyLines, lay.L.W, lay.L.H, m.frame, anim)
	sideLines := m.renderSidePanel(bodySt, lay)
	rightPanel := bodySt.PanelKindBox(rightKind, m.sidePanelTitle(), sideLines, lay.R.W, lay.R.H, m.frame, anim)

	lRows := strings.Split(leftPanel, "\n")
	rRows := strings.Split(rightPanel, "\n")
	panelRows := make([]string, 0, lay.L.H)
	sp1 := st.Canvas.Render(" ")
	for i := 0; i < lay.L.H; i++ {
		lr, rr := "", ""
		if i < len(lRows) {
			lr = lRows[i]
		}
		if i < len(rRows) {
			rr = rRows[i]
		}
		panelRows = append(panelRows, padBg(sp1+lr+sp1+rr))
	}

	// Rows h-3..h-2: 2-line status banner slot on bg.
	slot1, slot2 := m.renderBannerSlot(st, w)

	// Row h-1: Footer on surface.
	footerRow := padSurf(m.renderFooterRow(st, w))

	var all []string
	all = append(all, hdrRows...)
	all = append(all, panelRows...)
	all = append(all, padBg(slot1), padBg(slot2), footerRow)
	return strings.Join(all, "\n")
}

// headerRows are the rows above the panels: the header band between two rows of bg.
func (m Model) headerRows(st palette.Styles, lay Layout) []string {
	bg := fitRowTo("", lay.Width, st.Canvas)
	bar := fitRowTo(m.renderUnifiedHeaderRow(st, lay.Width), lay.Width, st.SurfaceBg)
	if lay.TallHeader {
		surf := fitRowTo("", lay.Width, st.SurfaceBg)
		return []string{bg, surf, bar, surf, bg}
	}
	return []string{bg, bar, bg}
}

func (m Model) activeLayout() Layout {
	if m.layout.Width > 0 && m.layout.Height > 0 {
		return m.layout
	}
	return layoutFor(m.width, m.height)
}

func (m Model) headerContext() string {
	if m.win {
		ctx := "PowerShell 7"
		if d, ok := m.selectedDistro(); ok && (m.screen == ScreenReview || m.screen == ScreenHandoff || m.screen == ScreenRunning) {
			ctx += " → " + d.Label
		}
		return ctx
	}
	host := m.distroName
	if host == "" {
		host = string(m.env.Target)
	}
	if host == "" {
		host = "linux"
	}
	if m.layout.Size == SizeCompact {
		return host
	}
	return host + " · " + string(m.mode())
}

// renderUnifiedHeaderRow composes the single organic header row on st.Surface:
// Left: wordmark (◢◤ UMBRA//SETUP), Center: unified rail (WINDOWS / LINUX / INSTALL),
// Right: context · step count · version.
func (m Model) renderUnifiedHeaderRow(st palette.Styles, w int) string {
	sweep := m.sweepFrame
	if m.noMotion() {
		sweep = 0
	}
	left := st.SurfaceBg.Render("  ") +
		st.Style("accent2", "surface", true).Render("◢◤") +
		st.SurfaceBg.Render(" ") +
		st.SweepOn("UMBRA", sweep, "surface") +
		st.Style("accent2", "surface", true).Render("//") +
		st.Style("fg", "surface", true).Render("SETUP")

	groups, count := m.railGroups()
	ver := m.version
	if ver == "" {
		ver = "v3.0.0"
	}
	// The whole rail with as much of the context as fits; else only its current step.
	var rights []string
	add := func(parts ...string) {
		parts = slices.DeleteFunc(parts, func(p string) bool { return p == "" })
		if r := strings.Join(parts, " · "); !slices.Contains(rights, r) {
			rights = append(rights, r)
		}
	}
	if w >= 100 {
		add(m.headerContext(), count, ver)
		add(m.headerContext(), count)
	}
	if w >= 92 {
		add(count, ver)
	}
	add(count)
	for _, rail := range []string{renderRail(st, groups), renderRail(st, currentRail(groups, false)), renderRail(st, currentRail(groups, true)), ""} {
		for _, r := range rights {
			right := st.Style("fgMuted", "surface", false).Render(r) + st.SurfaceBg.Render("  ")
			avail := w - lipgloss.Width(left) - lipgloss.Width(right)
			mw := lipgloss.Width(rail)
			if mw+4 > avail {
				continue
			}
			padL := (avail - mw) / 2
			return left + st.SurfaceBg.Render(strings.Repeat(" ", padL)) + rail +
				st.SurfaceBg.Render(strings.Repeat(" ", avail-mw-padL)) + right
		}
	}
	return left
}

// currentRail is the rail without the steps before and after the current one; with activeOnly,
// without the other groups too.
func currentRail(groups []railGroup, activeOnly bool) []railGroup {
	var out []railGroup
	for _, g := range groups {
		if activeOnly && !g.active {
			continue
		}
		var cur []railItem
		for _, it := range g.items {
			if it.state == "cur" {
				cur = append(cur, it)
			}
		}
		if len(cur) > 0 {
			g.items = cur
		}
		out = append(out, g)
	}
	return out
}

func renderRail(st palette.Styles, groups []railGroup) string {
	var parts []string
	for _, g := range groups {
		nameRole := "fgMuted"
		if g.active {
			nameRole = "fg"
		}
		cells := []string{st.Style(nameRole, "surface", g.active).Render(g.name)}
		switch {
		case g.done:
			cells = append(cells, st.StatusGlyphOn(palette.StatusOK, "surface"))
		case len(g.items) == 0:
			cells = append(cells, st.Style("fgMuted", "surface", false).Render("◇"))
		default:
			for _, it := range g.items {
				switch it.state {
				case "done":
					cells = append(cells, st.Style("accent", "surface", false).Render("■"))
				case "cur":
					cells = append(cells, st.Style("accent", "surface", true).Render("◆"), st.Style("fg", "surface", true).Render(it.label))
				default:
					cells = append(cells, st.Style("fgMuted", "surface", false).Render("◇"))
				}
			}
		}
		parts = append(parts, strings.Join(cells, st.SurfaceBg.Render(" ")))
	}
	return strings.Join(parts, st.SurfaceBg.Render("  "))
}

type railItem struct {
	label string
	state string // "done", "cur", "next"
}

type railGroup struct {
	name   string
	active bool
	done   bool
	items  []railItem
}

func (m Model) railGroups() ([]railGroup, string) {
	if m.screen == ScreenRunning || m.screen == ScreenFailed || m.screen == ScreenDone {
		groups := []railGroup{}
		if m.win || m.fromWindows {
			groups = append(groups, railGroup{name: "WINDOWS", done: true})
		}
		if !m.win {
			groups = append(groups, railGroup{name: "LINUX", done: true})
		}
		switch {
		case m.screen == ScreenFailed || (m.screen == ScreenDone && m.Failed()):
			groups = append(groups, railGroup{name: "INSTALL", active: true, items: []railItem{{label: "Stopped", state: "cur"}}})
		case m.screen == ScreenDone:
			groups = append(groups, railGroup{name: "INSTALL", done: true, active: true})
		default:
			groups = append(groups, railGroup{name: "INSTALL", active: true, items: []railItem{{label: "Running", state: "cur"}}})
		}
		doneCount := 0
		for _, r := range m.rows {
			if r.status != "pending" && r.status != "running" {
				doneCount++
			}
		}
		count := ""
		if len(m.rows) > 0 {
			if m.screen == ScreenDone && !m.Failed() {
				secs := m.rep.Seconds
				if m.win {
					for _, p := range m.winRep.Phases {
						secs += p.Seconds
					}
				}
				count = formatDuration(secs)
			} else {
				count = fmt.Sprintf("%d/%d", min(len(m.rows), doneCount+1), len(m.rows))
			}
		}
		return groups, count
	}

	if m.screen == ScreenHandoff {
		steps := m.collapseWinSteps()
		items := make([]railItem, len(steps))
		for i, s := range steps {
			items[i] = railItem{label: s, state: "done"}
		}
		return []railGroup{
			{name: "WINDOWS", active: true, items: items},
			{name: "LINUX"},
		}, "handoff"
	}

	if m.win {
		steps := m.collapseWinSteps()
		curLabel := screenChip(m.screen)
		curIdx := slices.Index(steps, curLabel)
		if curIdx < 0 {
			curIdx = 0
		}
		items := make([]railItem, len(steps))
		for i, lbl := range steps {
			state := "next"
			if i < curIdx {
				state = "done"
			} else if i == curIdx {
				state = "cur"
			}
			items[i] = railItem{label: lbl, state: state}
		}
		return []railGroup{
			{name: "WINDOWS", active: true, items: items},
			{name: "LINUX"},
		}, fmt.Sprintf("%d/%d", curIdx+1, len(steps))
	}

	f := m.flow()
	curIdx := slices.Index(f, m.screen)
	if curIdx < 0 {
		if m.screen == ScreenSudo || (m.screen == ScreenUser && m.askPassword) {
			curIdx = max(0, len(f)-2)
		} else {
			curIdx = 0
		}
	}
	items := make([]railItem, len(f))
	for i, s := range f {
		state := "next"
		if i < curIdx {
			state = "done"
		} else if i == curIdx {
			state = "cur"
		}
		items[i] = railItem{label: screenChip(s), state: state}
	}
	var groups []railGroup
	if m.fromWindows {
		groups = append(groups, railGroup{name: "WINDOWS", done: true})
	}
	groups = append(groups, railGroup{name: "LINUX", active: true, items: items})
	return groups, fmt.Sprintf("%d/%d", curIdx+1, len(f))
}

func (m Model) collapseWinSteps() []string {
	var out []string
	for _, s := range m.flow() {
		lbl := screenChip(s)
		if !slices.Contains(out, lbl) {
			out = append(out, lbl)
		}
	}
	return out
}

func (m Model) activeBanner() *bannerMsg {
	if m.banner != nil {
		return m.banner
	}
	if sp, ok := screenSpecs[m.screen]; ok && sp.banner != nil {
		return sp.banner(m)
	}
	return nil
}

func (m Model) renderBannerSlot(st palette.Styles, w int) (string, string) {
	bn := m.activeBanner()
	if bn == nil {
		return "", ""
	}
	chip := st.StatusChip(bn.level)
	chipW := lipgloss.Width(chip)
	room := max(1, w-chipW-4)
	one := func(t string) string {
		return strings.Join(strings.Fields(strings.Join(palette.CleanLines([]string{t}), " ")), " ")
	}
	fg, muted, info := st.Style("fg", "bg", false), st.Style("fgMuted", "bg", false), st.Style("info", "bg", false)
	indent := st.Canvas.Render(strings.Repeat(" ", 3+chipW))
	line1, line2 := one(bn.line1), ""
	if bn.line2 != "" || bn.line2Info != "" {
		text := one(bn.line2)
		if bn.line2 != "" && bn.line2Info != "" {
			text += " "
		}
		text = ansi.Truncate(text, room, "…")
		line2 = indent + muted.Render(text)
		if rest := room - lipgloss.Width(text); bn.line2Info != "" && rest > 0 {
			line2 += info.Render(ansi.Truncate(one(bn.line2Info), rest, "…"))
		}
	} else if rows := wrapWords(line1, room); len(rows) > 1 {
		line1 = rows[0]
		line2 = indent + fg.Render(ansi.Truncate(strings.Join(rows[1:], " "), room, "…"))
	}
	return st.Canvas.Render("  ") + chip + st.Canvas.Render(" ") + fg.Render(ansi.Truncate(line1, room, "…")), line2
}

func (m Model) renderFooterRow(st palette.Styles, w int) string {
	var keys []footerKV
	right := ""
	if sp, ok := screenSpecs[m.screen]; ok && sp.footer != nil {
		keys, right = sp.footer(m)
	} else if m.typing() {
		keys = []footerKV{{"tab", "next field"}, {"enter", "continue"}, {"esc", "back"}, {"ctrl+c", "quit"}}
	} else {
		keys = []footerKV{{"↑↓", "move"}, {"enter", "continue"}, {"esc", "back"}, {"t", "theme (" + string(themeOptions[m.themeIdx]) + ")"}, {"q", "quit"}}
	}

	draw := func() string {
		var b strings.Builder
		b.WriteString(st.SurfaceBg.Render("  "))
		for i, item := range keys {
			if i > 0 {
				b.WriteString(st.SurfaceBg.Render("   "))
			}
			b.WriteString(st.FooterKey.Render(item.k) + st.SurfaceBg.Render(" ") + st.FooterDesc.Render(item.d))
		}
		return b.String()
	}
	left := draw()
	// Too narrow for every key: the ones before the last go first, so the first and the last stay.
	for lipgloss.Width(left)+2 > w && len(keys) > 2 {
		keys = slices.Delete(slices.Clone(keys), len(keys)-2, len(keys)-1)
		left = draw()
	}
	if right == "" {
		return left
	}
	room := w - lipgloss.Width(left) - 5
	if lipgloss.Width(right) > room {
		if room < 16 {
			return left
		}
		right = ansi.Truncate(right, room, "…")
	}
	rightStr := st.Style("fgMuted", "surface", false).Render(right) + st.SurfaceBg.Render("  ")
	gap := w - lipgloss.Width(left) - lipgloss.Width(rightStr)
	return left + st.SurfaceBg.Render(strings.Repeat(" ", gap)) + rightStr
}

func (m Model) renderSidePanel(st palette.Styles, lay Layout) []string {
	if sp, ok := screenSpecs[m.screen]; ok && sp.side != nil {
		return sp.side(m, st, lay)
	}
	return m.renderPreviewLines(st, lay.R.W-2, lay.R.H-2)
}

// verticalCenter pads a block of panel lines equally from top so logos & summaries stay
// centered on fullscreen, 1/2 vertical, 1/2 horizontal, and 1/4-screen layouts.
func verticalCenter(lines []string, innerH int) []string {
	topPad := max(0, (innerH-len(lines))/2)
	if topPad == 0 {
		return lines
	}
	out := make([]string, 0, topPad+len(lines))
	for i := 0; i < topPad; i++ {
		out = append(out, "")
	}
	return append(out, lines...)
}

// renderPreviewLines fills the right-hand LIVE PREVIEW panel with a responsive Umbra Eclipse
// + wordmark (or fastfetch OS art on Windows screens), theme swatches, and summary, centered
// both horizontally and vertically.
func (m Model) renderPreviewLines(st palette.Styles, innerW, innerH int) []string {
	var lines []string
	pad := st.SurfaceBg.Render("  ")

	useWindowsLogo := m.win && (m.screen == ScreenWSL || m.screen == ScreenTerminal)
	if useWindowsLogo {
		for _, l := range st.ResponsiveDistroLogo("powershell", innerW, innerH, 8) {
			lines = append(lines, l)
		}
	} else {
		wordmark := st.ResponsiveWordmark("surface", innerW-2, max(8, innerH-8), 0)
		for _, l := range wordmark {
			lw := lipgloss.Width(l)
			leftPad := max(1, (innerW-lw)/2)
			lines = append(lines, st.SurfaceBg.Render(strings.Repeat(" ", leftPad))+l)
		}
	}

	lines = append(lines, "")
	lines = append(lines, centerLine(st, st.Title.Render("UMBRA // "+strings.ToUpper(string(st.Variant))), innerW))
	lines = append(lines, centerLine(st,
		st.Swatch(st.Accent)+st.SurfaceBg.Render(" ")+
			st.Swatch(st.Accent2)+st.SurfaceBg.Render(" ")+
			st.Swatch(st.Info)+st.SurfaceBg.Render(" ")+
			st.Swatch(st.WarnHex)+st.SurfaceBg.Render(" ")+
			st.Swatch(st.OKCol)+st.SurfaceBg.Render(" ")+
			st.Swatch(st.ErrCol)+st.SurfaceBg.Render("  ")+
			st.Muted.Render(st.Bg+" / "+st.Surface), innerW))
	lines = append(lines, "")

	if m.win {
		distro := "-"
		if d, ok := m.selectedDistro(); ok {
			distro = d.Label
		}
		lines = append(lines, pad+st.Muted.Render("Distro:   ")+st.InfoStyle.Render(distro))
		lines = append(lines, pad+st.Muted.Render("Theme:    ")+st.Normal.Render(string(themeOptions[m.themeIdx])))
		termVal := m.tr.No
		if m.winTerminal {
			termVal = m.tr.Yes
		}
		lines = append(lines, pad+st.Muted.Render("Terminal: ")+st.Normal.Render(termVal))
	} else {
		lines = append(lines, pad+st.Muted.Render("Mode:     ")+st.InfoStyle.Render(string(m.mode())))
		lines = append(lines, pad+st.Muted.Render("Shell:    ")+st.Normal.Render(orDash(string(m.man.Shell.Name))))
		lines = append(lines, pad+st.Muted.Render("Profile:  ")+st.Normal.Render(orDash(string(m.man.Profile))))
		lines = append(lines, pad+st.Muted.Render("Theme:    ")+st.Normal.Render(string(themeOptions[m.themeIdx])))
	}
	return verticalCenter(lines, innerH)
}

// runningProgressBar renders a progress bar + completion ratio for ScreenRunning.
func (m Model) runningProgressBar(st palette.Styles) string {
	done := 0
	for _, r := range m.rows {
		if r.status != "pending" && r.status != "running" {
			done++
		}
	}
	total := len(m.rows)
	barW := 36
	if m.width >= 60 {
		barW = min(38, max(20, m.activeLayout().L.CW-10))
	}
	spin := "◐"
	if !m.noMotion() {
		spin = spinnerFrames[m.frame%len(spinnerFrames)]
	}
	bar := st.Bar(done, total, barW, m.frame, !m.noMotion())
	return st.InfoStyle.Render(spin) + st.SurfaceBg.Render(" ") + bar + st.SurfaceBg.Render(" ") +
		st.Muted.Render(fmt.Sprintf("%d/%d", done, total))
}

func formatDuration(secs float64) string {
	if secs < 0 {
		secs = 0
	}
	total := int(secs)
	return fmt.Sprintf("%d:%02d", total/60, total%60)
}

func centerLine(st palette.Styles, s string, width int) string {
	lw := lipgloss.Width(s)
	padL := max(0, (width-lw)/2)
	return st.SurfaceBg.Render(strings.Repeat(" ", padL)) + s
}
