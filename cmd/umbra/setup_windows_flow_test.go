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

	"github.com/robert-rocker/umbra/internal/winsys"
	"github.com/robert-rocker/umbra/internal/wsl"
	"github.com/robert-rocker/umbra/pkg/umbra"
	"github.com/robert-rocker/umbra/pkg/umbra/runtime"
)

// fakeWinEngine answers WindowsState and WindowsSetup and records the manifest it got.
type fakeWinEngine struct {
	umbra.Engine
	state    umbra.WindowsState
	report   umbra.WindowsReport
	got      *umbra.WindowsManifest
	setupRan *bool
}

func (f fakeWinEngine) WindowsState() (umbra.WindowsState, error) { return f.state, nil }

func (f fakeWinEngine) WindowsSetup(m umbra.WindowsManifest, _ umbra.EventHandler) (umbra.WindowsReport, error) {
	*f.got = m
	*f.setupRan = true
	return f.report, nil
}

// fetchPrefix is how every handoff script starts: the distro made ready, install.sh fetched.
var fetchPrefix = strings.ReplaceAll(bootstrapSh, "\n", " ") + " quiet curl -fsSL " + installURL + " -o $f; rm -f $log; "

// winCall is one recorded wsl.exe run: its argv and what it read on stdin.
type winCall struct {
	name  string
	args  []string
	stdin string
}

// winRig is the faked Windows host of one test.
type winRig struct {
	tuiArgv  []string
	calls    []winCall
	wslCalls []winCall
	wslFn    func(name string, args ...string) (string, error)
	manifest umbra.WindowsManifest
	setupRan bool
	eng      fakeWinEngine
}

type fakeWSLRunner struct{ r *winRig }

func (f fakeWSLRunner) Run(_ context.Context, name string, args ...string) (string, error) {
	f.r.wslCalls = append(f.r.wslCalls, winCall{name: name, args: args})
	if f.r.wslFn != nil {
		return f.r.wslFn(name, args...)
	}
	return "", nil
}

func (fakeWSLRunner) LookPath(string) bool { return true }

func (r *winRig) factory() engineFactory {
	r.eng.got, r.eng.setupRan = &r.manifest, &r.setupRan
	return func(runtime.Options) (umbra.Engine, error) { return r.eng, nil }
}

// stubWindows makes the host Windows: tty is the terminal check, tuiRC the TUI's exit code,
// linuxRC what the handoff (the last wsl.exe run) exits with, env the Windows environment and
// version umbra.exe's version.
func stubWindows(t *testing.T, tty bool, tuiRC, linuxRC int, env map[string]string, version string) *winRig {
	t.Helper()
	r := &winRig{}
	oldWin, oldTTY, oldLook, oldExe, oldExec, oldWinExec, oldWSLRunner, oldEnv, oldVer := isWindows, ttyAvailable, lookPath, executable, execProgram, winExec, wslRunner, getenv, Version
	t.Cleanup(func() {
		isWindows, ttyAvailable, lookPath, executable, execProgram, winExec, wslRunner, getenv, Version = oldWin, oldTTY, oldLook, oldExe, oldExec, oldWinExec, oldWSLRunner, oldEnv, oldVer
	})
	wslRunner = fakeWSLRunner{r: r}
	isWindows = func() bool { return true }
	ttyAvailable = func() bool { return tty }
	executable = func() (string, error) { return "/nowhere/umbra.exe", nil }
	lookPath = func(name string) (string, error) {
		if strings.HasPrefix(name, "umbra-tui") {
			return `C:\umbra\umbra-tui.exe`, nil
		}
		return "", exec.ErrNotFound
	}
	execProgram = func(path string, argv []string) (int, error) {
		r.tuiArgv = argv
		return tuiRC, nil
	}
	winExec = func(name string, args []string, in io.Reader, _, _ io.Writer) (int, error) {
		c := winCall{name: name, args: args}
		if in != nil {
			b, _ := io.ReadAll(in)
			c.stdin = string(b)
		}
		r.calls = append(r.calls, c)
		if strings.HasPrefix(args[len(args)-1], "cat > ") {
			return 0, nil
		}
		return linuxRC, nil
	}
	getenv = func(k string) string { return env[k] }
	Version = version
	return r
}

const installURL = "https://raw.githubusercontent.com/robert-rocker/umbra/main/install.sh"

func noDoubleQuote(t *testing.T, calls []winCall) {
	t.Helper()
	for _, c := range calls {
		for _, a := range c.args {
			if strings.Contains(a, `"`) {
				t.Fatalf("a wsl.exe argument holds a double quote: %q", a)
			}
		}
	}
}

