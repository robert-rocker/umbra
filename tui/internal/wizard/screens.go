package wizard

import (
	"embed"
	"fmt"
	"slices"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/tui/internal/palette"
)

// The list screens: Mode, Shell, Profile, Tools, Theme, AI tools and gh. Each has an update
// (it writes only its own manifest fields when the person moves on) and a view.

// moveCursor applies up/down keys to a list cursor.
func moveCursor(key string, cur, n int) int {
	switch key {
	case "up", "k":
		return max(0, cur-1)
	case "down", "j":
		return min(max(0, n-1), cur+1)
	}
	return cur
}

func (m Model) shells() []umbra.ShellName {
	if len(m.cat.Shells) > 0 {
		return m.cat.Shells
	}
	return []umbra.ShellName{umbra.ShellFish, umbra.ShellZsh, umbra.ShellBash}
}

func (m Model) profiles() []umbra.Profile {
	if len(m.cat.Profiles) > 0 {
		return m.cat.Profiles
	}
	return []umbra.Profile{umbra.ProfileMinimal, umbra.ProfileDefault, umbra.ProfileFull}
}

func inProfile(t umbra.CatalogTool, p umbra.Profile) bool { return slices.Contains(t.Profiles, p) }

// shown reports whether the Mode lets the tool be offered: work Mode hides what is not work-safe.
func (m Model) shown(t umbra.CatalogTool) bool { return m.mode() != umbra.ModeWork || t.WorkSafe }

// catalogTools lists the offered tools: the AI CLIs or the others, filtered by Mode.
func (m Model) catalogTools(ai bool) []umbra.CatalogTool {
	var out []umbra.CatalogTool
	for _, t := range m.cat.Tools {
		if (t.Category == "ai") == ai && m.shown(t) {
			out = append(out, t)
		}
	}
	return out
}

func (m Model) profileTicks(p umbra.Profile) map[string]bool {
	ticks := map[string]bool{}
	for _, t := range m.cat.Tools {
		if t.Category != "ai" {
			ticks[t.ID] = inProfile(t, p)
		}
	}
	return ticks
}

// initAI ticks the AI CLIs: the manifest's list, or the profile's when there is none yet.
func (m *Model) initAI() {
	m.aiTicks = map[string]bool{}
	for _, t := range m.cat.Tools {
		if t.Category == "ai" {
			if m.man.AI.Tools != nil {
				m.aiTicks[t.ID] = slices.Contains(m.man.AI.Tools, t.ID)
			} else {
				m.aiTicks[t.ID] = inProfile(t, m.man.Profile)
			}
		}
	}
}

// ---- Mode ----

func (m Model) updateMode(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up", "k", "down", "j":
		m.modeIdx = moveCursor(key, m.modeIdx, len(modeOptions))
	case "enter":
		m = m.next()
	case "esc":
		m = m.back()
	}
	return m, nil
}

func (m Model) viewMode(b *strings.Builder, st palette.Styles) {
	b.WriteString(st.Title.Render(m.tr.ModeTitle) + "\n\n")
	m.writeOption(b, st, m.modeIdx == 0, m.tr.PersonalLabel, m.tr.PersonalDesc)
	m.writeOption(b, st, m.modeIdx == 1, m.tr.WorkLabel, m.tr.WorkDesc)
	if m.width < 60 || m.height < 16 {
		b.WriteString("\n" + st.Muted.Render(m.tr.HelpNav))
	}
}

// ---- Shell ----

func (m Model) updateShell(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up", "k", "down", "j":
		m.cur = moveCursor(key, m.cur, len(m.shells()))
	case "enter":
		m.man.Shell.Name = m.shells()[m.cur]
		m = m.next()
	case "esc":
		m = m.back()
	}
	return m, nil
}

func (m Model) viewShell(b *strings.Builder, st palette.Styles) {
	b.WriteString(st.Title.Render(m.tr.ShellTitle) + "\n\n")
	for i, s := range m.shells() {
		m.writeOption(b, st, i == m.cur, string(s), "")
	}
	if m.width < 60 || m.height < 16 {
		b.WriteString("\n" + st.Muted.Render(m.tr.HelpNav))
	}
}

// ---- Profile ----

