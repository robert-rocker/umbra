// Package sudo asks for the sudo password once and keeps the credentials fresh while a long
// run needs root.
package sudo

import (
	"context"
	"errors"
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
}

// Start makes sure sudo works without a prompt, then refreshes it until Stop. It tries cached
// credentials, then the password (if any) on stdin; otherwise it returns ErrNeedSudo.
func (s *Session) Start(ctx context.Context, password string) error {
	if _, err := s.Runner.Run(ctx, "sudo", "-n", "true"); err != nil {
		if password == "" {
			return ErrNeedSudo
		}
		if _, err := providers.RunInput(s.Runner, ctx, password, "sudo", "-S", "-p", "", "-v"); err != nil {
			return ErrNeedSudo
		}
	}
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

// Stop ends the keep-alive and waits for it. It is safe to call more than once, or without Start.
func (s *Session) Stop() {
	s.once.Do(func() {
		if s.cancel != nil {
			s.cancel()
			<-s.done
		}
	})
}