func TestWindowsSetupOpensTUIThenHandsOff(t *testing.T) {
	r := stubWindows(t, true, 0, 0, nil, "v2.1.0")
	r.eng.state = umbra.WindowsState{WSLEnabled: true, Theme: umbra.ThemeVoid, Distro: "Ubuntu-24.04", Ready: true}
	var out, errBuf bytes.Buffer
	if rc := run([]string{"setup"}, &out, &errBuf, r.factory()); rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errBuf.String())
	}
	if !slices.Equal(r.tuiArgv, []string{"umbra-tui", "setup"}) {
		t.Fatalf("TUI argv = %v", r.tuiArgv)
	}
	if r.setupRan {
		t.Fatal("WindowsSetup ran: the TUI does the Windows phases")
	}
	script := fetchPrefix + "UMBRA_VERSION='v2.1.0' UMBRA_FROM_WINDOWS='1' UMBRA_DISTRO_NAME='Ubuntu-24.04' bash $f setup --theme 'void'"
	if len(r.calls) != 1 || r.calls[0].name != "wsl.exe" || !slices.Equal(r.calls[0].args, wsl.HandoffArgs("Ubuntu-24.04", script)) {
		t.Fatalf("wsl.exe calls = %+v", r.calls)
	}

	// --resume reaches the TUI.
	r = stubWindows(t, true, 0, 0, nil, "v2.1.0")
	r.eng.state = umbra.WindowsState{Distro: "Ubuntu-24.04", Ready: true}
	if rc := run([]string{"setup", "--resume"}, &out, &errBuf, r.factory()); rc != 0 || !slices.Equal(r.tuiArgv, []string{"umbra-tui", "setup", "--resume"}) {
		t.Fatalf("rc=%d TUI argv = %v", rc, r.tuiArgv)
	}

	// --theme reaches the TUI, which preselects it; --no-terminal does not: the TUI asks.
	r = stubWindows(t, true, 0, 0, nil, "v2.1.0")
	r.eng.state = umbra.WindowsState{Distro: "Ubuntu-24.04", Theme: umbra.ThemeLux, Ready: true}
	if rc := run([]string{"setup", "--theme", "lux", "--no-terminal"}, &out, &errBuf, r.factory()); rc != 0 ||
		!slices.Equal(r.tuiArgv, []string{"umbra-tui", "setup", "--theme", "lux"}) {
		t.Fatalf("rc=%d TUI argv = %v", rc, r.tuiArgv)
	}

	// The TUI exited 0 but the Windows phases are not done: no handoff.
	r = stubWindows(t, true, 0, 0, nil, "v2.1.0")
	r.eng.state = umbra.WindowsState{Distro: "Ubuntu-24.04"}
	errBuf.Reset()
	if rc := run([]string{"setup"}, &out, &errBuf, r.factory()); rc != 1 || len(r.calls) != 0 ||
		!strings.Contains(errBuf.String(), "umbra setup: Windows setup did not finish") {
		t.Fatalf("rc=%d calls=%v stderr=%s", rc, r.calls, errBuf.String())
	}

	// Another TUI exit code is passed on.
	r = stubWindows(t, true, 4, 0, nil, "v2.1.0")
	if rc := run([]string{"setup"}, &out, &errBuf, r.factory()); rc != 4 || len(r.calls) != 0 {
		t.Fatalf("rc=%d calls=%v", rc, r.calls)
	}
}

func TestTUIRestartPendingExitsZeroWithMessage(t *testing.T) {
	r := stubWindows(t, true, 10, 0, nil, "v2.1.0")
	var out, errBuf bytes.Buffer
	if rc := run([]string{"setup"}, &out, &errBuf, r.factory()); rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errBuf.String())
	}
	if out.String() != "Restart Windows; Umbra continues after you log in.\n" || len(r.calls) != 0 {
		t.Fatalf("stdout=%q calls=%v", out.String(), r.calls)
	}

	// Unattended, a pending restart prints the same line.
	r = stubWindows(t, false, 0, 0, nil, "v2.1.0")
	r.eng.report = umbra.WindowsReport{RestartNeeded: true}
	out.Reset()
	if rc := run([]string{"setup", "--distro", "ubuntu"}, &out, &errBuf, r.factory()); rc != 0 ||
		!strings.Contains(out.String(), "Restart Windows; Umbra continues after you log in.\n") || len(r.calls) != 0 {
		t.Fatalf("rc=%d stdout=%q calls=%v", rc, out.String(), r.calls)
	}

	// With --json: one object on stdout, the line on stderr.
	r = stubWindows(t, false, 0, 0, nil, "v2.1.0")
	r.eng.report = umbra.WindowsReport{RestartNeeded: true}
	out.Reset()
	errBuf.Reset()
	if rc := run([]string{"setup", "--distro", "ubuntu", "--json"}, &out, &errBuf, r.factory()); rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errBuf.String())
	}
	var got struct {
		Windows   umbra.WindowsReport `json:"windows"`
		LinuxExit *int                `json:"linux_exit"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || !got.Windows.RestartNeeded || got.LinuxExit != nil ||
		!strings.Contains(out.String(), `"linux_exit":null`) {
		t.Fatalf("stdout=%s err=%v", out.String(), err)
	}
	if !strings.Contains(errBuf.String(), "Restart Windows; Umbra continues after you log in.") {
		t.Fatalf("stderr=%s", errBuf.String())
	}
}

func TestUnattendedHandoffScript(t *testing.T) {
	env := map[string]string{"UMBRA_REPO": "me/fork", "UMBRA_RELEASE_URL": "file:///mnt/c/dist"}
	r := stubWindows(t, false, 0, 0, env, "v2.1.0")
	r.eng.report = umbra.WindowsReport{Distro: "FedoraLinux-42"}
	var out, errBuf bytes.Buffer
	if rc := run([]string{"setup", "--distro", "fedora", "--theme", "lux", "--no-terminal"}, &out, &errBuf, r.factory()); rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errBuf.String())
	}
	if r.manifest != (umbra.WindowsManifest{Family: "fedora", Theme: umbra.ThemeLux, Terminal: false}) || r.tuiArgv != nil {
		t.Fatalf("manifest = %+v, TUI argv = %v", r.manifest, r.tuiArgv)
	}
	script := fetchPrefix +
		"UMBRA_REPO='me/fork' UMBRA_RELEASE_URL='file:///mnt/c/dist' UMBRA_VERSION='v2.1.0' UMBRA_FROM_WINDOWS='1' UMBRA_DISTRO_NAME='FedoraLinux-42' bash $f setup --theme 'lux'"
	if len(r.calls) != 1 || !slices.Equal(r.calls[0].args, wsl.HandoffArgs("FedoraLinux-42", script)) {
		t.Fatalf("wsl.exe calls = %+v\nwant script %s", r.calls, script)
	}
	noDoubleQuote(t, r.calls)

	// A TTY with --distro is unattended too; the defaults: theme umbra, the terminal on.
	r = stubWindows(t, true, 0, 0, nil, "v2.1.0")
	r.eng.report = umbra.WindowsReport{Distro: "Ubuntu-24.04"}
	if rc := run([]string{"setup", "--distro", "ubuntu"}, &out, &errBuf, r.factory()); rc != 0 || r.tuiArgv != nil ||
		r.manifest != (umbra.WindowsManifest{Family: "ubuntu", Theme: umbra.ThemeUmbra, Terminal: true}) ||
		!strings.HasSuffix(r.calls[0].args[len(r.calls[0].args)-1], " UMBRA_FROM_WINDOWS='1' UMBRA_DISTRO_NAME='Ubuntu-24.04' bash $f setup --theme 'umbra'") {
		t.Fatalf("rc=%d manifest=%+v calls=%v", rc, r.manifest, r.calls)
	}

	// --resume without --distro uses the saved answers (an empty Family).
	r = stubWindows(t, false, 0, 0, nil, "v2.1.0")
	r.eng.report = umbra.WindowsReport{Distro: "Ubuntu-24.04"}
	if rc := run([]string{"setup", "--resume"}, &out, &errBuf, r.factory()); rc != 0 || !r.setupRan || r.manifest.Family != "" {
		t.Fatalf("rc=%d ran=%v manifest=%+v", rc, r.setupRan, r.manifest)
	}

	// No terminal, no --distro, nothing to resume: a usage error.
	r = stubWindows(t, false, 0, 0, nil, "v2.1.0")
	errBuf.Reset()
	if rc := run([]string{"setup"}, &out, &errBuf, r.factory()); rc != 2 || r.setupRan ||
		!strings.Contains(errBuf.String(), "umbra setup: --distro is required without a terminal") {
		t.Fatalf("rc=%d stderr=%s", rc, errBuf.String())
	}

	// A quote in a value put in single quotes is refused before any wsl.exe call.
	for _, bad := range []map[string]string{{"UMBRA_REPO": "me/it's"}, {"UMBRA_RELEASE_URL": `file:///"x"`}} {
		r = stubWindows(t, false, 0, 0, bad, "v2.1.0")
		r.eng.report = umbra.WindowsReport{Distro: "Ubuntu-24.04"}
		errBuf.Reset()
		if rc := run([]string{"setup", "--distro", "ubuntu"}, &out, &errBuf, r.factory()); rc != 2 || len(r.calls) != 0 || r.setupRan {
			t.Fatalf("%v: rc=%d calls=%v stderr=%s", bad, rc, r.calls, errBuf.String())
		}
	}

	// --distro is only ubuntu, fedora or arch.
	r = stubWindows(t, false, 0, 0, nil, "v2.1.0")
	if rc := run([]string{"setup", "--distro", "debian"}, &out, &errBuf, r.factory()); rc != 2 || r.setupRan {
		t.Fatalf("rc=%d", rc)
	}
}