func (m Model) updateProfile(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up", "k", "down", "j":
		m.cur = moveCursor(key, m.cur, len(m.profiles()))
	case "enter":
		p := m.profiles()[m.cur]
		m.man.Profile = p
		if p != m.tickProf { // a new profile starts from its own tools, without the old deltas
			m.tickProf = p
			m.ticks = m.profileTicks(p)
			m.man.Tools = umbra.ToolDelta{}
			if !m.aiTouched {
				m.initAI()
			}
		}
		m = m.next()
	case "esc":
		m = m.back()
	}
	return m, nil
}

func (m Model) viewProfile(b *strings.Builder, st palette.Styles) {
	b.WriteString(st.Title.Render(m.tr.ProfileTitle) + "\n\n")
	desc := map[umbra.Profile]string{
		umbra.ProfileMinimal: m.tr.ProfileMinimal, umbra.ProfileDefault: m.tr.ProfileDefault, umbra.ProfileFull: m.tr.ProfileFull,
	}
	for i, p := range m.profiles() {
		m.writeOption(b, st, i == m.cur, string(p), desc[p])
	}
	if m.width < 60 || m.height < 16 {
		b.WriteString("\n" + st.Muted.Render(m.tr.HelpNav))
	}
}

// ---- Tools ----

func (m Model) updateTools(key string) (tea.Model, tea.Cmd) {
	tools := m.catalogTools(false)
	switch key {
	case "up", "k", "down", "j":
		m.cur = moveCursor(key, m.cur, len(tools))
	case "space", " ", "x":
		if m.cur < len(tools) {
			m.ticks = cloneTicks(m.ticks)
			m.ticks[tools[m.cur].ID] = !m.ticks[tools[m.cur].ID]
		}
	case "enter":
		// Only the difference from the profile is stored, never the profile's own list.
		var d umbra.ToolDelta
		for _, t := range tools {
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
		m = m.next()
	case "esc":
		m = m.back()
	}
	return m, nil
}

func (m Model) viewTools(b *strings.Builder, st palette.Styles) {
	b.WriteString(st.Title.Render(m.tr.ToolsTitle) + "\n\n")
	var items []checkItem
	for _, t := range m.catalogTools(false) {
		items = append(items, checkItem{t.ID, t.Description, m.ticks[t.ID]})
	}
	m.writeChecks(b, st, items)
	if m.width < 60 || m.height < 16 {
		b.WriteString("\n" + st.Muted.Render(m.tr.HelpTicks))
	}
}

// ---- Theme ----

func (m Model) updateTheme(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up", "k", "down", "j":
		m.themeIdx = moveCursor(key, m.themeIdx, len(themeOptions))
	case "enter":
		m.man.Theme = themeOptions[m.themeIdx]
		m = m.next()
	case "esc":
		m = m.back()
	}
	return m, nil
}

func (m Model) viewTheme(b *strings.Builder, st palette.Styles) {
	b.WriteString(st.Title.Render(m.tr.ThemeTitle) + "\n\n")
	m.writeOption(b, st, m.themeIdx == 0, "umbra", m.tr.UmbraDesc)
	m.writeOption(b, st, m.themeIdx == 1, "void", m.tr.VoidDesc)
	m.writeOption(b, st, m.themeIdx == 2, "lux", m.tr.LuxDesc)
	if m.width < 60 || m.height < 16 {
		b.WriteString("\n" + st.Muted.Render(m.tr.HelpNav))
	}
}

// ---- Prompt ----

func (m Model) prompts() []umbra.PromptStyle {
	if len(m.cat.Prompts) > 0 {
		return m.cat.Prompts
	}
	return promptOptions
}

func (m Model) updatePrompt(key string) (tea.Model, tea.Cmd) {
	opts := m.prompts()
	switch key {
	case "up", "k", "down", "j":
		m.promptIdx = moveCursor(key, m.promptIdx, len(opts))
	case "enter":
		m.man.Prompt = opts[m.promptIdx]
		return m.nextWithTrans()
	case "esc":
		return m.backWithTrans()
	}
	return m, nil
}

