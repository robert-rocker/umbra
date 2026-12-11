// Package winsys holds the Windows-side steps of setup: the UAC prompt, the RunOnce value,
// the per-user Nerd Font and the Windows Terminal fragment. OS calls go through a
// providers.Runner; every path derives from an injected %LOCALAPPDATA%.
package winsys

import (
	"context"
	"errors"
	"path/filepath"
	"strings"

	"github.com/robert-rocker/umbra/internal/providers"
)

// ErrDeclined means the user answered no to the administrator prompt.
var ErrDeclined = errors.New("the administrator prompt was declined")

// psQuote renders s as a single-quoted PowerShell literal.
func psQuote(s string) string { return "'" + strings.ReplaceAll(s, "'", "''") + "'" }

// errCancelled is ERROR_CANCELLED, the Win32 code of a declined UAC prompt. The PowerShell
// wrapper exits with it, so a decline is known whatever language Windows speaks.
const errCancelled = 1223

// Elevate runs exe with args elevated (UAC) and waits for it. A non-zero exit of the
// elevated program is returned as exitCode with a nil error; a declined prompt is
// ErrDeclined; a failure to run PowerShell at all is -1 with the error.
func Elevate(ctx context.Context, r providers.Runner, exe string, args ...string) (int, error) {
	start := "Start-Process -FilePath " + psQuote(exe)
	if len(args) > 0 {
		q := make([]string, len(args))
		for i, a := range args {
			q[i] = psQuote(a)
		}
		start += " -ArgumentList " + strings.Join(q, ",")
	}
	start += " -Verb RunAs -Wait -PassThru -ErrorAction Stop"
	cmd := "try { $p = " + start + " } " +
		"catch { if ($_.Exception.NativeErrorCode -eq 1223 -or $_.Exception.InnerException.NativeErrorCode -eq 1223) { exit 1223 }; throw }; " +
		"exit $p.ExitCode"
	out, err := r.Run(ctx, "powershell.exe", "-NoProfile", "-NonInteractive", "-Command", cmd)
	if err == nil {
		return 0, nil
	}
	var ec interface{ ExitCode() int }
	hasCode := errors.As(err, &ec)
	// The exit code first; the English message is a second check (an older wrapper, or a
	// PowerShell that reports the decline only in text).
	if (hasCode && ec.ExitCode() == errCancelled) ||
		strings.Contains(out, "canceled by the user") || strings.Contains(err.Error(), "canceled by the user") {
		return -1, ErrDeclined
	}
	if hasCode {
		return ec.ExitCode(), nil
	}
	return -1, err
}

// winJoin joins path elements with the OS separator. It is the one place paths are built,
// so tests can stand a temp dir in for %LOCALAPPDATA%.
func winJoin(base string, elem ...string) string {
	return filepath.Join(append([]string{base}, elem...)...)
}
