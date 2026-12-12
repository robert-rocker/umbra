// Package wizard implements Umbra's Elm-architecture interactive TUI on
// Bubble Tea v2, consuming only pkg/umbra.Engine (ADR 0050 Rule A3).
//
// The wizard asks every setup question first (one screen each, in screens*.go), builds a
// umbra.SetupManifest and saves it on the Review screen. Secrets (passwords, the JIRA token and
// email) live only in the model's umbra.SetupSecrets: never in the manifest, a view or an error.
package wizard

import (
	"errors"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/tui/internal/i18n"
	"github.com/robert-rocker/umbra/tui/internal/palette"
)

// Screen enumerates the wizard screens.
type Screen int

// The screens, in flow order. Sudo is asked after gh, only when the plan needs root; Running
// and Done belong to the run (Task 10). WSL, Distro and Terminal are the Windows screens: on
// Windows the flow is WSL (only when it is off), Distro, Theme, Terminal, Review, Running, Done.
const (
	ScreenUser Screen = iota
	ScreenMode
	ScreenShell
	ScreenProfile
	ScreenTools
	ScreenTheme
	ScreenAITools
	ScreenAISources
	ScreenAgents
	ScreenGH
	ScreenSudo
	ScreenReview
	ScreenRunning
	ScreenDone
	ScreenWSL
	ScreenDistro
	ScreenTerminal
)

var (
	modeOptions  = []umbra.Mode{umbra.ModePersonal, umbra.ModeWork}
	themeOptions = []umbra.ThemeVariant{umbra.ThemeUmbra, umbra.ThemeVoid, umbra.ThemeLux}
)

type detectedMsg struct {
	env    umbra.Environment
	mode   umbra.Mode // the environment's recorded Mode, "" when it has none
	man    umbra.SetupManifest
	hasMan bool
	cat    umbra.SetupCatalog
	win    umbra.WindowsState // on Windows: WSL, the distros on offer and the saved state
	err    error
}

type plannedMsg struct {
	plan umbra.SetupPlan
	err  error
}

type savedMsg struct{ err error }

// inputs are the text buffers; each secret has its own, cleared whenever a screen is entered.
type inputs struct {
	name, pw, confirm string // user
	src               string // AI .md source
	email, token      string // JIRA
	sudo              string
}

// Config configures the interactive wizard.
type Config struct {
	Engine       umbra.Engine
	Lang         i18n.Lang
	DryRun       bool
	SkipPackages bool
	SkipTools    bool
	Resume       bool            // setup --resume: skip the stages the last run finished
	Until        umbra.StageName // setup --until: the last stage to run
	// Exec runs a login's process on the terminal; nil is tea.ExecProcess.
	Exec func(*exec.Cmd, tea.ExecCallback) tea.Cmd
	// Mode is `--mode`: the Mode for a first run. The Mode screen is skipped; a different
	// recorded Mode ends the program with the CLI's mismatch error.
	Mode umbra.Mode
	// Theme is `--theme`: the variant the Theme screen opens on (carried from Windows). The
	// screen is still shown. Empty keeps the manifest's.
	Theme umbra.ThemeVariant
	// WindowsManifest is `--windows-manifest`: the absolute path of umbra.exe's --manifest,
	// which WindowsSetup saves so the handoff after a restart still has it. Never a secret.
	WindowsManifest string
	// Now is the clock; nil is time.Now.
	Now func() time.Time
}

