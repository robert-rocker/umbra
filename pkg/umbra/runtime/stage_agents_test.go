package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// agentsRunner answers the Orchestrator's check with a canned JSON and records what `secrets set`
// was fed on stdin.
type agentsRunner struct {
	flakyRunner
	check     string // stdout of `check`
	checkErr  error
	setErr    error
	stdins    map[string]string // the command line -> its stdin
	setOutput string
	noUV      bool // LookPath("uv") is false: only mise's shim has it
}

func (a *agentsRunner) LookPath(c string) bool { return !(a.noUV && c == "uv") }

func (a *agentsRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	cmd := name + " " + strings.Join(args, " ")
	if strings.Contains(cmd, "umbra-orchestrator check") {
		a.calls = append(a.calls, cmd)
		return a.check, a.checkErr
	}
	return a.flakyRunner.Run(ctx, name, args...)
}

func (a *agentsRunner) RunInput(_ context.Context, stdin, name string, args ...string) (string, error) {
	cmd := name + " " + strings.Join(args, " ")
	a.calls = append(a.calls, cmd)
	if a.stdins == nil {
		a.stdins = map[string]string{}
	}
	a.stdins[cmd] = stdin
	if a.setErr != nil {
		return a.setOutput, a.setErr
	}
	return "", nil
}

func agentsEngine(t *testing.T, r *agentsRunner) (*engine, string) {
	t.Helper()
	tmp := t.TempDir()
	probe := ubuntu
	probe.user = true
	probe.env = map[string]string{"USER": "robert"}
	e := newTestEngine(t, probe, r, tmp, filepath.Join(tmp, "state")).(*engine)
	aiDir := filepath.Join(tmp, "ai")
	e.opts.AIDir = aiDir
	return e, aiDir
}

func withOrchestrator() umbra.SetupManifest {
	m := minimal()
	m.Agents.Orchestrator = true
	return m
}

func orchCalls(calls []string) []string {
	var out []string
	for _, c := range calls {
		if strings.HasPrefix(c, "uv ") {
			out = append(out, c)
		}
	}
	return out
}

func stageOf(rep umbra.SetupReport, n umbra.StageName) (umbra.StageResult, bool) {
	for _, s := range rep.Stages {
		if s.Name == n {
			return s, true
		}
	}
	return umbra.StageResult{}, false
}

