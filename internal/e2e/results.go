package e2e

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// Result is one run of one case: the report `umbra setup --json` printed; or SetupError, when
// the container ran but printed no report (Umbra's failure); or EnvError, when the container
// could not run (the runtime's).
type Result struct {
	Date       string             `json:"date"`
	Commit     string             `json:"commit"`
	Runtime    string             `json:"runtime"`
	Distro     string             `json:"distro"`
	Profile    umbra.Profile      `json:"profile"`
	Run        int                `json:"run"`
	EnvError   string             `json:"env_error,omitempty"`
	SetupError string             `json:"setup_error,omitempty"`
	Report     *umbra.SetupReport `json:"report,omitempty"`
	// Checks is what run.sh found in the person's environment after setup; absent in results
	// recorded before the user stage ran from root.
	Checks *Checks `json:"checks,omitempty"`
}

// Checks are the findings of the person's login shell after a root setup run. OrchestratorOK is
// nil when the profile has no agents: not checked.
type Checks struct {
	LoginShell     string   `json:"login_shell"`
	ExpectedShell  string   `json:"expected_shell,omitempty"`
	MissingTools   []string `json:"missing_tools"`
	DoctorOK       bool     `json:"doctor_ok"`
	ClaudeMDKept   bool     `json:"claude_md_kept"`
	AgentsMDKept   bool     `json:"agents_md_kept"`
	OrchestratorOK *bool    `json:"orchestrator_ok"`
	// Error is set by the harness when a run produced a report but its checks file was absent
	// or unreadable: the checks did not run, which is a finding.
	Error string `json:"error,omitempty"`
}

// Append adds the results to a JSON-lines file, one result per line, creating it.
func Append(path string, rs []Result) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	enc := json.NewEncoder(f)
	for _, r := range rs {
		if err := enc.Encode(r); err != nil {
			_ = f.Close()
			return fmt.Errorf("append %s: %w", path, err)
		}
	}
	return f.Close()
}
