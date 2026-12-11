package runtime

import (
	"context"
	"slices"

	"github.com/robert-rocker/umbra/internal/domain"
	"github.com/robert-rocker/umbra/internal/stages"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

// reportStage is the run's last stage: it runs the doctor against the machine as the run left
// it, for the report to carry. It is untimed and never fails the run; the stages that were not
// ok are counted onto its result afterwards (markNotOK), when every status is known.
func (r *stageRun) reportStage(context.Context) stages.Outcome {
	if r.opts.DryRun {
		return stages.Outcome{Skipped: true}
	}
	env := r.env
	if r.envNow != nil {
		env = r.envNow()
	}
	d := domain.EvaluateDoctor(env, umbra.Selection{Mode: r.mode}, r.e.bundle)
	r.doctor = &d
	r.send("report", "doctor", "ok", string(d.Mode))
	return stages.Outcome{}
}

// markNotOK sets the report stage's Counts to the stages that were not ok: the number of items
// that failed in each (at least 1), keyed by stage name. A stage a resume skipped was ok.
func (r *stageRun) markNotOK(results []umbra.StageResult) {
	i := slices.IndexFunc(results, func(s umbra.StageResult) bool { return s.Name == umbra.StageReport })
	if i < 0 || results[i].Status == umbra.StageNotRun {
		return
	}
	counts := map[string]int{}
	for _, s := range results {
		switch s.Status {
		case umbra.StagePartial, umbra.StageFailed:
			counts[string(s.Name)] = max(1, len(s.Failures))
		}
	}
	if len(counts) > 0 {
		results[i].Counts = counts
	}
}