// Model is the Elm-architecture Bubble Tea v2 model for umbra-tui.
type Model struct {
	eng    umbra.Engine
	tr     i18n.Strings
	screen Screen
	env    umbra.Environment
	cat    umbra.SetupCatalog

	// What the questions build: the manifest, and the secrets that never leave the model.
	man         umbra.SetupManifest
	sec         umbra.SetupSecrets
	hasManifest bool // a manifest was loaded: Review shows the diff
	userKnown   bool // the loaded manifest already names the user
	// askPassword: the user screen asks only the password of the manifest's user, whom the
	// system does not have yet (a root re-run); it was entered from the review.
	askPassword bool

	modeIdx    int
	modeLocked bool // the environment has a Mode; only `umbra mode set` changes it (ADR 0055)
	themeIdx   int
	askedTheme umbra.ThemeVariant // --theme: wins over the manifest's theme

	// Per-screen state.
	cur       int             // list cursor
	field     int             // the input field of a multi-field screen
	inputs    inputs          // one buffer per input, so no screen sees another's text
	msg       string          // the validation message of the screen
	ticks     map[string]bool // Tools screen: catalog id -> ticked
	tickProf  umbra.Profile   // the profile ticks were computed for
	aiTicks   map[string]bool
	aiTouched bool // the person chose the AI tools: a profile change no longer resets them
	ghLogin   bool
	srcAgent  int

	// Review.
	plan     umbra.SetupPlan
	planning bool
	planErr  error
	needSudo bool
	sudoDone bool
	saveErr  error

	// The run.
	run         *runState
	rows        []stageRow
	loginEnded  time.Time // when the last login's process exited
	termPending bool      // SIGTERM during a login: cancel when it ends
	loggingIn   string    // the login whose process holds the terminal
	stopping    bool      // Ctrl+C: waiting for Setup to return
	rep         umbra.SetupReport
	runErr      error
	resume      bool
	until       umbra.StageName
	execFn      func(*exec.Cmd, tea.ExecCallback) tea.Cmd
	now         func() time.Time // the clock; nil is time.Now
	askedMode   umbra.Mode       // --mode
	modeFixed   bool             // --mode skips the Mode screen

	// Windows: the host is Windows; the answers go to WindowsSetup, not to a manifest.
	win         bool
	winState    umbra.WindowsState
	distroIdx   int  // the Distro screen's card
	winTerminal bool // the font and the Windows Terminal profile
	winRep      umbra.WindowsReport
	winErr      error  // WindowsSetup's error: a fatal phase
	winManifest string // --windows-manifest: saved with the answers for the handoff
	winStopped  bool   // the person stopped the run: no handoff

	dryRun       bool
	skipPackages bool
	skipTools    bool
	err          error
	aborted      bool
	detected     bool
	frame        int
	animating    bool
	width        int
	height       int
}

// New constructs the initial wizard model.
func New(cfg Config) Model {
	m := Model{
		eng:          cfg.Engine,
		tr:           i18n.For(cfg.Lang),
		screen:       ScreenMode,
		dryRun:       cfg.DryRun,
		skipPackages: cfg.SkipPackages,
		skipTools:    cfg.SkipTools,
		resume:       cfg.Resume,
		until:        cfg.Until,
		execFn:       cfg.Exec,
		askedMode:    cfg.Mode,
		askedTheme:   cfg.Theme,
		now:          cfg.Now,
		winManifest:  cfg.WindowsManifest,
	}
	return m
}

// Selection returns the currently selected Mode and theme variant.
func (m Model) Selection() umbra.Selection {
	return umbra.Selection{
		Mode:      m.mode(),
		Theme:     themeOptions[m.themeIdx],
		SkipTools: m.skipTools,
	}
}

func (m Model) mode() umbra.Mode { return modeOptions[m.modeIdx] }

// Screen returns the current active wizard screen.
func (m Model) Screen() Screen { return m.screen }

// Aborted reports whether the user cancelled before completing the questions.
func (m Model) Aborted() bool { return m.aborted }

// Err returns any fatal execution error encountered.
func (m Model) Err() error { return m.err }

// Init kicks off host detection, the stored Mode, the saved manifest and the catalog.
func (m Model) Init() tea.Cmd {
	if m.eng == nil {
		return nil
	}
	return func() tea.Msg {
		env, err := m.eng.Detect()
		if err != nil {
			return detectedMsg{err: err}
		}
		if env.OS == umbra.OSWindows {
			win, err := m.eng.WindowsState()
			return detectedMsg{env: env, win: win, err: err}
		}
		st, err := m.eng.Mode()
		if err != nil {
			return detectedMsg{env: env, err: err}
		}
		man, ok, err := m.eng.LoadSetupManifest()
		if err != nil {
			return detectedMsg{env: env, err: err}
		}
		cat, err := m.eng.SetupCatalog()
		return detectedMsg{env: env, mode: st.Mode, man: man, hasMan: ok, cat: cat, err: err}
	}
}

