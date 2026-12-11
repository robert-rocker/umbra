package stages

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// fakeClock advances 1.5 s on every call.
func fakeClock() func() time.Time {
	t := time.Date(2026, 12, 9, 0, 0, 0, 0, time.UTC)
	return func() time.Time {
		now := t
		t = t.Add(1500 * time.Millisecond)
		return now
	}
}

type fake struct {
	name  umbra.StageName
	fatal bool
	out   Outcome
	calls int
}

func (f *fake) Name() umbra.StageName { return f.name }
func (f *fake) Fatal() bool           { return f.fatal }
func (f *fake) Timed() bool           { return true }
func (f *fake) Run(context.Context) Outcome {
	f.calls++
	return f.out
}

func statuses(rs []umbra.StageResult) map[umbra.StageName]umbra.StageStatus {
	m := map[umbra.StageName]umbra.StageStatus{}
	for _, r := range rs {
		m[r.Name] = r.Status
	}
	return m
}

func TestRunTimesEachStage(t *testing.T) {
	a, b := &fake{name: "a"}, &fake{name: "b"}
	rs, err := Runner{Stages: []Stage{a, b}, Now: fakeClock()}.Run(context.Background(), false)
	if err != nil {
		t.Fatal(err)
	}
	if len(rs) != 2 {
		t.Fatalf("results = %+v", rs)
	}
	for _, r := range rs {
		if r.Status != umbra.StageOK || r.Seconds != 1.5 || !r.Timed {
			t.Errorf("%s = %+v, want ok, 1.5 s, timed", r.Name, r)
		}
	}
}

func TestFatalFailureStopsTheRun(t *testing.T) {
	boom := errors.New("no sudo")
	a := &fake{name: "a", fatal: true, out: Outcome{Err: boom}}
	b := &fake{name: "b"}
	rs, err := Runner{Stages: []Stage{a, b}, Now: fakeClock()}.Run(context.Background(), false)
	if !errors.Is(err, boom) {
		t.Fatalf("err = %v, want %v", err, boom)
	}
	got := statuses(rs)
	if got["a"] != umbra.StageFailed || got["b"] != umbra.StageNotRun {
		t.Fatalf("statuses = %v, want a failed, b not_run", got)
	}
	if b.calls != 0 {
		t.Fatalf("b ran %d time(s) after a fatal failure", b.calls)
	}
	if rs[0].Failures[0] != "no sudo" {
		t.Fatalf("a's failures = %v, want the stage error", rs[0].Failures)
	}
}

func TestNonFatalStageErrorContinues(t *testing.T) {
	a := &fake{name: "a", out: Outcome{Err: errors.New("disk")}}
	b := &fake{name: "b"}
	rs, err := Runner{Stages: []Stage{a, b}, Now: fakeClock()}.Run(context.Background(), false)
	if err == nil || err.Error() != "setup: 1 item(s) failed" {
		t.Fatalf("err = %v", err)
	}
	if got := statuses(rs); got["a"] != umbra.StageFailed || got["b"] != umbra.StageOK {
		t.Fatalf("statuses = %v", got)
	}
}

func TestItemFailuresDoNotStopTheRun(t *testing.T) {
	a := &fake{name: "a", out: Outcome{Counts: map[string]int{"installed": 3, "failed": 1}, Failures: []string{"fd: network"}}}
	b := &fake{name: "b"}
	rs, err := Runner{Stages: []Stage{a, b}, Now: fakeClock()}.Run(context.Background(), false)
	if err == nil || err.Error() != "setup: 1 item(s) failed" {
		t.Fatalf("err = %v, want setup: 1 item(s) failed", err)
	}
	if got := statuses(rs); got["a"] != umbra.StagePartial || got["b"] != umbra.StageOK {
		t.Fatalf("statuses = %v, want a partial, b ok", got)
	}
	if len(rs[0].Failures) != 1 || rs[0].Failures[0] != "fd: network" || rs[0].Counts["installed"] != 3 {
		t.Fatalf("a = %+v", rs[0])
	}
}

