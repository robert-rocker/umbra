package main

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/pkg/umbra/runtime"
)

func TestProgramOptionsAddTheTerminalInput(t *testing.T) {
	if got := len(programOptions(nil)); got != 1 {
		t.Fatalf("options without a terminal = %d, want only WithoutSignalHandler", got)
	}
	f, err := os.Open(os.DevNull)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if got := len(programOptions(f)); got != 2 {
		t.Fatalf("options with a terminal = %d, want the input and WithoutSignalHandler", got)
	}
}

// tempRoot is t.TempDir() in the form engineOptions resolves paths to: on Windows runners the
// temp dir is an 8.3 short path (RUNNER~1) that resolves to the long one.
func tempRoot(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

func writeExe(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
}

func TestEngineOptionsUseTheUmbraNextToTheTUIAndItsAIDir(t *testing.T) {
	root := tempRoot(t)
	tui := filepath.Join(root, "build", umbraName("umbra-tui"))
	self := filepath.Join(root, "build", umbraName("umbra"))
	writeExe(t, tui)
	writeExe(t, self)
	writeExe(t, filepath.Join(root, "ai", "tools", "umbra_ai.py"))
	noEnv := func(string) string { return "" }
	noPath := func(string) (string, error) { return "", errors.New("not on PATH") }

	opts, err := engineOptions(runtime.Options{StateDir: "/s"}, func() (string, error) { return tui, nil }, noPath, noEnv)
	if err != nil {
		t.Fatal(err)
	}
	if opts.SelfPath != self {
		t.Errorf("SelfPath = %q, want %q", opts.SelfPath, self)
	}
	if want := filepath.Join(root, "ai"); opts.AIDir != want {
		t.Errorf("AIDir = %q, want %q", opts.AIDir, want)
	}
	if opts.StateDir != "/s" {
		t.Errorf("the flags' options were lost: %+v", opts)
	}
}

func TestEngineOptionsFallBackToTheUmbraOnPATH(t *testing.T) {
	root := tempRoot(t)
	tui := filepath.Join(root, "tui", umbraName("umbra-tui"))
	onPath := filepath.Join(root, "bin", umbraName("umbra"))
	writeExe(t, tui)
	writeExe(t, onPath)
	look := func(name string) (string, error) {
		if name == umbraName("umbra") {
			return onPath, nil
		}
		return "", errors.New("not found")
	}
	opts, err := engineOptions(runtime.Options{}, func() (string, error) { return tui, nil }, look, func(string) string { return "" })
	if err != nil {
		t.Fatal(err)
	}
	if opts.SelfPath != onPath {
		t.Errorf("SelfPath = %q, want the one on PATH %q", opts.SelfPath, onPath)
	}
}

func TestEngineOptionsWithoutAnUmbraSayWhatIsMissing(t *testing.T) {
	root := tempRoot(t)
	tui := filepath.Join(root, umbraName("umbra-tui"))
	writeExe(t, tui)
	_, err := engineOptions(runtime.Options{}, func() (string, error) { return tui, nil },
		func(string) (string, error) { return "", errors.New("not found") }, func(string) string { return "" })
	if err == nil {
		t.Fatal("no umbra anywhere: want an error")
	}
	for _, want := range []string{umbraName("umbra"), root, "PATH"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not name %q", err, want)
		}
	}
}
