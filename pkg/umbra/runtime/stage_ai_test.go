package runtime

import (
	"context"
	"errors"
	"time"

	"github.com/robert-rocker/umbra/internal/deploy"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// aiEngine is setupEngine with an AI directory, and the https client the sources are fetched with.
func aiEngine(t *testing.T, r *flakyRunner, client *http.Client) (*engine, string, string) {
	t.Helper()
	eng, state := setupEngine(t, r)
	e := eng.(*engine)
	aiDir := filepath.Join(t.TempDir(), "ai")
	e.opts.AIDir = aiDir
	e.mdHTTP = client
	return e, state, aiDir
}

func withAI(tools []string, md ...umbra.MDSource) umbra.SetupManifest {
	m := minimal()
	m.AI = umbra.SetupAI{Tools: tools, MDSources: md}
	return m
}

func umbraAICalls(calls []string) []string {
	var out []string
	for _, c := range calls {
		if strings.HasPrefix(c, "python3 ") {
			out = append(out, c)
		}
	}
	return out
}

func TestAIStageCallsUmbraAIWithTheSourcesAndAgents(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.URL.Path != "/rules/team.md" {
			http.NotFound(w, req)
			return
		}
		_, _ = w.Write([]byte("# team\n"))
	}))
	defer srv.Close()
	r := &flakyRunner{}
	e, state, aiDir := aiEngine(t, r, srv.Client())
	home := filepath.Join(filepath.Dir(state), "home")
	local := filepath.Join(home, "mine.md")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(local, []byte("# mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m := withAI([]string{"claude", "opencode"},
		umbra.MDSource{Source: "~/mine.md", Agent: "claude"},
		umbra.MDSource{Source: srv.URL + "/rules/team.md", Agent: "opencode"})
	rep, err := e.Setup(m, umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	if st := stageStatus(rep)[umbra.StageAI]; st != umbra.StageOK {
		t.Fatalf("ai stage = %q, want ok", st)
	}
	calls := umbraAICalls(r.calls)
	if len(calls) != 1 {
		t.Fatalf("umbra_ai calls = %v", calls)
	}
	f := strings.Fields(calls[0])
	if !slices.Equal(f[:6], []string{"python3", "-I", filepath.Join(aiDir, "tools", "umbra_ai.py"), "setup", "--agents", "claude,opencode"}) || !slices.Contains(f, "--yes") {
		t.Fatalf("command = %q", calls[0])
	}
	var md []string
	for i, a := range f {
		if a == "--md" {
			md = append(md, f[i+1])
		}
	}
	if len(md) != 2 || md[0] != "claude="+local {
		t.Fatalf("--md arguments = %v", md)
	}
	fetched, ok := strings.CutPrefix(md[1], "opencode=")
	if !ok || filepath.Dir(fetched) != filepath.Join(state, "setup", "md") || !strings.HasSuffix(fetched, "-team.md") {
		t.Fatalf("fetched source = %q", md[1])
	}
	if b, _ := os.ReadFile(fetched); string(b) != "# team\n" {
		t.Fatalf("fetched file = %q", b)
	}
}

func TestAIStageRecordsTheToolsItSetUp(t *testing.T) {
	r := &flakyRunner{}
	e, state, _ := aiEngine(t, r, nil)
	if _, err := e.Setup(withAI([]string{"claude", "copilot"}), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil); err != nil {
		t.Fatal(err)
	}
	a, err := readApplied(state)
	if err != nil || !slices.Equal(a.AITools, []string{"claude", "copilot"}) {
		t.Fatalf("applied = %+v, %v", a, err)
	}
}

func TestAIStagePrivateSourcesWait(t *testing.T) {
	r := &flakyRunner{}
	e, _, _ := aiEngine(t, r, nil)
	m := withAI([]string{"claude"}, umbra.MDSource{Source: "gist:abc", Agent: "claude"})
	rep, err := e.Setup(m, umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	calls := umbraAICalls(r.calls)
	if len(calls) != 1 || strings.Contains(calls[0], "--md") || strings.Contains(calls[0], "gist") {
		t.Fatalf("umbra_ai calls = %v", calls)
	}
	if !slices.ContainsFunc(rep.Pending, func(p string) bool { return strings.Contains(p, "gist:abc") }) {
		t.Fatalf("pending = %v, want one naming gist:abc", rep.Pending)
	}
}

func TestAIStageSkippedWithoutAITools(t *testing.T) {
	r := &flakyRunner{}
	e, _, _ := aiEngine(t, r, nil)
	rep, err := e.Setup(withAI([]string{}), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	if st := stageStatus(rep)[umbra.StageAI]; st != umbra.StageSkipped {
		t.Fatalf("ai stage = %q, want skipped", st)
	}
	if got := umbraAICalls(r.calls); len(got) != 0 {
		t.Fatalf("umbra_ai ran: %v", got)
	}
	for _, c := range r.calls {
		if strings.Contains(c, "python") {
			t.Fatalf("python was installed without AI tools: %q", c)
		}
	}
}

func TestAIStageUsesUVInsteadOfOSPython(t *testing.T) {
	r := &flakyRunner{}
	e, _, _ := aiEngine(t, r, nil)
	if _, err := e.Setup(withAI([]string{"claude"}), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil); err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(r.calls, func(c string) bool { return strings.Contains(c, "apt-get install") && strings.Contains(c, "python3") }) {
		t.Fatalf("OS python3 must not be installed (ADR 0067): %v", r.calls)
	}
	if !slices.ContainsFunc(r.calls, func(c string) bool { return strings.Contains(c, "mise") && strings.Contains(c, "uv") }) {
		t.Fatalf("uv was not planned/installed for AI tool: %v", r.calls)
	}
}

func TestAIStageFailuresAreItemsNotFatal(t *testing.T) {
	srv := httptest.NewTLSServer(http.NotFoundHandler())
	defer srv.Close()
	r := &flakyRunner{}
	e, _, _ := aiEngine(t, r, srv.Client())
	m := withAI([]string{"claude"},
		umbra.MDSource{Source: "~/nothing-here.md", Agent: "claude"},
		umbra.MDSource{Source: srv.URL + "/gone.md", Agent: "claude"})
	rep, err := e.Setup(m, umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err == nil || rep.OK {
		t.Fatalf("want a failed report, got %+v, %v", rep, err)
	}
	var fails []string
	for _, s := range rep.Stages {
		if s.Name == umbra.StageAI {
			fails = s.Failures
		}
	}
	if len(fails) != 2 || !strings.Contains(fails[0], "nothing-here.md") || !strings.Contains(fails[1], srv.URL+"/gone.md") {
		t.Fatalf("failures = %v", fails)
	}
	if st := stageStatus(rep)[umbra.StageAI]; st != umbra.StagePartial {
		t.Fatalf("ai stage = %q, want partial", st)
	}
}

func TestAIStageFailsWithoutTheAIDirectory(t *testing.T) {
	r := &flakyRunner{}
	e, _, _ := aiEngine(t, r, nil)
	e.opts.AIDir = ""
	rep, err := e.Setup(withAI([]string{"claude"}), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err == nil {
		t.Fatal("want an error for the failed stage")
	}
	if st := stageStatus(rep)[umbra.StageAI]; st != umbra.StageFailed {
		t.Fatalf("ai stage = %q, want failed", st)
	}
	if st := stageStatus(rep)[umbra.StageConfig]; st != umbra.StageOK {
		t.Fatalf("config = %q: a failed ai stage must not stop the run before it", st)
	}
}

func TestAIStageRefusesARedirectToHTTP(t *testing.T) {
	plain := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte("# x\n")) }))
	defer plain.Close()
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		http.Redirect(w, req, plain.URL+"/x.md", http.StatusFound)
	}))
	defer srv.Close()
	r := &flakyRunner{}
	e, _, _ := aiEngine(t, r, srv.Client())
	m := withAI([]string{"claude"}, umbra.MDSource{Source: srv.URL + "/go.md", Agent: "claude"})
	rep, err := e.Setup(m, umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err == nil {
		t.Fatalf("want a failure, got %+v", rep)
	}
	for _, s := range rep.Stages {
		if s.Name == umbra.StageAI && (len(s.Failures) != 1 || !strings.Contains(s.Failures[0], srv.URL+"/go.md") || !strings.Contains(s.Failures[0], "https")) {
			t.Fatalf("failures = %v", s.Failures)
		}
	}
}

