package wizard

import (
	"fmt"
	"io"
	"os"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/tui/internal/palette"
)

// New redesign messages (Section 8).
type (
	distroTargetMsg struct{ Into bool }
	handoffStepMsg  struct {
		Step    string
		Status  string
		Seconds float64
	}
)

// logEntry is one timestamped line in the 200-line live LOG ring buffer.
type logEntry struct {
	ts     string
	text   string
	status string // "", "ok", "run", "error", "warn"
}

const maxLogLines = 200

func (m *Model) appendLog(ts, text, status string) {
	text = strings.Join(strings.Fields(text), " ")
	if text == "" {
		return
	}
	m.logLines = append(m.logLines, logEntry{ts: ts, text: text, status: status})
	if len(m.logLines) > maxLogLines {
		m.logLines = m.logLines[len(m.logLines)-maxLogLines:]
	}
}

func (m Model) selectedDistro() (umbra.DistroOption, bool) {
	if m.distroIdx >= 0 && m.distroIdx < len(m.winState.Distros) {
		return m.winState.Distros[m.distroIdx], true
	}
	return umbra.DistroOption{}, false
}

func (m Model) logPath() string {
	if m.win {
		return m.winRep.LogPath
	}
	return m.rep.LogPath
}

// ---- DistroTarget screen ("Install into <name>" vs "Create a new <family> distro") ----

func (m Model) updateDistroTarget(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up", "k", "down", "j":
		m.distroTargetInto = !m.distroTargetInto
	case "enter":
		into := m.distroTargetInto
		return m, func() tea.Msg { return distroTargetMsg{Into: into} }
	case "esc":
		return m.backWithTrans()
	}
	return m, nil
}

func (m Model) viewDistroTarget(b *strings.Builder, st palette.Styles) {
	d, ok := m.selectedDistro()
	if !ok {
		return
	}
	existing := ""
	if len(d.Existing) > 0 {
		existing = d.Existing[0]
	}
	b.WriteString(st.Title.Render(fmt.Sprintf(m.tr.DistroTargetTitle, d.Label, existing)) + "\n")
	b.WriteString(st.Muted.Render("Choose where Umbra sets up "+d.Label+".") + "\n\n")

	m.writeRadioOption(b, st, m.distroTargetInto,
		fmt.Sprintf(m.tr.DistroTargetInto, existing),
		m.tr.DistroTargetIntoDesc)
	b.WriteString("\n")
	m.writeRadioOption(b, st, !m.distroTargetInto,
		fmt.Sprintf(m.tr.DistroTargetNew, d.Label),
		fmt.Sprintf(m.tr.DistroTargetNewDesc, d.Label, existing))
}

func (m Model) renderDistroTargetSide(st palette.Styles, innerW int) []string {
	d, ok := m.selectedDistro()
	existing := ""
	if ok && len(d.Existing) > 0 {
		existing = d.Existing[0]
	}
	pad := st.SurfaceBg.Render("  ")
	lines := []string{
		"",
		pad + st.Title.Render("What Umbra changes"),
		"",
		pad + st.OK.Render("+") + st.SurfaceBg.Render(" ") + st.Normal.Render("packages    ") + st.Muted.Render("system + mise"),
		pad + st.OK.Render("+") + st.SurfaceBg.Render(" ") + st.Normal.Render("shell       ") + st.Muted.Render("fish/zsh, Umbra config"),
		pad + st.Warn.Render("~") + st.SurfaceBg.Render(" ") + st.Normal.Render("dotfiles    ") + st.Muted.Render("backed up first"),
		pad + st.Muted.Render("=") + st.SurfaceBg.Render(" ") + st.Normal.Render("your files  ") + st.Muted.Render("not touched"),
		"",
		pad + st.Title.Render("Detected"),
		"",
		pad + st.Muted.Render("distro    ") + st.Normal.Render(orDash(existing)),
		pad + st.Muted.Render("version   ") + st.Normal.Render("WSL 2"),
	}
	if len(d.Existing) > 1 {
		lines = append(lines, pad+st.Muted.Render("others    ")+st.Normal.Render(strings.Join(d.Existing[1:], ", ")))
	}
	return lines
}

// ---- DistroName screen (live pure validateDistroName + tab suggestion) ----

func (m Model) allExistingDistros() []string {
	if len(m.winState.AllInstalled) > 0 {
		return m.winState.AllInstalled
	}
	var out []string
	for _, d := range m.winState.Distros {
		out = append(out, d.Existing...)
	}
	return out
}

func (m Model) updateDistroName(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	d, _ := m.selectedDistro()
	existing := m.allExistingDistros()
	sugg := suggestDistroName(d.Family, existing)

	switch msg.String() {
	case "esc":
		return m.backWithTrans()
	case "tab":
		m.distroCustomName = sugg
		m.msg = ""
		return m, nil
	case "backspace":
		if r := []rune(m.distroCustomName); len(r) > 0 {
			m.distroCustomName = string(r[:len(r)-1])
		}
		m.msg = ""
		return m, nil
	case "enter":
		rules := validateDistroName(m.distroCustomName, existing)
		if !distroNameValid(rules) {
			if distroNameTaken(m.distroCustomName, existing) {
				m.msg = fmt.Sprintf(m.tr.DistroNameTaken, strings.TrimSpace(m.distroCustomName))
			} else {
				m.msg = "Name must start with a letter or digit and use only letters, digits, . - _"
			}
			return m, nil
		}
		m.msg = ""
		return m.nextWithTrans()
	default:
		if msg.Text != "" && !strings.ContainsAny(msg.Text, "\r\n\t") {
			m.distroCustomName += msg.Text
			m.msg = ""
		}
	}
	return m, nil
}

