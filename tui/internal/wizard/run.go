package wizard

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"slices"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"
	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/tui/internal/palette"
)

// The messages of a run. Setup runs in one tea.Cmd; its events and login requests reach the
// model through a channel that waitForEvent reads and re-arms.
type (
	eventMsg struct{ ev umbra.Event }
	loginMsg struct {
		step  umbra.LoginStep
		reply chan error // buffered: the answer never blocks, whoever is left to read it
	}
	loginDoneMsg struct{}
	setupDoneMsg struct {
		rep umbra.SetupReport
		err error
	}
	windowsDoneMsg struct {
		rep umbra.WindowsReport
		err error
	}
	tickMsg time.Time

	// Interrupted is a signal to the process: the same as Ctrl+C. A SIGINT is ignored while a
	// login runs and for loginGrace after it, since the login's terminal sent it to the whole
	// foreground group (the signal can reach the model after loginDoneMsg). Terminate (SIGTERM,
	// SIGHUP) is never ignored: during a login it waits for the login to end, then cancels.
	Interrupted struct{ Terminate bool }
)

// loginGrace is how long after a login a SIGINT is still taken as the login's.
const loginGrace = 500 * time.Millisecond

// runState is the part of a run the copies of the Model share.
type runState struct {
	ctx    context.Context
	cancel context.CancelFunc
	events chan tea.Msg
}

// stageNames are the ten stages, in run order; the table shows all of them from the start.
var stageNames = []umbra.StageName{
	umbra.StageDetect, umbra.StageUser, umbra.StageBase, umbra.StageShell, umbra.StageTools,
	umbra.StageConfig, umbra.StageAI, umbra.StageAgents, umbra.StageLogins, umbra.StageReport,
}

// winPhases are the Windows phases, in run order.
var winPhases = []string{"wsl_enable", "distro_install", "terminal"}

// stageRow is one stage (or Windows phase) as the events show it.
type stageRow struct {
	name    string
	status  string // pending, running, or the outcome
	seconds float64
	started time.Time
}

func newRows() []stageRow {
	rows := make([]stageRow, len(stageNames))
	for i, n := range stageNames {
		rows[i] = stageRow{name: string(n), status: "pending"}
	}
	return rows
}

func newWinRows() []stageRow {
	rows := make([]stageRow, len(winPhases))
	for i, n := range winPhases {
		rows[i] = stageRow{name: n, status: "pending"}
	}
	return rows
}

// send hands a run's message to the model; it never blocks the run for good: a cancelled run
// drops what nobody will read.
func (rs *runState) send(msg tea.Msg) bool {
	if rs.ctx.Err() != nil {
		return false
	}
	select {
	case rs.events <- msg:
		return true
	case <-rs.ctx.Done():
		return false
	}
}

func newRunState() *runState {
	ctx, cancel := context.WithCancel(context.Background())
	return &runState{ctx: ctx, cancel: cancel, events: make(chan tea.Msg, eventBuffer)}
}

const eventBuffer = 256