func TestResumeSkipsFinishedStages(t *testing.T) {
	state := filepath.Join(t.TempDir(), "setup", "state.json")
	a := &fake{name: "a"}
	b := &fake{name: "b", out: Outcome{Failures: []string{"fd: network"}}}
	r := Runner{Stages: []Stage{a, b}, Now: fakeClock(), StatePath: state}
	if _, err := r.Run(context.Background(), false); err == nil {
		t.Fatal("first run: want the item failure")
	}
	b.out = Outcome{}
	rs, err := r.Run(context.Background(), true)
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	if got := statuses(rs); got["a"] != umbra.StageSkipped || got["b"] != umbra.StageOK {
		t.Fatalf("resume statuses = %v, want a skipped, b ok", got)
	}
	if a.calls != 1 || b.calls != 2 {
		t.Fatalf("calls a=%d b=%d, want 1 and 2", a.calls, b.calls)
	}
	// Without resume, everything runs again.
	if _, err := r.Run(context.Background(), false); err != nil || a.calls != 2 {
		t.Fatalf("fresh run: err=%v a.calls=%d", err, a.calls)
	}
}

// A state written for another Key (a changed manifest or Mode) is not resumed: every stage runs.
func TestResumeWithAnotherKeyRunsEverything(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state.json")
	a := &fake{name: "a"}
	b := &fake{name: "b", out: Outcome{Failures: []string{"fd: network"}}}
	r := Runner{Stages: []Stage{a, b}, Now: fakeClock(), StatePath: state, Key: "theme=umbra"}
	_, _ = r.Run(context.Background(), false)
	b.out = Outcome{}
	r.Key = "theme=lux"
	rs, err := r.Run(context.Background(), true)
	if err != nil {
		t.Fatalf("resume: %v", err)
	}
	if got := statuses(rs); got["a"] != umbra.StageOK || a.calls != 2 {
		t.Fatalf("statuses = %v, a.calls = %d: want a run again", got, a.calls)
	}
	// The same Key resumes as before.
	if rs, _ := r.Run(context.Background(), true); statuses(rs)["a"] != umbra.StageSkipped {
		t.Fatalf("same key: statuses = %v, want a skipped", statuses(rs))
	}
}

func TestStateFileRecordsEachStage(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state.json")
	a := &fake{name: "a"}
	b := &fake{name: "b", out: Outcome{Failures: []string{"x: y"}}}
	_, _ = Runner{Stages: []Stage{a, b}, Now: fakeClock(), StatePath: state}.Run(context.Background(), false)
	raw, err := os.ReadFile(state)
	if err != nil {
		t.Fatal(err)
	}
	var s struct {
		Version int                                   `json:"version"`
		Stages  map[umbra.StageName]umbra.StageStatus `json:"stages"`
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		t.Fatalf("state file: %v\n%s", err, raw)
	}
	if s.Version != 1 || s.Stages["a"] != umbra.StageOK || s.Stages["b"] != umbra.StagePartial {
		t.Fatalf("state = %+v", s)
	}
	if matches, _ := filepath.Glob(state + "*.tmp"); len(matches) != 0 {
		t.Fatalf("temp files left: %v", matches)
	}
}

