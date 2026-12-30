package wizard

import (
	"fmt"
	"os"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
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
	level      palette.StatusLevel
	line1      string
	line2      string
	line2Info  string // optional cyan info command appended after line2 (e.g. wsl --export ...)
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
	switch m.screen {
	case ScreenWSL:
		return "WSL"
	case ScreenDistro:
		return "DISTRO"
	case ScreenDistroTarget:
		if d, ok := m.selectedDistro(); ok {
			return "DISTRO · " + strings.ToUpper(d.Family)
		}
		return "DISTRO"
	case ScreenDistroName:
		if d, ok := m.selectedDistro(); ok {
			return "DISTRO · NEW " + strings.ToUpper(d.Family)
		}
		return "DISTRO · NEW"
	case ScreenTerminal:
		return "TERMINAL"
	case ScreenUser:
		return "ACCOUNT"
	case ScreenMode:
		return "MODE"
	case ScreenShell:
		return "SHELL"
	case ScreenProfile:
		return "PROFILE"
	case ScreenTools:
		return "TOOLS"
	case ScreenTheme:
		return "THEME"
	case ScreenPrompt:
		return "PROMPT"
	case ScreenAITools:
		return "AI TOOLS"
	case ScreenAISources:
		return "AI SOURCES"
	case ScreenAgents:
		return "AGENTS"
	case ScreenGH:
		return "GITHUB"
	case ScreenSudo:
		return "SUDO"
	case ScreenReview:
		return "REVIEW"
	case ScreenHandoff:
		return "HANDOFF"
	case ScreenRunning:
		return "PHASES"
	case ScreenFailed:
		return "FAILED"
	case ScreenDone:
		if m.Failed() {
			return "FAILED"
		}
		return "DONE"
	default:
		return "SETUP"
	}
}

func (m Model) sidePanelTitle() string {
	switch m.screen {
	case ScreenDistro:
		return "TARGET"
	case ScreenDistroTarget:
		if d, ok := m.selectedDistro(); ok && len(d.Existing) > 0 {
			return "IN " + d.Existing[0]
		}
		return "TARGET"
	case ScreenDistroName:
		return "RULES"
	case ScreenTools:
		return "DETAIL"
	case ScreenReview:
		return "TARGET"
	case ScreenHandoff:
		return "CARRIED OVER"
	case ScreenUser:
		if m.fromWindows {
			return "FROM WINDOWS"
		}
		return "LIVE PREVIEW"
	case ScreenRunning:
		if m.activeStage != "" {
			return "LOG · " + m.activeStage
		}
		return "LOG"
	case ScreenFailed:
		return "LOG"
	case ScreenDone:
		if m.Failed() {
			return "LOG"
		}
		return "DOCTOR"
	default:
		return "LIVE PREVIEW"
	}
}

