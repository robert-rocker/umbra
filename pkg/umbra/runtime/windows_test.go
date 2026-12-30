package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// winRunner fakes wsl.exe, the elevated PowerShell and reg.exe on a Windows machine.
type winRunner struct {
	wslOn     bool
	enableOK  bool // the elevated install turns WSL on (after the restart)
	declined  bool
	online    string
	installed []string
	runOnce   bool
	// runOnceFail makes registering RunOnce fail.
	runOnceFail bool
	// policy answers pwsh's Get-ExecutionPolicy -List.
	policy string
	calls  []string
}

const onlineList = "The following is a list of valid distributions that can be installed.\n\n" +
	"NAME                            FRIENDLY NAME\n" +
	"Ubuntu                          Ubuntu\n" +
	"Ubuntu-22.04                    Ubuntu 22.04 LTS\n" +
	"Ubuntu-24.04                    Ubuntu 24.04 LTS\n" +
	"FedoraLinux-42                  Fedora Linux 42\n" +
	"archlinux                       Arch Linux\n"

func (w *winRunner) Run(_ context.Context, name string, args ...string) (string, error) {
	w.calls = append(w.calls, name+" "+strings.Join(args, " "))
	switch name {
	case "wsl.exe":
		switch {
		case len(args) == 1 && args[0] == "--status":
			if !w.wslOn {
				return "", errors.New("exit status 1")
			}
			return "", nil
		case len(args) == 2 && args[1] == "--online":
			if !w.wslOn {
				return "", errors.New("exit status 1")
			}
			return w.online, nil
		case len(args) == 2 && args[1] == "--quiet":
			if !w.wslOn {
				return "", errors.New("exit status 1")
			}
			return strings.Join(w.installed, "\n"), nil
		case len(args) == 1 && args[0] == "--version":
			if !w.wslOn {
				return "", errors.New("exit status 1")
			}
			return "WSL version: 2.4.12.0\n", nil
		case len(args) == 1 && args[0] == "--help":
			return "    --name <DistroName>\n", nil
		case len(args) == 3 && args[0] == "--install":
			w.installed = append(w.installed, args[1])
			return "", nil
		case len(args) == 5 && args[0] == "--install" && args[2] == "--name":
			w.installed = append(w.installed, args[3])
			return "", nil
		}
	case "pwsh":
		if strings.Contains(strings.Join(args, " "), "Get-ExecutionPolicy") {
			return w.policy, nil
		}
		return "", nil
	case "powershell.exe":
		if w.declined {
			return "The operation was canceled by the user.", errors.New("exit status 1")
		}
		return "", nil
	case "reg.exe":
		switch args[0] {
		case "add":
			if strings.Contains(args[1], `\RunOnce`) {
				if w.runOnceFail {
					return "ERROR: Access is denied.", errors.New("exit status 1")
				}
				w.runOnce = true
			}
		case "query":
			if !w.runOnce {
				return "", errors.New("exit status 1")
			}
		case "delete":
			w.runOnce = false
		}
		return "", nil
	}
	return "", nil
}

func (w *winRunner) LookPath(string) bool { return true }

func (w *winRunner) count(prefix string) int {
	n := 0
	for _, c := range w.calls {
		if strings.HasPrefix(c, prefix) {
			n++
		}
	}
	return n
}

type winFixture struct {
	eng   *engine
	r     *winRunner
	lad   string
	state string
}

func newWinEngine(t *testing.T, r *winRunner, lad string) winFixture {
	t.Helper()
	tmp := t.TempDir()
	if lad == "" {
		lad = filepath.Join(tmp, "LocalAppData")
	}
	state := filepath.Join(tmp, "state")
	probe := stubProbe{goos: "windows", goarch: "amd64", home: filepath.Join(tmp, "home"),
		env: map[string]string{"LOCALAPPDATA": lad}}
	eng, err := NewEngine(Options{Probe: probe, Runner: r, HomeDir: filepath.Join(tmp, "home"), StateDir: state, SelfPath: `C:\Users\me\umbra\umbra.exe`})
	if err != nil {
		t.Fatal(err)
	}
	e := eng.(*engine)
	e.winGet = func(string) ([]byte, error) { return nil, errors.New("offline") }
	return winFixture{e, r, lad, state}
}

