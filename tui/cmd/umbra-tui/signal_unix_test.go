//go:build !windows

package main

import (
	"io"
	"strings"
	"syscall"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/robert-rocker/umbra/tui/internal/wizard"
)

func TestSIGINTAndSIGTERMBecomeInterruptedMessages(t *testing.T) {
	got := make(chan wizard.Interrupted, 4)
	stop := wizard.ForwardSignals(func(m wizard.Interrupted) { got <- m })
	defer stop()
	for _, sig := range []syscall.Signal{syscall.SIGINT, syscall.SIGTERM} {
		if err := syscall.Kill(syscall.Getpid(), sig); err != nil {
			t.Fatal(err)
		}
		select {
		case m := <-got:
			if m.Terminate != (sig == syscall.SIGTERM) {
				t.Fatalf("%v: got %+v", sig, m)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%v: no message", sig)
		}
	}
}

// probe is a program that records what it is sent and quits on the first Interrupted.
type probe struct{ got chan tea.Msg }

func (p probe) Init() tea.Cmd { return nil }
func (p probe) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg.(type) {
	case wizard.Interrupted, tea.InterruptMsg:
		p.got <- msg
		return p, tea.Quit
	}
	return p, nil
}
func (p probe) View() tea.View { return tea.NewView("") }

// The real wiring: a program built with programOptions and forwardSignals sees a SIGINT as
// wizard.Interrupted, never as Bubble Tea's own InterruptMsg (which ends Run with Setup running),
// and so do SIGTERM and SIGHUP.
func TestARealProgramGetsInterruptedNotBubbleTeasInterrupt(t *testing.T) {
	for _, tc := range []struct {
		sig  syscall.Signal
		term bool
	}{{syscall.SIGINT, false}, {syscall.SIGTERM, true}, {syscall.SIGHUP, true}} {
		m := probe{got: make(chan tea.Msg, 1)}
		opts := append(programOptions(nil), tea.WithInput(strings.NewReader("")), tea.WithOutput(io.Discard))
		p := tea.NewProgram(m, opts...)
		stop := wizard.ForwardSignals(func(m wizard.Interrupted) { p.Send(m) })
		done := make(chan error, 1)
		go func() { _, err := p.Run(); done <- err }()
		time.Sleep(200 * time.Millisecond) // the program is up
		if err := syscall.Kill(syscall.Getpid(), tc.sig); err != nil {
			t.Fatal(err)
		}
		select {
		case msg := <-m.got:
			in, ok := msg.(wizard.Interrupted)
			if !ok || in.Terminate != tc.term {
				t.Fatalf("%v: got %#v", tc.sig, msg)
			}
		case <-time.After(5 * time.Second):
			t.Fatalf("%v: nothing", tc.sig)
		}
		if err := <-done; err != nil {
			t.Fatalf("%v: Run = %v", tc.sig, err)
		}
		stop()
	}
}