func screenChip(s Screen) string {
	switch s {
	case ScreenWSL:
		return "WSL"
	case ScreenDistro, ScreenDistroTarget, ScreenDistroName:
		return "Distro"
	case ScreenTerminal:
		return "Terminal"
	case ScreenUser:
		return "Account"
	case ScreenMode:
		return "Mode"
	case ScreenShell:
		return "Shell"
	case ScreenProfile:
		return "Profile"
	case ScreenTools:
		return "Tools"
	case ScreenTheme:
		return "Theme"
	case ScreenPrompt:
		return "Prompt"
	case ScreenAITools:
		return "AI"
	case ScreenAISources:
		return "Sources"
	case ScreenAgents:
		return "Agents"
	case ScreenGH:
		return "GitHub"
	case ScreenSudo:
		return "Sudo"
	case ScreenReview:
		return "Review"
	case ScreenHandoff:
		return "Handoff"
	default:
		return "Setup"
	}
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

	padBg := func(s string) string {
		vis := lipgloss.Width(s)
		if vis < w {
			s += st.Canvas.Render(strings.Repeat(" ", w-vis))
		} else if vis > w {
			s = lipgloss.NewStyle().MaxWidth(w).Render(s)
		}
		return s
	}
	padSurf := func(s string) string {
		vis := lipgloss.Width(s)
		if vis < w {
			s += st.SurfaceBg.Render(strings.Repeat(" ", w-vis))
		} else if vis > w {
			s = lipgloss.NewStyle().MaxWidth(w).Render(s)
		}
		return s
	}

	// Transition blend applies to panel contents while the single header stays anchored.
	bodySt := st
	if m.trans.active() && !m.noMotion() {
		bodySt = st.Blend(float64(m.trans.frame) / 3.0)
	}

	// Single unified header band separated cleanly from the terminal tab strip.
	var hdrRows []string
	hdrRows = append(hdrRows, padBg("")) // row 0: bg breathing room under terminal tabs
	if lay.TallHeader {
		hdrRows = append(hdrRows, padSurf(""))
		hdrRows = append(hdrRows, padSurf(m.renderUnifiedHeaderRow(st, w)))
		hdrRows = append(hdrRows, padSurf(""))
	} else {
		hdrRows = append(hdrRows, padSurf(m.renderUnifiedHeaderRow(st, w)))
	}
	hdrRows = append(hdrRows, padBg("")) // breathing gap before panels

	// Panels at exact breakpoint columns.
	rawLines := strings.Split(strings.TrimRight(body, "\n"), "\n")
	if m.err != nil {
		rawLines = append([]string{bodySt.Error.Render("Error: " + m.err.Error()), ""}, rawLines...)
	}
	bodyLines := make([]string, 0, len(rawLines)+1)
	gutter := bodySt.SurfaceBg.Render("  ")
	bodyLines = append(bodyLines, "")
	for _, l := range rawLines {
		bodyLines = append(bodyLines, gutter+l)
	}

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
	var rb strings.Builder
	for gi, g := range groups {
		if gi > 0 {
			rb.WriteString(st.SurfaceBg.Render("  "))
		}
		nameRole := "fgMuted"
		if g.active {
			nameRole = "fg"
		}
		rb.WriteString(st.Style(nameRole, "surface", g.active).Render(g.name))
		rb.WriteString(st.SurfaceBg.Render(" "))
		if g.done {
			rb.WriteString(st.StatusGlyphOn(palette.StatusOK, "surface"))
			continue
		}
		if len(g.items) == 0 {
			rb.WriteString(st.Style("fgMuted", "surface", false).Render("◇"))
			continue
		}
		for _, it := range g.items {
			switch it.state {
			case "done":
				rb.WriteString(st.Style("accent", "surface", false).Render("■"))
			case "cur":
				rb.WriteString(st.Style("accent", "surface", true).Render("◆"))
				rb.WriteString(st.SurfaceBg.Render(" "))
				rb.WriteString(st.Style("fg", "surface", true).Render(it.label))
			default:
				rb.WriteString(st.Style("fgMuted", "surface", false).Render("◇"))
			}
			rb.WriteString(st.SurfaceBg.Render(" "))
		}
	}
	rail := strings.TrimRight(rb.String(), " ")

	ver := m.version
	if ver == "" {
		ver = "v3.0.0"
	}
	var rightParts []string
	if w >= 100 {
		rightParts = append(rightParts, m.headerContext())
	}
	if count != "" {
		rightParts = append(rightParts, count)
	}
	if w >= 92 {
		rightParts = append(rightParts, ver)
	}
	right := st.Style("fgMuted", "surface", false).Render(strings.Join(rightParts, " · ")) + st.SurfaceBg.Render("  ")

	lw, rw, mw := lipgloss.Width(left), lipgloss.Width(right), lipgloss.Width(rail)
	if lw+mw+rw+4 <= w {
		// Center the rail organically between left wordmark and right context.
		avail := w - lw - rw
		padL := max(2, (avail-mw)/2)
		padR := max(2, avail-mw-padL)
		return left + st.SurfaceBg.Render(strings.Repeat(" ", padL)) + rail + st.SurfaceBg.Render(strings.Repeat(" ", padR)) + right
	}
	// Compact fallback (e.g. 80 cols): left + rail + count without overflowing.
	shortR := ""
	if count != "" {
		shortR = st.Style("fgMuted", "surface", false).Render(count) + st.SurfaceBg.Render(" ")
	}
	rem := w - lw - lipgloss.Width(shortR) - 2
	if rem > 8 {
		trimmedRail := lipgloss.NewStyle().MaxWidth(rem).Render(rail)
		gap := max(1, w-lw-lipgloss.Width(trimmedRail)-lipgloss.Width(shortR)-2)
		return left + st.SurfaceBg.Render("  ") + trimmedRail + st.SurfaceBg.Render(strings.Repeat(" ", gap)) + shortR
	}
	gap := max(1, w-lw-lipgloss.Width(shortR))
	return left + st.SurfaceBg.Render(strings.Repeat(" ", gap)) + shortR
}