func phase(rep umbra.WindowsReport, name string) umbra.WindowsPhase {
	for _, p := range rep.Phases {
		if p.Name == name {
			return p
		}
	}
	return umbra.WindowsPhase{}
}

var ubuntuManifest = umbra.WindowsManifest{Family: "ubuntu", Theme: umbra.ThemeVoid, Terminal: true}

func TestWindowsSetupFreshMachine(t *testing.T) {
	r := &winRunner{online: onlineList}
	f := newWinEngine(t, r, "")
	var events []umbra.Event
	rep, err := f.eng.WindowsSetup(ubuntuManifest, func(ev umbra.Event) { events = append(events, ev) })
	if err != nil {
		t.Fatal(err)
	}
	if !rep.RestartNeeded || rep.Distro != "" {
		t.Fatalf("rep = %+v", rep)
	}
	if p := phase(rep, "wsl_enable"); p.Status != "ok" {
		t.Fatalf("wsl_enable = %+v", p)
	}
	if f.r.count("powershell.exe") != 1 {
		t.Fatalf("calls = %v", f.r.calls)
	}
	ps := ""
	for _, c := range f.r.calls {
		if strings.HasPrefix(c, "powershell.exe") {
			ps = c
		}
	}
	if !strings.Contains(ps, "'wsl.exe' -ArgumentList '--install','--no-distribution'") {
		t.Fatalf("elevated = %s", ps)
	}
	want := `reg.exe add HKCU\Software\Microsoft\Windows\CurrentVersion\RunOnce /v umbra /t REG_SZ /d "C:\Users\me\umbra\umbra.exe" setup --resume --pause-on-exit /f`
	found := false
	for _, c := range f.r.calls {
		found = found || c == want
	}
	if !found {
		t.Fatalf("no RunOnce: %v", f.r.calls)
	}
	if f.r.count("wsl.exe --install Ubuntu") != 0 {
		t.Fatal("the distro must not be installed before the restart")
	}
	if len(events) < 2 || events[0] != (umbra.Event{Phase: "windows", ActionID: "wsl_enable", Status: "start", Message: events[0].Message}) {
		t.Fatalf("events = %+v", events)
	}
	if last := events[len(events)-1]; last.Phase != "windows" || last.ActionID != "wsl_enable" || last.Status != "ok" {
		t.Fatalf("last event = %+v", last)
	}
	st, err := f.eng.WindowsState()
	if err != nil {
		t.Fatal(err)
	}
	if !st.Resuming || st.WSLEnabled || st.Theme != umbra.ThemeVoid || st.Ready || len(st.Distros) != 4 {
		t.Fatalf("state = %+v", st)
	}
	for _, d := range st.Distros {
		if d.Online != "" || d.HasExisting() || d.Label == "" {
			t.Fatalf("distro option with WSL off = %+v", d)
		}
	}
}

