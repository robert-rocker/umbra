package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/robert-rocker/umbra/internal/providers"
	"github.com/robert-rocker/umbra/internal/stages"
)

// orchestratorSecrets are the Orchestrator's secrets the agents stage can write, in the order it
// writes them: the name `secrets set` takes.
const (
	secretJiraToken = "JIRA_TOKEN"
	secretJiraEmail = "JIRA_EMAIL"
)

// agentsStage sets up the Orchestrator (D10, D31): it syncs its Python environment, writes the
// JIRA secrets it was given, and reads back what its install level still lacks. A failing step is
// an item failure; what is merely not configured yet is a pending entry.
func (r *stageRun) agentsStage(ctx context.Context) stages.Outcome {
	if !r.orchestrator {
		return stages.Outcome{Skipped: true}
	}
	if r.orchestratorLater {
		if !r.opts.DryRun {
			r.pending = append(r.pending, orchestratorLaterPending(r.e.opts.AIDir))
		}
		return stages.Outcome{Skipped: true}
	}
	out := stages.Outcome{Counts: map[string]int{}}
	fail := func(err error) stages.Outcome {
		r.send("agents", "orchestrator", "fail", err.Error())
		out.Err = err
		return out
	}
	if r.opts.DryRun {
		r.send("agents", "orchestrator", "dry-run", "orchestrator")
		out.Counts["orchestrator"] = 1
		return out
	}
	dir := r.e.opts.AIDir
	if dir == "" {
		return fail(fmt.Errorf("the Orchestrator is not set up: there is no AI directory (see the pending entry about it)"))
	}
	uv := r.uvBin()
	if uv == "" {
		return fail(fmt.Errorf("uv is not on the PATH or in mise's shims: the Orchestrator needs it"))
	}
	orch := func(args ...string) []string {
		return append([]string{"run", "--quiet", "--frozen", "--directory", dir, "--package", "umbra-orchestrator", "umbra-orchestrator"}, args...)
	}
	var failures []string
	item := func(id string, err error) {
		tail := errTail(err.Error())
		r.send("agents", id, "fail", tail)
		failures = append(failures, fmt.Sprintf("%s: %s", id, tail))
	}
	// Any failed item fails the stage (not fatal: the run goes on to the later stages).
	done := func() stages.Outcome {
		if len(failures) > 0 {
			out.Err, out.Failures = fmt.Errorf("%s", failures[0]), failures[1:]
		}
		return out
	}

	r.send("agents", "sync", "start", dir)
	if _, err := r.cmds().Run(ctx, uv, "sync", "--quiet", "--frozen", "--directory", dir); err != nil {
		item("sync", err)
		return done()
	}
	r.send("agents", "sync", "ok", dir)

	// The secrets go on stdin: never in an argument, an event or an error. The check comes after
	// them, so what it lists as pending is what is still missing.
	for _, s := range []struct{ name, value string }{{secretJiraToken, r.jiraToken}, {secretJiraEmail, r.jiraEmail}} {
		if s.value == "" {
			continue
		}
		if strings.ContainsAny(s.value, "\r\n") {
			item(s.name, fmt.Errorf("the value has a line break"))
			continue
		}
		r.send("agents", s.name, "start", s.name)
		if _, err := providers.RunInput(r.cmds(), ctx, s.value+"\n", uv, orch("secrets", "set", s.name)...); err != nil {
			item(s.name, err)
			continue
		}
		out.Counts["secrets"]++
		r.send("agents", s.name, "ok", s.name)
	}
	if r.jiraToken == "" {
		r.pending = append(r.pending, `Orchestrator: add the JIRA token later with "umbra orchestrator secrets set JIRA_TOKEN"`)
	}
	noToken := r.jiraToken == ""

	r.send("agents", "check", "start", "install level")
	raw, err := r.cmds().Run(ctx, uv, orch("check", "--level", "install", "--json")...)
	var rep struct {
		OK       bool     `json:"ok"`
		Problems []string `json:"problems"`
		Pending  []string `json:"pending"`
	}
	if jerr := decodeReport(raw, &rep); jerr != nil {
		cause := err
		if cause == nil {
			cause = fmt.Errorf("its report is not JSON: %w", jerr)
		}
		item("check", cause)
		return done()
	}
	for _, p := range rep.Pending {
		// The missing token has its own entry above; the check's would give other advice.
		if noToken && strings.Contains(p, secretJiraToken) {
			continue
		}
		r.pending = append(r.pending, "Orchestrator: "+p)
	}
	if !rep.OK || err != nil {
		problems := rep.Problems
		if len(problems) == 0 && err != nil {
			problems = []string{err.Error()}
		}
		for _, p := range problems {
			item("check", fmt.Errorf("%s", p))
		}
		return done()
	}
	out.Counts["pending"] = len(rep.Pending)
	if len(failures) == 0 {
		r.send("agents", "check", "ok", "install level")
	}
	return done()
}

// orchestratorLaterPending says how to finish an Orchestrator that was installed without being
// synced: the commands, ready to paste.
func orchestratorLaterPending(dir string) string {
	if dir == "" {
		return `Orchestrator: not synced yet, and its files are missing: run install.sh again, then "umbra setup" and set it up now`
	}
	return "Orchestrator: installed, not synced. Sync it with: uv sync --frozen --directory '" + strings.ReplaceAll(dir, "'", `'\''`) +
		"'. Then set its secrets: umbra orchestrator secrets set JIRA_EMAIL, and umbra orchestrator secrets set JIRA_TOKEN"
}

// uvBin is the uv to run: the one on the PATH, else the one mise installed in its shims, which a
// first run's PATH does not have yet. "" when there is none.
func (r *stageRun) uvBin() string {
	if r.cmds().LookPath("uv") {
		return "uv"
	}
	if r.env.HomeDir != "" {
		shim := filepath.Join(r.env.HomeDir, ".local", "share", "mise", "shims", "uv")
		if fi, err := os.Stat(shim); err == nil && !fi.IsDir() {
			return shim
		}
	}
	return ""
}

// decodeReport reads the check's JSON object out of output that may hold uv's warnings before or
// after it (the runner's output is stdout and stderr together): the first line starting with "{"
// that begins an object that decodes.
func decodeReport(raw string, v any) error {
	for i := 0; i < len(raw); {
		if raw[i] == '{' && (i == 0 || raw[i-1] == '\n') {
			if err := json.NewDecoder(strings.NewReader(raw[i:])).Decode(v); err == nil {
				return nil
			}
		}
		j := strings.IndexByte(raw[i:], '\n')
		if j < 0 {
			break
		}
		i += j + 1
	}
	return errors.New("no JSON object in its output")
}
