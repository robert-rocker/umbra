// Package e2e is the setup suite: it runs `umbra setup` from a release in fresh containers of
// each distro and profile, records each run's report, and checks the install times against the
// profiles' limits (setup v2, §8; D19, D20, D27, D28). Only the CLI subset Docker, Podman and
// wslc share is used: pull, and run with --rm, -v and -e.
package e2e

import (
	"errors"
	"fmt"
	"path/filepath"
	"sort"
	"strings"
)

// Runtime is a container runtime.
type Runtime interface {
	Name() string
	Pull(image string) error
	Run(spec RunSpec) (stdout []byte, err error)
}

// RunSpec is one container run: Mounts map host paths to container paths.
type RunSpec struct {
	Image  string
	Mounts map[string]string
	Env    map[string]string
	Cmd    []string
}

type cliRuntime struct {
	bin  string
	exec func(name string, args ...string) ([]byte, error)
}

// CLIRuntime drives a runtime's command line (docker, podman or wslc) through exec.
func CLIRuntime(bin string, exec func(name string, args ...string) ([]byte, error)) Runtime {
	return cliRuntime{bin: bin, exec: exec}
}

// Name is the runtime's command name: "docker" for /usr/bin/docker, "wslc" for wslc.exe.
func (c cliRuntime) Name() string {
	return strings.TrimSuffix(filepath.Base(c.bin), ".exe")
}

func (c cliRuntime) Pull(image string) error {
	_, err := c.exec(c.bin, "pull", image)
	return err
}

func (c cliRuntime) Run(spec RunSpec) ([]byte, error) {
	args := []string{"run", "--rm"}
	for _, host := range sortedKeys(spec.Mounts) {
		args = append(args, "-v", host+":"+spec.Mounts[host])
	}
	for _, k := range sortedKeys(spec.Env) {
		args = append(args, "-e", k+"="+spec.Env[k])
	}
	args = append(append(args, spec.Image), spec.Cmd...)
	return c.exec(c.bin, args...)
}

func sortedKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// autoOrder is the order "auto" tries: Podman and Docker first, wslc on Windows without them.
var autoOrder = []string{"podman", "docker", "wslc"}

// FindRuntime returns the runtime asked for (auto, docker, podman or wslc), found on the PATH by
// lookPath. Its commands run through ExecCommand.
func FindRuntime(want string, lookPath func(string) (string, error)) (Runtime, error) {
	names := []string{want}
	switch want {
	case "auto":
		names = autoOrder
	case "docker", "podman", "wslc":
	default:
		return nil, fmt.Errorf("unknown runtime %q: want auto, docker, podman or wslc", want)
	}
	for _, n := range names {
		if path, err := lookPath(n); err == nil {
			return CLIRuntime(path, ExecCommand), nil
		}
	}
	if want == "auto" {
		return nil, errors.New("no container runtime found: install podman, docker or wslc")
	}
	return nil, fmt.Errorf("%s not found", want)
}