// Update advances the Elm state machine.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width, m.height = msg.Width, msg.Height
		if !m.animating && !motionDisabled() {
			m.animating = true
			return m, animTick()
		}
		return m, nil

	case tickMsg:
		m.frame++
		if m.animating || m.screen == ScreenRunning {
			return m, animTick()
		}
		return m, nil

	case detectedMsg:
		m = m.onDetected(msg)
		if m.err != nil && errors.As(m.err, new(umbra.ModeMismatchError)) {
			return m, tea.Quit // as the CLI: the Mode is never changed here
		}
		if m.win && m.screen == ScreenRunning && m.run == nil {
			return m.beginWindows() // a pending restart: straight to the run, with the saved answers
		}
		return m, nil

	case plannedMsg:
		m.planning = false
		m.planErr = msg.err
		m.plan = msg.plan
		return m.gate(), nil

	case savedMsg:
		m.saveErr = msg.err
		if msg.err != nil || m.eng == nil {
			return m, nil
		}
		m.screen, m.rows = ScreenRunning, newRows()
		rs, start := m.startCmd()
		m.run = rs
		return m, tea.Batch(start, waitForEvent(rs.events), tick())

	case tea.KeyPressMsg:
		return m.handleKey(msg)
	}

	if _, ok := msg.(Interrupted); ok && m.screen != ScreenRunning {
		if m.screen != ScreenDone {
			m.aborted = true
		}
		return m, tea.Quit
	}
	if m.run != nil {
		if mm, cmd, ok := m.onRunMsg(msg); ok {
			return mm, cmd
		}
	}
	return m, nil
}

func (m Model) onDetected(msg detectedMsg) Model {
	m.detected = true
	if msg.err != nil {
		m.err = msg.err
		return m
	}
	if msg.env.OS == umbra.OSWindows {
		return m.onWindows(msg)
	}
	m.env, m.cat = msg.env, msg.cat
	m.hasManifest = msg.hasMan
	m.man = msg.man
	m.userKnown = msg.man.User != nil
	if m.man.Profile == "" {
		m.man.Profile = umbra.ProfileDefault
	}
	if m.man.Shell.Name == "" {
		m.man.Shell.Name = umbra.ShellFish
	}
	if m.man.Theme == "" {
		m.man.Theme = umbra.ThemeUmbra
	}
	if m.askedTheme != "" {
		m.man.Theme = m.askedTheme
	}
	m.themeIdx = max(0, slices.Index(themeOptions, m.man.Theme))
	if msg.mode != "" {
		m.modeLocked = true
		m.modeIdx = max(0, slices.Index(modeOptions, msg.mode))
	}
	if m.askedMode != "" {
		if msg.mode != "" && msg.mode != m.askedMode {
			m.err = umbra.ModeMismatchError{Stored: msg.mode, Asked: m.askedMode}
			return m
		}
		m.modeFixed = true
		m.modeIdx = max(0, slices.Index(modeOptions, m.askedMode))
	}
	m.ghLogin = !msg.hasMan || slices.Contains(m.man.Logins, "gh")
	m.tickProf = m.man.Profile
	m.ticks = m.profileTicks(m.man.Profile)
	for _, id := range m.man.Tools.Add {
		m.ticks[id] = true
	}
	for _, id := range m.man.Tools.Remove {
		m.ticks[id] = false
	}
	m.aiTouched = m.man.AI.Tools != nil
	m.initAI()
	return m.enter(m.flow()[0])
}

// onWindows starts the Windows flow. A pending restart (the saved state, with or without
// --resume) goes straight to the run: the person who answered before the restart is never
// asked again.
func (m Model) onWindows(msg detectedMsg) Model {
	m.env, m.win, m.winState, m.winTerminal = msg.env, true, msg.win, true
	theme := msg.win.Theme
	if m.askedTheme != "" {
		theme = m.askedTheme
	}
	m.themeIdx = max(0, slices.Index(themeOptions, theme))
	if msg.win.Resuming {
		m.screen = ScreenRunning // Update starts the run
		return m
	}
	return m.enter(m.flow()[0])
}