func TestNoStateFileWhenPathEmpty(t *testing.T) {
	dir := t.TempDir()
	t.Chdir(dir)
	a := &fake{name: "a"}
	r := Runner{Stages: []Stage{a}, Now: fakeClock()}
	if _, err := r.Run(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	rs, _ := r.Run(context.Background(), true)
	if rs[0].Status != umbra.StageOK || a.calls != 2 {
		t.Fatalf("resume without a state file: %+v, calls %d", rs[0], a.calls)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		names := []string{}
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("files written: %s", strings.Join(names, ", "))
	}
}

func TestCorruptStateFileIsAnError(t *testing.T) {
	state := filepath.Join(t.TempDir(), "state.json")
	if err := os.WriteFile(state, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}
	a := &fake{name: "a"}
	_, err := Runner{Stages: []Stage{a}, Now: fakeClock(), StatePath: state}.Run(context.Background(), true)
	if err == nil || a.calls != 0 {
		t.Fatalf("err = %v, calls = %d; want an error before any stage runs", err, a.calls)
	}
}

func TestUntilStopsWithoutFailure(t *testing.T) {
	a, b, c := &fake{name: "a"}, &fake{name: "b"}, &fake{name: "c"}
	rs, err := Runner{Stages: []Stage{a, b, c}, Now: fakeClock(), Until: "b"}.Run(context.Background(), false)
	if err != nil {
		t.Fatalf("err = %v, want nil", err)
	}
	if got := statuses(rs); got["a"] != umbra.StageOK || got["b"] != umbra.StageOK || got["c"] != umbra.StageNotRun {
		t.Fatalf("statuses = %v, want a and b ok, c not_run", got)
	}
	if c.calls != 0 {
		t.Fatalf("c ran %d time(s) after Until", c.calls)
	}
	// Item failures before Until still count.
	a.out = Outcome{Failures: []string{"x: y"}}
	if _, err := (Runner{Stages: []Stage{a, b, c}, Until: "b"}).Run(context.Background(), false); err == nil || err.Error() != "setup: 1 item(s) failed" {
		t.Fatalf("err = %v", err)
	}
	// An Until no stage has runs every stage.
	a.out = Outcome{}
	if rs, err := (Runner{Stages: []Stage{a, b, c}, Until: "z"}).Run(context.Background(), false); err != nil || statuses(rs)["c"] != umbra.StageOK {
		t.Fatalf("err = %v, statuses = %v", err, statuses(rs))
	}
}

func TestASkippedOutcomeIsSkipped(t *testing.T) {
	a := &fake{name: "a", out: Outcome{Skipped: true}}
	rs, err := Runner{Stages: []Stage{a}}.Run(context.Background(), false)
	if err != nil || rs[0].Status != umbra.StageSkipped {
		t.Fatalf("err = %v, result = %+v", err, rs[0])
	}
}

type rerun struct{ fake }

func (rerun) Always() bool { return true }

func TestResumeRerunsAStageThatAsksToAlwaysRun(t *testing.T) {
	path := filepath.Join(t.TempDir(), "state.json")
	first := &rerun{fake{name: "report"}}
	if _, err := (Runner{Stages: []Stage{&fake{name: "a"}, first}, StatePath: path, Key: "k"}).Run(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	a, again := &fake{name: "a"}, &rerun{fake{name: "report"}}
	rs, err := Runner{Stages: []Stage{a, again}, StatePath: path, Key: "k"}.Run(context.Background(), true)
	if err != nil {
		t.Fatal(err)
	}
	if a.calls != 0 || again.calls != 1 || statuses(rs)["report"] != umbra.StageOK {
		t.Fatalf("a ran %d times, the always-stage %d (%v)", a.calls, again.calls, statuses(rs))
	}
}

func TestRunEmitsAStartAndAnEndEventPerStage(t *testing.T) {
	a := &fake{name: "a"}
	b := &fake{name: "b", out: Outcome{Failures: []string{"x: boom"}}}
	c := &fake{name: "c", fatal: true, out: Outcome{Err: errors.New("no")}}
	d := &fake{name: "d"}
	var got []string
	emit := func(ev umbra.Event) {
		if ev.Phase != "stage" {
			t.Errorf("phase = %q", ev.Phase)
		}
		s := ev.ActionID + ":" + ev.Status
		if ev.Seconds != 0 {
			s += ":secs"
		}
		got = append(got, s)
	}
	Runner{Stages: []Stage{a, b, c, d}, Now: fakeClock(), Emit: emit}.Run(context.Background(), false) //nolint:errcheck
	want := []string{"a:running", "a:ok:secs", "b:running", "b:partial:secs", "c:running", "c:failed:secs", "d:not_run"}
	if strings.Join(got, " ") != strings.Join(want, " ") {
		t.Fatalf("events = %v\nwant     %v", got, want)
	}
}