func (m Model) viewDistroName(b *strings.Builder, st palette.Styles) {
	d, _ := m.selectedDistro()
	existing := m.allExistingDistros()
	rules := validateDistroName(m.distroCustomName, existing)
	taken := distroNameTaken(m.distroCustomName, existing)
	invalid := m.msg != "" || taken || (m.distroCustomName != "" && !distroNameValid(rules))

	b.WriteString(st.Title.Render(fmt.Sprintf(m.tr.DistroNameTitle, d.Label)) + "\n")
	b.WriteString(st.Muted.Render("You use this name with wsl -d. It is set once and kept.") + "\n\n")
	b.WriteString(st.Normal.Render("Distro name") + "\n")

	borderRole := "accent"
	if invalid {
		borderRole = "error"
	}
	boxW := min(40, max(24, m.activeLayout().L.CW))
	for _, line := range st.InputBox(m.distroCustomName, boxW, borderRole, true) {
		b.WriteString(markFocus + line + "\n")
	}

	if m.msg != "" {
		b.WriteString(markFocus + st.StatusGlyph(palette.StatusError) + st.SurfaceBg.Render(" ") + st.Error.Render(m.msg) + "\n")
	} else if taken {
		b.WriteString(markFocus + st.StatusGlyph(palette.StatusError) + st.SurfaceBg.Render(" ") +
			st.Error.Render(fmt.Sprintf(m.tr.DistroNameTaken, strings.TrimSpace(m.distroCustomName))) + "\n")
	} else {
		b.WriteString("\n")
	}

	sugg := suggestDistroName(d.Family, existing)
	b.WriteString("\n" + st.Muted.Render(fmt.Sprintf(m.tr.DistroNameSuggested, sugg)) + "\n")
}

func (m Model) renderDistroNameSide(st palette.Styles, innerW int) []string {
	existing := m.allExistingDistros()
	rules := validateDistroName(m.distroCustomName, existing)
	pad := st.SurfaceBg.Render("  ")

	lines := []string{"", pad + st.Muted.Render("Checked as you type"), ""}
	for _, r := range rules {
		lv := palette.StatusOK
		txtStyle := st.Muted
		if !r.OK {
			lv = palette.StatusError
			txtStyle = st.Normal
		}
		lines = append(lines, pad+st.StatusGlyph(lv)+st.SurfaceBg.Render(" ")+txtStyle.Render(r.Label))
	}

	lines = append(lines, "", pad+st.Title.Render("Existing distros"), "")
	if len(existing) == 0 {
		lines = append(lines, pad+st.Muted.Render("none installed yet"))
	}
	for _, ex := range existing {
		style := st.Normal
		if strings.EqualFold(strings.TrimSpace(ex), strings.TrimSpace(m.distroCustomName)) {
			style = st.Error
		}
		lines = append(lines, pad+st.Muted.Render("· ")+style.Render(ex))
	}
	return lines
}

// ---- Redesigned Distro side panel (full/small fastfetch logo) ----

func (m Model) renderDistroSide(st palette.Styles, innerW, innerH int, compact bool) []string {
	d, ok := m.selectedDistro()
	if !ok {
		return m.renderPreviewLines(st, innerW, innerH)
	}
	footerRows := 4
	if compact {
		footerRows = 5
	}
	var lines []string
	lines = append(lines, st.ResponsiveDistroLogo(d.Family, innerW, innerH, footerRows)...)
	lines = append(lines, "")
	if compact {
		lines = append(lines, centerLine(st, st.Title.Render(d.Label), innerW))
		lines = append(lines, centerLine(st, st.Muted.Render(m.distroShortDesc(d.Family)), innerW))
		if len(d.Existing) > 0 {
			lines = append(lines, "", centerLine(st, st.OK.Render("✓ "+d.Existing[0]), innerW))
		}
	} else {
		lines = append(lines, centerLine(st, st.Title.Render(d.Label+" · "+m.distroShortDesc(d.Family)), innerW))
		if len(d.Existing) > 0 {
			lines = append(lines, centerLine(st, st.OK.Render("✓ installed · "+strings.Join(d.Existing, ", ")), innerW))
		}
	}
	return verticalCenter(lines, innerH)
}

func (m Model) distroShortDesc(family string) string {
	switch family {
	case "ubuntu":
		return "the most common"
	case "fedora":
		return "recent, close to upstream"
	case "arch":
		return "rolling, minimal"
	case "powershell":
		return "native Windows, <200 ms"
	default:
		return family
	}
}

func (m Model) writeRadioOption(b *strings.Builder, st palette.Styles, selected bool, label, desc string) {
	mark := "( )"
	prefix := "  "
	labelStyle := st.Normal
	markStyle := st.Muted
	if selected {
		mark = "(●)"
		prefix = "› "
		labelStyle = st.Title
		markStyle = st.Selected
	}
	focus := ""
	if selected {
		focus = markFocus
	}
	b.WriteString(focus + st.Selected.Render(prefix) + markStyle.Render(mark) + st.SurfaceBg.Render(" ") + labelStyle.Render(label) + "\n")
	if desc != "" {
		b.WriteString(focus + st.SurfaceBg.Render("      ") + st.Muted.Render(desc) + "\n")
	}
}

// ---- Redesigned Tools Tree Screen ----

