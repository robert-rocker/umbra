package wizard

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"
	"github.com/robert-rocker/umbra/tui/internal/palette"
)

type footerKV struct{ k, d string }

// screenSpec centralizes each screen's chrome metadata and render/update handlers so
// chrome.go and wizard.go share one declarative registry instead of parallel switches.
type screenSpec struct {
	title     string
	titleFn   func(Model) string
	sideTitle string
	sideTitFn func(Model) string
	chip      string
	banner    func(Model) *bannerMsg
	footer    func(Model) ([]footerKV, string)
	updateKey func(Model, tea.KeyPressMsg) (tea.Model, tea.Cmd)
	view      func(Model, *strings.Builder, palette.Styles)
	side      func(Model, palette.Styles, Layout) []string
}

func keyOnly(fn func(Model, string) (tea.Model, tea.Cmd)) func(Model, tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	return func(m Model, msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
		return fn(m, msg.String())
	}
}

func wslFooterRight(m Model) string {
	if m.winState.WSLVersion != "" {
		return "WSL " + m.winState.WSLVersion
	}
	return ""
}

func quitKeyUpdate(m Model, key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up", "k", "down", "j":
		m, _ = m.scrollKey(key)
		return m, nil
	case "l":
		m.showFullLog = true
		return m, nil
	case "c":
		if m.screen == ScreenFailed || m.Failed() {
			m.copyResumeCommand()
		}
		return m, nil
	case "enter", "esc":
		return m, tea.Quit
	}
	return m, nil
}