func writeManifest(t *testing.T) (string, string) {
	t.Helper()
	body := `{"version":2,"profile":"minimal","user":{"name":"robert"},"shell":{"name":"bash"}}`
	p := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p, body
}

func TestManifestCopiedBeforeHandoff(t *testing.T) {
	path, body := writeManifest(t)
	r := stubWindows(t, false, 0, 0, nil, "v2.1.0")
	r.eng.report = umbra.WindowsReport{Distro: "Ubuntu-24.04"}
	var out, errBuf bytes.Buffer
	if rc := run([]string{"setup", "--distro", "ubuntu", "--manifest", path}, &out, &errBuf, r.factory()); rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errBuf.String())
	}
	if len(r.calls) != 2 {
		t.Fatalf("wsl.exe calls = %+v", r.calls)
	}
	if !slices.Equal(r.calls[0].args, wsl.HandoffArgs("Ubuntu-24.04", "cat > /root/umbra-manifest.json")) || r.calls[0].stdin != body {
		t.Fatalf("the copy = %+v", r.calls[0])
	}
	script := fetchPrefix + "UMBRA_VERSION='v2.1.0' UMBRA_FROM_WINDOWS='1' UMBRA_DISTRO_NAME='Ubuntu-24.04' bash $f setup --theme 'umbra' --manifest /root/umbra-manifest.json"
	if !slices.Equal(r.calls[1].args, wsl.HandoffArgs("Ubuntu-24.04", script)) {
		t.Fatalf("the handoff = %+v", r.calls[1])
	}
	noDoubleQuote(t, r.calls)

	// A manifest that does not load is a usage error, before any wsl.exe call.
	r = stubWindows(t, false, 0, 0, nil, "v2.1.0")
	if rc := run([]string{"setup", "--distro", "ubuntu", "--manifest", filepath.Join(t.TempDir(), "none.json")}, &out, &errBuf, r.factory()); rc != 2 || len(r.calls) != 0 || r.setupRan {
		t.Fatalf("rc=%d calls=%v", rc, r.calls)
	}
}

func TestPasswordOnlyOnStdin(t *testing.T) {
	path, body := writeManifest(t)
	r := stubWindows(t, false, 0, 0, nil, "v2.1.0")
	r.eng.report = umbra.WindowsReport{Distro: "Ubuntu-24.04"}
	withStdin(t, "pw-SECRET\r\n")
	var out, errBuf bytes.Buffer
	if rc := run([]string{"setup", "--distro", "ubuntu", "--manifest", path, "--password-stdin"}, &out, &errBuf, r.factory()); rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errBuf.String())
	}
	if len(r.calls) != 2 || r.calls[0].stdin != body || r.calls[1].stdin != "pw-SECRET\n" {
		t.Fatalf("wsl.exe calls = %+v", r.calls)
	}
	if !strings.HasSuffix(r.calls[1].args[len(r.calls[1].args)-1], " --manifest /root/umbra-manifest.json --password-stdin") {
		t.Fatalf("the handoff = %v", r.calls[1].args)
	}
	for _, c := range r.calls {
		if strings.Contains(strings.Join(c.args, " "), "pw-SECRET") {
			t.Fatalf("the password reached an argument: %v", c.args)
		}
	}
	if strings.Contains(out.String()+errBuf.String(), "pw-SECRET") || strings.Contains(r.calls[0].stdin, "pw-SECRET") {
		t.Fatal("the password reached the output or the manifest copy")
	}

	// --password-stdin wants --manifest, and an empty line is refused; neither runs wsl.exe.
	for _, tc := range []struct {
		args  []string
		stdin string
	}{
		{[]string{"setup", "--distro", "ubuntu", "--password-stdin"}, "pw-SECRET\n"},
		{[]string{"setup", "--distro", "ubuntu", "--manifest", path, "--password-stdin"}, "\n"},
	} {
		r = stubWindows(t, false, 0, 0, nil, "v2.1.0")
		withStdin(t, tc.stdin)
		errBuf.Reset()
		if rc := run(tc.args, &out, &errBuf, r.factory()); rc != 2 || len(r.calls) != 0 || r.setupRan || strings.Contains(errBuf.String(), "pw-SECRET") {
			t.Fatalf("%v: rc=%d calls=%v stderr=%s", tc.args, rc, r.calls, errBuf.String())
		}
	}
}

