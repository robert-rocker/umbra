package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/pkg/umbra/runtime"
)

// fakeRunner records commands and fails the ones in fail.
type fakeRunner struct {
	calls []string
	fail  map[string]bool
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) (string, error) {
	cmd := name + " " + strings.Join(args, " ")
	f.calls = append(f.calls, cmd)
	if f.fail[cmd] || f.fail[miseTool(cmd)] {
		return "", errors.New("network unreachable")
	}
	return "", nil
}

// miseTool is the tool a command installs, locked (`mise install --locked <name>`, ADR 0060) or
// not (`mise use --global <pkg>`); "" for any other command.
func miseTool(cmd string) string {
	for _, prefix := range []string{"mise install --locked ", "mise use --global "} {
		if p, ok := strings.CutPrefix(cmd, prefix); ok {
			return p
		}
	}
	return ""
}
func (f *fakeRunner) LookPath(string) bool { return true }

// setupFactory runs setup as a user (not root) on Ubuntu.
func setupFactory(r *fakeRunner) engineFactory { return setupFactoryAs(r, false) }

func setupFactoryAs(r *fakeRunner, root bool) engineFactory {
	p := testProbe{goos: "linux", goarch: "amd64", nonRoot: !root,
		files: map[string]string{"/etc/os-release": "ID=ubuntu\n"},
		bins:  map[string]bool{"apt-get": true, "git": true, "mise": true}}
	return func(opts runtime.Options) (umbra.Engine, error) {
		opts.Probe = p
		opts.Runner = r
		return runtime.NewEngine(opts)
	}
}

func setupArgs(t *testing.T, manifest string, extra ...string) []string {
	t.Helper()
	dir := t.TempDir()
	args := []string{"setup", "--home-dir", filepath.Join(dir, "home"), "--state-dir", filepath.Join(dir, "state")}
	if manifest != "" {
		p := filepath.Join(dir, "manifest.json")
		if err := os.WriteFile(p, []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
		args = append(args, "--manifest", p)
	}
	return append(args, extra...)
}

func TestSetupWithoutManifestExplains(t *testing.T) {
	stubTUI(t, false, "")
	var out, errBuf bytes.Buffer
	rc := run(setupArgs(t, "", "--mode", "personal"), &out, &errBuf, setupFactory(&fakeRunner{}))
	if rc != 2 || !strings.Contains(errBuf.String(), "no manifest at") {
		t.Fatalf("rc=%d stderr=%s", rc, errBuf.String())
	}
}

func TestSetupJSONPrintsTheReport(t *testing.T) {
	var out, errBuf bytes.Buffer
	rc := run(setupArgs(t, `{"version":1,"profile":"minimal","shell":{"name":"bash"}}`, "--mode", "personal", "--json"), &out, &errBuf, setupFactory(&fakeRunner{}))
	if rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errBuf.String())
	}
	var rep umbra.SetupReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil {
		t.Fatalf("invalid json: %v\n%s", err, out.String())
	}
	if len(rep.Stages) != 10 || !rep.OK || rep.Mode != umbra.ModePersonal {
		t.Fatalf("report = %+v", rep)
	}
}

func TestSetupExitCodeFollowsReport(t *testing.T) {
	r := &fakeRunner{fail: map[string]bool{"fd": true}}
	var out, errBuf bytes.Buffer
	rc := run(setupArgs(t, `{"version":1,"profile":"minimal","shell":{"name":"bash"}}`, "--mode", "personal"), &out, &errBuf, setupFactory(r))
	if rc != 1 {
		t.Fatalf("rc=%d, want 1; stdout=%s stderr=%s", rc, out.String(), errBuf.String())
	}
	for _, want := range []string{"tools", "partial", "fd: ", "config", "ok"} {
		if !strings.Contains(out.String(), want) {
			t.Fatalf("stdout lacks %q:\n%s", want, out.String())
		}
	}
	// --json still prints the report, and exits 1 too.
	out.Reset()
	r.fail = map[string]bool{"fd": true}
	if rc := run(setupArgs(t, `{"version":1,"profile":"minimal","shell":{"name":"bash"}}`, "--mode", "personal", "--json"), &out, &errBuf, setupFactory(r)); rc != 1 {
		t.Fatalf("--json rc=%d", rc)
	}
	var rep umbra.SetupReport
	if err := json.Unmarshal(out.Bytes(), &rep); err != nil || rep.OK {
		t.Fatalf("--json report: %v %+v", err, rep)
	}
}

