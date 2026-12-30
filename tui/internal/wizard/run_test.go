package wizard

import (
	"context"
	"errors"
	"io"
	"os/exec"
	"slices"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/tui/internal/i18n"
)

// setupEngine runs fn as Engine.Setup.
type setupEngine struct {
	*fakeEngine
	fn func(umbra.SetupManifest, umbra.SetupOptions, umbra.EventHandler) (umbra.SetupReport, error)
}

func (s *setupEngine) Setup(m umbra.SetupManifest, o umbra.SetupOptions, e umbra.EventHandler) (umbra.SetupReport, error) {
	return s.fn(m, o, e)
}

// running is a model that has just saved its manifest: Running, with Setup started.
func running(t *testing.T, eng umbra.Engine, cfg Config) (Model, tea.Cmd) {
	t.Helper()
	cfg.Engine, cfg.Lang = eng, i18n.EN
	m := New(cfg)
	m.screen = ScreenReview
	tm, cmd := m.Update(savedMsg{})
	return tm.(Model), cmd
}

// batch runs the commands of a tea.Batch concurrently and delivers each message to out.
func batch(t *testing.T, cmd tea.Cmd, out chan<- tea.Msg) {
	t.Helper()
	b, ok := cmd().(tea.BatchMsg)
	if !ok {
		t.Fatalf("not a batch")
	}
	for _, c := range b {
		go func() { out <- c() }()
	}
}

func recv(t *testing.T, ch <-chan tea.Msg) tea.Msg {
	t.Helper()
	select {
	case m := <-ch:
		return m
	case <-time.After(5 * time.Second):
		t.Fatal("timed out")
		return nil
	}
}

func stageEv(name umbra.StageName, status string, secs float64) umbra.Event {
	return umbra.Event{Phase: "stage", ActionID: string(name), Status: status, Seconds: secs}
}

func TestRunningShowsStagesFromEvents(t *testing.T) {
	var got umbra.SetupOptions
	step := make(chan struct{})
	eng := &setupEngine{fakeEngine: linuxEngine(false), fn: func(_ umbra.SetupManifest, o umbra.SetupOptions, emit umbra.EventHandler) (umbra.SetupReport, error) {
		got = o
		emit(stageEv(umbra.StageDetect, "running", 0))
		<-step
		emit(umbra.Event{Phase: "tools", ActionID: "fd", Status: "fail", Message: "not a stage"})
		emit(stageEv(umbra.StageDetect, "ok", 0.2))
		<-step
		return umbra.SetupReport{OK: true}, nil
	}}
	m, cmd := running(t, eng, Config{})
	m.sec = umbra.SetupSecrets{UserPassword: "pw-SECRET", JiraToken: "tok-SECRET"}
	if m.Screen() != ScreenRunning {
		t.Fatalf("screen = %v", m.Screen())
	}
	// All ten stages are there from the start, pending.
	v := m.View().Content
	for _, n := range stageNames {
		if !strings.Contains(v, string(n)) {
			t.Fatalf("the table lacks %s:\n%s", n, v)
		}
	}
	if strings.Count(v, "pending") != 10 {
		t.Fatalf("want ten pending rows:\n%s", v)
	}
	out := make(chan tea.Msg, 8)
	batch(t, cmd, out)
	feed := func() tea.Msg { // one message from the run into the model
		for {
			msg := recv(t, out)
			if msg == nil {
				continue
			}
			if _, tk := msg.(tickMsg); tk {
				continue
			}
			tm, next := m.Update(msg)
			m = tm.(Model)
			if next != nil {
				go func() { out <- next() }()
			}
			return msg
		}
	}
	feed() // detect running
	if m.rows[0].status != "running" || strings.Count(m.View().Content, "pending") != 9 {
		t.Fatalf("rows = %+v", m.rows)
	}
	step <- struct{}{}
	feed() // a tools event: not a stage, no row changes
	feed() // detect ok
	if m.rows[0].status != "ok" || m.rows[0].seconds != 0.2 || len(m.rows) != 10 {
		t.Fatalf("rows = %+v", m.rows)
	}
	v = m.View().Content
	if !strings.Contains(v, "0.2s") || strings.Contains(v, "not a stage") || strings.Contains(v, "pw-SECRET") {
		t.Fatalf("view:\n%s", v)
	}
	step <- struct{}{}
	if _, ok := feed().(setupDoneMsg); !ok || m.Screen() != ScreenDone {
		t.Fatalf("screen = %v", m.Screen())
	}
	if !got.Events || got.Login == nil || got.Mode == "" || got.Context == nil {
		t.Fatalf("opts = %+v", got)
	}
}