func TestResumeAfterRestart(t *testing.T) {
	r := &winRunner{online: onlineList}
	f := newWinEngine(t, r, "")
	if _, err := f.eng.WindowsSetup(ubuntuManifest, nil); err != nil {
		t.Fatal(err)
	}
	// The restart: WSL is now on.
	r.wslOn = true
	r.calls = nil
	rep, err := f.eng.WindowsSetup(umbra.WindowsManifest{}, nil) // a resume reads the saved answers
	if err != nil {
		t.Fatal(err)
	}
	if rep.RestartNeeded || rep.Distro != "Ubuntu-24.04" {
		t.Fatalf("rep = %+v", rep)
	}
	if r.runOnce || r.count("reg.exe delete") != 1 {
		t.Fatalf("RunOnce not cleared: %v", r.calls)
	}
	if !strings.HasPrefix(r.calls[0], "reg.exe query") {
		t.Fatalf("ClearRunOnce must come first: %v", r.calls)
	}
	if r.count("powershell.exe") != 0 {
		t.Fatalf("second elevate: %v", r.calls)
	}
	if r.count("wsl.exe --install Ubuntu-24.04 --no-launch") != 1 {
		t.Fatalf("calls = %v", r.calls)
	}
	if p := phase(rep, "distro_install"); p.Status != "ok" {
		t.Fatalf("distro_install = %+v", p)
	}
	if p := phase(rep, "terminal"); p.Status != "ok" {
		t.Fatalf("terminal = %+v", p)
	}
	frag := filepath.Join(f.lad, "Microsoft", "Windows Terminal", "Fragments", "Umbra", "umbra-ubuntu-24.04.json")
	raw, err := os.ReadFile(frag)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), "wsl.exe -d Ubuntu-24.04 --cd ~") || !strings.Contains(string(raw), `"colorScheme": "Umbra Void"`) {
		t.Fatalf("fragment = %s", raw)
	}
	if rep.Font != "Cascadia Mono" || rep.FontReason == "" { // the pin has no checksum yet
		t.Fatalf("font = %q, reason = %q", rep.Font, rep.FontReason)
	}
	st, err := f.eng.WindowsState()
	if err != nil {
		t.Fatal(err)
	}
	if st.Resuming || !st.Ready || st.Distro != "Ubuntu-24.04" || !st.WSLEnabled {
		t.Fatalf("state = %+v", st)
	}
}

func TestResumeWithWSLStillOffStops(t *testing.T) {
	r := &winRunner{online: onlineList}
	f := newWinEngine(t, r, "")
	if _, err := f.eng.WindowsSetup(ubuntuManifest, nil); err != nil {
		t.Fatal(err)
	}
	r.calls = nil
	_, err := f.eng.WindowsSetup(ubuntuManifest, nil)
	want := `WSL is still off after the restart: run "wsl --install --no-distribution" in an administrator PowerShell, then "umbra setup --resume"`
	if err == nil || err.Error() != want {
		t.Fatalf("err = %v", err)
	}
	if r.count("powershell.exe") != 0 || r.count("wsl.exe --install") != 0 {
		t.Fatalf("retried: %v", r.calls)
	}
	if r.runOnce || !strings.HasPrefix(r.calls[0], "reg.exe query") {
		t.Fatalf("RunOnce must be cleared first: %v", r.calls)
	}
}

func TestEnableDeclinedLeavesNoRunOnce(t *testing.T) {
	r := &winRunner{online: onlineList, declined: true}
	f := newWinEngine(t, r, "")
	rep, err := f.eng.WindowsSetup(ubuntuManifest, nil)
	if err == nil || err.Error() != "WSL was not enabled: the administrator prompt was declined" {
		t.Fatalf("err = %v", err)
	}
	if rep.RestartNeeded || r.runOnce || r.count("reg.exe add") != 0 {
		t.Fatalf("RunOnce registered: %v", r.calls)
	}
	if p := phase(rep, "wsl_enable"); p.Status != "fail" {
		t.Fatalf("wsl_enable = %+v", p)
	}
	// The answers are saved, with no restart pending.
	st, err := f.eng.WindowsState()
	if err != nil {
		t.Fatal(err)
	}
	if st.Resuming || st.Theme != umbra.ThemeVoid {
		t.Fatalf("state = %+v", st)
	}
}