func TestSetupBadManifestIsAUsageError(t *testing.T) {
	var out, errBuf bytes.Buffer
	rc := run(setupArgs(t, `{"version":1,"profle":"full"}`, "--mode", "personal"), &out, &errBuf, setupFactory(&fakeRunner{}))
	if rc != 2 || !strings.Contains(errBuf.String(), "profle") {
		t.Fatalf("rc=%d stderr=%s", rc, errBuf.String())
	}
}

func TestSetupWithoutModeFails(t *testing.T) {
	r := &fakeRunner{}
	var out, errBuf bytes.Buffer
	rc := run(setupArgs(t, `{"version":1}`), &out, &errBuf, setupFactory(r))
	if rc != 1 || !strings.Contains(errBuf.String(), "no Mode") || len(r.calls) != 0 {
		t.Fatalf("rc=%d stderr=%s calls=%v", rc, errBuf.String(), r.calls)
	}
}

// captureEngine records the options Setup got and returns an empty, OK report.
type captureEngine struct {
	umbra.Engine
	opts *umbra.SetupOptions
}

func (c captureEngine) Setup(m umbra.SetupManifest, opts umbra.SetupOptions, emit umbra.EventHandler) (umbra.SetupReport, error) {
	*c.opts = opts
	if emit != nil {
		emit(umbra.Event{Phase: "tools", Status: "ok", Message: "fd"})
	}
	return umbra.SetupReport{Mode: umbra.ModePersonal, Manifest: m, OK: true, Stages: []umbra.StageResult{{Name: umbra.StageDetect, Status: umbra.StageOK}}}, nil
}

func captureFactory(got *umbra.SetupOptions) engineFactory {
	inner := setupFactory(&fakeRunner{})
	return func(opts runtime.Options) (umbra.Engine, error) {
		eng, err := inner(opts)
		return captureEngine{Engine: eng, opts: got}, err
	}
}

func TestPasswordStdinStripsCRLFAndRefusesEmpty(t *testing.T) {
	for _, in := range []string{"pw-XYZ\r\n", "pw-XYZ\n", "pw-XYZ", "pw-XYZ\nsecond line\n"} {
		var got umbra.SetupOptions
		withStdin(t, in)
		var out, errBuf bytes.Buffer
		rc := run(setupArgs(t, `{"version":2}`, "--mode", "personal", "--password-stdin"), &out, &errBuf, captureFactory(&got))
		if rc != 0 || got.Secrets.UserPassword != "pw-XYZ" {
			t.Fatalf("%q: rc=%d password=%q stderr=%s", in, rc, got.Secrets.UserPassword, errBuf.String())
		}
		if strings.Contains(out.String()+errBuf.String(), "pw-XYZ") {
			t.Fatalf("%q: the password was printed", in)
		}
	}
	for _, in := range []string{"", "\n", "\r\n"} {
		var got umbra.SetupOptions
		withStdin(t, in)
		var out, errBuf bytes.Buffer
		if rc := run(setupArgs(t, `{"version":2}`, "--mode", "personal", "--password-stdin"), &out, &errBuf, captureFactory(&got)); rc != 2 {
			t.Fatalf("%q: rc=%d, want 2", in, rc)
		}
	}
	// --secrets-stdin and --password-stdin share stdin: not both.
	withStdin(t, "pw\n")
	var out, errBuf bytes.Buffer
	if rc := run(setupArgs(t, `{"version":2}`, "--mode", "personal", "--password-stdin", "--secrets-stdin"), &out, &errBuf, captureFactory(new(umbra.SetupOptions))); rc != 2 {
		t.Fatalf("both: rc=%d", rc)
	}
}

