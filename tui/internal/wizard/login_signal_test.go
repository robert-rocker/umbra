//go:build !windows

package wizard

import (
	"io"
	"os/exec"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

// A login whose process sends SIGINT to the group (as its terminal does on Ctrl+C) never
// cancels the run, however the scheduler orders the signal and the login's exit.
func TestARealLoginsSIGINTNeverCancelsTheRun(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil {
		t.Skip("needs sh")
	}
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	var cancelled atomic.Int32
	for i := 0; i < 50; i++ {
		var hit atomic.Bool // this iteration was cancelled; it counts once however it shows
		eng := &setupEngine{fakeEngine: linuxEngine(false), fn: func(_ umbra.SetupManifest, o umbra.SetupOptions, _ umbra.EventHandler) (umbra.SetupReport, error) {
			_ = o.Login(umbra.LoginStep{ID: "gh", Command: []string{"sh", "-c", "kill -INT $PPID; exit 130"}})
			time.Sleep(60 * time.Millisecond) // more stages: the run goes on, the signal may land now
			if o.Context.Err() != nil {
				hit.Store(true)
			}
			return umbra.SetupReport{OK: true}, nil
		}}
		m, cmd := running(t, eng, Config{})
		m.eng = nil // Init would detect the host and reset the screen; the run is already started
		p := tea.NewProgram(m, tea.WithoutSignalHandler(), tea.WithInput(strings.NewReader("")), tea.WithOutput(io.Discard))
		var got atomic.Int32 // the login's SIGINT must reach this run's handler, not the next one's
		stop := ForwardSignals(func(msg Interrupted) { got.Add(1); p.Send(msg) })
		b, _ := cmd().(tea.BatchMsg) // start, waitForEvent, tick
		go func() {
			p.Send(b[0]()) // Setup's end; the program is on the report screen after it
			for n := 0; got.Load() == 0 && n < 500; n++ {
				time.Sleep(10 * time.Millisecond)
			}
			p.Send(tea.KeyPressMsg{Code: 'q', Text: "q"})
		}()
		go func() {
			if msg := b[1](); msg != nil {
				p.Send(msg)
			}
		}()
		final, err := p.Run()
		stop()
		if err != nil {
			t.Fatal(err)
		}
		if hit.Load() || final.(Model).Aborted() {
			t.Logf("iteration %d: the run was cancelled", i)
			cancelled.Add(1)
		}
	}
	if n := cancelled.Load(); n != 0 {
		t.Fatalf("%d of 50 runs were cancelled by their login's SIGINT", n)
	}
}