var screenSpecs = map[Screen]screenSpec{
	ScreenWSL: {
		title:     "WSL",
		chip:      "WSL",
		updateKey: keyOnly(Model.updateWSL),
		view:      Model.viewWSL,
	},
	ScreenDistro: {
		title:     "DISTRO",
		sideTitle: "TARGET",
		chip:      "Distro",
		banner: func(m Model) *bannerMsg {
			if d, ok := m.selectedDistro(); ok && len(d.Existing) > 0 {
				return &bannerMsg{level: palette.StatusInfo, line1: fmt.Sprintf(m.tr.DistroInstalledAs, d.Label, d.Existing[0])}
			}
			return nil
		},
		footer: func(m Model) ([]footerKV, string) {
			return []footerKV{{"↑↓", "move"}, {"enter", "choose"}, {"esc", "back"}, {"q", "quit"}}, wslFooterRight(m)
		},
		updateKey: keyOnly(Model.updateDistro),
		view:      Model.viewDistro,
		side: func(m Model, st palette.Styles, lay Layout) []string {
			return m.renderDistroSide(st, lay.R.W-2, lay.R.H-2, lay.Size == SizeCompact)
		},
	},
	ScreenDistroTarget: {
		titleFn: func(m Model) string {
			if d, ok := m.selectedDistro(); ok {
				return "DISTRO · " + strings.ToUpper(d.Family)
			}
			return "DISTRO"
		},
		sideTitFn: func(m Model) string {
			if d, ok := m.selectedDistro(); ok && len(d.Existing) > 0 {
				return "IN " + d.Existing[0]
			}
			return "TARGET"
		},
		chip: "Distro",
		banner: func(m Model) *bannerMsg {
			if d, ok := m.selectedDistro(); ok && len(d.Existing) > 0 && m.distroTargetInto {
				name := d.Existing[0]
				return &bannerMsg{
					level:     palette.StatusWarn,
					line1:     fmt.Sprintf(m.tr.DistroTargetWarn, name),
					line2:     "Back up first: ",
					line2Info: fmt.Sprintf("wsl --export %s %s.tar", name, name),
				}
			}
			return nil
		},
		footer: func(m Model) ([]footerKV, string) {
			return []footerKV{{"↑↓", "move"}, {"enter", "choose"}, {"esc", "back"}, {"q", "quit"}}, wslFooterRight(m)
		},
		updateKey: keyOnly(Model.updateDistroTarget),
		view:      Model.viewDistroTarget,
		side: func(m Model, st palette.Styles, lay Layout) []string {
			return m.renderDistroTargetSide(st, lay.R.W-2)
		},
	},
	ScreenDistroName: {
		titleFn: func(m Model) string {
			if d, ok := m.selectedDistro(); ok {
				return "DISTRO · NEW " + strings.ToUpper(d.Family)
			}
			return "DISTRO · NEW"
		},
		sideTitle: "RULES",
		chip:      "Distro",
		footer: func(m Model) ([]footerKV, string) {
			return []footerKV{{"tab", "use suggestion"}, {"enter", "continue"}, {"esc", "back"}, {"q", "quit"}}, wslFooterRight(m)
		},
		updateKey: Model.updateDistroName,
		view:      Model.viewDistroName,
		side: func(m Model, st palette.Styles, lay Layout) []string {
			return m.renderDistroNameSide(st, lay.R.W-2)
		},
	},
	ScreenTerminal: {
		title:     "TERMINAL",
		chip:      "Terminal",
		updateKey: keyOnly(Model.updateTerminal),
		view:      Model.viewTerminal,
	},
	ScreenUser: {
		title: "ACCOUNT",
		sideTitFn: func(m Model) string {
			if m.fromWindows {
				return "FROM WINDOWS"
			}
			return "LIVE PREVIEW"
		},
		chip: "Account",
		banner: func(m Model) *bannerMsg {
			if m.fromWindows {
				return &bannerMsg{level: palette.StatusOK, line1: m.tr.ResumeBanner, line2: "Distro, theme, prompt and terminal came along."}
			}
			return nil
		},
		footer: func(m Model) ([]footerKV, string) {
			keys := []footerKV{{"enter", "continue"}}
			if m.field > m.firstField() {
				keys = append(keys, footerKV{"shift+tab/esc", "previous field"})
			} else if m.askPassword || m.flow()[0] != ScreenUser {
				keys = append(keys, footerKV{"esc", "back"})
			}
			return append(keys, footerKV{"ctrl+c", "quit"}), ""
		},
		updateKey: Model.updateUser,
		view:      Model.viewUser,
		side: func(m Model, st palette.Styles, lay Layout) []string {
			if m.fromWindows {
				return m.renderFromWindowsSide(st, lay.R.W-2)
			}
			return m.renderPreviewLines(st, lay.R.W-2, lay.R.H-2)
		},
	},
	ScreenMode: {
		title:     "MODE",
		chip:      "Mode",
		updateKey: keyOnly(Model.updateMode),
		view:      Model.viewMode,
	},
	ScreenShell: {
		title:     "SHELL",
		chip:      "Shell",
		updateKey: keyOnly(Model.updateShell),
		view:      Model.viewShell,
	},
	ScreenProfile: {
		title:     "PROFILE",
		chip:      "Profile",
		updateKey: keyOnly(Model.updateProfile),
		view:      Model.viewProfile,
	},
	ScreenTools: {
		title:     "TOOLS",
		sideTitle: "DETAIL",
		chip:      "Tools",
		footer: func(m Model) ([]footerKV, string) {
			keys := []footerKV{{"↑↓", "move"}, {"←→", "fold"}, {"space", "tick"}, {"/", "filter"}, {"a n r", "all none reset"}, {"enter", "next"}}
			if m.tree.filtering {
				keys = []footerKV{{"↑↓", "move"}, {"space", "tick"}, {"esc", "clear"}, {"enter", "next"}}
			}
			sel, total, _, _ := toolSummary(m.cat, m.ticks, m.man.Profile, m.mode())
			return keys, fmt.Sprintf("%d of %d", sel, total)
		},
		updateKey: Model.updateToolsTree,
		view:      Model.viewToolsTree,
		side: func(m Model, st palette.Styles, lay Layout) []string {
			return m.renderToolsDetailSide(st, lay.R.W-2)
		},
	},
	ScreenTheme: {
		title:     "THEME",
		chip:      "Theme",
		updateKey: keyOnly(Model.updateTheme),
		view:      Model.viewTheme,
	},
	ScreenPrompt: {
		title:     "PROMPT",
		chip:      "Prompt",
		updateKey: keyOnly(Model.updatePrompt),
		view:      Model.viewPrompt,
		side: func(m Model, st palette.Styles, lay Layout) []string {
			return m.renderPromptSide(st, lay.R.W-2, lay.R.H-2)
		},
	},
	ScreenAITools: {
		title:     "AI TOOLS",
		chip:      "AI",
		updateKey: keyOnly(Model.updateAITools),
		view:      Model.viewAITools,
	},
	ScreenAISources: {
		title:     "AI SOURCES",
		chip:      "Sources",
		updateKey: Model.updateSources,
		view:      Model.viewSources,
	},
	ScreenAgents: {
		title: "AGENTS",
		chip:  "Agents",
		footer: func(m Model) ([]footerKV, string) {
			if m.field > 0 {
				return []footerKV{{"enter", "continue"}, {"shift+tab/esc", "previous"}, {"ctrl+c", "quit"}}, "optional"
			}
			return []footerKV{{"↑↓", "move"}, {"enter", "choose"}, {"esc", "back"}, {"q", "quit"}}, ""
		},
		updateKey: Model.updateAgents,
		view:      Model.viewAgents,
	},
	ScreenGH: {
		title:     "GITHUB",
		chip:      "GitHub",
		updateKey: keyOnly(Model.updateGH),
		view:      Model.viewGH,
	},
	ScreenSudo: {
		title:     "SUDO",
		chip:      "Sudo",
		updateKey: Model.updateSudo,
		view:      Model.viewSudo,
	},
	ScreenReview: {
		title:     "REVIEW",
		sideTitle: "TARGET",
		chip:      "Review",
		banner: func(Model) *bannerMsg {
			return &bannerMsg{level: palette.StatusInfo, line1: "Nothing has changed on this machine yet."}
		},
		footer: func(m Model) ([]footerKV, string) {
			right := ""
			if m.win {
				right = wslFooterRight(m)
			}
			keys := append([]footerKV{{"←→", "button"}, {"enter", "start"}}, m.scrollKeys()...)
			return append(keys, footerKV{"esc", "back"}, footerKV{"t", "theme"}, footerKV{"q", "quit"}), right
		},
		updateKey: keyOnly(Model.updateReview),
		view:      Model.viewReview,
		side: func(m Model, st palette.Styles, lay Layout) []string {
			return m.renderReviewSide(st, lay.R.W-2, lay.R.H-2, lay.Size == SizeCompact)
		},
	},
	ScreenHandoff: {
		title:     "HANDOFF",
		sideTitle: "CARRIED OVER",
		chip:      "Handoff",
		footer: func(Model) ([]footerKV, string) {
			return []footerKV{{"ctrl+c", "stop after this step"}, {"l", "log"}}, "about a minute"
		},
		view: Model.viewHandoff,
		side: func(m Model, st palette.Styles, lay Layout) []string {
			return m.renderHandoffSide(st, lay.R.W-2)
		},
	},
	ScreenRunning: {
		title: "PHASES",
		sideTitFn: func(m Model) string {
			if m.activeStage != "" {
				return "LOG · " + m.activeStage
			}
			return "LOG"
		},
		banner: func(m Model) *bannerMsg {
			if m.slowWarning != "" {
				return &bannerMsg{
					level: palette.StatusWarn,
					line1: m.slowWarning,
					line2: "ctrl+c stops after this phase. Phases that passed are kept.",
				}
			}
			return nil
		},
		footer: func(m Model) ([]footerKV, string) {
			right := ""
			if p := m.logPath(); p != "" {
				right = "log: " + p
			}
			return []footerKV{{"l", "full log"}, {"ctrl+c", "stop after this phase"}}, right
		},
		view: Model.viewRunning,
		side: func(m Model, st palette.Styles, lay Layout) []string {
			return m.renderRunningLogSide(st, lay.R.W-2, lay.R.H-2)
		},
	},
	ScreenFailed: {
		title:     "FAILED",
		sideTitle: "LOG",
		footer: func(m Model) ([]footerKV, string) {
			return append(append([]footerKV{{"enter", "exit"}}, m.scrollKeys()...), footerKV{"l", "full log"}, footerKV{"c", "copy resume command"}), "exit code 1"
		},
		updateKey: keyOnly(quitKeyUpdate),
		view:      Model.viewFailed,
		side: func(m Model, st palette.Styles, lay Layout) []string {
			return m.renderFailedSide(st, lay.R.W-2, lay.R.H-2)
		},
	},
	ScreenDone: {
		titleFn: func(m Model) string {
			if m.Failed() {
				return "FAILED"
			}
			return "DONE"
		},
		sideTitFn: func(m Model) string {
			if m.Failed() {
				return "LOG"
			}
			return "DOCTOR"
		},
		footer: func(m Model) ([]footerKV, string) {
			if m.Failed() {
				return append(append([]footerKV{{"enter", "exit"}}, m.scrollKeys()...), footerKV{"l", "full log"}, footerKV{"c", "copy resume command"}), "exit code 1"
			}
			return append(append([]footerKV{{"enter", "exit"}}, m.scrollKeys()...), footerKV{"l", "log"}), fmt.Sprintf("exit code %d", m.ExitCode())
		},
		updateKey: keyOnly(quitKeyUpdate),
		view:      Model.viewDone,
		side: func(m Model, st palette.Styles, lay Layout) []string {
			if m.Failed() {
				return m.renderFailedSide(st, lay.R.W-2, lay.R.H-2)
			}
			return m.renderDoneSide(st, lay.R.W-2)
		},
	},
}