func TestDevBuildOmitsVersion(t *testing.T) {
	for _, v := range []string{"dev", "2.0.0-dev"} {
		r := stubWindows(t, false, 0, 0, nil, v)
		r.eng.report = umbra.WindowsReport{Distro: "Ubuntu-24.04"}
		var out, errBuf bytes.Buffer
		if rc := run([]string{"setup", "--distro", "ubuntu"}, &out, &errBuf, r.factory()); rc != 0 {
			t.Fatalf("%s: rc=%d stderr=%s", v, rc, errBuf.String())
		}
		script := fetchPrefix + "UMBRA_FROM_WINDOWS='1' UMBRA_DISTRO_NAME='Ubuntu-24.04' bash $f setup --theme 'umbra'"
		if len(r.calls) != 1 || !slices.Equal(r.calls[0].args, wsl.HandoffArgs("Ubuntu-24.04", script)) {
			t.Fatalf("%s: wsl.exe calls = %+v", v, r.calls)
		}
	}
}

func TestLinuxExitCodePropagates(t *testing.T) {
	r := stubWindows(t, false, 0, 3, nil, "v2.1.0")
	r.eng.report = umbra.WindowsReport{Distro: "Ubuntu-24.04"}
	var out, errBuf bytes.Buffer
	if rc := run([]string{"setup", "--distro", "ubuntu"}, &out, &errBuf, r.factory()); rc != 3 {
		t.Fatalf("rc=%d, want the distro's 3", rc)
	}

	// --json: one object with the Windows report and the distro's exit code.
	r = stubWindows(t, false, 0, 3, nil, "v2.1.0")
	r.eng.report = umbra.WindowsReport{Distro: "Ubuntu-24.04", Font: "JetBrainsMono Nerd Font"}
	out.Reset()
	if rc := run([]string{"setup", "--distro", "ubuntu", "--json"}, &out, &errBuf, r.factory()); rc != 3 {
		t.Fatalf("--json rc=%d", rc)
	}
	var got struct {
		Windows   umbra.WindowsReport `json:"windows"`
		LinuxExit *int                `json:"linux_exit"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil || got.LinuxExit == nil || *got.LinuxExit != 3 ||
		got.Windows.Distro != "Ubuntu-24.04" || got.Windows.Font != "JetBrainsMono Nerd Font" {
		t.Fatalf("stdout=%s err=%v", out.String(), err)
	}
}

// Off Windows, the Windows flags are refused.
func TestWindowsFlagsRefusedOffWindows(t *testing.T) {
	for _, flagArgs := range [][]string{{"--distro", "ubuntu"}, {"--no-terminal"}} {
		var out, errBuf bytes.Buffer
		if rc := run(append([]string{"setup"}, flagArgs...), &out, &errBuf, setupFactory(&fakeRunner{})); rc != 2 ||
			!strings.Contains(errBuf.String(), "only for Windows") {
			t.Fatalf("%v: rc=%d stderr=%s", flagArgs, rc, errBuf.String())
		}
	}
}

// --json is for scripts: it never opens the TUI, even with a terminal, so it needs --distro
// or a pending resume.
func TestJSONNeverOpensTUI(t *testing.T) {
	r := stubWindows(t, true, 0, 0, nil, "v2.1.0")
	r.eng.report = umbra.WindowsReport{Distro: "Ubuntu-24.04"}
	var out, errBuf bytes.Buffer
	if rc := run([]string{"setup", "--json", "--distro", "ubuntu"}, &out, &errBuf, r.factory()); rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errBuf.String())
	}
	if r.tuiArgv != nil || !r.setupRan {
		t.Fatalf("TUI argv = %v, WindowsSetup ran = %v", r.tuiArgv, r.setupRan)
	}
	dec := json.NewDecoder(bytes.NewReader(out.Bytes()))
	var obj map[string]json.RawMessage
	if err := dec.Decode(&obj); err != nil || obj["windows"] == nil || string(obj["linux_exit"]) != "0" || dec.More() {
		t.Fatalf("stdout is not one object: %q (%v)", out.String(), err)
	}

	// With a terminal, --json and --resume continue unattended with the saved answers.
	r = stubWindows(t, true, 0, 0, nil, "v2.1.0")
	r.eng.report = umbra.WindowsReport{Distro: "Ubuntu-24.04"}
	if rc := run([]string{"setup", "--json", "--resume"}, &out, &errBuf, r.factory()); rc != 0 || r.tuiArgv != nil || !r.setupRan || r.manifest.Family != "" {
		t.Fatalf("rc=%d TUI argv=%v ran=%v manifest=%+v", rc, r.tuiArgv, r.setupRan, r.manifest)
	}

	// With a terminal, --json without --distro or a resume is a usage error.
	r = stubWindows(t, true, 0, 0, nil, "v2.1.0")
	errBuf.Reset()
	if rc := run([]string{"setup", "--json"}, &out, &errBuf, r.factory()); rc != 2 || r.tuiArgv != nil || r.setupRan ||
		!strings.Contains(errBuf.String(), "umbra setup: --json needs --distro") {
		t.Fatalf("rc=%d TUI argv=%v stderr=%s", rc, r.tuiArgv, errBuf.String())
	}
}

// The RunOnce console closes when umbra.exe exits: --pause-on-exit (hidden) waits for Enter
// after a non-zero exit, so the failure stays on screen (final-review I6).
func TestPauseOnExit(t *testing.T) {
	r := stubWindows(t, false, 0, 3, nil, "v2.1.0")
	r.eng.report = umbra.WindowsReport{Distro: "Ubuntu-24.04"}
	in := strings.NewReader("\n")
	old := stdin
	stdin = in
	t.Cleanup(func() { stdin = old })
	var out, errBuf bytes.Buffer
	if rc := run([]string{"setup", "--distro", "ubuntu", "--pause-on-exit"}, &out, &errBuf, r.factory()); rc != 3 {
		t.Fatalf("rc=%d", rc)
	}
	if !strings.Contains(errBuf.String(), "Press Enter to close this window.") || in.Len() != 0 {
		t.Fatalf("no pause: stderr=%q unread=%d", errBuf.String(), in.Len())
	}

	// A zero exit (done, or a restart pending) closes at once.
	for _, rep := range []umbra.WindowsReport{{Distro: "Ubuntu-24.04"}, {RestartNeeded: true}} {
		r = stubWindows(t, false, 0, 0, nil, "v2.1.0")
		r.eng.report = rep
		in = strings.NewReader("\n")
		stdin = in
		errBuf.Reset()
		if rc := run([]string{"setup", "--distro", "ubuntu", "--pause-on-exit"}, &out, &errBuf, r.factory()); rc != 0 ||
			strings.Contains(errBuf.String(), "Press Enter") || in.Len() != 1 {
			t.Fatalf("%+v: rc=%d stderr=%q", rep, rc, errBuf.String())
		}
	}

	// Without the flag, no pause.
	r = stubWindows(t, false, 0, 3, nil, "v2.1.0")
	r.eng.report = umbra.WindowsReport{Distro: "Ubuntu-24.04"}
	errBuf.Reset()
	if rc := run([]string{"setup", "--distro", "ubuntu"}, &out, &errBuf, r.factory()); rc != 3 || strings.Contains(errBuf.String(), "Press Enter") {
		t.Fatalf("rc=%d stderr=%q", rc, errBuf.String())
	}

	// Hidden from -h; refused off Windows.
	var help bytes.Buffer
	run([]string{"setup", "-h"}, io.Discard, &help, r.factory())
	if strings.Contains(help.String(), "pause") || !strings.Contains(help.String(), "-no-terminal") {
		t.Fatalf("setup -h:\n%s", help.String())
	}
	isWindows = func() bool { return false }
	errBuf.Reset()
	if rc := run([]string{"setup", "--pause-on-exit"}, &out, &errBuf, r.factory()); rc != 2 || !strings.Contains(errBuf.String(), "only for Windows") {
		t.Fatalf("off Windows: rc=%d stderr=%s", rc, errBuf.String())
	}
}

// The unattended path prints why the font fell back (final-review I4).
func TestUnattendedPrintsFontReason(t *testing.T) {
	r := stubWindows(t, false, 0, 0, nil, "v2.1.0")
	r.eng.report = umbra.WindowsReport{Distro: "Ubuntu-24.04", Font: "Cascadia Mono", FontReason: "the font is not pinned yet"}
	var out, errBuf bytes.Buffer
	if rc := run([]string{"setup", "--distro", "ubuntu"}, &out, &errBuf, r.factory()); rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errBuf.String())
	}
	if !strings.Contains(out.String(), "Terminal font: Cascadia Mono (the font is not pinned yet)") {
		t.Fatalf("stdout=%s", out.String())
	}
}

func writeManifestBody(t *testing.T, body string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "manifest.json")
	if err := os.WriteFile(p, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	return p
}

// The --manifest path is saved (absolute) for the restart: the unattended run passes it to
// WindowsSetup and the TUI gets it (final-review I5).
func TestManifestPathIsSaved(t *testing.T) {
	path, _ := writeManifest(t)
	dir, name := filepath.Split(path)
	t.Chdir(dir)
	r := stubWindows(t, false, 0, 0, nil, "v2.1.0")
	r.eng.report = umbra.WindowsReport{Distro: "Ubuntu-24.04"}
	var out, errBuf bytes.Buffer
	if rc := run([]string{"setup", "--distro", "ubuntu", "--manifest", name}, &out, &errBuf, r.factory()); rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errBuf.String())
	}
	if r.manifest.ManifestPath != path {
		t.Fatalf("ManifestPath = %q, want %q", r.manifest.ManifestPath, path)
	}

	r = stubWindows(t, true, 0, 0, nil, "v2.1.0")
	r.eng.state = umbra.WindowsState{Distro: "Ubuntu-24.04", Ready: true}
	if rc := run([]string{"setup", "--manifest", name}, &out, &errBuf, r.factory()); rc != 0 ||
		!slices.Equal(r.tuiArgv, []string{"umbra-tui", "setup", "--windows-manifest", path}) {
		t.Fatalf("rc=%d TUI argv = %v", rc, r.tuiArgv)
	}
}

// After the restart, RunOnce runs `setup --resume` with no --manifest: the saved one is copied
// and passed on, so the Linux setup asks nothing again (final-review I5).
func TestResumeUsesSavedManifest(t *testing.T) {
	path, body := writeManifest(t) // user robert, not created: no password needed
	r := stubWindows(t, true, 0, 0, nil, "v2.1.0")
	r.eng.state = umbra.WindowsState{Distro: "Ubuntu-24.04", Ready: true, Theme: umbra.ThemeVoid, ManifestPath: path}
	var out, errBuf bytes.Buffer
	if rc := run([]string{"setup", "--resume", "--pause-on-exit"}, &out, &errBuf, r.factory()); rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errBuf.String())
	}
	if len(r.calls) != 2 || r.calls[0].stdin != body ||
		!strings.HasSuffix(r.calls[1].args[len(r.calls[1].args)-1], " --manifest /root/umbra-manifest.json") {
		t.Fatalf("wsl.exe calls = %+v", r.calls)
	}

	// Unattended (--json), the same.
	r = stubWindows(t, false, 0, 0, nil, "v2.1.0")
	r.eng.state = umbra.WindowsState{Resuming: true, ManifestPath: path}
	r.eng.report = umbra.WindowsReport{Distro: "Ubuntu-24.04"}
	if rc := run([]string{"setup", "--resume", "--json"}, &out, &errBuf, r.factory()); rc != 0 || len(r.calls) != 2 || r.calls[0].stdin != body {
		t.Fatalf("rc=%d calls=%+v", rc, r.calls)
	}

	// The saved file is gone: the handoff goes on without it, and says so.
	r = stubWindows(t, true, 0, 0, nil, "v2.1.0")
	r.eng.state = umbra.WindowsState{Distro: "Ubuntu-24.04", Ready: true, ManifestPath: filepath.Join(t.TempDir(), "gone.json")}
	errBuf.Reset()
	if rc := run([]string{"setup", "--resume"}, &out, &errBuf, r.factory()); rc != 0 || len(r.calls) != 1 ||
		!strings.Contains(errBuf.String(), "gone.json") {
		t.Fatalf("rc=%d calls=%+v stderr=%s", rc, r.calls, errBuf.String())
	}

	// Not a resume: a saved path from an earlier run is not used.
	r = stubWindows(t, true, 0, 0, nil, "v2.1.0")
	r.eng.state = umbra.WindowsState{Distro: "Ubuntu-24.04", Ready: true, ManifestPath: path}
	if rc := run([]string{"setup"}, &out, &errBuf, r.factory()); rc != 0 || len(r.calls) != 1 {
		t.Fatalf("rc=%d calls=%+v", rc, r.calls)
	}
}

// The password does not survive the restart: for a manifest that creates its user, umbra.exe
// asks for it on the console (no echo) and hands it over on stdin only (final-review I5).
func TestResumeAsksPasswordForNewUser(t *testing.T) {
	body := `{"version":2,"profile":"minimal","user":{"name":"robert","create":true},"shell":{"name":"bash"}}`
	path := writeManifestBody(t, body)
	oldAsk := askPassword
	t.Cleanup(func() { askPassword = oldAsk })
	var prompt string
	askPassword = func(p string) (string, error) { prompt = p; return "pw-SECRET", nil }

	r := stubWindows(t, true, 0, 0, nil, "v2.1.0")
	r.eng.state = umbra.WindowsState{Distro: "Ubuntu-24.04", Ready: true, ManifestPath: path}
	var out, errBuf bytes.Buffer
	if rc := run([]string{"setup", "--resume"}, &out, &errBuf, r.factory()); rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errBuf.String())
	}
	if !strings.Contains(prompt, "robert") || len(r.calls) != 2 || r.calls[1].stdin != "pw-SECRET\n" ||
		!strings.HasSuffix(r.calls[1].args[len(r.calls[1].args)-1], " --manifest /root/umbra-manifest.json --password-stdin") {
		t.Fatalf("prompt=%q calls=%+v", prompt, r.calls)
	}
	for _, c := range r.calls {
		if strings.Contains(strings.Join(c.args, " ")+c.stdin, "pw-SECRET") && c.stdin != "pw-SECRET\n" {
			t.Fatalf("the password leaked: %+v", c)
		}
	}
	if strings.Contains(out.String()+errBuf.String(), "pw-SECRET") {
		t.Fatal("the password reached the output")
	}

	// An empty answer stops before the handoff.
	askPassword = func(string) (string, error) { return "", nil }
	r = stubWindows(t, true, 0, 0, nil, "v2.1.0")
	r.eng.state = umbra.WindowsState{Distro: "Ubuntu-24.04", Ready: true, ManifestPath: path}
	if rc := run([]string{"setup", "--resume"}, &out, &errBuf, r.factory()); rc != 2 || len(r.calls) != 0 {
		t.Fatalf("empty password: rc=%d calls=%+v", rc, r.calls)
	}

	// No console to ask on (--json): it says the password is needed and how to give it.
	askPassword = func(string) (string, error) { t.Fatal("asked without a console"); return "", nil }
	r = stubWindows(t, false, 0, 0, nil, "v2.1.0")
	r.eng.state = umbra.WindowsState{Resuming: true, ManifestPath: path}
	r.eng.report = umbra.WindowsReport{Distro: "Ubuntu-24.04"}
	errBuf.Reset()
	if rc := run([]string{"setup", "--resume", "--json"}, &out, &errBuf, r.factory()); rc != 0 ||
		!strings.Contains(errBuf.String(), "--password-stdin") || strings.HasSuffix(r.calls[1].args[len(r.calls[1].args)-1], "--password-stdin") {
		t.Fatalf("rc=%d stderr=%s calls=%+v", rc, errBuf.String(), r.calls)
	}

	// --password-stdin with the saved manifest needs no --manifest on a resume.
	r = stubWindows(t, false, 0, 0, nil, "v2.1.0")
	r.eng.state = umbra.WindowsState{Resuming: true, ManifestPath: path}
	r.eng.report = umbra.WindowsReport{Distro: "Ubuntu-24.04"}
	withStdin(t, "pw-SECRET\n")
	if rc := run([]string{"setup", "--resume", "--password-stdin"}, &out, &errBuf, r.factory()); rc != 0 || len(r.calls) != 2 || r.calls[1].stdin != "pw-SECRET\n" {
		t.Fatalf("rc=%d calls=%+v", rc, r.calls)
	}
}

func TestWindowsPowerShellSkipsWSLHandoff(t *testing.T) {
	r := stubWindows(t, true, 0, 0, nil, "v3.0.0")
	r.eng.state = umbra.WindowsState{Distro: "powershell", Theme: umbra.ThemeUmbra, Ready: true}
	var out, errBuf bytes.Buffer
	if rc := run([]string{"setup"}, &out, &errBuf, r.factory()); rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errBuf.String())
	}
	if len(r.calls) != 0 {
		t.Fatalf("powershell target must not invoke wsl.exe: %+v", r.calls)
	}
}

func TestToWSLReleaseURL(t *testing.T) {
	if got := toWSLReleaseURL(`C:\Users\dev user\AppData\Local\umbra\release`); got != "file:///mnt/c/Users/dev%20user/AppData/Local/umbra/release" {
		t.Fatalf("got %q", got)
	}
	if got := toWSLReleaseURL("https://example.com/rel"); got != "https://example.com/rel" {
		t.Fatalf("got %q", got)
	}
}

func hasTerminateCall(calls []winCall, distro string) bool {
	return slices.ContainsFunc(calls, func(c winCall) bool {
		return c.name == "wsl.exe" && slices.Equal(c.args, []string{"--terminate", distro})
	})
}

func TestWindowsSetupTerminatesAndRewritesFragmentOnSuccess(t *testing.T) {
	lad := t.TempDir()
	data, err := winsys.Fragment("archlinux", umbra.ThemeUmbra, "JetBrainsMono Nerd Font")
	if err != nil {
		t.Fatal(err)
	}
	fragPath, err := winsys.WriteFragment(lad, data)
	if err != nil {
		t.Fatal(err)
	}
	env := map[string]string{"LOCALAPPDATA": lad}
	r := stubWindows(t, false, 0, 0, env, "v3.0.0")
	r.eng.report = umbra.WindowsReport{Distro: "archlinux"}
	r.wslFn = func(_ string, args ...string) (string, error) {
		if slices.Contains(args, "/etc/wsl.conf") {
			return "[boot]\nsystemd=true\n\n[user]\ndefault=rocker\n", nil
		}
		if slices.Contains(args, "id") && slices.Contains(args, "rocker") {
			return "rocker\n", nil
		}
		return "", nil
	}
	var out, errBuf bytes.Buffer
	if rc := run([]string{"setup", "--distro", "arch", "--json"}, &out, &errBuf, r.factory()); rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errBuf.String())
	}
	if !hasTerminateCall(r.wslCalls, "archlinux") {
		t.Fatalf("expected wsl.exe --terminate archlinux, got %+v", r.wslCalls)
	}
	noDoubleQuote(t, r.wslCalls)
	noDoubleQuote(t, r.calls)
	updated, err := os.ReadFile(fragPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(updated), `"wsl.exe -d archlinux -u rocker --cd ~"`) {
		t.Fatalf("fragment not updated with -u rocker:\n%s", updated)
	}
	var got struct {
		Windows   umbra.WindowsReport `json:"windows"`
		LinuxExit *int                `json:"linux_exit"`
	}
	if err := json.Unmarshal(out.Bytes(), &got); err != nil {
		t.Fatalf("json=%s err=%v", out.String(), err)
	}
	foundPhase := false
	for _, p := range got.Windows.Phases {
		if p.Name == "distro_restart" && p.Status == "ok" {
			foundPhase = true
		}
	}
	if !foundPhase {
		t.Fatalf("missing distro_restart ok phase: %+v", got.Windows.Phases)
	}
}

func TestWindowsSetupDoesNotTerminateOnFailure(t *testing.T) {
	for _, rc := range []int{1, 3, 130} {
		lad := t.TempDir()
		data, err := winsys.Fragment("archlinux", umbra.ThemeUmbra, "JetBrainsMono Nerd Font")
		if err != nil {
			t.Fatal(err)
		}
		fragPath, err := winsys.WriteFragment(lad, data)
		if err != nil {
			t.Fatal(err)
		}
		r := stubWindows(t, false, 0, rc, map[string]string{"LOCALAPPDATA": lad}, "v3.0.0")
		r.eng.report = umbra.WindowsReport{Distro: "archlinux"}
		var out, errBuf bytes.Buffer
		if got := run([]string{"setup", "--distro", "arch"}, &out, &errBuf, r.factory()); got != rc {
			t.Fatalf("rc=%d, want %d", got, rc)
		}
		if hasTerminateCall(r.wslCalls, "archlinux") {
			t.Fatalf("exit %d: must not terminate distro, got %+v", rc, r.wslCalls)
		}
		after, _ := os.ReadFile(fragPath)
		if string(after) != string(data) {
			t.Fatalf("exit %d: fragment modified on failure", rc)
		}
	}
}

func TestWindowsSetupFragmentUsesManifestUser(t *testing.T) {
	path, _ := writeManifest(t) // user.name = robert
	lad := t.TempDir()
	data, err := winsys.Fragment("Ubuntu-24.04", umbra.ThemeUmbra, "JetBrainsMono Nerd Font")
	if err != nil {
		t.Fatal(err)
	}
	fragPath, err := winsys.WriteFragment(lad, data)
	if err != nil {
		t.Fatal(err)
	}
	r := stubWindows(t, false, 0, 0, map[string]string{"LOCALAPPDATA": lad}, "v3.0.0")
	r.eng.report = umbra.WindowsReport{Distro: "Ubuntu-24.04"}
	var out, errBuf bytes.Buffer
	if rc := run([]string{"setup", "--distro", "ubuntu", "--manifest", path}, &out, &errBuf, r.factory()); rc != 0 {
		t.Fatalf("rc=%d stderr=%s", rc, errBuf.String())
	}
	if !hasTerminateCall(r.wslCalls, "Ubuntu-24.04") {
		t.Fatalf("expected terminate, got %+v", r.wslCalls)
	}
	updated, _ := os.ReadFile(fragPath)
	if !strings.Contains(string(updated), `"wsl.exe -d Ubuntu-24.04 -u robert --cd ~"`) {
		t.Fatalf("fragment = %s", updated)
	}
}

func TestInstallPS1TerminatesOnlyAfterHandoffOK(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "install.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	s := string(raw)
	okIdx := strings.Index(s, `Write-RunLog "handoff" "ok"`)
	termIdx := strings.Index(s, `& wsl.exe --terminate $distroName`)
	logStartIdx := strings.Index(s, `Write-RunLog "distro_restart" "start"`)
	if okIdx < 0 || termIdx < 0 || logStartIdx < 0 || !(okIdx < logStartIdx && logStartIdx < termIdx) {
		t.Fatalf("expected handoff ok (%d) -> distro_restart start (%d) -> wsl.exe --terminate (%d)", okIdx, logStartIdx, termIdx)
	}
	if !strings.Contains(s, `"wsl.exe -d " + $distroName + " -u " + $chosenUser + " --cd ~"`) {
		t.Fatal("install.ps1 does not rewrite fragment commandline with -u $chosenUser")
	}
	if !strings.Contains(s, "Restart $DistroName") {
		t.Fatal("install.ps1 handoff curtain missing Restart row")
	}
	// Ensure no double quotes inside wsl.exe arguments in the new helpers/calls.
	for _, line := range strings.Split(s, "\n") {
		if strings.Contains(line, "& wsl.exe") && strings.Contains(line, `"`) {
			t.Fatalf("wsl.exe call contains double quote (ADR 0042): %s", strings.TrimSpace(line))
		}
	}
}