func TestRunningViewListsTheStages(t *testing.T) {
	m := New(Config{Lang: i18n.EN})
	m.screen, m.rows = ScreenRunning, newRows()
	m.sec = umbra.SetupSecrets{UserPassword: "pw-SECRET", SudoPassword: "sudo-SECRET", JiraToken: "tok-SECRET"}
	m.noteEvent(stageEv(umbra.StageDetect, "ok", 3), time.Now())
	m.noteEvent(stageEv(umbra.StageUser, "skipped", 0), time.Now())
	m.noteEvent(stageEv(umbra.StageBase, "running", 0), time.Now())
	m.noteEvent(stageEv(umbra.StageTools, "partial", 9.5), time.Now())
	v := m.View().Content
	for _, want := range []string{"detect", "3.0s", "skipped", "base", "running", "9.5s", "partial", "report", "pending"} {
		if !strings.Contains(v, want) {
			t.Errorf("view lacks %q:\n%s", want, v)
		}
	}
	for _, s := range []string{"pw-SECRET", "sudo-SECRET", "tok-SECRET"} {
		if strings.Contains(v, s) {
			t.Errorf("view shows %q", s)
		}
	}
}

func TestSetupGetsTheSecretsAndMode(t *testing.T) {
	var got umbra.SetupOptions
	eng := &setupEngine{fakeEngine: linuxEngine(false), fn: func(_ umbra.SetupManifest, o umbra.SetupOptions, _ umbra.EventHandler) (umbra.SetupReport, error) {
		got = o
		return umbra.SetupReport{OK: true}, nil
	}}
	m := New(Config{Engine: eng, Lang: i18n.EN, Resume: true, Until: umbra.StageConfig})
	m.sec = umbra.SetupSecrets{SudoPassword: "s", JiraToken: "t"}
	m.modeIdx = 1
	_, start := m.startCmd()
	start()
	if got.Secrets.SudoPassword != "s" || got.Secrets.JiraToken != "t" || got.Mode != umbra.ModeWork || !got.Resume || got.Until != umbra.StageConfig {
		t.Fatalf("opts = %+v", got)
	}
}

func TestLoginStepRunsAndReplies(t *testing.T) {
	step := umbra.LoginStep{ID: "gh", Command: []string{"gh", "auth", "login", "--web; rm -rf /"}}
	var loginErr atomic.Value
	eng := &setupEngine{fakeEngine: linuxEngine(false), fn: func(_ umbra.SetupManifest, o umbra.SetupOptions, _ umbra.EventHandler) (umbra.SetupReport, error) {
		err := o.Login(step)
		loginErr.Store(errors.New("login returned: " + errString(err)))
		return umbra.SetupReport{OK: true}, nil
	}}
	var ran *exec.Cmd
	cfg := Config{Exec: func(c *exec.Cmd, fn tea.ExecCallback) tea.Cmd {
		ran = c
		return func() tea.Msg { return fn(errors.New("exit status 1")) }
	}}
	m, cmd := running(t, eng, cfg)
	out := make(chan tea.Msg, 8)
	batch(t, cmd, out)
	var lm loginMsg
	for {
		msg := recv(t, out)
		if l, ok := msg.(loginMsg); ok {
			lm = l
			break
		}
	}
	tm, next := m.Update(lm)
	m = tm.(Model)
	if m.loggingIn != "gh" || !strings.Contains(m.View().Content, "gh") {
		t.Fatalf("loggingIn=%q", m.loggingIn)
	}
	b := next().(tea.BatchMsg)
	var done tea.Msg
	for _, c := range b {
		go func() {
			if msg := c(); msg != nil {
				out <- msg
			}
		}()
	}
	for {
		msg := recv(t, out)
		if _, ok := msg.(loginDoneMsg); ok {
			tm, _ = m.Update(msg)
			m = tm.(Model)
		}
		if d, ok := msg.(setupDoneMsg); ok {
			done = d
			break
		}
	}
	if ran == nil || strings.Join(ran.Args, "|") != "gh|auth|login|--web; rm -rf /" {
		t.Fatalf("ran %v", ran)
	}
	if got := loginErr.Load().(error).Error(); got != "login returned: exit status 1" {
		t.Fatalf("Login callback got %q", got)
	}
	if m.loggingIn != "" || done == nil {
		t.Fatalf("loggingIn=%q", m.loggingIn)
	}
}

