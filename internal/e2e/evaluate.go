package e2e

import (
	"fmt"
	"path"
	"sort"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// Finding is one problem the suite found: "over" (the median install time is above the
// profile's limit), "failed" (a report with a failed stage), "check" (the person's environment
// failed a check after setup) or "env" (the container could not run: a pull or runtime error,
// not Umbra's).
type Finding struct {
	Distro  string
	Profile umbra.Profile
	Seconds float64
	Limit   float64
	Kind    string
	Detail  string
}

// Group is one distro and profile's runs, with the median install time of those that ran.
type Group struct {
	Distro  string
	Profile umbra.Profile
	Runs    int
	Median  float64
	HasTime bool
}

// Groups orders the results by distro and profile, in the order they first appear.
func Groups(rs []Result) []Group {
	type key struct {
		d string
		p umbra.Profile
	}
	var order []key
	times := map[key][]float64{}
	count := map[key]int{}
	for _, r := range rs {
		k := key{r.Distro, r.Profile}
		if count[k] == 0 {
			order = append(order, k)
		}
		count[k]++
		if r.Report != nil {
			times[k] = append(times[k], r.Report.Seconds)
		}
	}
	out := make([]Group, 0, len(order))
	for _, k := range order {
		g := Group{Distro: k.d, Profile: k.p, Runs: count[k]}
		if ts := times[k]; len(ts) > 0 {
			g.Median, g.HasTime = median(ts), true
		}
		out = append(out, g)
	}
	return out
}

// Evaluate checks the results: per distro and profile, the median of the reports' install
// times against the profile's limit (never in a baseline run, which only reports, D32); every
// report that is not OK; every environment error.
func Evaluate(rs []Result, limits map[umbra.Profile]float64, baseline bool) []Finding {
	var out []Finding
	for _, r := range rs {
		switch {
		case r.EnvError != "":
			out = append(out, Finding{Distro: r.Distro, Profile: r.Profile, Kind: "env", Detail: r.EnvError})
		case r.SetupError != "":
			out = append(out, Finding{Distro: r.Distro, Profile: r.Profile, Kind: "failed", Detail: r.SetupError})
		case r.Report != nil && !r.Report.OK:
			out = append(out, Finding{Distro: r.Distro, Profile: r.Profile, Seconds: r.Report.Seconds, Kind: "failed"})
		}
		if r.Checks != nil {
			wantShell := r.Checks.ExpectedShell
			if wantShell == "" && r.Report != nil && r.Report.Manifest.Shell.Name != "" {
				wantShell = string(r.Report.Manifest.Shell.Name)
			}
			for _, d := range r.Checks.failures(wantShell) {
				out = append(out, Finding{Distro: r.Distro, Profile: r.Profile, Kind: "check", Detail: fmt.Sprintf("run %d: %s", r.Run, d)})
			}
		}
	}
	// Checks fail in a baseline run too: it relaxes the thresholds only.
	if baseline {
		return out
	}
	for _, g := range Groups(rs) {
		limit, ok := limits[g.Profile]
		if ok && g.HasTime && g.Median > limit {
			out = append(out, Finding{Distro: g.Distro, Profile: g.Profile, Seconds: g.Median, Limit: limit, Kind: "over"})
		}
	}
	return out
}

// failures names each failed check.
func (c Checks) failures(expectedShell string) []string {
	if c.Error != "" {
		return []string{"checks did not run: " + c.Error}
	}
	if expectedShell == "" {
		expectedShell = "fish"
	}
	var out []string
	if path.Base(c.LoginShell) != expectedShell {
		out = append(out, fmt.Sprintf("login shell is %q, not %s", c.LoginShell, expectedShell))
	}
	for _, t := range c.MissingTools {
		out = append(out, "tool "+t+" is missing from the login shell's PATH")
	}
	if !c.DoctorOK {
		out = append(out, "umbra doctor is not ok")
	}
	if !c.ClaudeMDKept {
		out = append(out, "the person's CLAUDE.md line was not kept")
	}
	if !c.AgentsMDKept {
		out = append(out, "the person's AGENTS.md line was not kept")
	}
	if c.OrchestratorOK != nil && !*c.OrchestratorOK {
		out = append(out, "orchestrator check (install level) is not ok")
	}
	return out
}

func median(xs []float64) float64 {
	s := append([]float64(nil), xs...)
	sort.Float64s(s)
	n := len(s)
	if n%2 == 1 {
		return s[n/2]
	}
	return (s[n/2-1] + s[n/2]) / 2
}
