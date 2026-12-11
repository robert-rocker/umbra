package main

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/internal/e2e"
	"github.com/robert-rocker/umbra/internal/setupfile"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

// fakeRuntime writes what a container would into the mounted out directory.
type fakeRuntime struct {
	report, stderr, checks string
	err                    error
}

func (f fakeRuntime) Name() string      { return "fake" }
func (f fakeRuntime) Pull(string) error { return nil }
func (f fakeRuntime) Run(spec e2e.RunSpec) ([]byte, error) {
	for host, ctr := range spec.Mounts {
		if ctr != "/umbra/out" {
			continue
		}
		name := spec.Env["NAME"]
		if f.report != "" {
			_ = os.WriteFile(filepath.Join(host, name+".json"), []byte(f.report), 0o644)
		}
		if f.checks != "" {
			_ = os.WriteFile(filepath.Join(host, name+".checks.json"), []byte(f.checks), 0o644)
		}
		if f.stderr != "" {
			_ = os.WriteFile(filepath.Join(host, name+".err"), []byte(f.stderr), 0o644)
		}
	}
	return nil, f.err
}

func classify(t *testing.T, rt fakeRuntime) e2e.Result {
	t.Helper()
	var r e2e.Result
	runCase(rt, t.TempDir(), t.TempDir(), e2e.Case{Distro: "ubuntu", Image: "ubuntu:24.04", Profile: umbra.ProfileMinimal, Run: 1}, nil, &r)
	return r
}

func TestRunCaseReadsTheReport(t *testing.T) {
	r := classify(t, fakeRuntime{report: `{"stages":[{"name":"base","status":"ok","seconds":3,"timed":true}],"seconds":3,"ok":true}`})
	if r.Report == nil || r.Report.Seconds != 3 || r.EnvError != "" || r.SetupError != "" {
		t.Fatalf("r = %+v", r)
	}
}

func TestRunCaseWithoutAReportIsASetupError(t *testing.T) {
	r := classify(t, fakeRuntime{report: " ", stderr: "umbra setup: no Mode"})
	if r.SetupError != "umbra setup: no Mode" || r.EnvError != "" || r.Report != nil {
		t.Fatalf("r = %+v", r)
	}
}

func TestRunCaseThatCouldNotRunIsAnEnvError(t *testing.T) {
	r := classify(t, fakeRuntime{err: errors.New("docker run: no space left")})
	if r.EnvError == "" || r.SetupError != "" || r.Report != nil {
		t.Fatalf("r = %+v", r)
	}
}

func TestParseLimits(t *testing.T) {
	got, err := parseLimits("minimal=45, default=90,full=180")
	if err != nil || got[umbra.ProfileMinimal] != 45 || got[umbra.ProfileDefault] != 90 || got[umbra.ProfileFull] != 180 {
		t.Fatalf("got %v, %v", got, err)
	}
	for _, bad := range []string{"max=1", "default", "default=0", "default=x", "=5"} {
		if _, err := parseLimits(bad); err == nil {
			t.Errorf("parseLimits(%q) accepted it", bad)
		}
	}
}

func TestManifestsAreV2WithUser(t *testing.T) {
	files, err := filepath.Glob("manifests/*.json")
	if err != nil || len(files) != 3 {
		t.Fatalf("manifests = %v, %v", files, err)
	}
	for _, f := range files {
		m, err := setupfile.Load(f)
		if err != nil {
			t.Fatalf("%s: %v", f, err)
		}
		if m.Version != umbra.SetupManifestVersion || m.User == nil || m.User.Name != "umbra" || !m.User.Create || m.Shell.Name != umbra.ShellFish || len(m.Logins) != 0 {
			t.Errorf("%s: %+v", f, m)
		}
	}
}

func TestToolsEnvListsTheSelectedCommands(t *testing.T) {
	env, err := selectionEnv("manifests", umbra.ProfileDefault)
	if err != nil {
		t.Fatal(err)
	}
	tools := strings.Fields(env["TOOLS"])
	for _, want := range []string{"rg", "claude", "copilot", "starship", "uv"} {
		if !slices.Contains(tools, want) {
			t.Errorf("TOOLS %q lacks %s", env["TOOLS"], want)
		}
	}
	if slices.Contains(tools, "opencode") || env["AGENTS"] != "1" {
		t.Errorf("default: TOOLS %q AGENTS %q", env["TOOLS"], env["AGENTS"])
	}
	full, err := selectionEnv("manifests", umbra.ProfileFull)
	if err != nil || !slices.Contains(strings.Fields(full["TOOLS"]), "opencode") {
		t.Fatalf("full: %v %v", full, err)
	}
	min, err := selectionEnv("manifests", umbra.ProfileMinimal)
	if err != nil || min["AGENTS"] != "0" || slices.Contains(strings.Fields(min["TOOLS"]), "claude") {
		t.Fatalf("minimal: %v %v", min, err)
	}
}

func TestRunCaseReadsTheChecks(t *testing.T) {
	r := classify(t, fakeRuntime{
		report: `{"stages":[{"name":"base","status":"ok","seconds":3,"timed":true}],"seconds":3,"ok":true}`,
		checks: `{"login_shell":"/usr/bin/fish","missing_tools":[],"doctor_ok":true,"claude_md_kept":true,"agents_md_kept":true,"orchestrator_ok":true}`,
	})
	if r.Checks == nil || r.Checks.LoginShell != "/usr/bin/fish" || r.Checks.OrchestratorOK == nil || !*r.Checks.OrchestratorOK {
		t.Fatalf("checks = %+v", r.Checks)
	}
}

func TestRunCaseMarksChecksThatDidNotRun(t *testing.T) {
	rep := `{"stages":[{"name":"base","status":"ok"}],"ok":true}`
	if r := classify(t, fakeRuntime{report: rep}); r.Checks == nil || r.Checks.Error == "" {
		t.Fatalf("missing checks file: %+v", r.Checks)
	}
	if r := classify(t, fakeRuntime{report: rep, checks: "not json"}); r.Checks == nil || r.Checks.Error == "" {
		t.Fatalf("unparsable checks file: %+v", r.Checks)
	}
}

// The limits come from the first baseline, commit a2122fa: the largest median
// over the three distros x 1.25, rounded up to the next 5 s; default is capped
// at 90 s (D32). Medians (s): minimal 42.0, 45.0, 43.8 -> 56.25 -> 60; default
// 72.8, 66.2, 64.0 -> 91 -> 95, capped at 90. full is the person's decision
// (2026-12-10), not derived: rust (static.rust-lang.org) and helm (get.helm.sh)
// were unreachable in the baseline's containers, so full never completed.
func TestDefaultLimitsAreTheBaselines(t *testing.T) {
	got, err := parseLimits(defaultLimits)
	if err != nil {
		t.Fatal(err)
	}
	want := map[umbra.Profile]float64{umbra.ProfileMinimal: 60, umbra.ProfileDefault: 90, umbra.ProfileFull: 200}
	for p, w := range want {
		if got[p] != w {
			t.Errorf("limit %s = %v, want %v", p, got[p], w)
		}
	}
}