func errString(err error) string {
	if err == nil {
		return "<nil>"
	}
	return err.Error()
}

func TestCancelStopsTheRunAndWaitsForSetup(t *testing.T) {
	var ctxSeen context.Context
	started := make(chan struct{})
	release := make(chan struct{})
	var loginErr atomic.Value
	eng := &setupEngine{fakeEngine: linuxEngine(false), fn: func(_ umbra.SetupManifest, o umbra.SetupOptions, _ umbra.EventHandler) (umbra.SetupReport, error) {
		ctxSeen = o.Context
		close(started)
		<-o.Context.Done() // the engine stops at its next stage boundary
		<-release          // the handoff revoking its sudoers grant
		err := o.Login(umbra.LoginStep{ID: "gh", Command: []string{"gh"}})
		loginErr.Store(err)
		return umbra.SetupReport{}, o.Context.Err()
	}}
	m, cmd := running(t, eng, Config{})
	out := make(chan tea.Msg, 8)
	batch(t, cmd, out)
	<-started

	tm, qcmd := m.Update(press('q', "q"))
	m = tm.(Model)
	if qcmd != nil || !m.stopping || ctxSeen.Err() == nil {
		t.Fatalf("cmd=%v stopping=%v ctxErr=%v", qcmd, m.stopping, ctxSeen.Err())
	}
	if !strings.Contains(m.View().Content, "Stopping") {
		t.Fatalf("no stopping state:\n%s", m.View().Content)
	}
	// A second q, Ctrl+C or a signal keeps waiting: Setup is not abandoned.
	for _, msg := range []tea.Msg{press('q', "q"), tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}, Interrupted{}} {
		tm, c := m.Update(msg)
		m = tm.(Model)
		if c != nil {
			t.Fatalf("%T returned a command while stopping", msg)
		}
	}
	select {
	case msg := <-out:
		if _, ok := msg.(setupDoneMsg); ok {
			t.Fatal("done before Setup returned")
		}
	case <-time.After(50 * time.Millisecond):
	}
	close(release)
	for {
		msg := recv(t, out)
		if lm, ok := msg.(loginMsg); ok {
			// A login asked after the cancel is answered with the context's error, never run.
			ran := false
			m.execFn = func(*exec.Cmd, tea.ExecCallback) tea.Cmd { ran = true; return nil }
			tm, _ := m.Update(lm)
			m = tm.(Model)
			if ran || m.loggingIn != "" {
				t.Fatal("a login ran after the cancel")
			}
			continue
		}
		if d, ok := msg.(setupDoneMsg); ok {
			tm, quit := m.Update(d)
			m = tm.(Model)
			if quit == nil {
				t.Fatal("no quit after Setup returned")
			}
			if _, isQuit := quit().(tea.QuitMsg); !isQuit || !m.Aborted() {
				t.Fatalf("aborted=%v", m.Aborted())
			}
			break
		}
	}
	if err, _ := loginErr.Load().(error); !errors.Is(err, context.Canceled) {
		t.Fatalf("Login returned %v, want the context's error", err)
	}
	if _, open := <-m.run.events; open {
		t.Fatal("the event channel is still open")
	}
}