func (m Model) updateToolsTree(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	rows := m.tree.rows(m.cat, m.ticks, m.man.Profile, m.mode())
	if m.tree.cursor >= len(rows) && len(rows) > 0 {
		m.tree.cursor = len(rows) - 1
	}

	if m.tree.filtering {
		switch key {
		case "esc":
			m.tree.filtering = false
			m.tree.filter = ""
			m.tree.cursor = 0
			return m, nil
		case "enter":
			m.tree.filtering = false
			return m, nil
		case "backspace":
			if r := []rune(m.tree.filter); len(r) > 0 {
				m.tree.filter = string(r[:len(r)-1])
				m.tree.cursor = 0
			}
			return m, nil
		case "up", "down":
			m.tree.cursor = moveCursor(key, m.tree.cursor, len(rows))
			return m, nil
		case "space", " ":
			m.toggleTreeRow(rows)
			return m, nil
		default:
			if msg.Text != "" && !strings.ContainsAny(msg.Text, "\r\n\t") {
				m.tree.filter += msg.Text
				m.tree.cursor = 0
			}
			return m, nil
		}
	}

	switch key {
	case "up", "k", "down", "j":
		m.tree.cursor = moveCursor(key, m.tree.cursor, len(rows))
	case "left", "h":
		if m.tree.cursor < len(rows) {
			r := rows[m.tree.cursor]
			if r.IsCategory && r.Open {
				m.tree.open[r.Category] = false
				if !m.noMotion() {
					m.tree.animCat = r.Category
					m.tree.animDir = -1
					m.tree.animRows = min(4, r.TotalCount)
					m.foldAnim = m.tree.animRows
					return m, animTick()
				}
			} else if !r.IsCategory {
				for i := m.tree.cursor - 1; i >= 0; i-- {
					if rows[i].IsCategory && rows[i].Category == r.Category {
						m.tree.cursor = i
						break
					}
				}
			}
		}
	case "right", "l":
		if m.tree.cursor < len(rows) {
			r := rows[m.tree.cursor]
			if r.IsCategory && !r.Open {
				m.tree.open[r.Category] = true
				if !m.noMotion() {
					m.tree.animCat = r.Category
					m.tree.animDir = 1
					m.tree.animRows = 1
					m.foldAnim = min(4, r.TotalCount)
					return m, animTick()
				}
			}
		}
	case "/":
		m.tree.filtering = true
		m.tree.cursor = 0
	case "a": // select all unlocked tools
		m.ticks = cloneTicks(m.ticks)
		for _, t := range m.cat.Tools {
			if t.Category != "ai" && m.shown(t) {
				m.ticks[t.ID] = true
			}
		}
	case "n": // select none
		m.ticks = cloneTicks(m.ticks)
		for _, t := range m.cat.Tools {
			if t.Category != "ai" && m.shown(t) {
				m.ticks[t.ID] = false
			}
		}
	case "r": // reset to profile defaults
		m.ticks = m.profileTicks(m.man.Profile)
	case "space", " ", "x":
		m.toggleTreeRow(rows)
	case "enter":
		m.commitToolsDelta()
		return m.nextWithTrans()
	case "esc":
		return m.backWithTrans()
	}
	return m, nil
}

func (m *Model) toggleTreeRow(rows []treeRow) {
	if m.tree.cursor < 0 || m.tree.cursor >= len(rows) {
		return
	}
	r := rows[m.tree.cursor]
	m.ticks = cloneTicks(m.ticks)
	if r.IsCategory {
		// Toggle all unlocked children of category: if all on -> turn off, else turn all on.
		allOn := true
		for _, t := range m.cat.Tools {
			c := t.Category
			if c == "" {
				c = "other"
			}
			if c == r.Category && m.shown(t) && !m.ticks[t.ID] {
				allOn = false
				break
			}
		}
		for _, t := range m.cat.Tools {
			c := t.Category
			if c == "" {
				c = "other"
			}
			if c == r.Category && m.shown(t) {
				m.ticks[t.ID] = !allOn
			}
		}
		return
	}
	if r.Locked {
		return
	}
	m.ticks[r.Tool.ID] = !m.ticks[r.Tool.ID]
}

func (m *Model) commitToolsDelta() {
	var d umbra.ToolDelta
	for _, t := range m.catalogTools(false) {
		switch on, in := m.ticks[t.ID], inProfile(t, m.man.Profile); {
		case on && !in:
			d.Add = append(d.Add, t.ID)
		case !on && in:
			d.Remove = append(d.Remove, t.ID)
		}
	}
	d.Add = append(d.Add, m.hiddenIDs(m.man.Tools.Add, false)...)
	d.Remove = append(d.Remove, m.hiddenIDs(m.man.Tools.Remove, false)...)
	m.man.Tools = d
}

func (m Model) viewToolsTree(b *strings.Builder, st palette.Styles) {
	sel, total, added, removed := toolSummary(m.cat, m.ticks, m.man.Profile, m.mode())
	rows := m.tree.rows(m.cat, m.ticks, m.man.Profile, m.mode())
	cw := max(36, m.activeLayout().L.CW)

	if m.tree.filtering || m.tree.filter != "" {
		matches := 0
		for _, r := range rows {
			if !r.IsCategory {
				matches++
			}
		}
		b.WriteString(st.Selected.Render("/") + st.SurfaceBg.Render(" ") + st.Normal.Render(m.tree.filter) +
			st.SurfaceBg.Render("  ") + st.Muted.Render(fmt.Sprintf("%d matches", matches)) + "\n")
		b.WriteString(st.Style("border", "surface", false).Render(strings.Repeat("─", min(cw, 40))) + "\n\n")
	} else {
		b.WriteString(st.Title.Render(m.tr.ToolsTitle) + "\n")
		b.WriteString(st.Muted.Render(fmt.Sprintf(m.tr.ToolsSummary, sel, total, added, removed)) + "\n\n")
	}

	lo, hi := m.treeWindow(len(rows))
	for i := lo; i < hi; i++ {
		r := rows[i]
		focused := i == m.tree.cursor
		lead := "  "
		if focused {
			lead = "› "
			b.WriteString(markFocus)
		}
		if r.IsCategory {
			caret := "▸"
			if r.Open {
				caret = "▾"
			}
			mk := r.categoryMarker()
			mkStyle := st.Muted
			if r.SelectedCount > 0 {
				mkStyle = st.Selected
			}
			line := st.Selected.Render(lead) +
				st.Muted.Render(caret+" ") +
				mkStyle.Render(mk) +
				st.SurfaceBg.Render(" ") +
				st.Title.Render(r.Category) +
				st.SurfaceBg.Render("  ") +
				st.Muted.Render(fmt.Sprintf("%d of %d", r.SelectedCount, r.TotalCount))
			b.WriteString(line + "\n")
			continue
		}

		branch := "├"
		if r.Last {
			branch = "└"
		}
		box := "[ ]"
		boxStyle := st.Muted
		if r.Checked {
			box = "[■]"
			boxStyle = st.Selected
		}
		if r.Locked {
			boxStyle = st.Muted
		}
		nameStyle := st.Normal
		if r.Locked {
			nameStyle = st.Muted
		} else if focused {
			nameStyle = st.Title
		}
		line := st.Selected.Render(lead) +
			st.Style("border", "surface", false).Render("  "+branch+" ") +
			boxStyle.Render(box) +
			st.SurfaceBg.Render(" ") +
			nameStyle.Render(r.Tool.ID)
		if r.Locked {
			line += st.SurfaceBg.Render("  ") + st.Muted.Render("locked · "+r.LockReason)
		} else if r.Checked != r.InDefault {
			if r.Checked {
				line += st.SurfaceBg.Render("  ") + st.OK.Render("+ added")
			} else {
				line += st.SurfaceBg.Render("  ") + st.Warn.Render("− removed")
			}
		}
		b.WriteString(line + "\n")
	}
	if m.width == 0 {
		b.WriteString("\n" + st.Muted.Render(m.tr.HelpTicks))
	}
}