func (m Model) viewPrompt(b *strings.Builder, st palette.Styles) {
	b.WriteString(st.Title.Render(m.tr.PromptTitle) + "\n\n")
	desc := map[umbra.PromptStyle]string{
		umbra.PromptEclipse: m.tr.EclipseDesc,
		umbra.PromptZen:     m.tr.ZenDesc,
		umbra.PromptCapsule: m.tr.CapsuleDesc,
		umbra.PromptOrbit:   m.tr.OrbitDesc,
	}
	for i, p := range m.prompts() {
		label := string(p)
		if p == umbra.PromptCapsule {
			label += " (Nerd Font)"
		}
		m.writeOption(b, st, i == m.promptIdx, label, desc[p])
	}
	if m.width < 60 || m.height < 16 {
		b.WriteString("\n" + st.Muted.Render(m.tr.HelpNav))
	}
}

// ---- AI tools ----

func (m Model) updateAITools(key string) (tea.Model, tea.Cmd) {
	tools := m.catalogTools(true)
	switch key {
	case "up", "k", "down", "j":
		m.cur = moveCursor(key, m.cur, len(tools))
	case "space", " ", "x":
		if m.cur < len(tools) {
			m.aiTicks = cloneTicks(m.aiTicks)
			m.aiTicks[tools[m.cur].ID] = !m.aiTicks[tools[m.cur].ID]
		}
	case "enter":
		ids := []string{} // an empty, non-nil list means none (nil would mean the profile's)
		for _, t := range tools {
			if m.aiTicks[t.ID] {
				ids = append(ids, t.ID)
			}
		}
		m.man.AI.Tools = append(ids, m.hiddenIDs(m.man.AI.Tools, true)...)
		m.aiTouched = true
		m.man.Logins = m.logins(slices.Contains(m.man.Logins, "gh"))
		m = m.next()
	case "esc":
		m = m.back()
	}
	return m, nil
}

func (m Model) viewAITools(b *strings.Builder, st palette.Styles) {
	b.WriteString(st.Title.Render(m.tr.AIToolsTitle) + "\n\n")
	var items []checkItem
	for _, t := range m.catalogTools(true) {
		items = append(items, checkItem{t.ID, t.Description, m.aiTicks[t.ID]})
	}
	if len(items) == 0 {
		b.WriteString(st.Muted.Render(m.tr.NoAITools) + "\n")
	}
	m.writeChecks(b, st, items)
	if m.width < 60 || m.height < 16 {
		b.WriteString("\n" + st.Muted.Render(m.tr.HelpTicks))
	}
}

// hiddenIDs are the catalog ids in a loaded list that the Mode hides from the screen (AI CLIs or
// the others): the person never saw them, so the answers keep them unchanged.
func (m Model) hiddenIDs(ids []string, ai bool) []string {
	var out []string
	for _, id := range ids {
		for _, t := range m.cat.Tools {
			if t.ID == id && (t.Category == "ai") == ai && !m.shown(t) {
				out = append(out, id)
			}
		}
	}
	return out
}

// logins is the Logins list for the answers so far: gh when asked, the other entries the
// manifest already had, then the ticked AI CLIs. Only a catalog tool that has a login may be
// listed: the engine refuses any other id before it runs a stage.
func (m Model) logins(gh bool) []string {
	hasLogin := map[string]bool{}
	ai := map[string]bool{}
	for _, t := range m.cat.Tools {
		hasLogin[t.ID] = t.Login
		ai[t.ID] = t.Category == "ai"
	}
	var out []string
	if gh {
		out = append(out, "gh")
	}
	for _, id := range m.man.Logins {
		if id != "gh" && !ai[id] {
			out = append(out, id)
		}
	}
	for _, t := range m.catalogTools(true) {
		if m.aiTicks[t.ID] && t.Login {
			out = append(out, t.ID)
		}
	}
	return out
}

// ---- gh ----

func (m Model) updateGH(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "space", " ", "x", "up", "down", "k", "j":
		m.ghLogin = !m.ghLogin
	case "enter":
		m.man.Logins = m.logins(m.ghLogin)
		m = m.next()
		m.planning = true
		return m, m.planCmd()
	case "esc":
		m = m.back()
	}
	return m, nil
}

func (m Model) viewGH(b *strings.Builder, st palette.Styles) {
	b.WriteString(st.Title.Render(m.tr.GHTitle) + "\n\n")
	m.writeChecks(b, st, []checkItem{{"gh", m.tr.GHDesc, m.ghLogin}})
	if m.width < 60 || m.height < 16 {
		b.WriteString("\n" + st.Muted.Render(m.tr.HelpTicks))
	}
}

// ---- Windows: WSL, Distro, Terminal and the review ----