func TestALoginAskedAfterTheCancelIsAnsweredNotRun(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	m := New(Config{Lang: i18n.EN, Exec: func(*exec.Cmd, tea.ExecCallback) tea.Cmd {
		t.Fatal("the login ran")
		return nil
	}})
	m.screen, m.run = ScreenRunning, &runState{ctx: ctx, cancel: cancel, events: make(chan tea.Msg)}
	reply := make(chan error, 1)
	tm, _ := m.Update(loginMsg{step: umbra.LoginStep{ID: "gh", Command: []string{"gh"}}, reply: reply})
	if err := <-reply; !errors.Is(err, context.Canceled) || tm.(Model).loggingIn != "" {
		t.Fatalf("reply = %v", err)
	}
}

func TestSignalOutsideRunningQuits(t *testing.T) {
	for _, s := range []Screen{ScreenMode, ScreenReview, ScreenDone} {
		m := New(Config{Lang: i18n.EN})
		m.screen = s
		tm, cmd := m.Update(Interrupted{})
		if cmd == nil {
			t.Fatalf("screen %v: no quit", s)
		}
		if _, ok := cmd().(tea.QuitMsg); !ok {
			t.Fatalf("screen %v: not a quit", s)
		}
		if got := tm.(Model).Aborted(); got != (s != ScreenDone) {
			t.Fatalf("screen %v: aborted = %v", s, got)
		}
	}
}

func TestModeFlagSkipsTheModeScreen(t *testing.T) {
	eng := linuxEngine(false)
	m := New(Config{Engine: eng, Lang: i18n.EN, Mode: umbra.ModeWork})
	m = drive(m, m.Init()())
	if m.Screen() == ScreenMode || m.mode() != umbra.ModeWork {
		t.Fatalf("screen=%v mode=%v", m.Screen(), m.mode())
	}
	if strings.Contains(m.View().Content, "already in") {
		t.Fatal("a Mode asked for is shown as recorded")
	}
	// The same Mode as the recorded one is fine.
	eng.mode = umbra.ModeWork
	m = New(Config{Engine: eng, Lang: i18n.EN, Mode: umbra.ModeWork})
	if m = drive(m, m.Init()()); m.Err() != nil || m.mode() != umbra.ModeWork {
		t.Fatalf("err=%v", m.Err())
	}
}

func TestModeFlagThatContradictsTheRecordedModeQuitsWithTheCLIsError(t *testing.T) {
	eng := linuxEngine(false)
	eng.mode = umbra.ModePersonal
	m := New(Config{Engine: eng, Lang: i18n.EN, Mode: umbra.ModeWork})
	tm, cmd := m.Update(m.Init()())
	m = tm.(Model)
	var mm umbra.ModeMismatchError
	if !errors.As(m.Err(), &mm) || mm.Stored != umbra.ModePersonal || mm.Asked != umbra.ModeWork {
		t.Fatalf("err = %v", m.Err())
	}
	if cmd == nil {
		t.Fatal("the program stays open")
	}
	if _, ok := cmd().(tea.QuitMsg); !ok {
		t.Fatal("not a quit")
	}
}

// fakeClock is a settable clock.
type fakeClock struct{ t time.Time }

func (c *fakeClock) now() time.Time { return c.t }

// loginModel is a Running model that is in the middle of a login, reached through the messages.
func loginModel(t *testing.T, clk *fakeClock) Model {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	m := New(Config{Lang: i18n.EN, Now: clk.now, Exec: func(*exec.Cmd, tea.ExecCallback) tea.Cmd { return nil }})
	m.screen, m.rows = ScreenRunning, newRows()
	m.run = &runState{ctx: ctx, cancel: cancel, events: make(chan tea.Msg, 4)}
	tm, _ := m.Update(loginMsg{step: umbra.LoginStep{ID: "gh", Command: []string{"gh"}}, reply: make(chan error, 1)})
	m = tm.(Model)
	if m.loggingIn != "gh" {
		t.Fatal("the login did not start")
	}
	return m
}

