//go:build linux

package runtime

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"strings"
	"sync"
	"syscall"
	"testing"
	"time"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// A SIGINT while the child runs cancels it and still revokes the grant: a root Setup turns the
// signal into a cancelled context instead of dying with the drop-in in place.
func TestSetupRevokesSudoOnSIGINT(t *testing.T) { revokesOn(t, syscall.SIGINT) }

// An SSH drop is a SIGHUP: it cancels the run the same way.
func TestSetupRevokesSudoOnSIGHUP(t *testing.T) { revokesOn(t, syscall.SIGHUP) }

func revokesOn(t *testing.T, sig syscall.Signal) {
	r := &rootRunner{childErr: errors.New("signal: killed")}
	s := newRootSetup(t, r, nil)
	r.onRunuser = func() {
		if err := syscall.Kill(os.Getpid(), sig); err != nil {
			t.Fatal(err)
		}
		select {
		case <-r.ctx.Done():
		case <-time.After(5 * time.Second):
			t.Errorf("%v did not cancel the child's context", sig)
		}
	}
	if _, err := s.eng.Setup(withRobert(), umbra.SetupOptions{Mode: umbra.ModePersonal, Secrets: robertSecrets}, nil); err == nil {
		t.Fatal("want an error from the interrupted child")
	}
	if _, err := os.Stat(s.dropIn()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("drop-in left after %v: %v", sig, err)
	}
}

// The handed-off child is a plain user's `umbra setup`: SIGTERM from the parent's cancel must
// stop it at the next stage boundary (and its commands), not kill it mid-write.
func TestAUserRunTurnsSIGTERMIntoACancel(t *testing.T) {
	var once sync.Once
	r := &cancelRunner{cancel: func() {
		once.Do(func() { // the second signal would kill the process, as it should
			if err := syscall.Kill(os.Getpid(), syscall.SIGTERM); err != nil {
				t.Fatal(err)
			}
			time.Sleep(100 * time.Millisecond)
		})
	}}
	tmp := t.TempDir()
	probe := ubuntu
	probe.user = true
	probe.env = map[string]string{"USER": "robert"}
	eng := newTestEngine(t, probe, r, tmp, tmp+"/state")
	rep, err := eng.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if st := stageStatus(rep); st[umbra.StageConfig] != umbra.StageNotRun {
		t.Fatalf("stages = %v: config ran after the SIGTERM", st)
	}
}

// TestHelperUserRun is the body of the helper process of the second-signal tests: a user's
// Setup (marked as a handed-off child when UMBRA_HELPER_USER_RUN is "child") whose first mise
// command signals the process twice, SIGINT then SIGTERM, a cancel apart: a terminal's Ctrl+C
// reaches the child, then the parent's cancel reaches it through runuser as SIGTERM.
// Exit 0 is a clean stop through the cancel; 3 and 4 are the wrong ends.
func TestHelperUserRun(t *testing.T) {
	kind := os.Getenv("UMBRA_HELPER_USER_RUN")
	if kind == "" {
		t.Skip("helper process")
	}
	var once sync.Once // the stage finishes its items: signal on the first mise command only
	r := &cancelRunner{cancel: func() {
		once.Do(func() {
			_ = syscall.Kill(os.Getpid(), syscall.SIGINT)
			time.Sleep(300 * time.Millisecond) // the first one cancels the run
			_ = syscall.Kill(os.Getpid(), syscall.SIGTERM)
			time.Sleep(300 * time.Millisecond) // a second one that kills has done so by now
		})
	}}
	tmp := t.TempDir()
	probe := ubuntu
	probe.user = true
	probe.env = map[string]string{"USER": "robert"}
	eng := newTestEngine(t, probe, r, tmp, tmp+"/state")
	rep, err := eng.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModePersonal, HandoffChild: kind == "child"}, nil)
	if !errors.Is(err, context.Canceled) {
		os.Exit(3)
	}
	if st := stageStatus(rep); st[umbra.StageConfig] != umbra.StageNotRun {
		os.Exit(4)
	}
	os.Exit(0)
}

func runUserRunHelper(t *testing.T, kind string) (*exec.ExitError, error, time.Duration) {
	t.Helper()
	c := exec.Command(os.Args[0], "-test.run=^TestHelperUserRun$")
	c.Env = append(os.Environ(), "UMBRA_HELPER_USER_RUN="+kind)
	start := time.Now()
	err := c.Run()
	var x *exec.ExitError
	errors.As(err, &x)
	return x, err, time.Since(start)
}

// After the first signal cancelled an interactive user's run, the next one kills the process
// as usual.
func TestASecondSignalKillsAUserRun(t *testing.T) {
	x, err, d := runUserRunHelper(t, "plain")
	if x == nil {
		t.Fatalf("the helper ended with %v after %v, want a signal", err, d)
	}
	if ws, ok := x.Sys().(syscall.WaitStatus); !ok || !ws.Signaled() || ws.Signal() != syscall.SIGTERM {
		t.Fatalf("the helper ended with %v after %v, want SIGTERM", x, d)
	}
}

// The handed-off child keeps swallowing signals after the first: the terminal's Ctrl+C and then
// the parent's SIGTERM both reach it, and it still stops at a stage boundary.
func TestAHandedOffChildStopsCleanlyOnASecondSignal(t *testing.T) {
	if _, err, d := runUserRunHelper(t, "child"); err != nil {
		t.Fatalf("the child helper ended with %v after %v, want a clean stop through the cancel", err, d)
	}
}

// The non-root sudo session starts with the run's context: it carries the run's cancel.
func TestTheSudoSessionGetsTheRunsContext(t *testing.T) {
	type key struct{}
	ctx := context.WithValue(context.Background(), key{}, true)
	var seen bool
	// detect's own probe runs with Background; the session's call runs with the run's context.
	r := &sudoCtxRunner{onSudo: func(c context.Context) { seen = seen || c.Value(key{}) != nil }}
	tmp := t.TempDir()
	probe := ubuntu
	probe.user = true
	probe.bins = map[string]bool{"apt-get": true, "git": true, "mise": true, "sudo": true}
	root := tmp + "/fsroot"
	if err := os.MkdirAll(root+"/etc", 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(root+"/etc/shells", []byte("/bin/sh\n/bin/bash\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	eng, err := NewEngine(Options{Probe: probe, Runner: r, HomeDir: tmp + "/home", StateDir: tmp + "/state", Root: root})
	if err != nil {
		t.Fatal(err)
	}
	_, _ = eng.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModeWork, Context: ctx}, nil)
	if !seen {
		t.Fatal("no sudo call ran with the run's context")
	}
}

type sudoCtxRunner struct {
	flakyRunner
	onSudo func(context.Context)
}

func (s *sudoCtxRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	if name == "sudo" && strings.Join(args, " ") == "-n true" {
		s.onSudo(ctx)
		return "", errors.New("a password is required")
	}
	return s.flakyRunner.Run(ctx, name, args...)
}