// logos are fastfetch's logos (MIT, logos/LICENSE-fastfetch), as plain text: the colour is the
// card's, never the file's.
//
//go:embed logos/ubuntu.txt logos/fedora.txt logos/arch.txt logos/powershell.txt logos/LICENSE-fastfetch
var logos embed.FS

// distroColour is each family's brand colour.
var distroColour = map[string]string{"ubuntu": "#E95420", "fedora": "#51A2DA", "arch": "#1793D1", "powershell": "#2BE4FF"}

// logo is a family's logo, "" for one without.
func logo(family string) string {
	raw, err := logos.ReadFile("logos/" + family + ".txt")
	if err != nil {
		return ""
	}
	return strings.TrimRight(string(raw), "\n")
}

// distroLine is a family's one line on its card.
func (m Model) distroLine(d umbra.DistroOption) string {
	switch d.Family {
	case "ubuntu":
		return m.tr.DistroUbuntu
	case "fedora":
		return m.tr.DistroFedora
	case "arch":
		return m.tr.DistroArch
	case "powershell":
		return m.tr.DistroPowerShell
	}
	return d.Label
}

func (m Model) updateWSL(key string) (tea.Model, tea.Cmd) {
	if key == "enter" {
		m = m.next()
	}
	return m, nil
}

func (m Model) viewWSL(b *strings.Builder, st palette.Styles) {
	b.WriteString(st.Title.Render(m.tr.WSLTitle) + "\n\n")
	b.WriteString(st.Normal.Render(m.tr.WSLDesc) + "\n")
	if m.width < 60 || m.height < 16 {
		b.WriteString("\n" + st.Muted.Render(m.tr.HelpWSL))
	}
}

func (m Model) updateDistro(key string) (tea.Model, tea.Cmd) {
	n := len(m.winState.Distros)
	switch key {
	case "left", "h", "up", "k":
		m.distroIdx = max(0, m.distroIdx-1)
	case "right", "l", "down", "j":
		m.distroIdx = min(max(0, n-1), m.distroIdx+1)
	case "enter":
		if m.distroIdx < n {
			m = m.next()
		}
	case "esc":
		m = m.back()
	}
	return m, nil
}

// distroCard is one family's card: its logo in its colour, its line and, for a distro that is
// already installed, the mark that it is used as it is.
func (m Model) distroCard(st palette.Styles, d umbra.DistroOption, selected bool) string {
	colour := lipgloss.Color(distroColour[d.Family])
	body := lipgloss.NewStyle().Foreground(colour).Render(logo(d.Family)) + "\n\n"
	line := st.Normal
	if selected {
		line = st.Selected
	}
	body += line.Render(m.distroLine(d))
	if d.HasExisting() {
		body += "\n" + st.OK.Render(m.tr.DistroInstalled)
	}
	card := lipgloss.NewStyle().Border(lipgloss.RoundedBorder()).Padding(0, 1)
	if selected {
		return card.BorderForeground(colour).Render(body)
	}
	return card.BorderForeground(st.Muted.GetForeground()).Render(body)
}

func (m Model) viewDistro(b *strings.Builder, st palette.Styles) {
	b.WriteString(st.Title.Render(m.tr.DistroTitle) + "\n")
	if m.width >= 60 && m.height >= 16 {
		b.WriteString(st.Muted.Render("A WSL Linux distro, or PowerShell 7.") + "\n\n")
		installedCount := 0
		for i, d := range m.winState.Distros {
			if d.HasExisting() {
				installedCount++
			}
			focused := i == m.distroIdx
			mark := "( )"
			lead := "  "
			markSt := st.Muted
			nameSt := st.Normal
			if focused {
				mark = "(●)"
				lead = "› "
				markSt = st.Selected
				nameSt = st.Title
			}
			line := st.Selected.Render(lead) + markSt.Render(mark) + st.SurfaceBg.Render(" ") + nameSt.Render(d.Label)
			if d.HasExisting() {
				badge := "✓ installed"
				if m.activeLayout().Size != SizeCompact {
					badge += " · " + d.Existing[0]
				}
				line += st.SurfaceBg.Render("  ") + st.OK.Render(badge)
			}
			b.WriteString(line + "\n")
			b.WriteString(st.SurfaceBg.Render("      ") + st.Muted.Render(m.distroLine(d)) + "\n\n")
		}
		b.WriteString(st.Muted.Render(fmt.Sprintf("%d targets · %d installed", len(m.winState.Distros), installedCount)) + "\n")
		return
	}
	b.WriteString("\n")
	var cards []string
	width := 0
	for i, d := range m.winState.Distros {
		c := m.distroCard(st, d, i == m.distroIdx)
		cards = append(cards, c)
		width += lipgloss.Width(c) + 1
	}
	if m.width == 0 || width+6 <= m.width {
		b.WriteString(lipgloss.JoinHorizontal(lipgloss.Top, intersperse(cards, " ")...) + "\n")
	} else if m.distroIdx < len(cards) {
		for i, d := range m.winState.Distros {
			desc := ""
			if d.HasExisting() {
				desc = m.tr.DistroInstalled
			}
			m.writeOption(b, st, i == m.distroIdx, m.distroLine(d), desc)
		}
		b.WriteString("\n" + cards[m.distroIdx] + "\n")
	}
	b.WriteString("\n" + st.Muted.Render(m.tr.HelpDistro))
}

