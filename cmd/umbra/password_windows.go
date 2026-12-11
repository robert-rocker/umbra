//go:build windows

package main

import (
	"fmt"
	"os"
	"strings"
	"syscall"
)

// enableEchoInput is the console input mode bit that echoes typed characters.
const enableEchoInput = 0x0004

var procSetConsoleMode = syscall.NewLazyDLL("kernel32.dll").NewProc("SetConsoleMode")

// readConsolePassword prints prompt on stderr and reads one line from the console with echo
// off; the mode is restored before it returns. The password is never echoed or logged.
func readConsolePassword(prompt string) (string, error) {
	h := syscall.Handle(os.Stdin.Fd())
	var mode uint32
	if err := syscall.GetConsoleMode(h, &mode); err != nil {
		return "", fmt.Errorf("stdin is not a console: %w", err)
	}
	if r, _, err := procSetConsoleMode.Call(uintptr(h), uintptr(mode&^enableEchoInput)); r == 0 {
		return "", fmt.Errorf("turn off the console echo: %w", err)
	}
	defer procSetConsoleMode.Call(uintptr(h), uintptr(mode)) //nolint:errcheck // best effort
	fmt.Fprint(os.Stderr, prompt)
	var b strings.Builder
	buf := make([]byte, 1)
	for {
		n, err := os.Stdin.Read(buf)
		if n == 1 {
			if buf[0] == '\n' {
				break
			}
			b.WriteByte(buf[0])
		}
		if err != nil {
			break
		}
	}
	fmt.Fprintln(os.Stderr)
	return strings.TrimSuffix(b.String(), "\r"), nil
}
