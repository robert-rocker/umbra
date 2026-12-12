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

// motionDisabled respects NO_COLOR and UMBRA_NO_MOTION for accessible/static terminals.
func motionDisabled() bool {
	return os.Getenv("NO_COLOR") != "" || os.Getenv("UMBRA_NO_MOTION") == "1"
}

// animTick drives smooth Corona border flow, header light-sweep, and running spinners.
func animTick() tea.Cmd {
	return tea.Tick(120*time.Millisecond, func(t time.Time) tea.Msg { return tickMsg(t) })
}

func (m Model) panelTitle() string {
	switch m.screen {
	case ScreenWSL:
		return "WSL"
	case ScreenDistro:
		return "DISTRO"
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
	case ScreenRunning:
		return "INSTALLING"
	case ScreenDone:
		return "DONE"
	default:
		return "SETUP"
	}
}

func screenChip(s Screen) string {
	switch s {
	case ScreenWSL:
		return "WSL"
	case ScreenDistro:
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
	default:
		return "Setup"
	}
}

// renderSplash draws the centered 17-line Umbra Eclipse + ANSI Shadow ASCII logo on a full-bleed
// canvas while host/WSL state detection or relaunch handoff initializes.
func (m Model) renderSplash(st palette.Styles) string {
	w, h := m.width, m.height
	bgLine := func(s string) string {
		vis := lipgloss.Width(s)
		if vis < w {
			s += st.Canvas.Render(strings.Repeat(" ", w-vis))
		}
		return s
	}

	shineFrame := (m.frame % 60) + 1
	banner := st.SplashBanner(shineFrame)
	var content []string
	content = append(content, banner...)
	content = append(content, "")
	content = append(content, st.Subtitle.Render(m.tr.Tagline))
	content = append(content, "")
	barW := min(44, max(16, w-10))
	content = append(content, st.ProgressBar(0, 0, barW, m.frame))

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

// renderFullWindow paints an edge-to-edge W x H canvas with zero outer margins, animated flowing
// Corona gradient borders, interactive step rail, and a right-hand live preview pane featuring
// the big 17-line Umbra ASCII logo and authentic fastfetch OS art.
func (m Model) renderFullWindow(st palette.Styles, body string) string {
	w, h := m.width, m.height
	padBg := func(s string) string {
		vis := lipgloss.Width(s)
		if vis < w {
			s += st.Canvas.Render(strings.Repeat(" ", w-vis))
		}
		return s
	}

	// Row 0: Header bar (Corona-swept UMBRA // SETUP on left, target/theme badge on right).
	shineFrame := (m.frame % 75) + 1
	leftHdr := st.Sweep("UMBRA", shineFrame) +
		st.Rule.Render(" // ") +
		st.StepOn.Render("SETUP") +
		st.Canvas.Render("  ") +
		st.Subtitle.Render(m.tr.Tagline)
	var rightParts []string
	if m.env.Target != "" {
		rightParts = append(rightParts, fmt.Sprintf("%s (%s/%s)", m.env.Target, m.env.OS, m.env.Arch))
	}
	if !m.win && m.env.PackageManager != "" {
		rightParts = append(rightParts, m.env.PackageManager)
	}
	rightParts = append(rightParts, "["+string(themeOptions[m.themeIdx])+"]")
	rightHdr := st.Subtitle.Render(strings.Join(rightParts, " · "))
	gap := w - lipgloss.Width(leftHdr) - lipgloss.Width(rightHdr)
	var hdrRow string
	if gap >= 1 {
		hdrRow = leftHdr + st.Canvas.Render(strings.Repeat(" ", gap)) + rightHdr
	} else {
		hdrRow = padBg(leftHdr)
	}

	// Row 1: Step rail + Step X of Y.
	railRow := padBg(m.renderStepRail(st))

	// Body area: H - 3 rows (header + rail + footer), flush edge-to-edge (zero outer margins).
	mainH := max(6, h-3)
	rawLines := strings.Split(strings.TrimRight(body, "\n"), "\n")
	if m.err != nil {
		rawLines = append([]string{st.Error.Render("Error: " + m.err.Error()), ""}, rawLines...)
	}
	// Prepend 1 space of left inner gutter on st.Surface so text never touches the vertical border.
	bodyLines := make([]string, 0, len(rawLines))
	gutter := st.SurfaceBg.Render(" ")
	for _, l := range rawLines {
		bodyLines = append(bodyLines, gutter+l)
	}

	var mainBlock string
	if w >= 104 && m.screen != ScreenDistro {
		leftW := w * 55 / 100
		rightW := w - leftW
		leftPanel := st.Panel(m.panelTitle(), bodyLines, leftW, mainH, true, m.frame)
		previewLines := m.renderPreviewLines(st, rightW-2)
		rightPanel := st.Panel("LIVE PREVIEW", previewLines, rightW, mainH, false, m.frame)
		mainBlock = lipgloss.JoinHorizontal(lipgloss.Top, leftPanel, rightPanel)
	} else {
		mainBlock = st.Panel(m.panelTitle(), bodyLines, w, mainH, true, m.frame)
	}

	// Bottom row: Compact keybinding footer on st.Bg.
	footer := m.renderFooter(st)
	return hdrRow + "\n" + railRow + "\n" + mainBlock + "\n" + padBg(footer)
}

func (m Model) renderStepRail(st palette.Styles) string {
	f := m.flow()
	curIdx := slices.Index(f, m.screen)
	if curIdx < 0 {
		switch {
		case m.screen == ScreenSudo || (m.screen == ScreenUser && m.askPassword):
			curIdx = len(f) - 2
		case m.screen == ScreenRunning || m.screen == ScreenDone:
			curIdx = len(f)
		}
	}

	var parts []string
	for i, s := range f {
		label := screenChip(s)
		switch {
		case i < curIdx:
			parts = append(parts, st.StepDone.Render("■ "+label))
		case i == curIdx:
			parts = append(parts, st.StepOn.Render("◆ "+label))
		default:
			parts = append(parts, st.StepOff.Render("◇ "+label))
		}
	}
	sep := st.Rule.Render(" › ")
	rail := strings.Join(parts, sep)
	if stepTxt := m.renderStep(st); stepTxt != "" {
		rail += st.Canvas.Render("   ") + st.Subtitle.Render(stepTxt)
	}
	return rail
}

func (m Model) renderFooter(st palette.Styles) string {
	item := func(k, desc string) string {
		return st.FooterKey.Render(k) + st.Canvas.Render(" ") + st.FooterDesc.Render(desc)
	}
	sep := st.Rule.Render(" · ")
	if m.screen == ScreenRunning {
		return item("Ctrl+C / q", "stop safely")
	}
	if m.screen == ScreenDone {
		return strings.Join([]string{item("Enter / q", "exit"), item("t", "cycle theme")}, sep)
	}
	if m.typing() {
		return strings.Join([]string{item("Enter", "continue"), item("Esc", "back"), item("Ctrl+C", "quit")}, sep)
	}
	return strings.Join([]string{
		item("↑/↓", "move"),
		item("Enter", "continue"),
		item("Esc", "back"),
		item("t", "theme ("+string(themeOptions[m.themeIdx])+")"),
		item("q", "quit"),
	}, sep)
}

// renderPreviewLines fills the right-hand LIVE PREVIEW panel with the big 17-line Umbra Eclipse
// + ANSI Shadow ASCII logo (or authentic fastfetch OS art on Windows/WSL screens), live theme
// color swatches, and current selection state.
func (m Model) renderPreviewLines(st palette.Styles, innerW int) []string {
	var lines []string
	pad := st.SurfaceBg.Render(" ")

	useWindowsLogo := m.win && (m.screen == ScreenWSL || m.screen == ScreenTerminal)
	if useWindowsLogo {
		for _, l := range st.FastfetchLogo("powershell", "windows") {
			lines = append(lines, l)
		}
	} else {
		wordmark := st.PreviewWordmark(0)
		for _, l := range wordmark {
			lw := lipgloss.Width(l)
			leftPad := max(1, (innerW-lw)/2)
			lines = append(lines, st.SurfaceBg.Render(strings.Repeat(" ", leftPad))+l)
		}
	}

	lines = append(lines, "")
	lines = append(lines, pad+st.Title.Render("UMBRA // "+strings.ToUpper(string(st.Variant))))
	lines = append(lines, pad+
		st.Swatch(st.Accent)+st.SurfaceBg.Render(" ")+
		st.Swatch(st.Accent2)+st.SurfaceBg.Render(" ")+
		st.Swatch(st.Info)+st.SurfaceBg.Render(" ")+
		st.Swatch(st.WarnHex)+st.SurfaceBg.Render(" ")+
		st.Swatch(st.OKCol)+st.SurfaceBg.Render(" ")+
		st.Swatch(st.ErrCol)+st.SurfaceBg.Render("  ")+
		st.Muted.Render(st.Bg+" / "+st.Surface))
	lines = append(lines, "")

	if m.win {
		distro := "-"
		if m.distroIdx >= 0 && m.distroIdx < len(m.winState.Distros) {
			distro = m.winState.Distros[m.distroIdx].Label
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
	return lines
}

// runningProgressBar renders an animated Corona progress bar + completion ratio for ScreenRunning.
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
		barW = min(44, max(20, m.width/3))
	}
	spin := spinnerFrames[m.frame%len(spinnerFrames)]
	bar := st.ProgressBar(done, total, barW, m.frame)
	return st.InfoStyle.Render(spin) + st.SurfaceBg.Render(" ") + bar + st.SurfaceBg.Render(" ") +
		st.Muted.Render(fmt.Sprintf("%d/%d", done, total))
}