func intersperse(items []string, sep string) []string {
	var out []string
	for i, s := range items {
		if i > 0 {
			out = append(out, sep)
		}
		out = append(out, s)
	}
	return out
}

func (m Model) updateTerminal(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "space", " ", "x", "up", "down", "k", "j":
		m.winTerminal = !m.winTerminal
	case "enter":
		m = m.next()
	case "esc":
		m = m.back()
	}
	return m, nil
}

func (m Model) viewTerminal(b *strings.Builder, st palette.Styles) {
	b.WriteString(st.Title.Render(m.tr.TerminalTitle) + "\n\n")
	m.writeChecks(b, st, []checkItem{{m.tr.TerminalLabel, m.tr.TerminalDesc, m.winTerminal}})
	if m.width < 60 || m.height < 16 {
		b.WriteString("\n" + st.Muted.Render(m.tr.HelpTicks))
	}
}

// windowsManifest is what WindowsSetup gets: the answers, or none on a resume, where the engine
// continues with the saved ones.
func (m Model) windowsManifest() umbra.WindowsManifest {
	if m.winState.Resuming || m.distroIdx >= len(m.winState.Distros) {
		return umbra.WindowsManifest{}
	}
	d := m.winState.Distros[m.distroIdx]
	man := umbra.WindowsManifest{
		Family:       d.Family,
		Theme:        themeOptions[m.themeIdx],
		Terminal:     m.winTerminal,
		ManifestPath: m.winManifest,
	}
	if d.Family != "powershell" && m.winState.SupportsNamedInstall {
		if d.HasExisting() && m.distroTargetInto {
			man.DistroMode = "into"
			man.DistroName = d.Existing[0]
		} else if strings.TrimSpace(m.distroCustomName) != "" {
			man.DistroMode = "new"
			man.DistroName = strings.TrimSpace(m.distroCustomName)
		}
	}
	return man
}

func (m Model) updateWinReview(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "left", "h":
		m.reviewBtn = max(0, m.reviewBtn-1)
	case "right", "l":
		m.reviewBtn = min(2, m.reviewBtn+1)
	case "esc":
		return m.backWithTrans()
	case "enter":
		switch m.reviewBtn {
		case 2:
			return m.backWithTrans()
		default:
			return m.beginWindows()
		}
	}
	return m, nil
}

