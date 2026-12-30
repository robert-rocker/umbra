// Package sudo asks for the sudo password once and keeps the credentials fresh while a long
// run needs root.
package sudo

import (
	"context"
	"errors"
	"strings"
	"sync"
	"time"

	"github.com/robert-rocker/umbra/internal/providers"
)

// ErrNeedSudo means sudo has no cached credentials and no usable password was given.
var ErrNeedSudo = errors.New("sudo needs a password")

// DefaultEvery is how often the keep-alive refreshes the credentials.
const DefaultEvery = 60 * time.Second

// Session holds sudo credentials open. The password is only ever sent on stdin.
type Session struct {
	Runner providers.Runner
	// Every is the refresh interval; zero means DefaultEvery.
	Every time.Duration
	// Tick returns the channel that paces the refresh; nil means time.Tick. Tests drive it.
	Tick func(time.Duration) <-chan time.Time

	cancel context.CancelFunc
	done   chan struct{}
	once   sync.Once

	mu       sync.Mutex
	password string // one that worked, until Stop
}

// Start makes sure sudo works without a prompt, then refreshes it until Stop. It tries cached
// credentials, then the password (if any) on stdin; otherwise it returns ErrNeedSudo.
func (s *Session) Start(ctx context.Context, password string) error {
	if _, err := s.Runner.Run(ctx, "sudo", "-n", "true"); err != nil {
		if password == "" {
			return ErrNeedSudo
		}
		if _, err := providers.RunInput(s.Runner, ctx, line(password), "sudo", "-S", "-p", "", "-v"); err != nil {
			return ErrNeedSudo
		}
	}
	s.setPassword(password)
	every := s.Every
	if every <= 0 {
		every = DefaultEvery
	}
	tick := s.Tick
	if tick == nil {
		tick = time.Tick
	}
	ch := tick(every)
	kctx, cancel := context.WithCancel(ctx)
	s.cancel = cancel
	s.done = make(chan struct{})
	go func() {
		defer close(s.done)
		for {
			select {
			case <-kctx.Done():
				return
			case <-ch:
				_, _ = s.Runner.Run(kctx, "sudo", "-n", "-v")
			}
		}
	}()
	return nil
}

// line is the password as sudo -S reads it: one line, with its end. Without the end some sudos
// wait for more or refuse it.
func line(password string) string { return strings.TrimRight(password, "\r\n") + "\n" }

func (s *Session) setPassword(p string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.password = p
}

// RunRoot runs name as root and never lets sudo ask on the terminal: with the cached credentials
// when sudo has them, else with the session's password on stdin. The second way is the only one
// where sudo keeps no credentials (timestamp_timeout=0) or ties them to another terminal or
// process. sudo reads the password line, so name finds its stdin empty.
func (s *Session) RunRoot(ctx context.Context, name string, args ...string) (string, error) {
	s.mu.Lock()
	password := s.password
	s.mu.Unlock()
	if password != "" {
		// Asked first: a sudo that needs no password would leave the line on stdin for name.
		if _, err := s.Runner.Run(ctx, "sudo", "-n", "true"); err != nil {
			return providers.RunInput(s.Runner, ctx, line(password), "sudo", append([]string{"-S", "-p", "", name}, args...)...)
		}
	}
	return s.Runner.Run(ctx, "sudo", append([]string{"-n", name}, args...)...)
}

// Commands is the session's Runner with RunRoot: what a stage runs its commands through.
func (s *Session) Commands() providers.Runner { return commands{Runner: s.Runner, s: s} }

type commands struct {
	providers.Runner
	s *Session
}

func (c commands) RunRoot(ctx context.Context, name string, args ...string) (string, error) {
	return c.s.RunRoot(ctx, name, args...)
}

func (c commands) RunInput(ctx context.Context, stdin, name string, args ...string) (string, error) {
	return providers.RunInput(c.Runner, ctx, stdin, name, args...)
}

func (c commands) RunStdout(ctx context.Context, name string, args ...string) (string, error) {
	return providers.RunStdout(c.Runner, ctx, name, args...)
}

// Stop ends the keep-alive, waits for it and forgets the password. It is safe to call more than
// once, or without Start.
func (s *Session) Stop() {
	s.setPassword("")
	s.once.Do(func() {
		if s.cancel != nil {
			s.cancel()
			<-s.done
		}
	})
}
