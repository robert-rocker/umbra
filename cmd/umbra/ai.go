package main

import (
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"

	"github.com/robert-rocker/umbra/pkg/umbra/runtime"
)

// aiTool is the AI-Standard's entry point, relative to the AI directory (`ai/` in this repository).
var aiTool = filepath.Join("tools", "umbra_ai.py")

// Seams for tests: the environment, the running binary and the process replacement.
var (
	getenv      = os.Getenv
	executable  = os.Executable
	lookPath    = exec.LookPath
	execProgram = replaceProcess
)

// runAI hands the command line to the AI-Standard tool (ADR 0052 §5): `umbra ai status` runs
// `python3 -I <ai dir>/tools/umbra_ai.py status`. Every argument, -h included, is the tool's.
func runAI(args []string, stderr io.Writer) int {
	dir, err := findAIDir()
	if err != nil {
		fmt.Fprintf(stderr, "umbra ai: %v\n", err)
		return 1
	}
	py := ""
	for _, name := range []string{"python3", "python"} {
		if p, err := lookPath(name); err == nil {
			py = p
			break
		}
	}
	var bin string
	var argv []string
	if py != "" {
		bin = py
		argv = append([]string{py, "-I", filepath.Join(dir, aiTool)}, args...)
	} else if uv, err := lookPath("uv"); err == nil {
		bin = uv
		argv = append([]string{uv, "run", "--no-project", "--directory", dir, "python", "-I", filepath.Join(dir, aiTool)}, args...)
	} else {
		fmt.Fprintln(stderr, "umbra ai: needs python3 or uv on PATH (see `umbra doctor`)")
		return 1
	}
	code, err := execProgram(bin, argv)
	if err != nil {
		fmt.Fprintf(stderr, "umbra ai: %v\n", err)
		return 1
	}
	return code
}

// findAIDir returns the AI directory (runtime.FindAIDir): UM_AI_DIR when set, else the `ai/`
// directory of the checkout this binary was built in (a `go build -o build/umbra` from the
// repo), else the one install.sh unpacked from a release.
func findAIDir() (string, error) {
	exe, _ := executable()
	if dir := runtime.FindAIDir(getenv, exe); dir != "" {
		return dir, nil
	}
	if dir := getenv("UM_AI_DIR"); dir != "" {
		return "", fmt.Errorf("UM_AI_DIR=%s has no %s", dir, filepath.ToSlash(aiTool))
	}
	return "", errors.New("the AI-Standard was not found: install.sh puts it in ~/.local/share/umbra/ai, " +
		"or set UM_AI_DIR to the `ai` directory of an umbra clone")
}

// runOrchestrator runs the Orchestrator from the AI directory with uv (ADR 0054):
// `umbra orchestrator check` is `uv run --frozen --package umbra-orchestrator umbra-orchestrator check`
// there; `ui` adds the Streamlit extra.
func runOrchestrator(args []string, stderr io.Writer) int {
	dir, err := findAIDir()
	if err != nil {
		fmt.Fprintf(stderr, "umbra orchestrator: %v\n", err)
		return 1
	}
	uv, err := lookPath("uv")
	if err != nil {
		fmt.Fprintln(stderr, "umbra orchestrator: needs uv on PATH (`umbra apply` installs it; see `umbra doctor`)")
		return 1
	}
	argv := []string{uv, "run", "--frozen", "--directory", dir, "--package", "umbra-orchestrator"}
	if len(args) > 0 && args[0] == "ui" {
		argv = append(argv, "--extra", "ui")
	}
	argv = append(append(argv, "umbra-orchestrator"), args...)
	code, err := execProgram(uv, argv)
	if err != nil {
		fmt.Fprintf(stderr, "umbra orchestrator: %v\n", err)
		return 1
	}
	return code
}