func (m Model) viewWinReview(b *strings.Builder, st palette.Styles) {
	b.WriteString(st.Title.Render(m.tr.WinReviewTitle) + "\n\n")
	man := m.windowsManifest()
	terminal := m.tr.No
	if man.Terminal {
		terminal = m.tr.Yes
	}
	if m.width >= 60 && m.height >= 16 {
		cw := max(30, m.activeLayout().L.CW)
		section := func(name string) {
			bar := strings.Repeat("─", max(2, cw-len(name)-2))
			b.WriteString(st.Selected.Render(name) + st.SurfaceBg.Render("  ") + st.Style("border", "surface", false).Render(bar) + "\n")
		}
		section("WINDOWS")
		wslVal := "already on · no restart"
		if !m.winState.WSLEnabled {
			wslVal = "enable WSL · restart required"
		}
		distroVal := man.Family
		if man.DistroMode == "new" && man.DistroName != "" {
			distroVal = "Create " + man.DistroName
		} else if man.DistroMode == "into" && man.DistroName != "" {
			distroVal = "Install into " + man.DistroName
		}
		termVal := "skipped"
		if man.Terminal {
			termVal = "Nerd Font + Umbra profile"
		}
		b.WriteString(st.Muted.Render("WSL       ") + st.Normal.Render(wslVal) + "\n")
		b.WriteString(st.Muted.Render("Distro    ") + st.Title.Render(distroVal) + "\n")
		b.WriteString(st.Muted.Render("Theme     ") + st.Normal.Render(string(man.Theme)) + "\n")
		b.WriteString(st.Muted.Render("Terminal  ") + st.Normal.Render(termVal) + "\n\n")
		if man.Family != "powershell" {
			section("LINUX")
			b.WriteString(st.Muted.Render("Asked inside Linux after handoff: account, mode, shell, profile, tools, AI and GitHub.") + "\n\n")
			section("HANDOFF")
			b.WriteString(st.StatusGlyph(palette.StatusOK) + st.SurfaceBg.Render(" ") + st.Normal.Render("same window, same theme") + "\n")
			b.WriteString(st.StatusGlyph(palette.StatusSkip) + st.SurfaceBg.Render(" ") + st.Muted.Render("no passwords or tokens are carried") + "\n\n")
		}
		b.WriteString(st.Muted.Render("Next time") + "\n")
		b.WriteString(st.InfoStyle.Render(m.nextTimeCommand()) + "\n\n")
		m.writeReviewButtons(b, st)
		return
	}
	b.WriteString(st.Normal.Render(fmt.Sprintf(m.tr.WinSummary, man.Family, man.Theme, terminal)) + "\n")
	if !m.winState.WSLEnabled {
		b.WriteString("\n" + st.Warn.Render(m.tr.WinEnableWSL) + "\n")
	}
	b.WriteString("\n" + st.Muted.Render(m.tr.HelpWinReview))
}

func (m Model) writeReviewButtons(b *strings.Builder, st palette.Styles) {
	labels := []string{"Install", "Dry run", "Back"}
	var parts []string
	for i, lbl := range labels {
		txt := "[ " + lbl + " ]"
		if i == m.reviewBtn {
			if st.Profile == palette.ProfileNone {
				parts = append(parts, "› "+txt)
			} else {
				btn := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color(st.Bg)).Background(lipgloss.Color(st.Accent)).Render(txt)
				parts = append(parts, st.Selected.Render("› ")+btn)
			}
		} else {
			parts = append(parts, st.Muted.Render("  "+txt))
		}
	}
	b.WriteString(strings.Join(parts, st.SurfaceBg.Render("  ")) + "\n")
}

// ---- shared drawing ----

type checkItem struct {
	label, desc string
	on          bool
}

func cloneTicks(t map[string]bool) map[string]bool {
	c := make(map[string]bool, len(t))
	for k, v := range t {
		c[k] = v
	}
	return c
}

// window picks the rows of an n-row list that fit the terminal around the cursor.
func (m Model) window(n int) (lo, hi int) {
	size := n
	if m.height > 0 {
		size = max(5, m.height-14)
	}
	if size >= n {
		return 0, n
	}
	lo = min(max(0, m.cur-size/2), n-size)
	return lo, lo + size
}

func (m Model) writeChecks(b *strings.Builder, st palette.Styles, items []checkItem) {
	lo, hi := m.window(len(items))
	for i := lo; i < hi; i++ {
		box := "[ ]"
		if items[i].on {
			box = "[x]"
		}
		line := box + " " + items[i].label
		if i == m.cur {
			b.WriteString(st.Selected.Render("➜ "+line) + "\n")
		} else {
			b.WriteString(st.Normal.Render("  "+line) + "\n")
		}
		if i == m.cur && items[i].desc != "" {
			b.WriteString(st.Muted.Render("      "+items[i].desc) + "\n")
		}
	}
}

func (m Model) writeOption(b *strings.Builder, st palette.Styles, selected bool, title, desc string) {
	if selected {
		b.WriteString(st.Selected.Render("➜ "+title) + "\n")
	} else {
		b.WriteString(st.Normal.Render("  "+title) + "\n")
	}
	if desc != "" {
		b.WriteString(st.Muted.Render("    "+desc) + "\n")
	}
}