func TestInstallPS1HasTheSameBootstrap(t *testing.T) {
	raw, err := os.ReadFile(filepath.Join("..", "..", "install.ps1"))
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(strings.ReplaceAll(string(raw), "\r\n", "\n"), "$BootstrapSh = @'\n"+bootstrapSh+"\n'@\n") {
		t.Fatal("install.ps1's $BootstrapSh is not bootstrapSh")
	}
}

// TestHandoffScriptKeepsTheTerminalClean runs the script on a machine that lacks sudo, with fakes
// that print as much as pacman does.
func TestHandoffScriptKeepsTheTerminalClean(t *testing.T) {
	if goruntime.GOOS == "windows" {
		t.Skip("the script runs inside the distro")
	}
	sh, err := exec.LookPath("sh")
	if err != nil {
		t.Skip("no sh")
	}
	run := func(pacman string) (string, string, error) {
		bin := t.TempDir()
		put := func(name, body string) {
			if err := os.WriteFile(filepath.Join(bin, name), []byte("#!"+sh+"\n"+body+"\n"), 0o755); err != nil {
				t.Fatal(err)
			}
		}
		for _, real := range []string{"mktemp", "rm", "tail"} {
			p := "/usr/bin/" + real
			if _, err := os.Stat(p); err != nil {
				p = "/bin/" + real
			}
			put(real, "exec "+p+` "$@"`)
		}
		put("pacman-key", "echo gpg: noise; echo gpg: noise >&2")
		put("pacman", pacman)
		put("curl", `while [ $# -gt 1 ]; do shift; done; echo noise; echo "echo SETUP" > "$1"`)
		put("bash", `echo "bash $2 $3 $4 $5 $6"; read -r line; echo "stdin: $line"`)
		script, err := handoffScript(nil, umbra.ThemeVoid, umbra.PromptZen, "umbra-arch", false, true)
		if err != nil {
			t.Fatal(err)
		}
		var out, errOut bytes.Buffer
		c := exec.Command(sh, "-c", script)
		c.Env = []string{"PATH=" + bin}
		c.Stdin, c.Stdout, c.Stderr = strings.NewReader("pw-1\n"), &out, &errOut
		err = c.Run()
		return out.String(), errOut.String(), err
	}

	// A command that reads the terminal would eat the password line meant for setup.
	out, errOut, err := run("read -r x; echo :: Proceed with installation?")
	if err != nil || out != "bash setup --theme void --prompt zen\nstdin: pw-1\n" || errOut != "" {
		t.Fatalf("err = %v\nout = %q\nstderr = %q", err, out, errOut)
	}

	out, errOut, err = run("echo error: no mirror >&2; exit 7")
	var x *exec.ExitError
	if !errors.As(err, &x) || x.ExitCode() != 7 || out != "" || !strings.Contains(errOut, "error: no mirror") || !strings.Contains(errOut, "/tmp/umbra-bootstrap.") {
		t.Fatalf("err = %v\nout = %q\nstderr = %q", err, out, errOut)
	}
	if _, log, ok := strings.Cut(errOut, "The whole log is "); ok {
		_ = os.Remove(strings.TrimSuffix(log, ", in the distro.\n"))
	}
}