func TestSecretsStdinUntilAndEvents(t *testing.T) {
	var got umbra.SetupOptions
	withStdin(t, `{"jira_token":"tok-1","jira_email":"r@example.com"}`+"\n")
	var out, errBuf bytes.Buffer
	rc := run(setupArgs(t, `{"version":2}`, "--mode", "personal", "--secrets-stdin", "--events", "--until", "agents"), &out, &errBuf, captureFactory(&got))
	if rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errBuf.String())
	}
	if got.Secrets.JiraToken != "tok-1" || got.Secrets.JiraEmail != "r@example.com" || got.Until != umbra.StageAgents || !got.Events {
		t.Fatalf("opts = %+v", got)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("stdout = %q", out.String())
	}
	var ev struct{ Event *umbra.Event }
	var rep struct{ Report *umbra.SetupReport }
	if json.Unmarshal([]byte(lines[0]), &ev) != nil || ev.Event == nil || ev.Event.Message != "fd" {
		t.Fatalf("event line = %s", lines[0])
	}
	if json.Unmarshal([]byte(lines[1]), &rep) != nil || rep.Report == nil || !rep.Report.OK {
		t.Fatalf("report line = %s", lines[1])
	}
	if strings.Contains(out.String(), "tok-1") {
		t.Fatal("the token was printed")
	}

	for _, bad := range [][]string{{"--until", "nope"}, {"--events", "--json"}} {
		var out, errBuf bytes.Buffer
		if rc := run(setupArgs(t, `{"version":2}`, append([]string{"--mode", "personal"}, bad...)...), &out, &errBuf, captureFactory(new(umbra.SetupOptions))); rc != 2 {
			t.Fatalf("%v: rc=%d", bad, rc)
		}
	}
	withStdin(t, "not json\n")
	if rc := run(setupArgs(t, `{"version":2}`, "--mode", "personal", "--secrets-stdin"), &out, &errBuf, captureFactory(new(umbra.SetupOptions))); rc != 2 {
		t.Fatalf("bad secrets: rc=%d", rc)
	}
}

func TestSetupAsRootWithoutUserExits2(t *testing.T) {
	r := &fakeRunner{}
	f := setupFactoryAs(r, true)
	root := func(opts runtime.Options) (umbra.Engine, error) {
		opts.Root = t.TempDir()
		return f(opts)
	}
	var out, errBuf bytes.Buffer
	args := setupArgs(t, `{"version":2}`, "--mode", "personal")
	// The error names the manifest the run read, whatever its name.
	i := slices.Index(args, "--manifest") + 1
	path := filepath.Join(filepath.Dir(args[i]), "robert-setup.json")
	if err := os.Rename(args[i], path); err != nil {
		t.Fatal(err)
	}
	args[i] = path
	rc := run(args, &out, &errBuf, root)
	if rc != 2 || !strings.Contains(errBuf.String(), "umbra setup: "+path+": user: running as root needs user.name") || len(r.calls) != 0 {
		t.Fatalf("rc=%d stderr=%s calls=%v", rc, errBuf.String(), r.calls)
	}
}

func TestSetupDryRunPrintsThePlan(t *testing.T) {
	var out, errBuf bytes.Buffer
	r := &fakeRunner{}
	rc := run(setupArgs(t, `{"version":2,"profile":"minimal","shell":{"name":"bash"}}`, "--mode", "personal", "--dry-run"), &out, &errBuf, setupFactory(r))
	if rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errBuf.String())
	}
	if !strings.Contains(out.String(), "tools: + ripgrep") || !strings.Contains(out.String(), "config: + ") {
		t.Fatalf("output has no plan lines:\n%s", out.String())
	}
}

func TestPrintSetupReportShowsPending(t *testing.T) {
	rep := umbra.SetupReport{
		Mode:    umbra.ModePersonal,
		Pending: []string{"log in: claude auth login", "gist:abc123: needs gh signed in"},
		Doctor: &umbra.DoctorReport{Mode: umbra.ModePersonal, Checks: []umbra.CheckResult{
			{Name: "git", Status: umbra.CheckPass, Message: "found"},
			{Name: "mise", Status: umbra.CheckWarn, Message: "not on PATH", Hint: "open a new shell"},
		}},
	}
	var out bytes.Buffer
	printSetupReport(&out, rep, false)
	for _, want := range []string{"Still to do", "- log in: claude auth login", "- gist:abc123: needs gh signed in",
		"Doctor (personal Mode): 1 pass, 1 warn, 0 fail", "WARN  mise", "hint: open a new shell"} {
		if !strings.Contains(out.String(), want) {
			t.Errorf("output lacks %q:\n%s", want, out.String())
		}
	}
	if strings.Contains(out.String(), "found") {
		t.Errorf("a passing check is listed:\n%s", out.String())
	}

	out.Reset()
	printSetupReport(&out, umbra.SetupReport{Mode: umbra.ModePersonal, OK: true}, false)
	if strings.Contains(out.String(), "Still to do") || strings.Contains(out.String(), "Doctor") {
		t.Errorf("empty sections printed:\n%s", out.String())
	}
}