// startCmd runs Engine.Setup in a tea.Cmd. It returns the model's run state with the command.
func (m Model) startCmd() (*runState, tea.Cmd) {
	rs := newRunState()
	ctx, cancel, send := rs.ctx, rs.cancel, rs.send
	man := m.finalManifest()
	opts := umbra.SetupOptions{
		Mode: m.mode(), DryRun: m.dryRun, Resume: m.resume, Secrets: m.sec, Events: true, Until: m.until, Context: ctx,
	}
	eng := m.eng
	opts.Login = func(step umbra.LoginStep) error {
		reply := make(chan error, 1)
		if !send(loginMsg{step: step, reply: reply}) {
			return ctx.Err()
		}
		select {
		case err := <-reply:
			return err
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return rs, func() tea.Msg {
		defer close(rs.events)
		defer cancel()
		rep, err := eng.Setup(man, opts, func(ev umbra.Event) { send(eventMsg{ev: ev}) })
		return setupDoneMsg{rep: rep, err: err}
	}
}

// beginWindows shows the Running screen and runs Engine.WindowsSetup in a tea.Cmd; its events
// (Phase "windows") fill the phase table.
func (m Model) beginWindows() (Model, tea.Cmd) {
	rs := newRunState()
	man, eng := m.windowsManifest(), m.eng
	m.screen, m.rows, m.run = ScreenRunning, newWinRows(), rs
	start := func() tea.Msg {
		defer close(rs.events)
		defer rs.cancel()
		rep, err := eng.WindowsSetup(man, func(ev umbra.Event) { rs.send(eventMsg{ev: ev}) })
		return windowsDoneMsg{rep: rep, err: err}
	}
	return m, tea.Batch(start, waitForEvent(rs.events), tick())
}

// waitForEvent reads the next message of the run; a closed channel ends the loop.
func waitForEvent(ch <-chan tea.Msg) tea.Cmd {
	return func() tea.Msg {
		msg, ok := <-ch
		if !ok {
			return nil
		}
		return msg
	}
}

func tick() tea.Cmd {
	return tea.Tick(time.Second, func(t time.Time) tea.Msg { return tickMsg(t) })
}

// interactiveLoginExec wraps interactive CLI logins (gh, claude, copilot, opencode) so the user
// can cleanly decline before launching OAuth/device-code flows, cancel mid-login with Ctrl+C
// without failing setup, and open the Windows browser on WSL when xdg-open/wslview are absent.
type interactiveLoginExec struct {
	id     string
	argv   []string
	stdin  io.Reader
	stdout io.Writer
	stderr io.Writer
	runCmd func(argv []string, in io.Reader, out, errOut io.Writer) error
}

func (g *interactiveLoginExec) SetStdin(r io.Reader)  { g.stdin = r }
func (g *interactiveLoginExec) SetStdout(w io.Writer) { g.stdout = w }
func (g *interactiveLoginExec) SetStderr(w io.Writer) { g.stderr = w }

func loginDisplayName(id string) (label, hintCmd string) {
	switch id {
	case "gh":
		return "GitHub", "gh auth login"
	case "claude":
		return "Claude Code", "claude auth login"
	case "copilot":
		return "GitHub Copilot", "copilot login"
	case "opencode":
		return "OpenCode", "opencode auth login"
	default:
		return id, id
	}
}

func (g *interactiveLoginExec) Run() error {
	out := g.stdout
	if out == nil {
		out = io.Discard
	}
	errOut := g.stderr
	if errOut == nil {
		errOut = io.Discard
	}
	label, hintCmd := loginDisplayName(g.id)
	// The terminal shows what was on it before the wizard, with the cursor anywhere on it.
	fmt.Fprint(out, "\x1b[2J\x1b[H")
	fmt.Fprintf(out, "\nUmbra · %s Sign-In\nSign in to %s now? [Y/n] (Ctrl+C anytime to skip): ", label, label)
	if g.stdin == nil {
		fmt.Fprintf(out, "Skipped %s sign-in (run '%s' anytime).\n", label, hintCmd)
		return errors.New("skipped by user")
	}
	line, err := bufio.NewReader(g.stdin).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		fmt.Fprintf(out, "Skipped %s sign-in (run '%s' anytime).\n", label, hintCmd)
		return errors.New("skipped by user")
	}
	ans := strings.ToLower(strings.TrimSpace(line))
	if errors.Is(err, io.EOF) && ans == "" {
		fmt.Fprintf(out, "Skipped %s sign-in (run '%s' anytime).\n", label, hintCmd)
		return errors.New("skipped by user")
	}
	if ans == "n" || ans == "no" {
		fmt.Fprintf(out, "Skipped %s sign-in (run '%s' anytime).\n", label, hintCmd)
		return errors.New("skipped by user")
	}

	envArgs, cleanup := wslBrowserEnvArgs()
	if cleanup != nil {
		defer cleanup()
	}
	runner := g.runCmd
	if runner == nil {
		runner = func(argv []string, in io.Reader, w, ew io.Writer) error {
			c := exec.Command(argv[0], argv[1:]...)
			c.Stdin, c.Stdout, c.Stderr = in, w, ew
			return c.Run()
		}
	}

	var runArgv []string
	var prefix []string
	if g.id == "gh" {
		prefix = loginCommandPrefix(g.argv, "gh")
		runArgv = append(append(slices.Clone(prefix), envArgs...), "gh", "auth", "login", "--hostname", "github.com", "--web")
	} else {
		idx := loginBinaryIndex(g.argv, g.id)
		if idx >= 0 {
			prefix = slices.Clone(g.argv[:idx])
			runArgv = append(append(slices.Clone(prefix), envArgs...), g.argv[idx:]...)
		} else {
			runArgv = append(slices.Clone(envArgs), g.argv...)
		}
	}

	if err := runner(runArgv, g.stdin, out, errOut); err != nil {
		if isCancelledExit(err) {
			fmt.Fprintf(out, "\nCancelled %s sign-in (skipped — run '%s' anytime).\n", label, hintCmd)
			return errors.New("skipped by user")
		}
		return err
	}
	if g.id == "gh" {
		setupGitArgv := append(slices.Clone(prefix), "gh", "auth", "setup-git", "--hostname", "github.com")
		_ = runner(setupGitArgv, g.stdin, out, errOut)
	}
	return nil
}

func isCancelledExit(err error) bool {
	var ee *exec.ExitError
	if errors.As(err, &ee) && ee.ExitCode() == 130 {
		return true
	}
	s := strings.ToLower(err.Error())
	return strings.Contains(s, "signal: interrupt") || strings.Contains(s, "exit status 130")
}

// loginBinaryIndex returns the index of bin (or */bin) in argv, or -1 if absent.
func loginBinaryIndex(argv []string, bin string) int {
	for i, a := range argv {
		if a == bin || strings.HasSuffix(a, "/"+bin) {
			return i
		}
	}
	return -1
}

// loginCommandPrefix extracts any wrapper prefix before bin (e.g. ["runuser", "-u", "user", "--", ...]).
func loginCommandPrefix(argv []string, bin string) []string {
	if idx := loginBinaryIndex(argv, bin); idx >= 0 {
		return slices.Clone(argv[:idx])
	}
	return nil
}

func isWSLHost() bool {
	if os.Getenv("WSL_DISTRO_NAME") != "" {
		return true
	}
	_, err := os.Stat("/proc/sys/fs/binfmt_misc/WSLInterop")
	return err == nil
}

func wslBrowserEnvArgs() ([]string, func()) {
	if !isWSLHost() {
		return nil, nil
	}
	if _, err := exec.LookPath("xdg-open"); err == nil {
		return nil, nil
	}
	if _, err := exec.LookPath("wslview"); err == nil {
		return nil, nil
	}
	if _, err := os.Stat("/mnt/c/Windows/System32/cmd.exe"); err != nil {
		return nil, nil
	}
	f, err := os.CreateTemp("", "umbra-wsl-open-*.sh")
	if err != nil {
		return nil, nil
	}
	script := "#!/bin/sh\n/mnt/c/Windows/System32/cmd.exe /c start \"\" \"$1\" >/dev/null 2>&1\n"
	if _, err := f.WriteString(script); err != nil {
		_ = f.Close()
		_ = os.Remove(f.Name())
		return nil, nil
	}
	_ = f.Close()
	_ = os.Chmod(f.Name(), 0o755)
	p := f.Name()
	return []string{"env", "GH_BROWSER=" + p, "BROWSER=" + p}, func() { _ = os.Remove(p) }
}

func isInteractiveLoginCommand(id string, argv []string) bool {
	switch id {
	case "gh":
		idx := loginBinaryIndex(argv, "gh")
		return idx >= 0 && idx+2 < len(argv) && argv[idx+1] == "auth" && argv[idx+2] == "login"
	case "claude", "opencode":
		idx := loginBinaryIndex(argv, id)
		return idx >= 0 && idx+2 < len(argv) && argv[idx+1] == "auth" && argv[idx+2] == "login"
	case "copilot":
		idx := loginBinaryIndex(argv, "copilot")
		return idx >= 0 && idx+1 < len(argv) && argv[idx+1] == "login"
	default:
		return false
	}
}

// loginCmd runs one login as its own process on the person's terminal and answers the callback
// that is waiting for it. The command is an argv: it is never joined into a shell string.
func (m Model) loginCmd(msg loginMsg) tea.Cmd {
	if len(msg.step.Command) == 0 {
		msg.reply <- fmt.Errorf("login %s: no command", msg.step.ID)
		return nil
	}
	if m.execFn == nil && isInteractiveLoginCommand(msg.step.ID, msg.step.Command) {
		return tea.Exec(&interactiveLoginExec{id: msg.step.ID, argv: msg.step.Command}, func(err error) tea.Msg {
			msg.reply <- err
			return loginDoneMsg{}
		})
	}
	c := exec.Command(msg.step.Command[0], msg.step.Command[1:]...)
	run := m.execFn
	if run == nil {
		run = tea.ExecProcess
	}
	return run(c, func(err error) tea.Msg {
		msg.reply <- err
		return loginDoneMsg{}
	})
}

// onRunMsg handles the messages of a run; ok is false for any other message.
func (m Model) onRunMsg(msg tea.Msg) (Model, tea.Cmd, bool) {
	switch msg := msg.(type) {
	case eventMsg:
		if m.screen != ScreenRunning {
			return m, nil, true // the report replaced the table
		}
		m.noteEvent(msg.ev, time.Now())
		return m, waitForEvent(m.run.events), true
	case loginMsg:
		if err := m.run.ctx.Err(); err != nil { // asked after the cancel: answer, do not run it
			msg.reply <- err
			return m, waitForEvent(m.run.events), true
		}
		m.loggingIn = msg.step.ID
		return m, tea.Batch(m.loginCmd(msg), waitForEvent(m.run.events)), true
	case loginDoneMsg:
		m.loggingIn, m.loginEnded = "", m.clock()
		if m.termPending {
			m.termPending = false
			mm, cmd := m.cancelRun()
			return mm, cmd, true
		}
		return m, nil, true
	case tickMsg:
		if m.screen != ScreenRunning {
			return m, nil, true
		}
		return m, tick(), true
	case Interrupted:
		switch {
		case msg.Terminate && m.loggingIn != "":
			m.termPending = true
			return m, nil, true
		case !msg.Terminate && (m.loggingIn != "" || (!m.loginEnded.IsZero() && m.clock().Sub(m.loginEnded) < loginGrace)):
			return m, nil, true // the login's own Ctrl+C
		}
		mm, cmd := m.cancelRun()
		return mm, cmd, true
	case setupDoneMsg:
		m.rep, m.runErr = msg.rep, msg.err
		if m.stopping {
			m.aborted = true
			return m, tea.Quit, true
		}
		m.screen = ScreenDone
		return m, nil, true
	case windowsDoneMsg:
		// The Windows phases cannot be stopped midway (UAC, wsl.exe): a stop request only waited
		// for them, and the outcome is shown either way, a pending restart included. A stopped
		// run that is otherwise done exits 130, so umbra.exe does not hand off to the distro;
		// the state stays Ready, and the next `umbra setup` continues.
		m.winRep, m.winErr = msg.rep, msg.err
		if m.stopping && msg.err == nil && !msg.rep.RestartNeeded {
			m.aborted, m.winStopped = true, true
		}
		m.stopping = false
		m.screen = ScreenDone
		return m, nil, true
	}
	return m, nil, false
}

// cancelRun stops the run: it cancels the context Setup runs with (a login that waits returns,
// the stages after the running one are not run) and leaves the quitting to setupDoneMsg, once
// Setup has returned and the handoff has revoked its sudoers grant. A second request keeps
// waiting: Setup is never abandoned.
func (m Model) cancelRun() (Model, tea.Cmd) {
	if m.run == nil || m.stopping {
		return m, nil
	}
	m.stopping = true
	m.run.cancel()
	return m, nil
}

// noteEvent folds a stage event (on Windows, a phase event) into the table and appends every
// non-secret event into the live 200-line log ring buffer.
func (m *Model) noteEvent(ev umbra.Event, now time.Time) {
	ts := now.UTC().Format("15:04:05")
	if ev.ActionID != "" || ev.Message != "" {
		txt := strings.TrimSpace(ev.ActionID + " " + ev.Message)
		logSt := ev.Status
		if logSt == "start" {
			logSt = "run"
		}
		m.appendLog(ts, txt, logSt)
	}
	want := "stage"
	if m.win {
		want = "windows"
	}
	if ev.Phase != want {
		return
	}
	status := ev.Status
	if status == "start" {
		status = "running"
	}
	if status == "running" {
		m.activeStage = ev.ActionID
		m.slowWarning = ""
	}
	for i := range m.rows {
		r := &m.rows[i]
		if r.name != ev.ActionID {
			continue
		}
		r.status = status
		if status == "running" {
			r.started = now
		} else {
			r.seconds = ev.Seconds
		}
	}
}

func (m Model) viewRunning(b *strings.Builder, st palette.Styles) {
	title, width := m.tr.Applying, 8
	if m.win {
		title, width = m.tr.WinApplying, 14
	}
	b.WriteString(st.Title.Render(title) + "\n")
	b.WriteString(m.runningProgressBar(st) + "\n\n")
	now := m.clock()
	spin := "◐"
	if !m.noMotion() {
		spin = spinnerFrames[m.frame%len(spinnerFrames)]
	}
	for _, r := range m.rows {
		style, secs, mark := st.Muted, "", "○ "
		switch r.status {
		case "running":
			style, secs, mark = st.Normal, fmt.Sprintf("%.1fs", now.Sub(r.started).Seconds()), spin+" "
		case "ok":
			style, secs, mark = st.OK, fmt.Sprintf("%.1fs", r.seconds), "✓ "
		case "partial", "skipped":
			style, secs, mark = st.Warn, fmt.Sprintf("%.1fs", r.seconds), "– "
		case "failed", "fail":
			style, secs, mark = st.Error, fmt.Sprintf("%.1fs", r.seconds), "✕ "
		}
		if r.status == "running" {
			b.WriteString(markFocus)
		}
		b.WriteString(style.Render(fmt.Sprintf("%s%-*s %-8s %7s", mark, width, r.name, r.status, secs)) + "\n")
	}
	if m.loggingIn != "" {
		b.WriteString(markPin + "\n" + st.Muted.Render(fmt.Sprintf(m.tr.LoginRunning, m.loggingIn)) + "\n")
	}
	if m.stopping {
		b.WriteString(markPin + "\n" + st.Warn.Render(m.tr.Stopping) + "\n")
	} else {
		b.WriteString("\n" + st.Muted.Render(m.tr.HelpRunning))
	}
}

func clip(s string, n int) string {
	s = strings.Join(strings.Fields(s), " ")
	return ansi.Truncate(s, n, "…")
}

// viewDone is the end screen: what failed, or the report.
func (m Model) viewDone(b *strings.Builder, st palette.Styles) {
	if m.width >= 60 && m.height >= 16 && m.Failed() {
		m.viewFailed(b, st)
		return
	}
	m.viewReport(b, st)
}

// viewReport is the end screen: the stage table, the install time, what is still to do and the
// doctor's verdict. Nothing here reads a secret: the report holds none.
func (m Model) viewReport(b *strings.Builder, st palette.Styles) {
	if m.win {
		m.viewWinReport(b, st)
		return
	}
	rep := m.rep
	if m.width >= 60 && m.height >= 16 && rep.OK && m.runErr == nil {
		passed := 0
		for _, s := range rep.Stages {
			if s.Status == umbra.StageOK || s.Status == umbra.StageSkipped {
				passed++
			}
		}
		b.WriteString(st.StatusChip(palette.StatusOK) + st.SurfaceBg.Render("  ") +
			st.Title.Render(fmt.Sprintf("Umbra is set up. %d of %d passed.", passed, max(1, len(rep.Stages)))) + "\n\n")
		if m.writePending(b, st) {
			b.WriteString("\n")
		}
		b.WriteString(st.Muted.Render("Your prompt") + "\n")
		user := m.env.User
		if user == "" && rep.Manifest.User != nil {
			user = rep.Manifest.User.Name
		}
		if user == "" {
			user = "dev"
		}
		host := orDash(m.distroName)
		promptTxt := fmt.Sprintf("%s@%s ~/code/umbra main ❯", user, host)
		boxW := min(max(30, m.activeLayout().L.CW), 56)
		for _, line := range st.InputBox(promptTxt, boxW, "border", true) {
			b.WriteString(line + "\n")
		}
		b.WriteString("\n" + st.Title.Render("Installed") + "\n")
		b.WriteString(st.Muted.Render("target   ") + st.Normal.Render(orDash(string(m.env.Target))) + "\n")
		b.WriteString(st.Muted.Render("shell    ") + st.Normal.Render(string(rep.Manifest.Shell.Name)+" + starship") + "\n")
		b.WriteString(st.Muted.Render("profile  ") + st.Normal.Render(string(rep.Manifest.Profile)) + "\n")
		b.WriteString(st.Muted.Render("theme    ") + st.Normal.Render(string(rep.Manifest.Theme)) + "\n\n")
		b.WriteString(st.Title.Render("Next") + "\n")
		b.WriteString(st.Selected.Render("1 ") + st.Normal.Render("New tab  ") + st.InfoStyle.Render("Windows Terminal › Umbra") + "\n")
		b.WriteString(st.Selected.Render("2 ") + st.Normal.Render("Here     ") + st.InfoStyle.Render("exec "+string(rep.Manifest.Shell.Name)) + "\n")
		b.WriteString(st.Selected.Render("3 ") + st.Normal.Render("Later    ") + st.InfoStyle.Render("umbra setup") + "\n")
		return
	}
	title, style := m.tr.DoneTitle, st.OK
	if !rep.OK || m.runErr != nil {
		title, style = m.tr.ReportFailed, st.Error
	}
	b.WriteString(style.Render(title) + "\n\n")
	for _, s := range rep.Stages {
		b.WriteString(st.Normal.Render(fmt.Sprintf("%-8s %-8s %6.1fs", s.Name, s.Status, s.Seconds)) + "\n")
		for _, f := range s.Failures {
			b.WriteString(st.Error.Render("           "+clip(f, 70)) + "\n")
		}
	}
	b.WriteString("\n" + st.Normal.Render(fmt.Sprintf(m.tr.InstallTime, rep.Seconds)) + "\n")
	if m.runErr != nil {
		b.WriteString(st.Error.Render(clip(m.runErr.Error(), 100)) + "\n")
	}
	if len(rep.Pending) > 0 {
		b.WriteString("\n")
		m.writePending(b, st)
	}
	if d := rep.Doctor; d != nil {
		var pass, warn, fail int
		for _, c := range d.Checks {
			switch c.Status {
			case umbra.CheckPass:
				pass++
			case umbra.CheckWarn:
				warn++
			case umbra.CheckFail:
				fail++
			}
		}
		b.WriteString("\n" + st.Title.Render(fmt.Sprintf(m.tr.DoctorLine, d.Mode, pass, warn, fail)) + "\n")
		for _, c := range d.Checks {
			if c.Status == umbra.CheckPass {
				continue
			}
			b.WriteString(st.Warn.Render(fmt.Sprintf("  %-4s %s: %s", strings.ToUpper(string(c.Status)), c.Name, clip(c.Message, 70))) + "\n")
		}
	}
	b.WriteString("\n" + st.Muted.Render(m.tr.HelpDone))
}

// writePending lists what is still to do, whole: an entry can hold the command to run.
func (m Model) writePending(b *strings.Builder, st palette.Styles) bool {
	if len(m.rep.Pending) == 0 {
		return false
	}
	b.WriteString(st.Title.Render(m.tr.StillToDo) + "\n")
	for _, p := range m.rep.Pending {
		b.WriteString(st.Normal.Render("  - "+strings.Join(strings.Fields(p), " ")) + "\n")
	}
	return true
}

// viewWinReport is the Windows end screen: the phases, the restart or the distro Umbra goes on
// in, the font and the hints. The hints only tell (ADR 0043, "Tell the user only"): Umbra never
// writes Windows Terminal's settings.json.
func (m Model) viewWinReport(b *strings.Builder, st palette.Styles) {
	rep := m.winRep
	switch {
	case m.winErr != nil:
		b.WriteString(st.Error.Render(m.tr.WinFailed) + "\n\n")
	case rep.RestartNeeded:
		b.WriteString(st.Warn.Render(m.tr.WinRestart) + "\n\n")
	case m.winStopped:
		b.WriteString(st.Warn.Render(m.tr.WinStopped) + "\n\n")
	case rep.Distro != "":
		b.WriteString(st.OK.Render(fmt.Sprintf(m.tr.WinDoneTitle, rep.Distro)) + "\n\n")
	}
	for _, p := range rep.Phases {
		style := st.Normal
		switch p.Status {
		case "fail":
			style = st.Error
		case "skipped":
			style = st.Muted
		}
		b.WriteString(style.Render(fmt.Sprintf("%-14s %-8s %6.1fs", p.Name, p.Status, p.Seconds)) + "\n")
		if p.Message != "" {
			b.WriteString(style.Render("                "+clip(p.Message, 100)) + "\n")
		}
	}
	if m.winErr != nil {
		b.WriteString("\n" + st.Error.Render(clip(m.winErr.Error(), 100)) + "\n")
	}
	if rep.Font != "" {
		font := rep.Font
		if rep.FontReason != "" {
			font += " (" + rep.FontReason + ")"
		}
		b.WriteString("\n" + st.Normal.Render(fmt.Sprintf(m.tr.WinFont, font)) + "\n")
	}
	if len(rep.Hints) > 0 {
		b.WriteString("\n" + st.Title.Render(m.tr.WinHints) + "\n")
		for _, h := range rep.Hints {
			b.WriteString(st.Normal.Render("  - "+h) + "\n")
		}
	}
	b.WriteString("\n" + st.Muted.Render(m.tr.HelpDone))
}

// Failed reports whether the finished run did not succeed (the exit code is 1). On Windows only
// a fatal phase (WindowsSetup's error) fails: a failed terminal phase is reported, not fatal.
func (m Model) Failed() bool {
	if m.screen == ScreenFailed {
		return true
	}
	if m.screen != ScreenDone {
		return false
	}
	if m.win {
		return m.winErr != nil
	}
	return !m.rep.OK || m.runErr != nil
}

// ExitRestart is the exit code when Windows must restart before setup goes on (umbra.exe
// prints the restart line and stops; it continues after the next sign-in).
const ExitRestart = 10

// ExitCode is the program's exit code: 130 when the person quit, 1 on an error or a failed
// run, ExitRestart when Windows must restart, else 0 (on Windows, umbra.exe then hands off).
func (m Model) ExitCode() int {
	switch {
	case m.aborted:
		return 130
	case m.err != nil, m.Failed():
		return 1
	case m.win && m.screen == ScreenDone && m.winRep.RestartNeeded:
		return ExitRestart
	}
	return 0
}

// Report returns the finished run's report.
func (m Model) Report() umbra.SetupReport { return m.rep }

func (m Model) clock() time.Time {
	if m.now != nil {
		return m.now()
	}
	return time.Now()
}