// The prompt chosen on Windows reaches the Windows phases, the saved answers and the distro.
func TestPromptIsCarriedIntoTheDistro(t *testing.T) {
	last := func(r *winRig) string { return r.calls[len(r.calls)-1].args[len(r.calls[len(r.calls)-1].args)-1] }
	var out, errBuf bytes.Buffer

	r := stubWindows(t, false, 0, 0, nil, "v2.1.0")
	r.eng.report = umbra.WindowsReport{Distro: "Ubuntu-24.04"}
	if rc := run([]string{"setup", "--distro", "ubuntu", "--prompt", "zen"}, &out, &errBuf, r.factory()); rc != 0 ||
		r.manifest.Prompt != umbra.PromptZen || !strings.HasSuffix(last(r), " --prompt 'zen'") {
		t.Fatalf("--prompt: rc=%d manifest=%+v calls=%v", rc, r.manifest, r.calls)
	}

	// The TUI's answer wins over the flag, which only preselects.
	r = stubWindows(t, true, 0, 0, nil, "v2.1.0")
	r.eng.state = umbra.WindowsState{Ready: true, Distro: "umbra-arch", Theme: umbra.ThemeVoid, Prompt: umbra.PromptOrbit}
	if rc := run([]string{"setup", "--prompt", "zen"}, &out, &errBuf, r.factory()); rc != 0 || !strings.HasSuffix(last(r), " --prompt 'orbit'") {
		t.Fatalf("TUI: rc=%d calls=%v", rc, r.calls)
	}

	// After a restart it comes from the saved state.
	r = stubWindows(t, false, 0, 0, nil, "v2.1.0")
	r.eng.state = umbra.WindowsState{Resuming: true, Prompt: umbra.PromptCapsule}
	r.eng.report = umbra.WindowsReport{Distro: "Ubuntu-24.04"}
	if rc := run([]string{"setup", "--resume"}, &out, &errBuf, r.factory()); rc != 0 || !strings.HasSuffix(last(r), " --prompt 'capsule'") {
		t.Fatalf("resume: rc=%d calls=%v", rc, r.calls)
	}
}