// flow lists the screens the person walks through, in order.
func (m Model) flow() []Screen {
	var s []Screen
	if m.win {
		if !m.winState.WSLEnabled {
			s = append(s, ScreenWSL)
		}
		return append(s, ScreenDistro, ScreenTheme, ScreenTerminal, ScreenReview)
	}
	if m.env.IsRoot && m.env.OS == umbra.OSLinux && !m.userKnown {
		s = append(s, ScreenUser)
	}
	if !m.modeLocked && !m.modeFixed {
		s = append(s, ScreenMode)
	}
	return append(s, ScreenShell, ScreenProfile, ScreenTools, ScreenTheme, ScreenAITools,
		ScreenAISources, ScreenAgents, ScreenGH, ScreenReview)
}

// gate sends the person from the review to what the run needs before it can start: as root,
// the password of the manifest's user when the run creates it; not as root, the sudo password
// when the plan has work for root and sudo has no cached credentials. A dry run needs neither;
// turning it off on the review gates again.
func (m Model) gate() Model {
	if m.screen != ScreenReview || m.planning || m.planErr != nil || m.dryRun || m.env.OS != umbra.OSLinux {
		return m
	}
	switch {
	case m.env.IsRoot && m.plan.NewUser && m.man.User != nil && m.sec.UserPassword == "":
		m = m.enter(ScreenUser)
		m.askPassword = true
		m.inputs.name, m.field = m.man.User.Name, 1
	case !m.env.IsRoot && !m.sudoDone && !m.env.SudoCached && m.plan.NeedsRoot:
		m.needSudo = true
		m = m.enter(ScreenSudo)
	}
	return m
}

// enter shows a screen with its per-screen state reset.
func (m Model) enter(s Screen) Model {
	m.screen, m.msg, m.field = s, "", 0
	m.askPassword = false
	m.inputs = inputs{}
	switch s {
	case ScreenShell:
		m.cur = max(0, slices.Index(m.shells(), m.man.Shell.Name))
	case ScreenProfile:
		m.cur = max(0, slices.Index(m.profiles(), m.man.Profile))
	case ScreenReview:
		m.saveErr = nil
	default:
		m.cur = 0
	}
	return m
}

func (m Model) next() Model {
	f := m.flow()
	if i := slices.Index(f, m.screen); i >= 0 && i+1 < len(f) {
		return m.enter(f[i+1])
	}
	return m
}

func (m Model) back() Model {
	if m.screen == ScreenSudo || (m.screen == ScreenUser && m.askPassword) {
		return m.enter(ScreenGH)
	}
	f := m.flow()
	if i := slices.Index(f, m.screen); i > 0 {
		return m.enter(f[i-1])
	}
	return m
}

// typing reports whether the screen reads text, where q is a letter and not "quit".
func (m Model) typing() bool {
	switch m.screen {
	case ScreenUser, ScreenAISources, ScreenSudo:
		return true
	case ScreenAgents:
		return m.field > 0
	}
	return false
}

func (m Model) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	if m.screen == ScreenRunning {
		if key == "ctrl+c" || key == "q" {
			return m.cancelRun()
		}
		return m, nil
	}
	if key == "ctrl+c" || (key == "q" && !m.typing()) {
		if m.screen != ScreenDone {
			m.aborted = true
		}
		return m, tea.Quit
	}
	if key == "t" && !m.typing() {
		m.themeIdx = (m.themeIdx + 1) % len(themeOptions)
		return m, nil
	}

	switch m.screen {
	case ScreenWSL:
		return m.updateWSL(key)
	case ScreenDistro:
		return m.updateDistro(key)
	case ScreenTerminal:
		return m.updateTerminal(key)
	case ScreenUser:
		return m.updateUser(msg)
	case ScreenMode:
		return m.updateMode(key)
	case ScreenShell:
		return m.updateShell(key)
	case ScreenProfile:
		return m.updateProfile(key)
	case ScreenTools:
		return m.updateTools(key)
	case ScreenTheme:
		return m.updateTheme(key)
	case ScreenAITools:
		return m.updateAITools(key)
	case ScreenAISources:
		return m.updateSources(msg)
	case ScreenAgents:
		return m.updateAgents(msg)
	case ScreenGH:
		return m.updateGH(key)
	case ScreenSudo:
		return m.updateSudo(msg)
	case ScreenReview:
		return m.updateReview(key)
	case ScreenDone:
		if key == "enter" || key == "esc" {
			return m, tea.Quit
		}
	}
	return m, nil
}