func (m Model) treeWindow(n int) (lo, hi int) {
	size := n
	if m.height >= 16 {
		size = max(6, m.activeLayout().L.H-7)
	}
	if size >= n {
		return 0, n
	}
	lo = min(max(0, m.tree.cursor-size/2), n-size)
	return lo, lo + size
}

func (m Model) renderToolsDetailSide(st palette.Styles, innerW int) []string {
	rows := m.tree.rows(m.cat, m.ticks, m.man.Profile, m.mode())
	pad := st.SurfaceBg.Render("  ")
	lines := []string{""}

	if m.tree.cursor >= 0 && m.tree.cursor < len(rows) {
		r := rows[m.tree.cursor]
		if r.IsCategory {
			lines = append(lines,
				pad+st.Title.Render(r.Category),
				pad+st.Muted.Render(fmt.Sprintf("%d of %d selected", r.SelectedCount, r.TotalCount)),
				"",
				pad+st.Muted.Render("space toggles the whole group."),
				pad+st.Muted.Render("← / → folds or unfolds."),
			)
		} else {
			t := r.Tool
			lines = append(lines, pad+st.Title.Render(t.ID))
			meta := t.Category
			if r.InDefault {
				meta += " · default"
			}
			if t.WorkSafe {
				meta += " · work-safe"
			}
			lines = append(lines, pad+st.Muted.Render(meta), "")
			if r.Locked {
				lines = append(lines,
					pad+st.StatusGlyph(palette.StatusInfo)+st.SurfaceBg.Render(" ")+st.Normal.Render(m.tr.ToolsLockedWork),
					pad+st.Muted.Render("  Switch to personal mode to pick it:"),
					pad+st.InfoStyle.Render("  umbra mode set personal"),
				)
			} else if t.Description != "" {
				lines = append(lines, pad+st.Normal.Render(clip(t.Description, max(16, innerW-4))))
			}
			lines = append(lines, "")
			ws := "yes"
			wsStyle := st.OK
			if !t.WorkSafe {
				ws = "no"
				wsStyle = st.Warn
			}
			profs := make([]string, len(t.Profiles))
			for i, p := range t.Profiles {
				profs[i] = string(p)
			}
			lines = append(lines,
				pad+st.Muted.Render("command   ")+st.Normal.Render(t.ID),
				pad+st.Muted.Render("profile   ")+st.Normal.Render(orDash(strings.Join(profs, ", "))),
				pad+st.Muted.Render("work-safe ")+wsStyle.Render(ws),
			)
		}
	}

	lines = append(lines,
		"",
		pad+st.Title.Render("Legend"),
		pad+st.Selected.Render("[■]")+st.Muted.Render(" all  ")+st.Selected.Render("[-]")+st.Muted.Render(" some  ")+st.Muted.Render("[ ] none"),
		pad+st.OK.Render("+ added  ")+st.Warn.Render("− removed vs default"),
	)
	return lines
}

// ---- Redesigned Review side panel & Next-time command ----

func (m Model) nextTimeCommand() string {
	if m.win {
		man := m.windowsManifest()
		parts := []string{"install.ps1", "-Distro", man.Family}
		if man.DistroName != "" {
			parts = append(parts, "-Name", man.DistroName)
		}
		if man.Theme != "" {
			parts = append(parts, "-Theme", string(man.Theme))
		}
		if man.Prompt != "" {
			parts = append(parts, "-Prompt", string(man.Prompt))
		}
		if !man.Terminal {
			parts = append(parts, "-NoTerminal")
		}
		return strings.Join(parts, " ")
	}
	cmd := fmt.Sprintf("umbra setup --mode %s --theme %s", m.mode(), themeOptions[m.themeIdx])
	if m.man.Prompt != "" {
		cmd += " --prompt " + string(m.man.Prompt)
	}
	return cmd
}

