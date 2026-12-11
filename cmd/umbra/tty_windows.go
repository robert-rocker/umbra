//go:build windows

package main

import "os"

// ttyOK reports whether stdin is a console.
func ttyOK() bool {
	fi, err := os.Stdin.Stat()
	return err == nil && fi.Mode()&os.ModeCharDevice != 0
}
