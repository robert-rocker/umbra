package e2e

import (
	"bufio"
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

func TestAppendWritesJSONLines(t *testing.T) {
	p := filepath.Join(t.TempDir(), "m", "setup.jsonl")
	rs := []Result{
		{Date: "2026-12-09", Distro: "ubuntu", Profile: umbra.ProfileDefault, Run: 1, Report: &umbra.SetupReport{Seconds: 42, OK: true}},
		{Date: "2026-12-09", Distro: "arch", Profile: umbra.ProfileMinimal, Run: 1, EnvError: "pull failed"},
	}
	if err := Append(p, rs[:1]); err != nil {
		t.Fatal(err)
	}
	if err := Append(p, rs[1:]); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(p)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	var got []Result
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		var r Result
		if err := json.Unmarshal(sc.Bytes(), &r); err != nil {
			t.Fatalf("line %q: %v", sc.Text(), err)
		}
		got = append(got, r)
	}
	if len(got) != 2 || got[0].Report.Seconds != 42 || got[1].EnvError != "pull failed" || got[1].Report != nil {
		t.Fatalf("got %+v", got)
	}
}

func TestResultWithoutChecksStillLoads(t *testing.T) {
	var r Result
	if err := json.Unmarshal([]byte(`{"distro":"ubuntu","profile":"default","run":1}`), &r); err != nil || r.Checks != nil {
		t.Fatalf("r = %+v, err = %v", r, err)
	}
	if err := json.Unmarshal([]byte(`{"checks":{"login_shell":"/usr/bin/fish","missing_tools":["rg"],"doctor_ok":true,"claude_md_kept":true,"agents_md_kept":false,"orchestrator_ok":null}}`), &r); err != nil ||
		r.Checks == nil || r.Checks.LoginShell != "/usr/bin/fish" || r.Checks.MissingTools[0] != "rg" || r.Checks.OrchestratorOK != nil || r.Checks.AgentsMDKept {
		t.Fatalf("r = %+v, err = %v", r, err)
	}
}