// stubTUI replaces the terminal check, the PATH lookup, the binary's path and the exec; it
// returns the argv handed to the TUI (nil while it was not run).
func stubTUI(t *testing.T, tty bool, tui string) *[]string {
	t.Helper()
	oldTTY, oldLook, oldExe, oldExec := ttyAvailable, lookPath, executable, execProgram
	t.Cleanup(func() { ttyAvailable, lookPath, executable, execProgram = oldTTY, oldLook, oldExe, oldExec })
	ttyAvailable = func() bool { return tty }
	executable = func() (string, error) { return "/nowhere/umbra", nil }
	lookPath = func(name string) (string, error) {
		if tui != "" && name == tuiName() {
			return tui, nil
		}
		return "", exec.ErrNotFound
	}
	var got []string
	execProgram = func(path string, argv []string) (int, error) {
		if path != tui {
			t.Fatalf("exec %s, want %s", path, tui)
		}
		got = argv
		return 7, nil
	}
	return &got
}

func TestSetupOpensTheTUIWithATTY(t *testing.T) {
	argv := stubTUI(t, true, "/usr/bin/umbra-tui")
	withStdin(t, "pw-SECRET\n")
	var out, errBuf bytes.Buffer
	dir := t.TempDir()
	rc := run([]string{"setup", "--resume", "--dry-run", "--until", "config", "--mode", "work", "--home-dir", dir, "--state-dir", dir}, &out, &errBuf, setupFactory(&fakeRunner{}))
	if rc != 7 {
		t.Fatalf("rc=%d (the TUI's exit code is 7); stderr=%s", rc, errBuf.String())
	}
	want := []string{"umbra-tui", "setup", "--resume", "--dry-run", "--until", "config", "--mode", "work", "--home-dir", dir, "--state-dir", dir}
	if !slices.Equal(*argv, want) {
		t.Fatalf("argv = %v, want %v", *argv, want)
	}
	if strings.Contains(strings.Join(*argv, " "), "pw-SECRET") {
		t.Fatal("a secret reached argv")
	}
}

func TestSetupStaysUnattendedWithManifestFlag(t *testing.T) {
	for _, extra := range [][]string{{"--json"}, {"--events"}, {"--password-stdin"}, {}} {
		argv := stubTUI(t, true, "/usr/bin/umbra-tui")
		withStdin(t, "pw\n")
		var out, errBuf bytes.Buffer
		args := setupArgs(t, `{"version":2,"profile":"minimal","shell":{"name":"bash"}}`, "--mode", "personal")
		args = append(args, extra...) // --manifest is already in args
		rc := run(args, &out, &errBuf, setupFactory(&fakeRunner{}))
		if *argv != nil || rc == 7 {
			t.Fatalf("%v: the TUI ran (rc=%d)", extra, rc)
		}
		if rc != 0 {
			t.Fatalf("%v: rc=%d stderr=%s", extra, rc, errBuf.String())
		}
	}
}

func TestSetupWithoutTTYOrManifestSaysWhatsMissing(t *testing.T) {
	for _, c := range []struct {
		tty bool
		tui string
	}{{false, "/usr/bin/umbra-tui"}, {true, ""}, {false, ""}} {
		argv := stubTUI(t, c.tty, c.tui)
		var out, errBuf bytes.Buffer
		rc := run(setupArgs(t, "", "--mode", "personal"), &out, &errBuf, setupFactory(&fakeRunner{}))
		msg := errBuf.String()
		if rc != 2 || *argv != nil || !strings.Contains(msg, "--manifest") || !strings.Contains(msg, "umbra-tui") {
			t.Fatalf("%+v: rc=%d stderr=%s", c, rc, msg)
		}
	}
}

