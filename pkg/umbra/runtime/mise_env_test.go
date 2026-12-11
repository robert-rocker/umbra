package runtime

import (
	"fmt"
	"os"
	"testing"
)

// TestMain points mise at a scratch directory: with mise.lock, a tool install writes the global
// mise config and lockfile (ADR 0060), and a test must never write the developer's own.
func TestMain(m *testing.M) {
	dir, err := os.MkdirTemp("", "umbra-test-mise-")
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	os.Setenv("MISE_CONFIG_DIR", dir)
	os.Unsetenv("MISE_GLOBAL_CONFIG_FILE")
	code := m.Run()
	os.RemoveAll(dir)
	os.Exit(code)
}
