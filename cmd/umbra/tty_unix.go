//go:build !windows

package main

import "os"

// ttyOK reports whether the person's terminal can be opened.
func ttyOK() bool {
	f, err := os.OpenFile("/dev/tty", os.O_RDWR, 0)
	if err != nil {
		return false
	}
	_ = f.Close()
	return true
}
