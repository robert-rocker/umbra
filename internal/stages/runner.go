// Package stages runs a setup as ordered stages: it times each one, stops at a fatal failure,
// carries on past item failures, and records each stage's status so a later run can resume
// (setup v2, §6.3 and D24).
package stages

import (
	"context"
	"fmt"
	"time"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// Outcome is what one stage's Run reports. Err is a failure of the whole stage; Failures are
// per-item failures ("<id>: <error>") that leave the rest of the stage done. Skipped says the
// stage had nothing to do here (a Linux-only stage on macOS): it is reported skipped.
type Outcome struct {
	Counts   map[string]int
	Failures []string
	Err      error
	Skipped  bool
}

// Stage is one step of a run. A Fatal stage's Err stops the run; Timed says whether its time
// counts towards the install time.
type Stage interface {
	Name() umbra.StageName
	Fatal() bool
	Timed() bool
	Run(ctx context.Context) Outcome
}

// Rerunner is an optional Stage interface: a stage that always runs, resume or not, because what
// it does is not kept from one run to the next (the logins and report stages: their pending
// items and doctor belong to the run that is printing them).
type Rerunner interface{ Always() bool }

// Runner runs Stages in order. Now is the clock (time.Now when nil). StatePath is the state file
// that resume reads; empty means no state file. Key names what the run applies (the manifest
// and Mode): a resume only skips stages recorded under the same Key. Until, when set, is the
// last stage to run: the stages after it are not_run, which is not a failure.
type Runner struct {
	Stages    []Stage
	Now       func() time.Time
	StatePath string
	Key       string
	Until     umbra.StageName
	// Emit, when set, gets a stage event when each stage starts and when it ends.
	Emit umbra.EventHandler
	// QuietPastUntil leaves out the events of the stages past Until, when nothing failed: the
	// run is handed on, and whoever runs those stages emits their events.
	QuietPastUntil bool
}

func (r Runner) event(name umbra.StageName, status umbra.StageStatus, secs float64) {
	if r.Emit != nil {
		r.Emit(umbra.Event{Phase: "stage", ActionID: string(name), Status: string(status), Seconds: secs})
	}
}

// Run runs the stages and returns one result per stage. A fatal stage's error stops the run:
// later stages are not_run and Run returns that error. Item failures, and a non-fatal stage's
// error, let the run go on; Run then returns "setup: N item(s) failed". With resume, stages the
// state file records as ok under the same Key are skipped.
func (r Runner) Run(ctx context.Context, resume bool) ([]umbra.StageResult, error) {
	now := r.Now
	if now == nil {
		now = time.Now
	}
	st := newState()
	if resume && r.StatePath != "" {
		var err error
		if st, err = readState(r.StatePath); err != nil {
			return nil, err
		}
	}
	done := st.Stages
	if st.Key != r.Key {
		// Recorded for another manifest or Mode: nothing it says is done applies to this run.
		done = nil
	}
	st = newState()
	st.Key = r.Key

	results := make([]umbra.StageResult, 0, len(r.Stages))
	failed := 0
	var stop error
	pastUntil := false
	for _, s := range r.Stages {
		res := umbra.StageResult{Name: s.Name(), Timed: s.Timed()}
		switch {
		case stop != nil, pastUntil:
			res.Status = umbra.StageNotRun
		case resume && done[s.Name()] == umbra.StageOK && !always(s):
			res.Status = umbra.StageSkipped
		case ctx.Err() != nil:
			stop = ctx.Err()
			res.Status = umbra.StageNotRun
		default:
			r.event(s.Name(), "running", 0)
			start := now()
			out := s.Run(ctx)
			res.Seconds = now().Sub(start).Seconds()
			res.Counts = out.Counts
			res.Failures = out.Failures
			switch {
			case out.Err != nil:
				res.Status = umbra.StageFailed
				res.Failures = append([]string{out.Err.Error()}, out.Failures...)
				if s.Fatal() {
					stop = out.Err
				} else {
					failed += len(res.Failures)
				}
			case len(out.Failures) > 0:
				res.Status = umbra.StagePartial
				failed += len(out.Failures)
			case out.Skipped:
				res.Status = umbra.StageSkipped
			default:
				res.Status = umbra.StageOK
			}
		}
		results = append(results, res)
		if !(r.QuietPastUntil && pastUntil && stop == nil && res.Status == umbra.StageNotRun) {
			r.event(res.Name, res.Status, res.Seconds)
		}
		if r.Until != "" && s.Name() == r.Until {
			pastUntil = true
		}
		// A skipped stage stays recorded as ok, so a second resume skips it too.
		st.Stages[res.Name] = res.Status
		if res.Status == umbra.StageSkipped {
			st.Stages[res.Name] = umbra.StageOK
		}
		if r.StatePath != "" {
			if err := writeState(r.StatePath, st); err != nil {
				return results, err
			}
		}
	}
	if stop != nil {
		return results, stop
	}
	if failed > 0 {
		return results, fmt.Errorf("setup: %d item(s) failed", failed)
	}
	return results, nil
}

func always(s Stage) bool {
	r, ok := s.(Rerunner)
	return ok && r.Always()
}
