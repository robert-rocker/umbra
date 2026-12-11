package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// loginRunner answers commands by their command line: an error for the ones in fail, an output
// for the ones in out. gh signs in when signIn is set.
type loginRunner struct {
	flakyRunner
	fail map[string]string // command line -> the error text
	out  map[string]string
	// noise is stderr: Run (combined output) has it after the output, RunStdout does not.
	noise string
}

func (l *loginRunner) RunStdout(ctx context.Context, name string, args ...string) (string, error) {
	cmd := name + " " + strings.Join(args, " ")
	if _, ok := l.fail[cmd]; ok {
		return l.Run(ctx, name, args...)
	}
	if out, ok := l.out[cmd]; ok {
		l.calls = append(l.calls, cmd)
		return out, nil
	}
	return l.flakyRunner.Run(ctx, name, args...)
}

func (l *loginRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	cmd := name + " " + strings.Join(args, " ")
	if msg, ok := l.fail[cmd]; ok {
		l.calls = append(l.calls, cmd)
		return l.out[cmd], errors.New(msg)
	}
	if out, ok := l.out[cmd]; ok {
		l.calls = append(l.calls, cmd)
		return out + l.noise, nil
	}
	return l.flakyRunner.Run(ctx, name, args...)
}

const ghStatus = "gh auth status"

func withLogins(ids []string, md ...umbra.MDSource) umbra.SetupManifest {
	m := minimal()
	m.Logins = ids
	m.AI = umbra.SetupAI{Tools: []string{"claude", "opencode", "copilot"}, MDSources: md}
	return m
}

func loginEngine(t *testing.T, r *loginRunner) (*engine, string) {
	t.Helper()
	e, state, _ := aiEngine(t, &r.flakyRunner, nil)
	e.runner = r
	return e, state
}

func countCalls(calls []string, cmd string) int {
	n := 0
	for _, c := range calls {
		if c == cmd {
			n++
		}
	}
	return n
}