// View renders the active screen using the currently highlighted theme variant.
func (m Model) View() tea.View {
	st := palette.For(themeOptions[m.themeIdx])
	var b strings.Builder

	b.WriteString(st.Title.Render("UMBRA") + "  " + st.Subtitle.Render(m.tr.Tagline) + "\n")
	if m.win {
		b.WriteString(st.Muted.Render(fmt.Sprintf("Target: %s (%s/%s)", m.env.Target, m.env.OS, m.env.Arch)) + "\n")
	} else if m.env.Target != "" {
		b.WriteString(st.Muted.Render(fmt.Sprintf("Target: %s (%s/%s) · PM: %s · Shell: %s",
			m.env.Target, m.env.OS, m.env.Arch, orDash(m.env.PackageManager), orDash(m.env.Shell))) + "\n")
	}
	b.WriteString(m.renderStep(st) + "\n")
	if m.err != nil {
		b.WriteString(st.Error.Render("Error: "+m.err.Error()) + "\n")
	}
	b.WriteString("\n")

	var body strings.Builder
	switch m.screen {
	case ScreenWSL:
		m.viewWSL(&body, st)
	case ScreenDistro:
		m.viewDistro(&body, st)
	case ScreenTerminal:
		m.viewTerminal(&body, st)
	case ScreenUser:
		m.viewUser(&body, st)
	case ScreenMode:
		m.viewMode(&body, st)
	case ScreenShell:
		m.viewShell(&body, st)
	case ScreenProfile:
		m.viewProfile(&body, st)
	case ScreenTools:
		m.viewTools(&body, st)
	case ScreenTheme:
		m.viewTheme(&body, st)
	case ScreenAITools:
		m.viewAITools(&body, st)
	case ScreenAISources:
		m.viewSources(&body, st)
	case ScreenAgents:
		m.viewAgents(&body, st)
	case ScreenGH:
		m.viewGH(&body, st)
	case ScreenSudo:
		m.viewSudo(&body, st)
	case ScreenReview:
		m.viewReview(&body, st)
	case ScreenRunning:
		m.viewRunning(&body, st)
	case ScreenDone:
		m.viewReport(&body, st)
	}

	if m.width >= 60 && m.height >= 16 {
		if m.eng != nil && !m.detected {
			v := tea.NewView(m.renderSplash(st))
			v.AltScreen = true
			v.BackgroundColor = lipgloss.Color(st.Bg)
			v.ForegroundColor = lipgloss.Color(st.Fg)
			return v
		}
		v := tea.NewView(m.renderFullWindow(st, body.String()))
		v.AltScreen = true
		v.BackgroundColor = lipgloss.Color(st.Bg)
		v.ForegroundColor = lipgloss.Color(st.Fg)
		return v
	}

	b.WriteString(st.Card.Render(body.String()) + "\n")

	v := tea.NewView(b.String())
	v.AltScreen = true
	v.BackgroundColor = lipgloss.Color(st.Bg)
	v.ForegroundColor = lipgloss.Color(st.Fg)
	return v
}

func (m Model) renderStep(st palette.Styles) string {
	f := m.flow()
	i := slices.Index(f, m.screen)
	if i < 0 {
		if m.screen == ScreenSudo || (m.screen == ScreenUser && m.askPassword) {
			i = len(f) - 2 // asked between gh and the review
		} else {
			return ""
		}
	}
	return st.Muted.Render(fmt.Sprintf(m.tr.StepOf, i+1, len(f)))
}

func orDash(s string) string {
	if s == "" {
		return "-"
	}
	return s
}
