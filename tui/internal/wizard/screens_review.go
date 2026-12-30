package wizard

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/tui/internal/palette"
)

// maxPlanLines caps the diff on screen.
const maxPlanLines = 30

// finalManifest is the manifest as the questions built it.
func (m Model) finalManifest() umbra.SetupManifest {
	man := m.man
	man.Version = umbra.SetupManifestVersion
	man.Theme = themeOptions[m.themeIdx]
	return man
}

func (m Model) planCmd() tea.Cmd {
	if m.eng == nil {
		return nil
	}
	man, mode, seq := m.finalManifest(), m.mode(), m.planSeq
	return func() tea.Msg {
		p, err := m.eng.PlanSetup(man, umbra.SetupOptions{Mode: mode})
		return plannedMsg{plan: p, err: err, seq: seq}
	}
}

// startPlan computes the plan the review shows. Its answer replaces any earlier one still to come.
func (m Model) startPlan() (Model, tea.Cmd) {
	m.planSeq++
	m.planning, m.planErr = true, nil
	return m, m.planCmd()
}

// tryStart starts the run the person asked for with Enter on the review, as soon as nothing is
// in the way: it waits for the plan, then for the password the run needs. One Enter is enough,
// whatever is still going on when it is pressed.
func (m Model) tryStart() (Model, tea.Cmd) {
	if !m.startQueued || m.saving || m.screen != ScreenReview || m.planning {
		return m, nil
	}
	if m.planErr != nil {
		m.startQueued = false
		return m, nil
	}
	if m = m.gate(); m.screen != ScreenReview {
		return m, nil // the password screen comes back here
	}
	m.startQueued = false
	cmd := m.saveCmd()
	m.saving = cmd != nil
	return m, cmd
}

func (m Model) saveCmd() tea.Cmd {
	if m.eng == nil {
		return nil
	}
	man := m.finalManifest()
	return func() tea.Msg { return savedMsg{err: m.eng.SaveSetupManifest(man)} }
}

func (m Model) updateReview(key string) (tea.Model, tea.Cmd) {
	if m.win {
		return m.updateWinReview(key)
	}
	switch key {
	case "up", "k", "down", "j":
		m, _ = m.scrollKey(key)
	case "left", "h":
		m.reviewBtn = max(0, m.reviewBtn-1)
	case "right", "l":
		m.reviewBtn = min(2, m.reviewBtn+1)
	case "esc":
		return m.enter(ScreenGH), nil
	case "d":
		m.dryRun = !m.dryRun
		return m.gate(), nil // a real run may need a password the dry run did not
	case "enter":
		if m.reviewBtn == 2 {
			return m.enter(ScreenGH), nil
		}
		if m.reviewBtn == 1 && !m.dryRun {
			m.dryRun = true
		}
		m.startQueued = true
		return m.tryStart()
	}
	return m, nil
}

func (m Model) viewReview(b *strings.Builder, st palette.Styles) {
	if m.win {
		m.viewWinReview(b, st)
		return
	}
	b.WriteString(st.Title.Render(m.tr.ReviewTitle) + "\n\n")
	b.WriteString(st.Normal.Render(fmt.Sprintf(m.tr.ModeLine, m.mode())) + "\n")
	if m.modeLocked {
		b.WriteString(st.Muted.Render(fmt.Sprintf(m.tr.ModeLocked, m.mode())) + "\n")
	}
	dry := m.tr.No
	if m.dryRun {
		dry = m.tr.Yes
	}
	b.WriteString(st.Normal.Render(fmt.Sprintf(m.tr.DryRunLine, dry)) + "\n")
	b.WriteString(st.Normal.Render(fmt.Sprintf(m.tr.PromptLine, orDash(string(m.man.Prompt)))) + "\n\n")
	switch {
	case m.planErr != nil:
		b.WriteString(st.Error.Render(fmt.Sprintf(m.tr.PlanFailed, m.planErr)) + "\n")
	case m.hasManifest:
		m.writeDiff(b, st)
	default:
		m.writeSummary(b, st)
	}
	b.WriteString(markPin)
	if m.saveErr != nil {
		b.WriteString("\n" + st.Error.Render(fmt.Sprintf(m.tr.SaveFailed, m.saveErr)) + "\n")
	}
	// Enter was taken, or the plan is not there yet: say so where the buttons are.
	busy := ""
	switch {
	case m.saving:
		busy = m.tr.Starting
	case m.planning:
		busy = m.tr.PreparingPlan
	}
	if m.width >= 60 && m.height >= 16 {
		b.WriteString("\n" + st.Muted.Render("Next time") + "\n")
		b.WriteString(st.InfoStyle.Render(m.nextTimeCommand()) + "\n\n")
		m.writeReviewButtons(b, st)
		if busy != "" {
			b.WriteString(st.InfoStyle.Render("◐ "+busy) + "\n")
		}
		return
	}
	if busy != "" {
		b.WriteString("\n" + st.InfoStyle.Render(busy) + "\n")
	}
	b.WriteString("\n" + st.Muted.Render(m.tr.HelpReview))
}

// writeSummary is the first-run review: the choices, no secrets.
func (m Model) writeSummary(b *strings.Builder, st palette.Styles) {
	man := m.finalManifest()
	yesNo := func(v bool) string {
		if v {
			return m.tr.Yes
		}
		return m.tr.No
	}
	orch := yesNo(man.Agents.Orchestrator)
	if man.Agents.Orchestrator && man.Agents.Later {
		orch = m.tr.OrchLater
	}
	b.WriteString(st.Normal.Render(fmt.Sprintf(m.tr.SummaryProfile, man.Profile, man.Shell.Name, man.Theme)) + "\n")
	b.WriteString(st.Normal.Render(fmt.Sprintf(m.tr.SummaryTools, len(man.Tools.Add), len(man.Tools.Remove))) + "\n")
	b.WriteString(st.Normal.Render(fmt.Sprintf(m.tr.SummaryAI, orDash(strings.Join(man.AI.Tools, ", ")), len(man.AI.MDSources))) + "\n")
	b.WriteString(st.Normal.Render(fmt.Sprintf(m.tr.SummaryAgents, orch, orDash(strings.Join(man.Logins, ", ")))) + "\n")
}

// writeDiff is the re-run review: PlanSetup's + - ~ lines, stage by stage.
func (m Model) writeDiff(b *strings.Builder, st palette.Styles) {
	sign := map[string]string{"add": "+", "remove": "-", "change": "~"}
	lines := 0
	for _, s := range m.plan.Stages {
		if len(s.Changes) == 0 {
			continue
		}
		b.WriteString(st.Muted.Render(string(s.Name)) + "\n")
		lines++
		for _, c := range s.Changes {
			if lines >= maxPlanLines {
				b.WriteString(st.Muted.Render("  ...") + "\n")
				return
			}
			line := fmt.Sprintf("  %s %s", sign[c.Kind], c.Item)
			if c.Detail != "" {
				line += "  " + c.Detail
			}
			style := st.Normal
			switch c.Kind {
			case "add":
				style = st.OK
			case "remove":
				style = st.Warn
			}
			b.WriteString(style.Render(line) + "\n")
			lines++
		}
	}
	if lines == 0 {
		b.WriteString(st.OK.Render(m.tr.NoChanges) + "\n")
	}
}
