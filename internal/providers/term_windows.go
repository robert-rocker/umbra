//go:build windows

package providers

import (
	"os/exec"
	"time"
)

const stopDelay = 10 * time.Second

// stopGently: Windows has no SIGTERM; the cancel kills the process, as exec.CommandContext does.
func stopGently(cmd *exec.Cmd) { cmd.WaitDelay = stopDelay }
