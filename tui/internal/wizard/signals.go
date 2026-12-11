package wizard

import (
	"os"
	"os/signal"
	"syscall"
)

// ForwardSignals sends Interrupted for each SIGINT, SIGTERM and SIGHUP until stop is called. The
// program handles no signals itself (tea.WithoutSignalHandler): a run must end through Setup.
func ForwardSignals(send func(msg Interrupted)) (stop func()) {
	sigs := make(chan os.Signal, 4)
	signal.Notify(sigs, os.Interrupt, syscall.SIGTERM, syscall.SIGHUP)
	done := make(chan struct{})
	go func() {
		for {
			select {
			case sig := <-sigs:
				send(Interrupted{Terminate: sig != os.Interrupt})
			case <-done:
				return
			}
		}
	}()
	return func() { signal.Stop(sigs); close(done) }
}