func TestACtrlCMeantForALoginNeverCancelsTheRun(t *testing.T) {
	clk := &fakeClock{t: time.Now()}
	m := loginModel(t, clk)
	// During the login.
	tm, _ := m.Update(Interrupted{})
	m = tm.(Model)
	tm, _ = m.Update(loginDoneMsg{})
	m = tm.(Model)
	// Just after it: the signal reached the model after loginDoneMsg.
	clk.t = clk.t.Add(100 * time.Millisecond)
	tm, _ = m.Update(Interrupted{})
	m = tm.(Model)
	if m.stopping || m.run.ctx.Err() != nil {
		t.Fatal("a SIGINT 100ms after the login cancelled the run")
	}
	// Later it is the person's.
	clk.t = clk.t.Add(500 * time.Millisecond)
	tm, _ = m.Update(Interrupted{})
	if !tm.(Model).stopping || m.run.ctx.Err() == nil {
		t.Fatal("a SIGINT 600ms after the login did not cancel")
	}
}

func TestATerminationDuringALoginCancelsAfterItEnds(t *testing.T) {
	for _, term := range []bool{true, false} {
		m := loginModel(t, &fakeClock{t: time.Now()})
		tm, _ := m.Update(Interrupted{Terminate: term})
		m = tm.(Model)
		if m.stopping || m.run.ctx.Err() != nil {
			t.Fatalf("terminate=%v: cancelled in the middle of a login", term)
		}
		tm, _ = m.Update(loginDoneMsg{})
		m = tm.(Model)
		// SIGTERM and SIGHUP wait for the login to end and cancel; a SIGINT was the login's.
		if m.stopping != term || (m.run.ctx.Err() != nil) != term {
			t.Fatalf("terminate=%v: stopping=%v after the login", term, m.stopping)
		}
	}
}

func TestATerminationOutsideALoginCancelsAtOnce(t *testing.T) {
	clk := &fakeClock{t: time.Now()}
	m := loginModel(t, clk)
	tm, _ := m.Update(loginDoneMsg{})
	tm, _ = tm.Update(Interrupted{Terminate: true})
	if !tm.(Model).stopping {
		t.Fatal("not cancelled")
	}
}

func TestReportShowsPending(t *testing.T) {
	m := New(Config{Lang: i18n.EN})
	m.screen = ScreenDone
	m.rep = umbra.SetupReport{
		Mode: umbra.ModePersonal, Seconds: 12.5,
		Stages: []umbra.StageResult{
			{Name: umbra.StageTools, Status: umbra.StagePartial, Seconds: 9.5, Failures: []string{"fd: network unreachable"}},
			{Name: umbra.StageConfig, Status: umbra.StageOK, Seconds: 3},
		},
		Pending: []string{"log in: claude auth login"},
		Doctor: &umbra.DoctorReport{Mode: umbra.ModePersonal, Checks: []umbra.CheckResult{
			{Name: "git", Status: umbra.CheckPass, Message: "found"},
			{Name: "mise", Status: umbra.CheckWarn, Message: "not on PATH"},
		}},
	}
	v := m.View().Content
	for _, want := range []string{"tools", "partial", "9.5s", "fd: network unreachable", "12.5s", "Still to do",
		"- log in: claude auth login", "Doctor (personal Mode): 1 pass, 1 warn, 0 fail", "WARN mise", "failures"} {
		if !strings.Contains(v, want) {
			t.Errorf("report lacks %q:\n%s", want, v)
		}
	}
	if strings.Contains(v, "found") {
		t.Errorf("a passing check is listed")
	}
	if !m.Failed() {
		t.Error("a report with !OK must fail")
	}
	m.rep.OK = true
	if m.Failed() {
		t.Error("an OK report failed")
	}
}

func TestThemePreselectedFromFlag(t *testing.T) {
	m := New(Config{Engine: linuxEngine(false), Lang: i18n.EN, Theme: umbra.ThemeLux})
	m = drive(m, m.Init()())
	m = until(t, m, ScreenTheme) // the screen is still shown
	if m.Selection().Theme != umbra.ThemeLux {
		t.Fatalf("theme = %q, want lux", m.Selection().Theme)
	}
}