func (m Model) renderHeaderRow(st palette.Styles, w int) string {
	return m.renderUnifiedHeaderRow(st, w)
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

func (m Model) renderUnifiedRail(st palette.Styles, w int) string {
	groups, count := m.railGroups()
	var b strings.Builder
	b.WriteString(st.Canvas.Render(" "))
	for gi, g := range groups {
		if gi > 0 {
			b.WriteString(st.Canvas.Render("  "))
		}
		nameRole := "fgMuted"
		if g.active {
			nameRole = "fg"
		}
		b.WriteString(st.Style(nameRole, "bg", g.active).Render(g.name))
		b.WriteString(st.Canvas.Render(" "))
		if g.done {
			b.WriteString(st.StatusGlyphOn(palette.StatusOK, "bg"))
			continue
		}
		if len(g.items) == 0 {
			b.WriteString(st.Style("fgMuted", "bg", false).Render("◇"))
			continue
		}
		for _, it := range g.items {
			switch it.state {
			case "done":
				b.WriteString(st.Style("accent", "bg", false).Render("■"))
			case "cur":
				b.WriteString(st.Style("accent", "bg", true).Render("◆"))
				b.WriteString(st.Canvas.Render(" "))
				b.WriteString(st.Style("fg", "bg", true).Render(it.label))
			default:
				b.WriteString(st.Style("fgMuted", "bg", false).Render("◇"))
			}
			b.WriteString(st.Canvas.Render(" "))
		}
	}
	left := b.String()
	if count == "" {
		return left
	}
	right := st.Style("fgMuted", "bg", false).Render(count) + st.Canvas.Render(" ")
	gap := w - lipgloss.Width(left) - lipgloss.Width(right)
	if gap < 1 {
		return left
	}
	return left + st.Canvas.Render(strings.Repeat(" ", gap)) + right
}

func (m Model) activeBanner() *bannerMsg {
	if m.banner != nil {
		return m.banner
	}
	switch m.screen {
	case ScreenDistro:
		if d, ok := m.selectedDistro(); ok && len(d.Existing) > 0 {
			line := fmt.Sprintf(m.tr.DistroInstalledAs, d.Label, d.Existing[0])
			return &bannerMsg{level: palette.StatusInfo, line1: line}
		}
	case ScreenDistroTarget:
		if d, ok := m.selectedDistro(); ok && len(d.Existing) > 0 && m.distroTargetInto {
			name := d.Existing[0]
			return &bannerMsg{
				level:     palette.StatusWarn,
				line1:     fmt.Sprintf(m.tr.DistroTargetWarn, name),
				line2:     "Back up first: ",
				line2Info: fmt.Sprintf("wsl --export %s %s.tar", name, name),
			}
		}
	case ScreenReview:
		return &bannerMsg{level: palette.StatusInfo, line1: "Nothing has changed on this machine yet."}
	case ScreenUser:
		if m.fromWindows {
			return &bannerMsg{level: palette.StatusOK, line1: m.tr.ResumeBanner, line2: "Distro, theme and terminal came along."}
		}
	case ScreenRunning:
		if m.slowWarning != "" {
			return &bannerMsg{
				level: palette.StatusWarn,
				line1: m.slowWarning,
				line2: "ctrl+c stops after this phase. Phases that passed are kept.",
			}
		}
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
	line1 := st.Canvas.Render("  ") + chip + st.Canvas.Render(" ") + st.Style("fg", "bg", false).Render(bn.line1)
	line2 := ""
	if bn.line2 != "" || bn.line2Info != "" {
		indent := st.Canvas.Render(strings.Repeat(" ", 3+chipW))
		line2 = indent + st.Style("fgMuted", "bg", false).Render(bn.line2)
		if bn.line2Info != "" {
			line2 += st.Style("info", "bg", false).Render(bn.line2Info)
		}
	}
	return line1, line2
}

func (m Model) renderFooterRow(st palette.Styles, w int) string {
	type kv struct{ k, d string }
	var keys []kv
	right := ""

	switch m.screen {
	case ScreenDistro:
		keys = []kv{{"↑↓", "move"}, {"enter", "choose"}, {"esc", "back"}, {"q", "quit"}}
		if m.winState.WSLVersion != "" {
			right = "WSL " + m.winState.WSLVersion
		}
	case ScreenDistroTarget:
		keys = []kv{{"↑↓", "move"}, {"enter", "choose"}, {"esc", "back"}, {"q", "quit"}}
		if m.winState.WSLVersion != "" {
			right = "WSL " + m.winState.WSLVersion
		}
	case ScreenDistroName:
		keys = []kv{{"tab", "use suggestion"}, {"enter", "continue"}, {"esc", "back"}, {"q", "quit"}}
		if m.winState.WSLVersion != "" {
			right = "WSL " + m.winState.WSLVersion
		}
	case ScreenTools:
		if m.tree.filtering {
			keys = []kv{{"↑↓", "move"}, {"space", "tick"}, {"esc", "clear"}, {"enter", "next"}}
		} else {
			keys = []kv{{"↑↓", "move"}, {"←→", "fold"}, {"space", "tick"}, {"/", "filter"}, {"a n r", "all none reset"}, {"enter", "next"}}
		}
		sel, total, _, _ := toolSummary(m.cat, m.ticks, m.man.Profile, m.mode())
		right = fmt.Sprintf("%d of %d", sel, total)
	case ScreenReview:
		keys = []kv{{"←→", "button"}, {"enter", "start"}, {"esc", "back"}, {"t", "theme"}, {"q", "quit"}}
		if m.win && m.winState.WSLVersion != "" {
			right = "WSL " + m.winState.WSLVersion
		}
	case ScreenHandoff:
		keys = []kv{{"ctrl+c", "stop after this step"}, {"l", "log"}}
		right = "about a minute"
	case ScreenRunning:
		keys = []kv{{"l", "full log"}, {"ctrl+c", "stop after this phase"}}
		if p := m.logPath(); p != "" {
			right = "log: " + p
		}
	case ScreenFailed:
		keys = []kv{{"enter", "exit"}, {"l", "full log"}, {"c", "copy resume command"}}
		right = "exit code 1"
	case ScreenDone:
		if m.Failed() {
			keys = []kv{{"enter", "exit"}, {"l", "full log"}, {"c", "copy resume command"}}
			right = "exit code 1"
		} else {
			keys = []kv{{"enter", "exit"}, {"l", "log"}}
			right = fmt.Sprintf("exit code %d", m.ExitCode())
		}
	default:
		if m.typing() {
			keys = []kv{{"tab", "next field"}, {"enter", "continue"}, {"esc", "back"}, {"ctrl+c", "quit"}}
		} else {
			keys = []kv{{"↑↓", "move"}, {"enter", "continue"}, {"esc", "back"}, {"t", "theme (" + string(themeOptions[m.themeIdx]) + ")"}, {"q", "quit"}}
		}
	}

	var b strings.Builder
	b.WriteString(st.SurfaceBg.Render("  "))
	for i, item := range keys {
		if i > 0 {
			b.WriteString(st.SurfaceBg.Render("   "))
		}
		b.WriteString(st.FooterKey.Render(item.k))
		b.WriteString(st.SurfaceBg.Render(" "))
		b.WriteString(st.FooterDesc.Render(item.d))
	}
	left := b.String()
	if right == "" {
		return left
	}
	rightStr := st.Style("fgMuted", "surface", false).Render(right) + st.SurfaceBg.Render("  ")
	gap := w - lipgloss.Width(left) - lipgloss.Width(rightStr)
	if gap < 1 {
		return left
	}
	return left + st.SurfaceBg.Render(strings.Repeat(" ", gap)) + rightStr
}

func (m Model) renderSidePanel(st palette.Styles, lay Layout) []string {
	innerW := lay.R.W - 2
	innerH := lay.R.H - 2
	compact := lay.Size == SizeCompact
	switch m.screen {
	case ScreenDistro:
		return m.renderDistroSide(st, innerW, innerH, compact)
	case ScreenDistroTarget:
		return m.renderDistroTargetSide(st, innerW)
	case ScreenDistroName:
		return m.renderDistroNameSide(st, innerW)
	case ScreenTools:
		return m.renderToolsDetailSide(st, innerW)
	case ScreenPrompt:
		return m.renderPromptSide(st, innerW, innerH)
	case ScreenReview:
		return m.renderReviewSide(st, innerW, innerH, compact)
	case ScreenHandoff:
		return m.renderHandoffSide(st, innerW)
	case ScreenUser:
		if m.fromWindows {
			return m.renderFromWindowsSide(st, innerW)
		}
		return m.renderPreviewLines(st, innerW, innerH)
	case ScreenRunning:
		return m.renderRunningLogSide(st, innerW, innerH)
	case ScreenFailed:
		return m.renderFailedSide(st, innerW, innerH)
	case ScreenDone:
		if m.Failed() {
			return m.renderFailedSide(st, innerW, innerH)
		}
		return m.renderDoneSide(st, innerW)
	default:
		return m.renderPreviewLines(st, innerW, innerH)
	}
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