func (m Model) renderReviewSide(st palette.Styles, innerW, innerH int, compact bool) []string {
	if m.win {
		d, ok := m.selectedDistro()
		if !ok {
			return m.renderPreviewLines(st, innerW, innerH)
		}
		var lines []string
		lines = append(lines, st.ResponsiveDistroLogo(d.Family, innerW, innerH, 6)...)
		lines = append(lines, "")
		man := m.windowsManifest()
		title := d.Label
		if man.DistroName != "" {
			title += " · " + man.DistroName
		}
		lines = append(lines, centerLine(st, st.Title.Render(title), innerW))
		if man.DistroMode == "new" {
			lines = append(lines, centerLine(st, st.Muted.Render("new WSL 2 distro"), innerW))
			if len(d.Existing) > 0 {
				lines = append(lines, "", centerLine(st, st.Muted.Render(d.Existing[0]+" is not changed"), innerW))
			}
		} else if len(d.Existing) > 0 {
			lines = append(lines, centerLine(st, st.Muted.Render("install into "+d.Existing[0]), innerW))
		}
		return verticalCenter(lines, innerH)
	}
	return m.renderPreviewLines(st, innerW, innerH)
}

// ---- Handoff screen (Windows -> Linux) + main-buffer curtain ----

type handoffRow struct {
	step    string
	detail  string
	status  string // ok, run, skip, pend, error
	seconds float64
}

func defaultHandoffRows(distroName string, wslWasOn bool) []handoffRow {
	restartDetail := "not needed: WSL was already on"
	restartStatus := "skip"
	if !wslWasOn {
		restartDetail = "required after enabling WSL"
		restartStatus = "pend"
	}
	return []handoffRow{
		{step: "Windows phases", detail: "WSL · distro · terminal", status: "ok"},
		{step: "Prepare " + orDash(distroName), detail: "distro ready for Linux setup", status: "ok"},
		{step: "First boot", detail: "bootstrapping Linux installer", status: "run"},
		{step: "Restart Windows", detail: restartDetail, status: restartStatus},
		{step: "Relaunch in " + orDash(distroName), detail: "same window, same theme", status: "pend"},
		{step: "Restart " + orDash(distroName), detail: "so your user and shell take effect", status: "pend"},
	}
}

func (m Model) viewHandoff(b *strings.Builder, st palette.Styles) {
	target := m.winRep.Distro
	if target == "" {
		target = m.windowsManifest().DistroName
	}
	if target == "" {
		if d, ok := m.selectedDistro(); ok {
			target = d.Label
		}
	}
	b.WriteString(st.Title.Render(m.tr.HandoffTitle) + "\n")
	b.WriteString(st.Muted.Render(fmt.Sprintf(m.tr.HandoffDesc, target)) + "\n\n")

	rows := m.handoffRows
	if len(rows) == 0 {
		rows = defaultHandoffRows(target, m.winState.WSLEnabled)
	}
	spin := "◐"
	if !m.noMotion() {
		spin = spinnerFrames[m.frame%len(spinnerFrames)]
	}
	doneCount := 0
	for _, r := range rows {
		glyph := st.Muted.Render("○")
		nameStyle := st.Muted
		switch r.status {
		case "ok":
			glyph = st.StatusGlyph(palette.StatusOK)
			nameStyle = st.Normal
			doneCount++
		case "run":
			glyph = st.InfoStyle.Render(spin)
			nameStyle = st.Title
		case "skip":
			glyph = st.StatusGlyph(palette.StatusSkip)
			doneCount++
		case "error":
			glyph = st.StatusGlyph(palette.StatusError)
			nameStyle = st.Error
		}
		secs := ""
		if r.seconds > 0 {
			secs = "  " + formatDuration(r.seconds)
		}
		b.WriteString(glyph + st.SurfaceBg.Render("  ") + nameStyle.Render(r.step) + st.Muted.Render(secs) + "\n")
		b.WriteString(st.SurfaceBg.Render("   ") + st.Muted.Render(r.detail) + "\n")
	}
	b.WriteString("\n")
	barW := min(34, max(16, m.activeLayout().L.CW-12))
	b.WriteString(st.Bar(doneCount, len(rows), barW, m.frame, !m.noMotion()) +
		st.SurfaceBg.Render("  ") + st.Muted.Render(fmt.Sprintf("%d of %d", doneCount, len(rows))) + "\n")
}

func (m Model) renderHandoffSide(st palette.Styles, innerW int) []string {
	target := m.winRep.Distro
	if target == "" {
		if d, ok := m.selectedDistro(); ok {
			target = d.Label
		}
	}
	pad := st.SurfaceBg.Render("  ")
	bw := min(24, max(16, innerW-4))
	topBox := st.InputBox("PowerShell 7", bw, "border", false)
	lines := []string{""}
	for _, l := range topBox {
		lines = append(lines, centerLine(st, l, innerW))
	}
	pulseSteps := 5
	p := 0.5
	if !m.noMotion() {
		p = float64(m.frame%30) / 30.0
	}
	for i := 0; i < pulseSteps; i++ {
		pos := float64(i) / float64(pulseSteps)
		diff := pos - p
		if diff < 0 {
			diff = -diff
		}
		ch := "┃"
		col := st.Style("border", "surface", false)
		if !m.noMotion() && diff < 0.22 && st.Profile != palette.ProfileNone {
			col = lipgloss.NewStyle().Foreground(lipgloss.Color(st.Corona(pos))).Background(lipgloss.Color(st.Surface))
		}
		lines = append(lines, centerLine(st, col.Render(ch), innerW))
	}
	lines = append(lines, centerLine(st, st.Selected.Render("▼"), innerW))

	brand := "accent"
	if d, ok := m.selectedDistro(); ok {
		brand = palette.BrandColor(d.Family)
	}
	for _, l := range st.InputBox(target, bw, brand, false) {
		lines = append(lines, centerLine(st, l, innerW))
	}
	lines = append(lines,
		"",
		pad+st.StatusGlyph(palette.StatusOK)+st.SurfaceBg.Render(" ")+st.Normal.Render("distro, theme, prompt"),
		pad+st.StatusGlyph(palette.StatusOK)+st.SurfaceBg.Render(" ")+st.Normal.Render("terminal, colours"),
		pad+st.StatusGlyph(palette.StatusSkip)+st.SurfaceBg.Render(" ")+st.Muted.Render(clip(m.tr.HandoffSecrets, max(20, innerW-6))),
	)
	return lines
}