func TestAgentsStageSyncsThenChecksAtInstallLevel(t *testing.T) {
	r := &agentsRunner{check: `{"ok": true, "problems": [], "pending": ["/h/orchestrator.toml not found: start from the example", "/h/secrets.env can be read by others: chmod 600 /h/secrets.env"]}`}
	e, aiDir := agentsEngine(t, r)
	rep, err := e.Setup(withOrchestrator(), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	if st := stageStatus(rep)[umbra.StageAgents]; st != umbra.StageOK {
		t.Fatalf("agents stage = %q, want ok", st)
	}
	want := []string{
		"uv sync --quiet --frozen --directory " + aiDir,
		"uv run --quiet --frozen --directory " + aiDir + " --package umbra-orchestrator umbra-orchestrator check --level install --json",
	}
	if got := orchCalls(r.calls); !slices.Equal(got, want) {
		t.Fatalf("uv calls = %q, want %q", got, want)
	}
	for _, p := range []string{"orchestrator.toml not found", "can be read by others"} {
		if !slices.ContainsFunc(rep.Pending, func(s string) bool { return strings.Contains(s, p) }) {
			t.Fatalf("pending = %v, want one naming %q", rep.Pending, p)
		}
	}
}

func TestAgentsStageSendsTheTokenOnStdin(t *testing.T) {
	const token, email = "s3cr3t-tok-9f2", "me@example.com"
	r := &agentsRunner{check: `{"ok": true, "problems": [], "pending": []}`}
	e, aiDir := agentsEngine(t, r)
	var events []umbra.Event
	rep, err := e.Setup(withOrchestrator(), umbra.SetupOptions{Mode: umbra.ModePersonal,
		Secrets: umbra.SetupSecrets{JiraToken: token, JiraEmail: email}},
		func(ev umbra.Event) { events = append(events, ev) })
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	base := "uv run --quiet --frozen --directory " + aiDir + " --package umbra-orchestrator umbra-orchestrator secrets set "
	if got := r.stdins[base+"JIRA_TOKEN"]; got != token+"\n" {
		t.Fatalf("JIRA_TOKEN stdin = %q", got)
	}
	if got := r.stdins[base+"JIRA_EMAIL"]; got != email+"\n" {
		t.Fatalf("JIRA_EMAIL stdin = %q", got)
	}
	// With a token there is nothing to add later.
	if slices.ContainsFunc(rep.Pending, func(s string) bool { return strings.Contains(s, "JIRA token") }) {
		t.Fatalf("pending = %v", rep.Pending)
	}
	assertNoSecret(t, token, r.calls, events, rep.Pending)
}

func TestAgentsStageSecretsSetFailureIsAnItemFailure(t *testing.T) {
	const token = "s3cr3t-tok-9f2"
	r := &agentsRunner{check: `{"ok": true, "problems": [], "pending": []}`,
		setErr: errors.New("uv run secrets set JIRA_TOKEN: exit status 1 (boom)")}
	e, _ := agentsEngine(t, r)
	var events []umbra.Event
	rep, err := e.Setup(withOrchestrator(), umbra.SetupOptions{Mode: umbra.ModePersonal,
		Secrets: umbra.SetupSecrets{JiraToken: token}}, func(ev umbra.Event) { events = append(events, ev) })
	if err == nil {
		t.Fatalf("want the run to report the failed stage, got %+v", rep)
	}
	s, ok := stageOf(rep, umbra.StageAgents)
	if !ok || s.Status != umbra.StageFailed || len(s.Failures) == 0 {
		t.Fatalf("agents stage = %+v", s)
	}
	if _, ok := stageOf(rep, umbra.StageAI); !ok {
		t.Fatalf("stages = %+v", rep.Stages)
	}
	var texts []string
	texts = append(texts, s.Failures...)
	assertNoSecret(t, token, r.calls, events, append(texts, err.Error()))
}

func TestAgentsStageFailingCheckIsAnItemFailure(t *testing.T) {
	r := &agentsRunner{check: `{"ok": false, "problems": ["this environment has no Mode: run umbra mode set"], "pending": []}`,
		checkErr: errors.New("exit status 1")}
	e, _ := agentsEngine(t, r)
	rep, _ := e.Setup(withOrchestrator(), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	s, ok := stageOf(rep, umbra.StageAgents)
	if !ok || s.Status != umbra.StageFailed || !strings.Contains(strings.Join(s.Failures, "\n"), "no Mode") {
		t.Fatalf("agents stage = %+v", s)
	}
}

func TestAgentsStagePendingWithoutToken(t *testing.T) {
	r := &agentsRunner{check: `{"ok": true, "problems": [], "pending": ["/h/secrets.env not found: write JIRA_TOKEN=... there, then chmod 600 it"]}`}
	e, _ := agentsEngine(t, r)
	rep, err := e.Setup(withOrchestrator(), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	want := `Orchestrator: add the JIRA token later with "umbra orchestrator secrets set JIRA_TOKEN"`
	if !slices.Contains(rep.Pending, want) {
		t.Fatalf("pending = %q, want %q", rep.Pending, want)
	}
	// The check's own entry about the missing token would give other advice for the same thing.
	if n := slices.IndexFunc(rep.Pending, func(s string) bool { return strings.Contains(s, "write JIRA_TOKEN=") }); n >= 0 {
		t.Fatalf("pending = %q has a second entry about the token", rep.Pending)
	}
	for _, c := range r.calls {
		if strings.Contains(c, "secrets set") {
			t.Fatalf("ran %q without a token", c)
		}
	}
}

func TestAgentsStageLaterLeavesTheCommands(t *testing.T) {
	r := &agentsRunner{}
	e, aiDir := agentsEngine(t, r)
	m := withOrchestrator()
	m.Agents.Later = true
	rep, err := e.Setup(m, umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	if st := stageStatus(rep)[umbra.StageAgents]; st != umbra.StageSkipped || len(orchCalls(r.calls)) != 0 {
		t.Fatalf("agents stage = %q, uv calls = %v, want nothing run", st, orchCalls(r.calls))
	}
	i := slices.IndexFunc(rep.Pending, func(s string) bool { return strings.HasPrefix(s, "Orchestrator: installed, not synced") })
	if i < 0 {
		t.Fatalf("pending = %q", rep.Pending)
	}
	for _, want := range []string{"uv sync --frozen --directory '" + aiDir + "'", "umbra orchestrator secrets set JIRA_EMAIL", "umbra orchestrator secrets set JIRA_TOKEN"} {
		if !strings.Contains(rep.Pending[i], want) {
			t.Errorf("pending %q lacks %q", rep.Pending[i], want)
		}
	}
}

func TestAgentsStageSkippedWithoutOrchestrator(t *testing.T) {
	r := &agentsRunner{}
	e, _ := agentsEngine(t, r)
	rep, err := e.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	if st := stageStatus(rep)[umbra.StageAgents]; st != umbra.StageSkipped {
		t.Fatalf("agents stage = %q, want skipped", st)
	}
	if len(orchCalls(r.calls)) != 0 {
		t.Fatalf("uv calls = %v", orchCalls(r.calls))
	}
}

// assertNoSecret fails when the secret appears in a command line, an event or any text.
func assertNoSecret(t *testing.T, secret string, calls []string, events []umbra.Event, texts []string) {
	t.Helper()
	for _, c := range calls {
		if strings.Contains(c, secret) {
			t.Errorf("secret in command line %q", c)
		}
	}
	for _, ev := range events {
		if strings.Contains(ev.Message, secret) || strings.Contains(ev.ActionID, secret) {
			t.Errorf("secret in event %+v", ev)
		}
	}
	for _, s := range texts {
		if strings.Contains(s, secret) {
			t.Errorf("secret in %q", s)
		}
	}
}

func TestAgentsStageFindsUVInMisesShims(t *testing.T) {
	r := &agentsRunner{check: `{"ok": true, "problems": [], "pending": []}`, noUV: true}
	e, aiDir := agentsEngine(t, r)
	shim := filepath.Join(e.opts.HomeDir, ".local", "share", "mise", "shims", "uv")
	if err := os.MkdirAll(filepath.Dir(shim), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(shim, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	rep, err := e.Setup(withOrchestrator(), umbra.SetupOptions{Mode: umbra.ModePersonal,
		Secrets: umbra.SetupSecrets{JiraToken: "tok"}}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	n := 0
	for _, c := range r.calls {
		if strings.Contains(c, "--directory "+aiDir) {
			n++
			if !strings.HasPrefix(c, shim+" ") {
				t.Errorf("call %q does not use the shim %s", c, shim)
			}
		}
	}
	if n != 3 {
		t.Fatalf("uv calls = %d, calls = %v", n, r.calls)
	}
}

func TestAgentsStageWithoutAnyUVFails(t *testing.T) {
	r := &agentsRunner{noUV: true}
	e, _ := agentsEngine(t, r)
	rep, _ := e.Setup(withOrchestrator(), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if s, _ := stageOf(rep, umbra.StageAgents); s.Status != umbra.StageFailed {
		t.Fatalf("agents stage = %+v", s)
	}
}

func TestAgentsStageRefusesMultiLineSecrets(t *testing.T) {
	r := &agentsRunner{check: `{"ok": true, "problems": [], "pending": []}`}
	e, _ := agentsEngine(t, r)
	var events []umbra.Event
	rep, _ := e.Setup(withOrchestrator(), umbra.SetupOptions{Mode: umbra.ModePersonal,
		Secrets: umbra.SetupSecrets{JiraToken: "line1-secret\nline2", JiraEmail: "a@b.c\r"}},
		func(ev umbra.Event) { events = append(events, ev) })
	s, _ := stageOf(rep, umbra.StageAgents)
	all := strings.Join(append([]string{}, s.Failures...), "\n")
	if s.Status != umbra.StageFailed || !strings.Contains(all, "JIRA_TOKEN") || !strings.Contains(all, "JIRA_EMAIL") {
		t.Fatalf("agents stage = %+v", s)
	}
	for _, c := range r.calls {
		if strings.Contains(c, "secrets set") {
			t.Fatalf("ran %q for a multi-line value", c)
		}
	}
	assertNoSecret(t, "line1-secret", r.calls, events, s.Failures)
	assertNoSecret(t, "line2", r.calls, events, s.Failures)
}

func TestAgentsStageParsesACheckWithAWarningBeforeIt(t *testing.T) {
	r := &agentsRunner{check: "warning: `VIRTUAL_ENV=/x` does not match the project environment\n{\n  \"ok\": true,\n  \"problems\": [],\n  \"pending\": [\"p1\"]\n}\nwarning: trailing\n"}
	e, _ := agentsEngine(t, r)
	rep, err := e.Setup(withOrchestrator(), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	if st := stageStatus(rep)[umbra.StageAgents]; st != umbra.StageOK {
		t.Fatalf("agents stage = %q", st)
	}
	if !slices.Contains(rep.Pending, "Orchestrator: p1") {
		t.Fatalf("pending = %v", rep.Pending)
	}
}
