//go:build !windows

package providers

import (
	"os/exec"
	"syscall"
	"time"
)

// stopDelay is how long a process gets to end after the cancel asks it to.
const stopDelay = 10 * time.Second

// stopGently makes a cancelled context ask the process to end (SIGTERM) instead of killing it:
// a child that forwards the signal, as runuser does, stops its own child; a kill would leave
// that grandchild running with the pipe open. WaitDelay kills it if it ignores the request.
func stopGently(cmd *exec.Cmd) {
	cmd.Cancel = func() error { return cmd.Process.Signal(syscall.SIGTERM) }
	cmd.WaitDelay = stopDelay
}