func TestLoginsUnattendedArePending(t *testing.T) {
	r := &loginRunner{fail: map[string]string{ghStatus: "exit status 1"}}
	e, _ := loginEngine(t, r)
	rep, err := e.Setup(withLogins([]string{"gh", "claude"}), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	for _, want := range []string{"log in: gh auth login --web --git-protocol https", "log in: claude auth login"} {
		if !slices.Contains(rep.Pending, want) {
			t.Errorf("pending lacks %q: %q", want, rep.Pending)
		}
	}
	if st, _ := stageOf(rep, umbra.StageLogins); st.Status != umbra.StageOK || st.Timed {
		t.Fatalf("logins stage = %+v, want ok and untimed", st)
	}
	for _, c := range r.calls {
		if strings.Contains(c, "auth login") {
			t.Fatalf("an interactive login ran without a callback: %q", c)
		}
	}
}

func TestLoginsCallTheCallbackInOrderAndSkipSignedIn(t *testing.T) {
	r := &loginRunner{}
	e, _ := loginEngine(t, r)
	var steps []umbra.LoginStep
	opts := umbra.SetupOptions{Mode: umbra.ModePersonal, Login: func(s umbra.LoginStep) error {
		steps = append(steps, s)
		if s.ID == "copilot" {
			return errors.New("closed the window")
		}
		return nil
	}}
	// gh auth status succeeds: gh is signed in, so only copilot and claude are asked, in order.
	rep, err := e.Setup(withLogins([]string{"copilot", "gh", "claude"}), opts, nil)
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	var ids []string
	for _, s := range steps {
		ids = append(ids, s.ID)
	}
	if !slices.Equal(ids, []string{"copilot", "claude"}) {
		t.Fatalf("asked %v, want [copilot claude]", ids)
	}
	if !slices.Equal(steps[1].Command, []string{"claude", "auth", "login"}) {
		t.Fatalf("claude step = %+v", steps[1])
	}
	// A login that failed is a pending line, never a failure.
	if !slices.ContainsFunc(rep.Pending, func(p string) bool { return strings.Contains(p, "copilot") && strings.Contains(p, "closed the window") }) {
		t.Fatalf("pending = %q", rep.Pending)
	}
	if slices.ContainsFunc(rep.Pending, func(p string) bool { return strings.Contains(p, "claude") }) {
		t.Fatalf("claude logged in but is pending: %q", rep.Pending)
	}
}

func TestLoginsRefuseAnUnknownIDBeforeAnyStage(t *testing.T) {
	r := &loginRunner{}
	e, _ := loginEngine(t, r)
	rep, err := e.Setup(withLogins([]string{"svn"}), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err == nil || !strings.Contains(err.Error(), "logins") || !strings.Contains(err.Error(), "svn") {
		t.Fatalf("err = %v, want one naming logins and svn", err)
	}
	if len(rep.Stages) != 0 || len(r.calls) != 0 {
		t.Fatalf("ran %v / %v", rep.Stages, r.calls)
	}
	// A catalog tool without a login command is not a login either.
	if _, err := e.Setup(withLogins([]string{"fd"}), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil); err == nil || !strings.Contains(err.Error(), "logins") {
		t.Fatalf("err = %v for a tool without login", err)
	}
}

// signingIn is a gh that is signed out until the callback signs it in.
func signingIn(r *loginRunner) func(umbra.LoginStep) error {
	return func(s umbra.LoginStep) error {
		if s.ID == "gh" {
			delete(r.fail, ghStatus)
		}
		return nil
	}
}

func privateSources() []umbra.MDSource {
	return []umbra.MDSource{
		{Source: "gist:abc123", Agent: "claude"},
		{Source: "repo:acme/rules/docs/team.md", Agent: "opencode"},
	}
}

const repoFetch = `gh api repos/acme/rules/contents/docs/team.md -H Accept: application/vnd.github.raw`

func TestPrivateSourcesFetchedAfterGhLogin(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("file modes and symlinks: not on Windows")
	}
	r := &loginRunner{
		noise: "STDERR-NOISE\n",
		fail:  map[string]string{ghStatus: "exit status 1"},
		out: map[string]string{
			"gh api gists/abc123 --jq .files[].content": "# SECRET-GIST-BODY\n",
			repoFetch: "# SECRET-REPO-BODY\n",
		},
	}
	e, state := loginEngine(t, r)
	var events []umbra.Event
	opts := umbra.SetupOptions{Mode: umbra.ModePersonal, Login: signingIn(r)}
	rep, err := e.Setup(withLogins([]string{"gh"}, privateSources()...), opts, func(ev umbra.Event) { events = append(events, ev) })
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	if len(rep.Pending) != 0 {
		t.Fatalf("pending = %q, want none", rep.Pending)
	}
	// The ai stage left them alone: no --md for them, no failure.
	if st, _ := stageOf(rep, umbra.StageAI); st.Status != umbra.StageOK {
		t.Fatalf("ai stage = %+v", st)
	}
	for _, c := range umbraAICalls(r.calls) {
		if strings.Contains(c, "--md") {
			t.Fatalf("the ai stage merged a private source: %q", c)
		}
	}
	// Each source was fetched after gh was signed in, then merged through umbra_ai.py md.
	gist := slices.Index(r.calls, "gh api gists/abc123 --jq .files[].content")
	repo := slices.Index(r.calls, repoFetch)
	if gist < 0 || repo < 0 {
		t.Fatalf("not fetched: %v", r.calls)
	}
	var md []string
	for _, c := range umbraAICalls(r.calls) {
		if strings.Contains(c, " md ") {
			md = append(md, c)
		}
	}
	if len(md) != 2 {
		t.Fatalf("md calls = %v", md)
	}
	for i, agent := range []string{"claude", "opencode"} {
		f := strings.Fields(md[i])
		if len(f) != 6 || f[1] != "-I" || !strings.HasSuffix(f[2], filepath.Join("tools", "umbra_ai.py")) || f[3] != "md" || f[4] != agent {
			t.Fatalf("md call %d = %q", i, md[i])
		}
		file := f[5]
		if !strings.HasPrefix(file, filepath.Join(state, "setup", "md")+string(filepath.Separator)) {
			t.Fatalf("file %s is outside the state dir", file)
		}
		st, err := os.Stat(file)
		if err != nil || st.Mode().Perm() != 0o600 {
			t.Fatalf("file %s: %v %v, want mode 0600", file, st, err)
		}
		body, _ := os.ReadFile(file)
		want := []string{"# SECRET-GIST-BODY\n", "# SECRET-REPO-BODY\n"}[i]
		if string(body) != want || strings.Contains(string(body), "STDERR-NOISE") {
			t.Fatalf("file body = %q", body)
		}
		if slices.Index(r.calls, md[i]) < []int{gist, repo}[i] {
			t.Fatalf("%s merged before it was fetched", agent)
		}
	}
	// Content never reaches an event or the report.
	raw, _ := json.Marshal(struct {
		E []umbra.Event
		R umbra.SetupReport
	}{events, rep})
	if strings.Contains(string(raw), "SECRET-") {
		t.Fatalf("fetched content leaked: %s", raw)
	}
}

func TestPrivateSourcesPendingWhenGhNotSignedIn(t *testing.T) {
	r := &loginRunner{fail: map[string]string{ghStatus: "exit status 1"}}
	e, _ := loginEngine(t, r)
	// No callback: gh stays signed out.
	rep, err := e.Setup(withLogins([]string{"gh"}, privateSources()...), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	for _, src := range []string{"gist:abc123", "repo:acme/rules/docs/team.md"} {
		if !slices.ContainsFunc(rep.Pending, func(p string) bool { return strings.HasPrefix(p, src) }) {
			t.Errorf("pending lacks %s: %q", src, rep.Pending)
		}
	}
	for _, c := range r.calls {
		if strings.HasPrefix(c, "gh gist") || strings.HasPrefix(c, "gh api") || strings.Contains(c, " md ") {
			t.Fatalf("fetched without gh: %q", c)
		}
	}
}

func TestPrivateSourceFailuresArePendingAndNeverLeakContent(t *testing.T) {
	r := &loginRunner{
		fail: map[string]string{"gh api gists/abc123 --jq .files[].content": "exit status 1: SECRET-ERR-TEXT"},
		out:  map[string]string{"gh api gists/abc123 --jq .files[].content": "SECRET-PARTIAL", repoFetch: "# ok\n"},
	}
	e, _ := loginEngine(t, r)
	var events []umbra.Event
	rep, err := e.Setup(withLogins(nil, privateSources()...), umbra.SetupOptions{Mode: umbra.ModePersonal}, func(ev umbra.Event) { events = append(events, ev) })
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	// gh is signed in (gh auth status succeeds): the gist failed, the repo source merged.
	if len(rep.Pending) != 1 || !strings.HasPrefix(rep.Pending[0], "gist:abc123") {
		t.Fatalf("pending = %q", rep.Pending)
	}
	raw, _ := json.Marshal(struct {
		E []umbra.Event
		R umbra.SetupReport
	}{events, rep})
	if strings.Contains(string(raw), "SECRET-") {
		t.Fatalf("content or error text leaked: %s", raw)
	}
	if countCalls(r.calls, "gh api gists/abc123 --jq .files[].content") != 1 || !slices.ContainsFunc(r.calls, func(c string) bool { return strings.Contains(c, " md opencode ") }) {
		t.Fatalf("calls = %v", r.calls)
	}
}

func TestPrivateSourceMergeFailureIsPending(t *testing.T) {
	r := &loginRunner{out: map[string]string{"gh api gists/abc123 --jq .files[].content": "# x\n"}}
	e, _ := loginEngine(t, r)
	r.fail = map[string]string{}
	// umbra_ai.py md fails for the claude merge.
	failing := &mdFailRunner{loginRunner: r}
	e.runner = failing
	rep, err := e.Setup(withLogins(nil, umbra.MDSource{Source: "gist:abc123", Agent: "claude"}), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	if len(rep.Pending) != 1 || !strings.HasPrefix(rep.Pending[0], "gist:abc123") || strings.Contains(rep.Pending[0], "SECRET") {
		t.Fatalf("pending = %q", rep.Pending)
	}
}

type mdFailRunner struct{ *loginRunner }

func (m *mdFailRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	if name == "python3" && slices.Contains(args, "md") {
		return "SECRET-MD-OUTPUT", errors.New("exit status 1")
	}
	return m.loginRunner.Run(ctx, name, args...)
}

func TestMalformedPrivateSourcesArePending(t *testing.T) {
	r := &loginRunner{}
	e, _ := loginEngine(t, r)
	rep, err := e.Setup(withLogins(nil,
		umbra.MDSource{Source: "gist:-x --raw", Agent: "claude"},
		umbra.MDSource{Source: "repo:acme/rules/../../etc", Agent: "claude"},
		umbra.MDSource{Source: "repo:acme", Agent: "claude"}), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil || !rep.OK || len(rep.Pending) != 3 {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	for _, c := range r.calls {
		if strings.HasPrefix(c, "gh ") {
			t.Fatalf("ran %q for a malformed source", c)
		}
	}
}

func TestReportStageAttachesDoctorAndCountsWhatWasNotOK(t *testing.T) {
	r := &loginRunner{}
	e, _ := loginEngine(t, r)
	rep, err := e.Setup(withLogins(nil), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	if rep.Doctor == nil || rep.Doctor.Mode != umbra.ModePersonal || len(rep.Doctor.Checks) == 0 {
		t.Fatalf("doctor = %+v", rep.Doctor)
	}
	st, ok := stageOf(rep, umbra.StageReport)
	if !ok || st.Status != umbra.StageOK || st.Timed || len(st.Counts) != 0 {
		t.Fatalf("report stage = %+v", st)
	}

	// With a failing tool the report stage counts it.
	r2 := &loginRunner{}
	r2.failOnce = map[string]bool{"fd": true}
	e2, _ := loginEngine(t, r2)
	rep, err = e2.Setup(withLogins(nil), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err == nil || rep.OK {
		t.Fatalf("want a failed tool: %+v, %v", rep, err)
	}
	st, _ = stageOf(rep, umbra.StageReport)
	if st.Status != umbra.StageOK || st.Counts[string(umbra.StageTools)] < 1 || rep.Doctor == nil {
		t.Fatalf("report stage = %+v, doctor %v", st, rep.Doctor)
	}
	if _, has := st.Counts[string(umbra.StageConfig)]; has {
		t.Fatalf("config was ok but is counted: %v", st.Counts)
	}
}

func TestDryRunRunsNoLoginCommands(t *testing.T) {
	r := &loginRunner{}
	e, _ := loginEngine(t, r)
	called := false
	opts := umbra.SetupOptions{Mode: umbra.ModePersonal, DryRun: true, Login: func(umbra.LoginStep) error { called = true; return nil }}
	if _, err := e.Setup(withLogins([]string{"gh"}, privateSources()...), opts, nil); err != nil {
		t.Fatal(err)
	}
	if called || slices.ContainsFunc(r.calls, func(c string) bool { return strings.HasPrefix(c, "gh ") }) {
		t.Fatalf("dry run ran logins: %v", r.calls)
	}
}

func TestRepoSourcesRefuseGhPlaceholders(t *testing.T) {
	r := &loginRunner{}
	e, _ := loginEngine(t, r)
	rep, err := e.Setup(withLogins(nil, umbra.MDSource{Source: "repo:acme/rules/{owner}/x.md", Agent: "claude"}), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil || len(rep.Pending) != 1 {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	for _, c := range r.calls {
		if strings.HasPrefix(c, "gh ") {
			t.Fatalf("ran %q", c)
		}
	}
}

func TestLoginsOfToolsThisRunDoesNotInstallArePending(t *testing.T) {
	r := &loginRunner{}
	e, _ := loginEngine(t, r)
	asked := false
	m := minimal()
	m.Logins = []string{"claude", "gh"} // minimal has no claude
	rep, err := e.Setup(m, umbra.SetupOptions{Mode: umbra.ModePersonal, Login: func(s umbra.LoginStep) error { asked = s.ID == "claude" || asked; return nil }}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	if asked || !slices.Contains(rep.Pending, "claude: not part of this setup's tools, log in after installing it") {
		t.Fatalf("asked %v, pending %q", asked, rep.Pending)
	}
}

func TestStoppedRunsListPrivateSourcesAsPending(t *testing.T) {
	r := &loginRunner{}
	e, _ := loginEngine(t, r)
	rep, err := e.Setup(withLogins([]string{"gh"}, privateSources()...), umbra.SetupOptions{Mode: umbra.ModePersonal, Until: umbra.StageAgents}, nil)
	if err != nil {
		t.Fatal(err)
	}
	for _, src := range []string{"gist:abc123", "repo:acme/rules/docs/team.md"} {
		want := src + `: fetched after "gh" sign-in; run umbra setup again`
		if !slices.Contains(rep.Pending, want) {
			t.Errorf("pending lacks %q: %q", want, rep.Pending)
		}
	}
}

func TestMDFileNamesAreShort(t *testing.T) {
	long := "repo:acme/rules/" + strings.Repeat("deep/", 80) + "team.md"
	n := mdFileName(long)
	if len(n) > 100 || strings.Contains(n, "/") || strings.HasSuffix(n, ".md.md") || !strings.HasSuffix(n, ".md") {
		t.Fatalf("name = %q", n)
	}
	if mdFileName(long) != n || mdFileName(long+"x") == n {
		t.Fatal("name is not a stable function of the source")
	}
}

func TestMDFileNamesHaveOneMDSuffix(t *testing.T) {
	for _, src := range []string{"repo:acme/rules/docs/team.md", "gist:abc123", "repo:acme/rules/docs/readme"} {
		n := mdFileName(src)
		if !strings.HasSuffix(n, ".md") || strings.HasSuffix(n, ".md.md") || strings.Count(n, ".md") != 1 {
			t.Errorf("%s -> %q", src, n)
		}
	}
}

func TestDirectWriteDoesNotFollowASymlink(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("file modes and symlinks: not on Windows")
	}
	dir := t.TempDir()
	run := &stageRun{env: umbra.Environment{StateDir: dir}, runner: &noopRunner{}}
	target := filepath.Join(dir, "setup", "md", mdFileName("gist:abc123"))
	victim := filepath.Join(dir, "victim")
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(victim, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, target); err != nil {
		t.Fatal(err)
	}
	file, err := run.writePrivateMD(context.Background(), "gist:abc123", "body")
	if err != nil || file != target {
		t.Fatalf("write: %q, %v", file, err)
	}
	if v, _ := os.ReadFile(victim); string(v) != "keep" {
		t.Fatalf("the symlink was followed: victim = %q", v)
	}
	st, err := os.Lstat(target)
	if err != nil || !st.Mode().IsRegular() || st.Mode().Perm() != 0o600 {
		t.Fatalf("target: %v %v", st, err)
	}
}

func TestWrappedLoginKeepsTheTerminalAndBrowserEnvironment(t *testing.T) {
	parent := []string{
		"TERM=xterm-256color", "COLORTERM=truecolor", "LANG=en_US.UTF-8", "LC_ALL=C", "LC_TIME=de_DE", "BROWSER=firefox",
		"DISPLAY=:0", "NO_PROXY=localhost", "HTTPS_PROXY=http://proxy.example:3128", "http_proxy=http://user:pass@proxy.example:3128",
		"SSL_CERT_FILE=/etc/ca.pem", "WSL_INTEROP=/run/WSL/1_interop",
		"PATH=/root/bin", "HOME=/root", "USER=root", "LOGNAME=root", "GH_TOKEN=ghp_x", "GITHUB_TOKEN=y", "SSH_AUTH_SOCK=/s",
		"XDG_RUNTIME_DIR=/run/user/0", "DBUS_SESSION_BUS_ADDRESS=x", "MY_API_KEY=k", "LC_SECRET=z", "LANGUAGE=",
	}
	u := userRunner{r: &noopRunner{}, user: "robert", home: "/home/tester", environ: func() []string { return parent }}
	got := strings.Join(u.wrap("gh", []string{"auth", "login"}), " ")
	const head = "runuser -u robert -- env -i HOME=/home/tester USER=robert PATH=/home/tester/.local/bin:/home/tester/.local/share/mise/shims:/usr/local/bin:/usr/bin:/bin "
	if !strings.HasPrefix(got, head) || !strings.HasSuffix(got, " gh auth login") {
		t.Fatalf("wrapped = %s", got)
	}
	for _, want := range []string{"TERM=xterm-256color", "COLORTERM=truecolor", "LANG=en_US.UTF-8", "LC_ALL=C", "LC_TIME=de_DE", "BROWSER=firefox",
		"DISPLAY=:0", "NO_PROXY=localhost", "HTTPS_PROXY=http://proxy.example:3128", "SSL_CERT_FILE=/etc/ca.pem", "WSL_INTEROP=/run/WSL/1_interop"} {
		if !strings.Contains(got, " "+want+" ") {
			t.Errorf("lacks %s: %s", want, got)
		}
	}
	for _, bad := range []string{"user:pass", "http_proxy", "/root/bin", "HOME=/root", "USER=root", "LOGNAME", "GH_TOKEN", "GITHUB_TOKEN", "SSH_AUTH_SOCK",
		"XDG_RUNTIME_DIR", "DBUS_", "API_KEY", "LC_SECRET", "LANGUAGE", "WAYLAND", "WSLENV", "NODE_EXTRA"} {
		if strings.Contains(got, bad) {
			t.Errorf("has %s: %s", bad, got)
		}
	}
	// The runner's own commands stay clean.
	rr := &noopRunner{}
	_, _ = userRunner{r: rr, user: "robert", home: "/home/tester", environ: func() []string { return parent }}.Run(context.Background(), "gh", "auth", "status")
	if want := "runuser -u robert -- env -i HOME=/home/tester USER=robert PATH=/home/tester/.local/bin:/home/tester/.local/share/mise/shims:/usr/local/bin:/usr/bin:/bin gh auth status"; len(rr.calls) != 1 || rr.calls[0] != want {
		t.Fatalf("Run argv = %v", rr.calls)
	}
}