// modeRunner reads the Mode file when umbra_ai.py runs, and can fail that run.
type modeRunner struct {
	flakyRunner
	state, modeSeen string
	fail            string
}

func (m *modeRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	if name == "python3" {
		b, _ := os.ReadFile(filepath.Join(m.state, "mode"))
		m.modeSeen = string(b)
		if m.fail != "" {
			return "", errors.New("python3 failed: exit status 1 (" + m.fail + ")")
		}
	}
	return m.flakyRunner.Run(ctx, name, args...)
}

func TestAIStageWritesTheResolvedModeBeforeUmbraAI(t *testing.T) {
	r := &modeRunner{}
	eng, state := setupEngine(t, &r.flakyRunner)
	e := eng.(*engine)
	e.runner = r
	e.opts.AIDir = t.TempDir()
	r.state = state
	if _, err := e.Setup(withAI([]string{"claude"}), umbra.SetupOptions{Mode: umbra.ModeWork}, nil); err != nil {
		t.Fatal(err)
	}
	if r.modeSeen != "work\n" {
		t.Fatalf("Mode file when umbra_ai ran = %q, want work", r.modeSeen)
	}
}

func TestAIStageLeavesARecordedModeAlone(t *testing.T) {
	r := &modeRunner{}
	eng, state := setupEngine(t, &r.flakyRunner)
	e := eng.(*engine)
	e.runner = r
	e.opts.AIDir = t.TempDir()
	r.state = state
	if err := deploy.WriteMode(state, umbra.ModePersonal); err != nil {
		t.Fatal(err)
	}
	old := time.Now().Add(-time.Hour).Truncate(time.Second)
	if err := os.Chtimes(filepath.Join(state, "mode"), old, old); err != nil {
		t.Fatal(err)
	}
	if _, err := e.Setup(withAI([]string{"claude"}), umbra.SetupOptions{}, nil); err != nil {
		t.Fatal(err)
	}
	st, err := os.Stat(filepath.Join(state, "mode"))
	if err != nil || !st.ModTime().Equal(old) || r.modeSeen != "personal\n" {
		t.Fatalf("mode file touched or wrong: %v, %v, seen %q", st, err, r.modeSeen)
	}
}

func TestAIStageFailureOfUmbraAIIsOnePerAgentWithTheTail(t *testing.T) {
	r := &modeRunner{fail: "um ai: boom from stderr"}
	eng, state := setupEngine(t, &r.flakyRunner)
	e := eng.(*engine)
	e.runner = r
	e.opts.AIDir = t.TempDir()
	r.state = state
	rep, err := e.Setup(withAI([]string{"claude", "opencode"}), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err == nil {
		t.Fatal("want a failed run")
	}
	for _, s := range rep.Stages {
		if s.Name != umbra.StageAI {
			continue
		}
		if s.Status != umbra.StagePartial || len(s.Failures) != 2 ||
			!strings.HasPrefix(s.Failures[0], "claude: ") || !strings.HasPrefix(s.Failures[1], "opencode: ") ||
			!strings.Contains(s.Failures[0], "boom from stderr") {
			t.Fatalf("ai stage = %+v", s)
		}
	}
	if a, _ := readApplied(state); len(a.AITools) != 0 {
		t.Fatalf("AITools = %v recorded for a failed run", a.AITools)
	}
}