// WriteCurtain paints a static bg-colored handoff frame to the main terminal buffer before the
// Windows process yields the terminal to wsl.exe, eliminating PowerShell scrollback flash.
func (m Model) WriteCurtain(w io.Writer) {
	if w == nil || !m.win {
		return
	}
	st := palette.ForProfile(themeOptions[m.themeIdx], m.colorProfile)
	if st.Profile == palette.ProfileNone {
		return
	}
	lay := m.activeLayout()
	// Clear the main buffer to the theme's bg. The cursor goes home onto an empty screen: what
	// the distro prints next has no frame to land on.
	fmt.Fprintf(w, "\x1b[2J\x1b[H")
	line := st.Canvas.Render(strings.Repeat(" ", lay.Width))
	for i := 0; i < lay.Height; i++ {
		if i > 0 {
			fmt.Fprint(w, "\n")
		}
		fmt.Fprint(w, line)
	}
	fmt.Fprintf(w, "\x1b[H")
}

// ---- Resumed from Windows (Linux Account side panel) ----

func (m Model) renderFromWindowsSide(st palette.Styles, innerW int) []string {
	pad := st.SurfaceBg.Render("  ")
	distro := orDash(m.distroName)
	lines := []string{
		"",
		pad + st.StatusGlyph(palette.StatusOK) + st.SurfaceBg.Render(" ") + st.Muted.Render("distro     ") + st.Normal.Render(distro),
		pad + st.StatusGlyph(palette.StatusOK) + st.SurfaceBg.Render(" ") + st.Muted.Render("theme      ") + st.Normal.Render(string(themeOptions[m.themeIdx])),
		pad + st.StatusGlyph(palette.StatusOK) + st.SurfaceBg.Render(" ") + st.Muted.Render("prompt     ") + st.Normal.Render(orDash(string(m.askedPrompt))),
		pad + st.StatusGlyph(palette.StatusOK) + st.SurfaceBg.Render(" ") + st.Muted.Render("terminal   ") + st.Normal.Render("Umbra profile"),
		"",
		pad + st.StatusGlyph(palette.StatusSkip) + st.SurfaceBg.Render(" ") + st.Muted.Render("passwords  ") + st.Muted.Render("asked once"),
	}
	return lines
}

// ---- Running right panel (live 200-line LOG) ----

func (m Model) renderRunningLogSide(st palette.Styles, innerW, innerH int) []string {
	pad := st.SurfaceBg.Render("  ")
	lines := []string{""}
	avail := max(4, innerH-4)
	start := max(0, len(m.logLines)-avail)
	spin := "◐"
	if !m.noMotion() {
		spin = spinnerFrames[m.frame%len(spinnerFrames)]
	}
	for _, entry := range m.logLines[start:] {
		glyph := ""
		switch entry.status {
		case "ok":
			glyph = " " + st.StatusGlyph(palette.StatusOK)
		case "run":
			glyph = " " + st.InfoStyle.Render(spin)
		case "error", "fail":
			glyph = " " + st.StatusGlyph(palette.StatusError)
		case "warn":
			glyph = " " + st.StatusGlyph(palette.StatusWarn)
		}
		maxMsg := max(10, innerW-16)
		lines = append(lines, pad+st.Muted.Render(entry.ts+" ")+st.Normal.Render(clip(entry.text, maxMsg))+glyph)
	}
	if len(m.logLines) == 0 {
		lines = append(lines, pad+st.Muted.Render("waiting for events…"))
	}
	lines = append(lines, "", pad+st.Muted.Render("last 200 lines kept"))
	return lines
}

// ---- Failed screen (Section 4 weight 3: What happened · Why · Fix · Resume · Log) ----

func (m Model) viewFailed(b *strings.Builder, st palette.Styles) {
	failedStage, stageIdx, reason := m.failureDetails()
	b.WriteString(st.StatusChip(palette.StatusError) + st.SurfaceBg.Render("  ") +
		st.Title.Render(fmt.Sprintf("Stopped at %s (%d of %d).", failedStage, stageIdx, max(1, len(m.rows)))) + "\n\n")

	maxW := max(24, m.activeLayout().L.CW-14)
	row := func(k, v string, valStyle lipgloss.Style) {
		lines := wrapWords(v, maxW)
		if len(lines) == 0 {
			lines = []string{""}
		}
		for i, line := range lines {
			label := ""
			if i == 0 {
				label = k
			}
			b.WriteString(st.Muted.Render(fmt.Sprintf("%-14s", label)) + valStyle.Render(line) + "\n")
		}
	}
	row("What happened", reason, st.Normal)
	row("Why", "The step returned a non-zero exit or network failure. Earlier steps remain intact.", st.Normal)
	row("Fix", "Resolve the cause above, then resume. Phases that passed are kept.", st.Normal)
	b.WriteString("\n")
	row("Resume", "umbra setup --resume", st.InfoStyle)
	if p := m.logPath(); p != "" {
		row("Log", p, st.Muted)
	}
	if m.copiedNotice != "" {
		b.WriteString("\n" + st.StatusGlyph(palette.StatusOK) + st.SurfaceBg.Render(" ") + st.OK.Render(m.copiedNotice) + "\n")
	}
}

