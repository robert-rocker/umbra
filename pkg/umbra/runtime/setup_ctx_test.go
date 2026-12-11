package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// cancelRunner cancels the run's context when mise is first asked to install something.
type cancelRunner struct {
	flakyRunner
	cancel context.CancelFunc
}

func (c *cancelRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	if name == "mise" && len(args) > 0 && args[0] != "--version" {
		c.cancel()
	}
	return c.flakyRunner.Run(ctx, name, args...)
}

func stageEvents(evs []umbra.Event) []string {
	var out []string
	for _, ev := range evs {
		if ev.Phase == "stage" {
			out = append(out, ev.ActionID+":"+ev.Status)
		}
	}
	return out
}

func TestSetupEmitsAStageEventPair(t *testing.T) {
	eng, _ := setupEngine(t, &flakyRunner{})
	var evs []umbra.Event
	rep, err := eng.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModePersonal, Events: true}, func(ev umbra.Event) { evs = append(evs, ev) })
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for _, s := range rep.Stages {
		want = append(want, string(s.Name)+":running", string(s.Name)+":"+string(s.Status))
	}
	if got := stageEvents(evs); !slices.Equal(got, want) || len(rep.Stages) != 10 {
		t.Fatalf("stage events = %v\nwant %v", got, want)
	}
}

func TestSetupCancelStopsAtTheNextStage(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := &cancelRunner{cancel: cancel}
	tmp := t.TempDir()
	probe := ubuntu
	probe.user = true
	probe.env = map[string]string{"USER": "robert"}
	eng := newTestEngine(t, probe, r, tmp, tmp+"/state")
	rep, err := eng.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModePersonal, Context: ctx}, nil)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	st := stageStatus(rep)
	if st[umbra.StageTools] == umbra.StageNotRun || st[umbra.StageConfig] != umbra.StageNotRun || st[umbra.StageReport] != umbra.StageNotRun {
		t.Fatalf("stages = %v: want tools run and everything after not_run", st)
	}
}

func TestSetupCancelledBeforeItStartsRunsNothing(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	r := &flakyRunner{}
	eng, _ := setupEngine(t, r)
	if _, err := eng.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModePersonal, Context: ctx}, nil); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v", err)
	}
	if len(r.calls) != 0 {
		t.Fatalf("ran %v", r.calls)
	}
}

func TestRootRunCancelledBeforeTheChildLeavesNoGrant(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	r := &rootRunner{}
	s := newRootSetup(t, r, nil)
	cancel()
	if _, err := s.eng.handoff(ctx, s.in(), nil); err == nil {
		t.Fatal("want an error from a cancelled handoff")
	}
	if _, err := os.Stat(s.dropIn()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("drop-in left: %v", err)
	}
	for _, c := range r.calls {
		if strings.HasPrefix(c, "runuser ") {
			t.Fatalf("the child ran: %v", r.calls)
		}
	}
}

func TestRootSetupWithAContextRevokesWhenItIsCancelledDuringTheChild(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	r := &rootRunner{childErr: context.Canceled}
	r.onRunuser = cancel
	s := newRootSetup(t, r, nil)
	_, err := s.eng.Setup(withRobert(), umbra.SetupOptions{Mode: umbra.ModePersonal, Secrets: robertSecrets, Context: ctx}, nil)
	if err == nil {
		t.Fatal("want an error")
	}
	if _, err := os.Stat(s.dropIn()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("drop-in left: %v", err)
	}
}

func TestHandoffDoesNotRepeatTheChildsDetectAndUserEvents(t *testing.T) {
	var got []umbra.Event
	c := &childReader{emit: func(ev umbra.Event) { got = append(got, ev) }}
	c.line(`{"event":{"phase":"stage","action_id":"detect","status":"running","message":""}}`)
	c.line(`{"event":{"phase":"stage","action_id":"user","status":"skipped","message":""}}`)
	c.line(`{"event":{"phase":"stage","action_id":"base","status":"running","message":""}}`)
	c.line(`{"event":{"phase":"tools","status":"ok","message":"fd"}}`)
	if len(got) != 2 || got[0].ActionID != "base" || got[1].Phase != "tools" {
		t.Fatalf("events = %+v", got)
	}
}

// childWithStageEvents is the child's output as a real child prints it: a pair of events per
// stage from detect to agents, then not_run for the two stages it leaves to the parent.
func childWithStageEvents(t *testing.T) string {
	t.Helper()
	var b strings.Builder
	add := func(ev umbra.Event) {
		raw, _ := json.Marshal(map[string]any{"event": ev})
		b.Write(append(raw, '\n'))
	}
	for _, n := range []umbra.StageName{umbra.StageDetect, umbra.StageUser, umbra.StageBase, umbra.StageShell, umbra.StageTools, umbra.StageConfig, umbra.StageAI, umbra.StageAgents} {
		add(umbra.Event{Phase: "stage", ActionID: string(n), Status: "running"})
		add(umbra.Event{Phase: "stage", ActionID: string(n), Status: "ok", Seconds: 1})
	}
	add(umbra.Event{Phase: "stage", ActionID: "logins", Status: "not_run"})
	add(umbra.Event{Phase: "stage", ActionID: "report", Status: "not_run"})
	return b.String() + childOutput(t, umbra.StageDetect, umbra.StageUser, umbra.StageBase, umbra.StageShell, umbra.StageTools, umbra.StageConfig, umbra.StageAI, umbra.StageAgents)
}

func TestARootRunEmitsEachStageOnceInOrder(t *testing.T) {
	r := &rootRunner{child: childWithStageEvents(t)}
	s := newRootSetup(t, r, nil)
	var evs []umbra.Event
	rep, err := s.eng.Setup(withRobert(), umbra.SetupOptions{Mode: umbra.ModePersonal, Secrets: robertSecrets, Events: true}, func(ev umbra.Event) { evs = append(evs, ev) })
	if err != nil {
		t.Fatalf("err = %v; report %+v", err, rep)
	}
	var want []string
	for _, n := range []string{"detect", "user", "base", "shell", "tools", "config", "ai", "agents", "logins", "report"} {
		want = append(want, n+":running", n+":ok")
	}
	got := stageEvents(evs)
	// logins and report end as the report says (ok, or skipped when they had nothing to do).
	for i := range got {
		if i >= 16 {
			got[i] = strings.Replace(strings.Replace(got[i], ":skipped", ":ok", 1), ":partial", ":ok", 1)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("stage events:\n got %v\nwant %v", got, want)
	}
}

func TestARootRunThatEndsEarlyEmitsTheNotRunStagesOnce(t *testing.T) {
	r := &rootRunner{child: childWithStageEvents(t)}
	s := newRootSetup(t, r, nil)
	var evs []umbra.Event
	if _, err := s.eng.Setup(withRobert(), umbra.SetupOptions{Mode: umbra.ModePersonal, Secrets: robertSecrets, Until: umbra.StageTools}, func(ev umbra.Event) { evs = append(evs, ev) }); err != nil {
		t.Fatal(err)
	}
	ends := map[string]int{}
	for _, ev := range evs {
		if ev.Phase == "stage" && ev.Status != "running" {
			ends[ev.ActionID]++
		}
	}
	for _, n := range []string{"detect", "user", "logins", "report"} {
		if ends[n] != 1 {
			t.Errorf("%s has %d end events: %v", n, ends[n], stageEvents(evs))
		}
	}
}