func TestOpenTUIFindsTheBinaryNextToUmbraThenOnPath(t *testing.T) {
	dir := t.TempDir()
	real := filepath.Join(dir, "real")
	if err := os.Mkdir(real, 0o755); err != nil {
		t.Fatal(err)
	}
	name := "umbra-tui"
	if goruntime.GOOS == "windows" {
		name += ".exe"
	}
	tui := filepath.Join(real, name)
	if err := os.WriteFile(tui, []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "umbra")
	if err := os.Symlink(filepath.Join(real, "umbra"), link); err != nil {
		t.Skip("no symlinks")
	}
	oldExe := executable
	t.Cleanup(func() { executable = oldExe })
	noPath := func(string) (string, error) { return "", exec.ErrNotFound }
	yes := func() bool { return true }

	// The binary is a symlink into the directory that holds umbra-tui.
	if err := os.WriteFile(filepath.Join(real, "umbra"), []byte("x"), 0o755); err != nil {
		t.Fatal(err)
	}
	executable = func() (string, error) { return link, nil }
	got, ok := openTUI(noPath, yes)
	want, _ := filepath.EvalSymlinks(tui)
	if !ok || got != want {
		t.Fatalf("next to the resolved binary: %q %v, want %q", got, ok, want)
	}
	if _, ok := openTUI(noPath, func() bool { return false }); ok {
		t.Fatal("opened without a terminal")
	}

	// Not next to it: PATH.
	executable = func() (string, error) { return "/nowhere/umbra", nil }
	if _, ok := openTUI(noPath, yes); ok {
		t.Fatal("found a binary that is nowhere")
	}
	got, ok = openTUI(func(n string) (string, error) { return "/opt/bin/" + n, nil }, yes)
	if !ok || got != "/opt/bin/"+tuiName() {
		t.Fatalf("on PATH: %q %v", got, ok)
	}
}

func TestOpenTUIIgnoresANonExecutableNextToUmbra(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("no mode bits")
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "umbra-tui"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	oldExe := executable
	t.Cleanup(func() { executable = oldExe })
	executable = func() (string, error) { return filepath.Join(dir, "umbra"), nil }
	got, ok := openTUI(func(n string) (string, error) { return "/opt/bin/" + n, nil }, func() bool { return true })
	if !ok || got != "/opt/bin/umbra-tui" {
		t.Fatalf("got %q %v, want the one on PATH", got, ok)
	}
	if err := os.Chmod(filepath.Join(dir, "umbra-tui"), 0o755); err != nil {
		t.Fatal(err)
	}
	got, _ = openTUI(func(n string) (string, error) { return "/opt/bin/" + n, nil }, func() bool { return true })
	want, _ := filepath.EvalSymlinks(filepath.Join(dir, "umbra-tui"))
	if gotReal, _ := filepath.EvalSymlinks(got); gotReal != want {
		t.Fatalf("got %q, want %q", got, want)
	}
}

func TestSetupEventsCarryTheStageEventsAndTextDoesNot(t *testing.T) {
	stubTUI(t, false, "")
	var out, errBuf bytes.Buffer
	rc := run(setupArgs(t, `{"version":2,"profile":"minimal","shell":{"name":"bash"}}`, "--mode", "personal", "--events"), &out, &errBuf, setupFactory(&fakeRunner{}))
	if rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errBuf.String())
	}
	var stageLines, reports int
	for _, l := range strings.Split(strings.TrimSpace(out.String()), "\n") {
		var line struct {
			Event  *umbra.Event
			Report *umbra.SetupReport
		}
		if err := json.Unmarshal([]byte(l), &line); err != nil || (line.Event == nil) == (line.Report == nil) {
			t.Fatalf("not an event or a report line: %s", l)
		}
		if line.Report != nil {
			reports++
		} else if line.Event.Phase == "stage" {
			stageLines++
		}
	}
	if stageLines < 20 || reports != 1 {
		t.Fatalf("stage events = %d, reports = %d", stageLines, reports)
	}
	out.Reset()
	if rc := run(setupArgs(t, `{"version":2,"profile":"minimal","shell":{"name":"bash"}}`, "--mode", "personal"), &out, &errBuf, setupFactory(&fakeRunner{})); rc != 0 {
		t.Fatalf("rc=%d", rc)
	}
	if strings.Contains(strings.ToLower(out.String()), " stage ") {
		t.Fatalf("text output shows stage events:\n%s", out.String())
	}
}

