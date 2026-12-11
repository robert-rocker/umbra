//go:build windows

package main

import "os"

// terminalInput: Windows reads the console through stdin.
func terminalInput() (*os.File, error) { return nil, nil }