func TestWindowsSetupUsesExistingDistro(t *testing.T) {
	r := &winRunner{online: onlineList, wslOn: true, installed: []string{"docker-desktop", "Ubuntu"}}
	f := newWinEngine(t, r, "")
	st, err := f.eng.WindowsState()
	if err != nil {
		t.Fatal(err)
	}
	if !st.WSLEnabled || st.Resuming || len(st.Distros) != 4 {
		t.Fatalf("state = %+v", st)
	}
	want := []umbra.DistroOption{
		{Family: "ubuntu", Online: "Ubuntu-24.04", Existing: []string{"Ubuntu"}, Label: "Ubuntu LTS"},
		{Family: "fedora", Online: "FedoraLinux-42", Label: "Fedora"},
		{Family: "arch", Online: "archlinux", Label: "Arch Linux"},
		{Family: "powershell", Label: "PowerShell 7"},
	}
	for i := range want {
		if st.Distros[i].Family != want[i].Family || st.Distros[i].Online != want[i].Online ||
			st.Distros[i].Label != want[i].Label || strings.Join(st.Distros[i].Existing, ",") != strings.Join(want[i].Existing, ",") {
			t.Fatalf("distro %d = %+v, want %+v", i, st.Distros[i], want[i])
		}
	}
	if !st.SupportsNamedInstall || st.WSLVersion != "2.4.12.0" {
		t.Fatalf("wsl capabilities: supports=%v version=%q", st.SupportsNamedInstall, st.WSLVersion)
	}
	rep, err := f.eng.WindowsSetup(ubuntuManifest, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.count("wsl.exe --install") != 0 || r.count("powershell.exe") != 0 {
		t.Fatalf("reinstalled: %v", r.calls)
	}
	p := phase(rep, "distro_install")
	if p.Status != "skipped" || p.Message != "already installed" || rep.Distro != "Ubuntu" {
		t.Fatalf("distro_install = %+v, rep = %+v", p, rep)
	}
	if p := phase(rep, "wsl_enable"); p.Status != "skipped" {
		t.Fatalf("wsl_enable = %+v", p)
	}
}

func TestTerminalFailureIsNotFatal(t *testing.T) {
	r := &winRunner{online: onlineList, wslOn: true}
	bad := filepath.Join(t.TempDir(), "not-a-dir")
	if err := os.WriteFile(bad, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := newWinEngine(t, r, bad)
	rep, err := f.eng.WindowsSetup(umbra.WindowsManifest{Family: "fedora", Terminal: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Distro != "FedoraLinux-42" || phase(rep, "distro_install").Status != "ok" {
		t.Fatalf("rep = %+v", rep)
	}
	p := phase(rep, "terminal")
	if p.Status != "fail" || p.Message == "" {
		t.Fatalf("terminal = %+v", p)
	}
	st, err := f.eng.WindowsState()
	if err != nil {
		t.Fatal(err)
	}
	if !st.Ready || st.Distro != "FedoraLinux-42" {
		t.Fatalf("state = %+v", st)
	}
}

func TestWindowsTerminalOff(t *testing.T) {
	r := &winRunner{online: onlineList, wslOn: true}
	f := newWinEngine(t, r, "")
	rep, err := f.eng.WindowsSetup(umbra.WindowsManifest{Family: "arch"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if p := phase(rep, "terminal"); p.Status != "skipped" {
		t.Fatalf("terminal = %+v", p)
	}
	if _, err := os.Stat(filepath.Join(f.lad, "Microsoft")); !os.IsNotExist(err) {
		t.Fatal("terminal off must write nothing under LOCALAPPDATA")
	}
}

func TestWindowsSetupRejectsUnknownFamily(t *testing.T) {
	r := &winRunner{online: onlineList}
	f := newWinEngine(t, r, "")
	if _, err := f.eng.WindowsSetup(umbra.WindowsManifest{Family: "debian"}, nil); err == nil {
		t.Fatal("want error")
	}
	if len(r.calls) != 0 {
		t.Fatalf("calls = %v", r.calls)
	}
}

func TestWindowsStateNotWindows(t *testing.T) {
	eng, err := NewEngine(Options{Probe: stubProbe{goos: "linux", goarch: "amd64", home: t.TempDir()}, Runner: &noopRunner{}, StateDir: t.TempDir()})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := eng.WindowsState(); err == nil || err.Error() != "not Windows" {
		t.Fatalf("err = %v", err)
	}
	if _, err := eng.WindowsSetup(ubuntuManifest, nil); err == nil || err.Error() != "not Windows" {
		t.Fatalf("err = %v", err)
	}
}

func TestStateFileHasNoSecret(t *testing.T) {
	r := &winRunner{online: onlineList}
	f := newWinEngine(t, r, "")
	withPath := ubuntuManifest
	withPath.ManifestPath = `C:\Users\me\m.json`
	if _, err := f.eng.WindowsSetup(withPath, nil); err != nil {
		t.Fatal(err)
	}
	r.wslOn = true
	if _, err := f.eng.WindowsSetup(umbra.WindowsManifest{}, nil); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(filepath.Join(f.state, "windows-setup.json"))
	if err != nil {
		t.Fatal(err)
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(raw, &doc); err != nil {
		t.Fatal(err)
	}
	var keys []string
	for k := range doc {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	if strings.Join(keys, ",") != "distro,manifest,pending_restart,phases" {
		t.Fatalf("keys = %v", keys)
	}
	var m map[string]any
	if err := json.Unmarshal(doc["manifest"], &m); err != nil {
		t.Fatal(err)
	}
	if len(m) != 4 || m["family"] != "ubuntu" || m["theme"] != "void" || m["terminal"] != true || m["manifest_path"] != `C:\Users\me\m.json` {
		t.Fatalf("manifest = %v", m)
	}
	var phases []map[string]any
	if err := json.Unmarshal(doc["phases"], &phases); err != nil {
		t.Fatal(err)
	}
	for _, p := range phases {
		for k := range p {
			if k != "name" && k != "status" && k != "seconds" && k != "message" {
				t.Fatalf("phase key %q", k)
			}
		}
	}
	// Not "secret": the temp dir holds the test name.
	for _, bad := range []string{"password", "token"} {
		if strings.Contains(strings.ToLower(string(raw)), bad) {
			t.Fatalf("state file mentions %s: %s", bad, raw)
		}
	}
}

func TestRunOnceFailureStillSavesPendingRestart(t *testing.T) {
	r := &winRunner{online: onlineList, runOnceFail: true}
	f := newWinEngine(t, r, "")
	rep, err := f.eng.WindowsSetup(ubuntuManifest, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !rep.RestartNeeded {
		t.Fatalf("rep = %+v", rep)
	}
	p := phase(rep, "wsl_enable")
	if p.Status != "ok" || !strings.Contains(p.Message, "umbra setup --resume") ||
		!strings.Contains(p.Message, "restart Windows") || !strings.Contains(p.Message, "exit status 1") {
		t.Fatalf("wsl_enable = %+v", p)
	}
	st, err := f.eng.WindowsState()
	if err != nil {
		t.Fatal(err)
	}
	if !st.Resuming || st.Theme != umbra.ThemeVoid {
		t.Fatalf("state = %+v", st)
	}
	// The person restarts and runs `umbra setup --resume` by hand.
	r.wslOn = true
	r.calls = nil
	rep, err = f.eng.WindowsSetup(umbra.WindowsManifest{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if r.count("powershell.exe") != 0 {
		t.Fatalf("second elevate: %v", r.calls)
	}
	if rep.RestartNeeded || rep.Distro != "Ubuntu-24.04" || r.count("wsl.exe --install Ubuntu-24.04 --no-launch") != 1 {
		t.Fatalf("rep = %+v, calls = %v", rep, r.calls)
	}
}

// The --manifest path (never the password) survives the restart: a resume with no answers
// keeps it, and WindowsState gives it back for the handoff (final-review I5).
func TestManifestPathSurvivesRestart(t *testing.T) {
	r := &winRunner{online: onlineList}
	f := newWinEngine(t, r, "")
	m := ubuntuManifest
	m.ManifestPath = `C:\Users\me\m.json`
	if _, err := f.eng.WindowsSetup(m, nil); err != nil {
		t.Fatal(err)
	}
	st, err := f.eng.WindowsState()
	if err != nil {
		t.Fatal(err)
	}
	if st.ManifestPath != m.ManifestPath {
		t.Fatalf("before the restart: %+v", st)
	}
	r.wslOn = true
	if _, err := f.eng.WindowsSetup(umbra.WindowsManifest{}, nil); err != nil {
		t.Fatal(err)
	}
	if st, err = f.eng.WindowsState(); err != nil || st.ManifestPath != m.ManifestPath || !st.Ready {
		t.Fatalf("after the restart: %+v %v", st, err)
	}
	// A new run with its own answers and no manifest forgets it.
	if _, err := f.eng.WindowsSetup(ubuntuManifest, nil); err != nil {
		t.Fatal(err)
	}
	if st, _ = f.eng.WindowsState(); st.ManifestPath != "" {
		t.Fatalf("a new run kept the old path: %+v", st)
	}
}

func TestWindowsSetupPowerShell(t *testing.T) {
	r := &winRunner{wslOn: false}
	f := newWinEngine(t, r, "")
	rep, err := f.eng.WindowsSetup(umbra.WindowsManifest{Family: "powershell", Theme: umbra.ThemeUmbra, Terminal: true}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.RestartNeeded || rep.Distro != "powershell" {
		t.Fatalf("rep = %+v", rep)
	}
	if p := phase(rep, "wsl_enable"); p.Status != "skipped" {
		t.Fatalf("wsl_enable = %+v, want skipped", p)
	}
	if p := phase(rep, "distro_install"); p.Status != "ok" {
		t.Fatalf("distro_install = %+v, want ok", p)
	}
	if r.count("wsl.exe") != 0 {
		t.Fatalf("wsl.exe must not be called for powershell target: %v", r.calls)
	}
	st, err := f.eng.WindowsState()
	if err != nil || !st.Ready || st.Distro != "powershell" {
		t.Fatalf("state = %+v err=%v", st, err)
	}
}

func TestWindowsSetupNamedDistroAndRunLog(t *testing.T) {
	r := &winRunner{online: onlineList, wslOn: true, installed: []string{"archlinux"}}
	f := newWinEngine(t, r, "")
	rep, err := f.eng.WindowsSetup(umbra.WindowsManifest{
		Family:     "arch",
		DistroName: "umbra-arch",
		DistroMode: "new",
		Theme:      umbra.ThemeUmbra,
	}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if rep.Distro != "umbra-arch" {
		t.Fatalf("distro = %q, want umbra-arch", rep.Distro)
	}
	if r.count("wsl.exe --install archlinux --name umbra-arch --no-launch") != 1 {
		t.Fatalf("calls = %v", r.calls)
	}
	if rep.LogPath == "" {
		t.Fatal("expected non-empty LogPath")
	}
	raw, err := os.ReadFile(rep.LogPath)
	if err != nil || !strings.Contains(string(raw), "umbra-arch installed") {
		t.Fatalf("log %s: err=%v content=%q", rep.LogPath, err, string(raw))
	}
}

func TestWindowsStateDetectsExistingPowerShell(t *testing.T) {
	r := &winRunner{online: onlineList, wslOn: true}
	f := newWinEngine(t, r, "")
	fragDir := filepath.Join(f.lad, "Microsoft", "Windows Terminal", "Fragments", "Umbra")
	if err := os.MkdirAll(fragDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(fragDir, "umbra-powershell.json"), []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := f.eng.WindowsState()
	if err != nil {
		t.Fatal(err)
	}
	found := false
	for _, d := range st.Distros {
		if d.Family == "powershell" && d.HasExisting() {
			found = true
		}
	}
	if !found {
		t.Fatalf("expected powershell target to be marked installed: %+v", st.Distros)
	}
}

// The prompt chosen on Windows reaches the bootstrap, which runs without the profile and whatever
// the default policy is, and stays for the handoff.
func TestWindowsPowerShellBootstrapArgs(t *testing.T) {
	r := &winRunner{policy: "MachinePolicy=Undefined\nUserPolicy=Undefined\nCurrentUser=Undefined\nLocalMachine=Restricted\n"}
	f := newWinEngine(t, r, "")
	src := t.TempDir()
	script := filepath.Join(src, "config", "powershell", "bootstrap.ps1")
	if err := os.MkdirAll(filepath.Dir(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(script, []byte("# stub\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	f.eng.opts.SourceDir = src
	if _, err := f.eng.WindowsSetup(umbra.WindowsManifest{Family: "powershell", Theme: umbra.ThemeVoid, Prompt: umbra.PromptZen, Terminal: true}, nil); err != nil {
		t.Fatal(err)
	}
	if want := "pwsh -NoProfile -ExecutionPolicy Bypass -File " + script + " -Theme void -Prompt zen"; r.count(want) != 1 {
		t.Fatalf("calls = %v, want %s", r.calls, want)
	}
	if cmd, _ := readFragmentPwsh(f.lad); cmd != "pwsh.exe -NoLogo -ExecutionPolicy RemoteSigned" {
		t.Fatalf("terminal profile = %q", cmd)
	}
	if st, err := f.eng.WindowsState(); err != nil || st.Prompt != umbra.PromptZen {
		t.Fatalf("state = %+v, %v", st, err)
	}
	if c := f.eng.powershellDoctorChecks(context.Background()); len(c) != 1 || c[0].Status != umbra.CheckPass {
		t.Fatalf("doctor = %+v", c)
	}
}

// A Group Policy that stops scripts is named before anything is written, and by doctor.
func TestWindowsPowerShellBlockedByGroupPolicy(t *testing.T) {
	r := &winRunner{policy: "MachinePolicy=AllSigned\nUserPolicy=Undefined\nCurrentUser=Bypass\nLocalMachine=Bypass\n"}
	f := newWinEngine(t, r, "")
	_, err := f.eng.WindowsSetup(umbra.WindowsManifest{Family: "powershell", Theme: umbra.ThemeUmbra, Terminal: true}, nil)
	if err == nil || !strings.Contains(err.Error(), "Group Policy (MachinePolicy: AllSigned)") || !strings.Contains(err.Error(), "IT team") {
		t.Fatalf("err = %v", err)
	}
	if r.count("pwsh") != 1 {
		t.Fatalf("calls = %v", r.calls)
	}
	c := f.eng.powershellDoctorChecks(context.Background())
	if len(c) != 1 || c[0].Status != umbra.CheckWarn || !strings.Contains(c[0].Hint, "RemoteSigned") {
		t.Fatalf("doctor = %+v", c)
	}
	// Someone who only uses WSL is not told about a policy that does not matter to them.
	r.policy = "MachinePolicy=Undefined\nLocalMachine=Restricted\n"
	if c := f.eng.powershellDoctorChecks(context.Background()); c != nil {
		t.Fatalf("doctor without Umbra's PowerShell = %+v", c)
	}
}

func TestUpdateToolsRemovesDone(t *testing.T) {
	f := newWinEngine(t, &winRunner{}, "")
	fish := filepath.Join(f.eng.opts.HomeDir, ".config", "fish")
	if err := os.MkdirAll(filepath.Join(fish, "conf.d"), 0o755); err != nil {
		t.Fatal(err)
	}
	for p, body := range map[string]string{"conf.d/done.fish": "# done\n", "fish_plugins": "franciscolourenco/done@1.21.1\n"} {
		if err := os.WriteFile(filepath.Join(fish, filepath.FromSlash(p)), []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := f.eng.UpdateTools(context.Background(), umbra.UpdateOptions{Tools: true, Latest: true}, nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(fish, "conf.d", "done.fish")); !os.IsNotExist(err) {
		t.Fatalf("done.fish is still there: %v", err)
	}
}