// The child a root run hands off to is marked with a hidden flag: it reaches the engine as
// SetupOptions.HandoffChild and appears neither in `umbra setup -h` nor in the completions.
func TestTheHiddenHandoffChildFlag(t *testing.T) {
	var got umbra.SetupOptions
	withStdin(t, `{"jira_token":"","jira_email":""}`+"\n")
	var out, errBuf bytes.Buffer
	rc := run(setupArgs(t, `{"version":2}`, "--mode", "personal", "--secrets-stdin", "--events", "--handoff-child"), &out, &errBuf, captureFactory(&got))
	if rc != 0 || !got.HandoffChild {
		t.Fatalf("rc=%d HandoffChild=%v stderr=%s", rc, got.HandoffChild, errBuf.String())
	}
	got = umbra.SetupOptions{}
	if rc := run(setupArgs(t, `{"version":2}`, "--mode", "personal"), &out, &errBuf, captureFactory(&got)); rc != 0 || got.HandoffChild {
		t.Fatalf("unmarked: rc=%d HandoffChild=%v", rc, got.HandoffChild)
	}
	var help bytes.Buffer
	run([]string{"setup", "-h"}, io.Discard, &help, captureFactory(new(umbra.SetupOptions)))
	if strings.Contains(help.String(), "handoff") || !strings.Contains(help.String(), "-secrets-stdin") {
		t.Fatalf("setup -h:\n%s", help.String())
	}
	if strings.Contains(zshCompletion()+fishCompletion(), "handoff") {
		t.Fatal("the completions offer --handoff-child")
	}
}

func TestSetupPassesThemeToTUI(t *testing.T) {
	argv := stubTUI(t, true, "/usr/bin/umbra-tui")
	var out, errBuf bytes.Buffer
	rc := run([]string{"setup", "--theme", "lux", "--mode", "work"}, &out, &errBuf, setupFactory(&fakeRunner{}))
	if rc != 7 {
		t.Fatalf("rc=%d; stderr=%s", rc, errBuf.String())
	}
	want := []string{"umbra-tui", "setup", "--mode", "work", "--theme", "lux"}
	if !slices.Equal(*argv, want) {
		t.Fatalf("argv = %v, want %v", *argv, want)
	}
}

func TestSetupThemeOverridesManifest(t *testing.T) {
	var got umbra.SetupManifest
	inner := setupFactory(&fakeRunner{})
	fac := func(opts runtime.Options) (umbra.Engine, error) {
		eng, err := inner(opts)
		return themeCapture{Engine: eng, m: &got}, err
	}
	var out, errBuf bytes.Buffer
	rc := run(setupArgs(t, `{"version":2,"profile":"minimal","theme":"void","shell":{"name":"bash"}}`, "--mode", "personal", "--theme", "lux"), &out, &errBuf, fac)
	if rc != 0 || got.Theme != umbra.ThemeLux {
		t.Fatalf("rc=%d theme=%q stderr=%s", rc, got.Theme, errBuf.String())
	}
}

type themeCapture struct {
	umbra.Engine
	m *umbra.SetupManifest
}

func (c themeCapture) Setup(m umbra.SetupManifest, _ umbra.SetupOptions, _ umbra.EventHandler) (umbra.SetupReport, error) {
	*c.m = m
	return umbra.SetupReport{Mode: umbra.ModePersonal, Manifest: m, OK: true, Stages: []umbra.StageResult{{Name: umbra.StageDetect, Status: umbra.StageOK}}}, nil
}

func TestSetupThemeInvalid(t *testing.T) {
	var out, errBuf bytes.Buffer
	rc := run([]string{"setup", "--theme", "neon"}, &out, &errBuf, setupFactory(&fakeRunner{}))
	if rc != 2 || !strings.Contains(errBuf.String(), "umbra setup: --theme: ") || !strings.Contains(errBuf.String(), "neon") {
		t.Fatalf("rc=%d stderr=%s", rc, errBuf.String())
	}
}
