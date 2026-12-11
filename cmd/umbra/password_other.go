//go:build !windows

package main

import "errors"

// readConsolePassword is only used by the Windows flow.
func readConsolePassword(string) (string, error) {
	return "", errors.New("no console password prompt off Windows")
}
