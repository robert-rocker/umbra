package sudo

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

type fakeRunner struct {
	mu       sync.Mutex
	calls    []string
	stdins   []string
	failN    bool // `sudo -n true` fails
	failS    bool // `sudo -S` fails
	refreshN int
}

func (f *fakeRunner) record(stdin, name string, args []string) string {
	f.mu.Lock()
	defer f.mu.Unlock()
	cmd := name + " " + strings.Join(args, " ")
	f.calls = append(f.calls, cmd)
	f.stdins = append(f.stdins, stdin)
	return cmd
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) (string, error) {
	cmd := f.record("", name, args)
	if cmd == "sudo -n true" && f.failN {
		return "", errors.New("password required")
	}
	return "", nil
}

func (f *fakeRunner) RunInput(_ context.Context, stdin, name string, args ...string) (string, error) {
	f.record(stdin, name, args)
	if f.failS {
		return "", errors.New("sorry")
	}
	return "", nil
}

func (f *fakeRunner) LookPath(string) bool { return true }

func (f *fakeRunner) count(cmd string) int {
	f.mu.Lock()
	defer f.mu.Unlock()
	n := 0
	for _, c := range f.calls {
		if c == cmd {
			n++
		}
	}
	return n
}

func TestStartUsesCachedCredentials(t *testing.T) {
	r := &fakeRunner{}
	s := &Session{Runner: r, Tick: func(time.Duration) <-chan time.Time { return nil }}
	if err := s.Start(context.Background(), "pw"); err != nil {
		t.Fatal(err)
	}
	s.Stop()
	if r.count("sudo -S -p  -v") != 0 || len(r.calls) != 1 {
		t.Fatalf("calls = %v", r.calls)
	}
}

func TestStartSendsThePasswordOnStdinOnly(t *testing.T) {
	r := &fakeRunner{failN: true}
	s := &Session{Runner: r, Tick: func(time.Duration) <-chan time.Time { return nil }}
	if err := s.Start(context.Background(), "s3cr\n"); err != nil {
		t.Fatal(err)
	}
	s.Stop()
	if r.stdins[1] != "s3cr\n" {
		t.Fatalf("stdin = %q", r.stdins[1])
	}
	for _, c := range r.calls {
		if strings.Contains(c, "s3cr") {
			t.Fatalf("password in arguments: %q", c)
		}
	}
	if r.calls[1] != "sudo -S -p  -v" {
		t.Fatalf("call = %q", r.calls[1])
	}
}

func TestStartWithoutPasswordOrCacheIsErrNeedSudo(t *testing.T) {
	s := &Session{Runner: &fakeRunner{failN: true}}
	if err := s.Start(context.Background(), ""); !errors.Is(err, ErrNeedSudo) {
		t.Fatalf("err = %v", err)
	}
	s = &Session{Runner: &fakeRunner{failN: true, failS: true}}
	if err := s.Start(context.Background(), "wrong"); !errors.Is(err, ErrNeedSudo) {
		t.Fatalf("wrong password: err = %v", err)
	}
	s.Stop()
}

func TestKeepAliveRefreshesUntilStop(t *testing.T) {
	r := &fakeRunner{}
	ticks := make(chan time.Time)
	s := &Session{Runner: r, Tick: func(time.Duration) <-chan time.Time { return ticks }}
	if err := s.Start(context.Background(), ""); err != nil {
		t.Fatal(err)
	}
	for range 3 {
		ticks <- time.Now()
	}
	s.Stop()
	if n := r.count("sudo -n -v"); n != 3 {
		t.Fatalf("refreshes = %d, want 3", n)
	}
	select {
	case ticks <- time.Now():
		t.Fatal("keep-alive still listening after Stop")
	case <-time.After(20 * time.Millisecond):
	}
	if n := r.count("sudo -n -v"); n != 3 {
		t.Fatalf("refreshes after Stop = %d", n)
	}
	s.Stop() // idempotent
}
