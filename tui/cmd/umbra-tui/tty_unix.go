//go:build !windows

package main

import "os"

// terminalInput is the terminal to read keys from when stdin is not one (a pipe, a script):
// /dev/tty. It returns nil when stdin already is a terminal.
func terminalInput() (*os.File, error) {
	if fi, err := os.Stdin.Stat(); err == nil && fi.Mode()&os.ModeCharDevice != 0 {
		return nil, nil
	}
	return os.OpenFile("/dev/tty", os.O_RDWR, 0)
}