func wrapWords(s string, maxW int) []string {
	if maxW <= 0 || len([]rune(s)) <= maxW {
		return []string{s}
	}
	var out []string
	var cur strings.Builder
	curLen := 0
	flush := func() {
		if curLen > 0 {
			out = append(out, cur.String())
			cur.Reset()
			curLen = 0
		}
	}
	for _, w := range strings.Fields(s) {
		wr := []rune(w)
		if curLen > 0 && curLen+1+len(wr) <= maxW {
			cur.WriteByte(' ')
			cur.WriteString(w)
			curLen += 1 + len(wr)
			continue
		}
		flush()
		for len(wr) > maxW {
			out = append(out, string(wr[:maxW]))
			wr = wr[maxW:]
		}
		if len(wr) > 0 {
			cur.WriteString(string(wr))
			curLen = len(wr)
		}
	}
	flush()
	if len(out) == 0 {
		return []string{""}
	}
	return out
}

func (m Model) failureDetails() (stage string, idx int, reason string) {
	stage = "setup"
	idx = 1
	if m.win {
		for i, p := range m.winRep.Phases {
			if p.Status == "fail" {
				stage = p.Name
				idx = i + 1
				reason = p.Message
				break
			}
		}
		if reason == "" && m.winErr != nil {
			reason = m.winErr.Error()
		}
	} else {
		for i, s := range m.rep.Stages {
			if s.Status == umbra.StageFailed || s.Status == umbra.StagePartial {
				stage = string(s.Name)
				idx = i + 1
				if len(s.Failures) > 0 {
					reason = s.Failures[0]
				}
				break
			}
		}
		if reason == "" && m.runErr != nil {
			reason = m.runErr.Error()
		}
	}
	if reason == "" {
		reason = "setup did not complete"
	}
	return stage, idx, reason
}

func (m Model) renderFailedSide(st palette.Styles, innerW, innerH int) []string {
	pad := st.SurfaceBg.Render("  ")
	lines := []string{"", pad + st.Title.Render("Last lines")}
	start := max(0, len(m.logLines)-5)
	for _, entry := range m.logLines[start:] {
		style := st.Muted
		if entry.status == "error" || entry.status == "fail" {
			style = st.Error
		}
		lines = append(lines, pad+st.Muted.Render(entry.ts+" ")+style.Render(clip(entry.text, max(12, innerW-13))))
	}
	if len(m.logLines) == 0 {
		_, _, reason := m.failureDetails()
		lines = append(lines, pad+st.Error.Render(clip(reason, max(12, innerW-4))))
	}
	lines = append(lines, "", pad+st.Title.Render("Phases"))
	for _, r := range m.rows {
		lv := palette.StatusSkip
		switch r.status {
		case "ok":
			lv = palette.StatusOK
		case "failed", "fail", "partial":
			lv = palette.StatusError
		}
		lines = append(lines, pad+st.StatusGlyph(lv)+st.SurfaceBg.Render(" ")+st.Normal.Render(r.name))
	}
	return lines
}

// ---- Done side panel (DOCTOR checks + Log path) ----

func (m Model) renderDoneSide(st palette.Styles, innerW int) []string {
	pad := st.SurfaceBg.Render("  ")
	lines := []string{""}
	if m.win {
		for _, p := range m.winRep.Phases {
			lv := palette.StatusOK
			switch p.Status {
			case "skipped":
				lv = palette.StatusSkip
			case "fail":
				lv = palette.StatusWarn
			}
			lines = append(lines, pad+st.StatusGlyph(lv)+st.SurfaceBg.Render(" ")+st.Normal.Render(p.Name))
		}
		if m.winRep.Font != "" {
			lines = append(lines, "", pad+st.Muted.Render("Font"), pad+st.Normal.Render(m.winRep.Font))
		}
		if p := m.logPath(); p != "" {
			lines = append(lines, "", pad+st.Muted.Render("Log"), pad+st.Muted.Render(clip(p, max(16, innerW-4))))
		}
		return lines
	}

	if d := m.rep.Doctor; d != nil {
		pass := 0
		for _, c := range d.Checks {
			lv := palette.StatusOK
			switch c.Status {
			case umbra.CheckWarn:
				lv = palette.StatusWarn
			case umbra.CheckFail:
				lv = palette.StatusError
			default:
				pass++
			}
			lines = append(lines, pad+st.StatusGlyph(lv)+st.SurfaceBg.Render(" ")+st.Normal.Render(c.Name))
		}
		lines = append(lines, "", pad+st.Muted.Render(fmt.Sprintf("%d of %d checks passed", pass, len(d.Checks))))
	} else {
		lines = append(lines, pad+st.StatusGlyph(palette.StatusOK)+st.SurfaceBg.Render(" ")+st.Normal.Render("setup complete"))
	}
	if p := m.logPath(); p != "" {
		lines = append(lines, "", pad+st.Muted.Render("Log"), pad+st.Muted.Render(clip(p, max(16, innerW-4))))
	}
	return lines
}

// ---- Full log viewer overlay (`l` key) ----

func (m Model) readFullLogLines() []string {
	if p := m.logPath(); p != "" {
		if raw, err := os.ReadFile(p); err == nil {
			text := strings.TrimRight(string(raw), "\n")
			if text != "" {
				return strings.Split(text, "\n")
			}
		}
	}
	var out []string
	for _, e := range m.logLines {
		out = append(out, fmt.Sprintf("%s  %s", e.ts, e.text))
	}
	if len(out) == 0 {
		out = []string{"(no log entries yet)"}
	}
	return out
}

// fullLogRows is how many log lines the overlay shows.
func (m Model) fullLogRows() int {
	lay := m.activeLayout()
	return max(2, lay.Height-lay.PanelY-3)
}