func TestInteractiveLoginCommandAndExec(t *testing.T) {
	if !isInteractiveLoginCommand("gh", []string{"gh", "auth", "login", "--web"}) {
		t.Fatal("expected gh auth login to match")
	}
	if !isInteractiveLoginCommand("gh", []string{"runuser", "-u", "tester", "--", "gh", "auth", "login", "--web"}) {
		t.Fatal("expected wrapped gh auth login to match")
	}
	if !isInteractiveLoginCommand("claude", []string{"runuser", "-u", "tester", "--", "claude", "auth", "login"}) {
		t.Fatal("expected wrapped claude auth login to match")
	}
	if !isInteractiveLoginCommand("copilot", []string{"runuser", "-u", "tester", "--", "copilot", "login"}) {
		t.Fatal("expected wrapped copilot login to match")
	}
	if !isInteractiveLoginCommand("opencode", []string{"opencode", "auth", "login"}) {
		t.Fatal("expected opencode auth login to match")
	}
	if isInteractiveLoginCommand("gh", []string{"sh", "-c", "kill -INT $PPID"}) {
		t.Fatal("sh command must not match isInteractiveLoginCommand")
	}

	// Declining stops immediately without invoking any tool (gh, claude, copilot).
	for _, tc := range []struct {
		id   string
		argv []string
	}{
		{"gh", []string{"gh", "auth", "login", "--web", "--git-protocol", "https"}},
		{"claude", []string{"claude", "auth", "login"}},
		{"copilot", []string{"copilot", "login"}},
	} {
		var calls [][]string
		skip := &interactiveLoginExec{
			id:     tc.id,
			argv:   tc.argv,
			stdin:  strings.NewReader("n\n"),
			stdout: io.Discard,
			stderr: io.Discard,
			runCmd: func(argv []string, _ io.Reader, _, _ io.Writer) error {
				calls = append(calls, argv)
				return nil
			},
		}
		if err := skip.Run(); err == nil || !strings.Contains(err.Error(), "skipped") {
			t.Fatalf("%s skip err = %v, want skipped error", tc.id, err)
		}
		if len(calls) != 0 {
			t.Fatalf("%s skip ran commands: %v", tc.id, calls)
		}
	}

	// Ctrl+C (exit status 130) mid-login returns a clean skipped error.
	cancelCopilot := &interactiveLoginExec{
		id:     "copilot",
		argv:   []string{"runuser", "-u", "tester", "--", "copilot", "login"},
		stdin:  strings.NewReader("y\n"),
		stdout: io.Discard,
		stderr: io.Discard,
		runCmd: func(_ []string, _ io.Reader, _, _ io.Writer) error {
			return errors.New("exit status 130")
		},
	}
	if err := cancelCopilot.Run(); err == nil || !strings.Contains(err.Error(), "skipped") {
		t.Fatalf("copilot Ctrl+C err = %v, want skipped error", err)
	}

	// Confirming gh preserves runuser prefix, strips --git-protocol, and calls setup-git after login.
	var calls [][]string
	confirm := &interactiveLoginExec{
		id:     "gh",
		argv:   []string{"runuser", "-u", "tester", "--", "gh", "auth", "login", "--web", "--git-protocol", "https"},
		stdin:  strings.NewReader("y\n"),
		stdout: io.Discard,
		stderr: io.Discard,
		runCmd: func(argv []string, _ io.Reader, _, _ io.Writer) error {
			calls = append(calls, argv)
			return nil
		},
	}
	if err := confirm.Run(); err != nil {
		t.Fatalf("confirm err = %v", err)
	}
	if len(calls) != 2 {
		t.Fatalf("confirm calls = %v, want 2", calls)
	}
	if slices.Contains(calls[0], "--git-protocol") {
		t.Fatalf("login call must drop --git-protocol: %v", calls[0])
	}
	if !slices.Equal(calls[0][:4], []string{"runuser", "-u", "tester", "--"}) || !slices.Equal(calls[0][len(calls[0])-6:], []string{"gh", "auth", "login", "--hostname", "github.com", "--web"}) {
		t.Fatalf("unexpected login argv: %v", calls[0])
	}
	wantSetup := []string{"runuser", "-u", "tester", "--", "gh", "auth", "setup-git", "--hostname", "github.com"}
	if !slices.Equal(calls[1], wantSetup) {
		t.Fatalf("setup-git argv = %v, want %v", calls[1], wantSetup)
	}
}
