package e2e

import (
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

var limits = map[umbra.Profile]float64{umbra.ProfileMinimal: 45, umbra.ProfileDefault: 90, umbra.ProfileFull: 180}

func runs(distro string, p umbra.Profile, seconds ...float64) []Result {
	var out []Result
	for i, s := range seconds {
		out = append(out, Result{Distro: distro, Profile: p, Run: i + 1, Report: &umbra.SetupReport{Seconds: s, OK: true}})
	}
	return out
}

func kinds(fs []Finding) map[string]int {
	m := map[string]int{}
	for _, f := range fs {
		m[f.Kind]++
	}
	return m
}

func TestMedianAgainstLimit(t *testing.T) {
	if fs := Evaluate(runs("ubuntu", umbra.ProfileDefault, 80, 95, 85), limits, false); len(fs) != 0 {
		t.Fatalf("findings = %+v, want none (median 85 <= 90)", fs)
	}
}

func TestOverLimit(t *testing.T) {
	fs := Evaluate(runs("ubuntu", umbra.ProfileDefault, 95, 96, 97), limits, false)
	if len(fs) != 1 || fs[0].Kind != "over" || fs[0].Seconds != 96 || fs[0].Limit != 90 {
		t.Fatalf("findings = %+v, want one over at 96 s", fs)
	}
}

func TestBaselineNeverOver(t *testing.T) {
	if fs := Evaluate(runs("ubuntu", umbra.ProfileDefault, 95, 96, 97), limits, true); len(fs) != 0 {
		t.Fatalf("baseline findings = %+v", fs)
	}
}

func TestFailedReport(t *testing.T) {
	rs := runs("fedora", umbra.ProfileMinimal, 10)
	rs[0].Report.OK = false
	fs := Evaluate(rs, limits, true)
	if k := kinds(fs); k["failed"] != 1 || len(fs) != 1 {
		t.Fatalf("findings = %+v, want one failed", fs)
	}
}

func TestEnvErrorIsItsOwnKind(t *testing.T) {
	rs := append(runs("arch", umbra.ProfileDefault, 95, 96, 97), Result{Distro: "arch", Profile: umbra.ProfileMinimal, Run: 1, EnvError: "pull failed"})
	k := kinds(Evaluate(rs, limits, false))
	if k["env"] != 1 || k["over"] != 1 {
		t.Fatalf("kinds = %v, want one env and the default runs still evaluated (one over)", k)
	}
}

func TestMissingLimitIsNotOver(t *testing.T) {
	if fs := Evaluate(runs("ubuntu", umbra.ProfileFull, 500), map[umbra.Profile]float64{}, false); len(fs) != 0 {
		t.Fatalf("findings = %+v: a profile with no limit is only reported", fs)
	}
}

// A container that ran but got no report from `umbra setup` is Umbra's failure, not the
// environment's.
func TestSetupErrorIsFailed(t *testing.T) {
	rs := []Result{{Distro: "ubuntu", Profile: umbra.ProfileMinimal, Run: 1, SetupError: "umbra setup: no Mode"}}
	if k := kinds(Evaluate(rs, limits, true)); k["failed"] != 1 || k["env"] != 0 {
		t.Fatalf("kinds = %v, want one failed", k)
	}
}

func checked(c *Checks) []Result {
	return []Result{{Distro: "arch", Profile: umbra.ProfileDefault, Run: 2, Report: &umbra.SetupReport{Seconds: 10, OK: true}, Checks: c}}
}

func bptr(b bool) *bool { return &b }

func TestEvaluateReportsFailedChecks(t *testing.T) {
	fs := Evaluate(checked(&Checks{LoginShell: "/bin/bash", MissingTools: []string{"rg", "bat"}, DoctorOK: false, ClaudeMDKept: false, AgentsMDKept: false, OrchestratorOK: bptr(false)}), limits, false)
	if len(fs) != 7 {
		t.Fatalf("findings = %+v, want 7 (shell, tools x2, doctor, claude, agents, orchestrator)", fs)
	}
	for _, f := range fs {
		if f.Kind != "check" || f.Distro != "arch" || f.Profile != umbra.ProfileDefault || !strings.Contains(f.Detail, "run 2") {
			t.Fatalf("finding %+v lacks the kind, distro, profile or run", f)
		}
	}
	if !strings.Contains(fs[0].Detail, "login shell") || !strings.Contains(fs[1].Detail, "rg") {
		t.Fatalf("details = %q, %q", fs[0].Detail, fs[1].Detail)
	}
}

func TestEvaluatePassingChecksAndNullOrchestrator(t *testing.T) {
	ok := &Checks{LoginShell: "/usr/bin/fish", DoctorOK: true, ClaudeMDKept: true, AgentsMDKept: true}
	if fs := Evaluate(checked(ok), limits, false); len(fs) != 0 {
		t.Fatalf("findings = %+v, want none (orchestrator not checked)", fs)
	}
	if fs := Evaluate(checked(nil), limits, false); len(fs) != 0 {
		t.Fatalf("findings = %+v, want none without checks", fs)
	}
}

func TestEvaluateBaselineStillFailsChecks(t *testing.T) {
	rs := checked(&Checks{LoginShell: "/bin/bash", DoctorOK: true, ClaudeMDKept: true, AgentsMDKept: true})
	rs[0].Report.Seconds = 9999
	fs := Evaluate(rs, limits, true)
	if len(fs) != 1 || fs[0].Kind != "check" {
		t.Fatalf("findings = %+v, want one check finding and no over", fs)
	}
}

func TestEvaluateReportsChecksThatDidNotRun(t *testing.T) {
	for _, baseline := range []bool{false, true} {
		fs := Evaluate(checked(&Checks{Error: "no checks file"}), limits, baseline)
		if len(fs) != 1 || fs[0].Kind != "check" || fs[0].Distro != "arch" || fs[0].Profile != umbra.ProfileDefault ||
			!strings.Contains(fs[0].Detail, "checks did not run: no checks file") || !strings.Contains(fs[0].Detail, "run 2") {
			t.Fatalf("baseline=%v findings = %+v", baseline, fs)
		}
	}
}

func TestEvaluateChecksChosenShell(t *testing.T) {
	for _, sh := range []string{"fish", "zsh", "bash"} {
		ok := &Checks{ExpectedShell: sh, LoginShell: "/usr/bin/" + sh, DoctorOK: true, ClaudeMDKept: true, AgentsMDKept: true}
		if fs := Evaluate(checked(ok), limits, false); len(fs) != 0 {
			t.Fatalf("%s: expected pass, got %+v", sh, fs)
		}
		bad := &Checks{ExpectedShell: sh, LoginShell: "/usr/bin/sh", DoctorOK: true, ClaudeMDKept: true, AgentsMDKept: true}
		fs := Evaluate(checked(bad), limits, false)
		if len(fs) != 1 || !strings.Contains(fs[0].Detail, "not "+sh) {
			t.Fatalf("%s mismatch: got %+v", sh, fs)
		}
	}
	// Fallback to the report's manifest shell when ExpectedShell is unset.
	rs := checked(&Checks{LoginShell: "/bin/zsh", DoctorOK: true, ClaudeMDKept: true, AgentsMDKept: true})
	rs[0].Report.Manifest.Shell.Name = umbra.ShellZsh
	if fs := Evaluate(rs, limits, false); len(fs) != 0 {
		t.Fatalf("manifest shell fallback: got %+v", fs)
	}
}