func (m Model) renderFullLogOverlay(st palette.Styles) string {
	lay := m.activeLayout()
	all := m.readFullLogLines()
	start := min(max(0, m.logScroll), max(0, len(all)-m.fullLogRows()))
	end := min(len(all), start+m.fullLogRows())
	body := make([]string, 0, end-start)
	for _, line := range all[start:end] {
		body = append(body, st.SurfaceBg.Render(" ")+st.Normal.Render(ansi.Strip(line)))
	}
	title := "FULL LOG"
	if p := m.logPath(); p != "" {
		title += " · " + p
	}
	rows := m.headerRows(st, lay)
	panel := st.PanelKindBox(palette.PanelMain, title, body, lay.Width-2, m.fullLogRows()+2, m.frame, false)
	for _, l := range strings.Split(panel, "\n") {
		rows = append(rows, fitRowTo(st.Canvas.Render(" ")+l, lay.Width, st.Canvas))
	}
	foot := st.SurfaceBg.Render(" ") + st.FooterKey.Render("↑↓") + st.FooterDesc.Render(" scroll  ") +
		st.FooterKey.Render("esc / l") + st.FooterDesc.Render(" close log")
	return strings.Join(append(rows, fitRowTo(foot, lay.Width, st.SurfaceBg)), "\n")
}

// copyResumeCommand emits an OSC 52 clipboard sequence notice and updates copiedNotice.
func (m *Model) copyResumeCommand() {
	m.copiedNotice = "Copied: umbra setup --resume"
}

// checkSlowWarning inspects the currently running stage and populates slowWarning if slow.
func (m *Model) checkSlowWarning(now time.Time) {
	if m.screen != ScreenRunning {
		return
	}
	for _, r := range m.rows {
		if r.status == "running" && !r.started.IsZero() {
			elapsed := now.Sub(r.started)
			if elapsed >= 90*time.Second {
				m.slowWarning = fmt.Sprintf(m.tr.RunSlow, r.name, formatDuration(elapsed.Seconds()))
				return
			}
		}
	}
}

// ---- Prompt preview side panel (3 realistic terminal states) ----

func (m Model) renderPromptSide(st palette.Styles, innerW, innerH int) []string {
	opts := m.prompts()
	style := umbra.PromptEclipse
	if m.promptIdx >= 0 && m.promptIdx < len(opts) {
		style = opts[m.promptIdx]
	}
	pad := st.SurfaceBg.Render("  ")
	modeLabel := string(m.mode())
	if modeLabel == "" {
		modeLabel = "personal"
	}

	uv := st.Style("accent", "surface", true)
	plasma := st.Style("accent2", "surface", true)
	ion := st.Style("info", "surface", false)
	warn := st.Style("warn", "surface", false)
	errS := st.Style("error", "surface", true)
	fg := st.Style("fg", "surface", true)
	muted := st.Style("fgMuted", "surface", false)
	pill := st.Normal
	pillEdge := st.Muted
	if st.Profile != palette.ProfileNone {
		pill = lipgloss.NewStyle().Background(lipgloss.Color(st.Border)).Foreground(lipgloss.Color(st.Fg)).Bold(true)
		pillEdge = lipgloss.NewStyle().Background(lipgloss.Color(st.Surface)).Foreground(lipgloss.Color(st.Border))
	}

	renderMock := func(dirty, failed bool, cmd string) []string {
		switch style {
		case umbra.PromptZen:
			l1 := pad + fg.Render("~/dev/umbra") + muted.Render(" main")
			if dirty {
				l1 += ion.Render(" *⇡") + warn.Render(" 2s")
			}
			ch := uv.Render("❯")
			if failed {
				ch = errS.Render("❯")
			}
			return []string{l1, pad + ch + st.SurfaceBg.Render(" ") + muted.Render(cmd)}
		case umbra.PromptCapsule:
			l1 := pad + pillEdge.Render("◖") + pill.Render(" ~/dev/umbra ") + pillEdge.Render("◗") +
				st.SurfaceBg.Render(" ") + uv.Render(" main")
			if dirty {
				l1 += warn.Render(" !1 +2") + ion.Render(" go1.27") + muted.Render(" 2.4s")
			}
			ch := plasma.Render("❯")
			if failed {
				ch = errS.Render("❯")
			}
			return []string{l1, pad + ch + st.SurfaceBg.Render(" ") + muted.Render(cmd)}
		case umbra.PromptOrbit:
			l1 := pad + warn.Render("["+modeLabel+"] ") + fg.Render("~/dev/umbra") + uv.Render(" · main")
			if dirty {
				l1 += warn.Render(" !1 ↑1") + ion.Render(" · go1.27") + muted.Render(" 2.4s")
			}
			ch := plasma.Render(" ❯")
			if failed {
				ch = errS.Render(" ✗")
			}
			return []string{l1 + ch + st.SurfaceBg.Render(" ") + muted.Render(cmd)}
		default: // eclipse (heavy ┏━ / ┗━)
			l1 := pad + uv.Render("┏━ ") + fg.Render("~/dev/umbra") + uv.Render(" main")
			if dirty {
				l1 += warn.Render(" !1 +2") + ion.Render(" go1.27") + muted.Render("  2.4s")
			}
			ch := plasma.Render("➜")
			if failed {
				ch = errS.Render("✗")
			}
			return []string{l1, pad + uv.Render("┗━ ") + ch + st.SurfaceBg.Render(" ") + muted.Render(cmd)}
		}
	}

	lines := []string{
		pad + st.Title.Render("PROMPT // "+strings.ToUpper(string(style))),
		pad + muted.Render("Theme: "+string(themeOptions[m.themeIdx])+"  ·  press t to switch"),
		"",
		pad + muted.Render("Clean repo"),
	}
	lines = append(lines, renderMock(false, false, "git status")...)
	lines = append(lines, "", pad+muted.Render("Dirty repo · runtimes · duration"))
	lines = append(lines, renderMock(true, false, "go test ./...")...)
	lines = append(lines, "", pad+muted.Render("Non-zero exit"))
	lines = append(lines, renderMock(false, true, "umbra doctor")...)
	if style == umbra.PromptCapsule {
		lines = append(lines, "", pad+muted.Render("Uses Nerd Font glyphs (installed by Umbra)."))
	}
	return verticalCenter(lines, innerH)
}
