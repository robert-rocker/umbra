package winsys

import (
	"context"
	"fmt"

	"github.com/robert-rocker/umbra/internal/providers"
)

const (
	runOnceKey   = `HKCU\Software\Microsoft\Windows\CurrentVersion\RunOnce`
	runOnceValue = "umbra"
)

// RegisterRunOnce makes Windows run command once at the next sign-in.
func RegisterRunOnce(ctx context.Context, r providers.Runner, command string) error {
	if _, err := r.Run(ctx, "reg.exe", "add", runOnceKey, "/v", runOnceValue, "/t", "REG_SZ", "/d", command, "/f"); err != nil {
		return fmt.Errorf("register RunOnce: %w", err)
	}
	return nil
}

// ClearRunOnce removes the value; a value that is not there is not an error.
func ClearRunOnce(ctx context.Context, r providers.Runner) error {
	if _, err := r.Run(ctx, "reg.exe", "query", runOnceKey, "/v", runOnceValue); err != nil {
		return nil // missing (checked by query, so it does not depend on the message language)
	}
	if _, err := r.Run(ctx, "reg.exe", "delete", runOnceKey, "/v", runOnceValue, "/f"); err != nil {
		return fmt.Errorf("clear RunOnce: %w", err)
	}
	return nil
}
