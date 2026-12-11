package runtime

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/internal/fishplug"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

// fakeFish gives the engine one fisher pin and a download that serves it. With good false the
// pinned checksum is wrong.
func fakeFish(t *testing.T, e *engine, good bool) {
	t.Helper()
	var buf bytes.Buffer
	zw := gzip.NewWriter(&buf)
	tw := tar.NewWriter(zw)
	body := "function fisher; end\n"
	_ = tw.WriteHeader(&tar.Header{Name: "fisher-4.4.8/functions/fisher.fish", Mode: 0o644, Size: int64(len(body)), Typeflag: tar.TypeReg})
	_, _ = tw.Write([]byte(body))
	_ = tw.Close()
	_ = zw.Close()
	tgz := buf.Bytes()
	sum, err := fishplug.TarballChecksum(bytes.NewReader(tgz))
	if err != nil {
		t.Fatal(err)
	}
	if !good {
		sum = strings.Repeat("0", 64)
	}
	url := "https://codeload.example/fisher"
	e.fishPins = []fishplug.Pin{{Repo: "jorgebucaran/fisher", Ref: "4.4.8", URL: url, SHA256: sum}}
	e.fishGet = func(u string) (io.ReadCloser, error) {
		if u != url {
			return nil, os.ErrNotExist
		}
		return io.NopCloser(bytes.NewReader(tgz)), nil
	}
}

func withShell(name umbra.ShellName, makeDefault *bool) umbra.SetupManifest {
	m := minimal()
	m.Shell = umbra.SetupShell{Name: name, MakeDefault: makeDefault}
	return m
}

func chshCalls(calls []string) []string {
	var out []string
	for _, c := range calls {
		if strings.Contains(c, "chsh") {
			out = append(out, strings.TrimSpace(c))
		}
	}
	return out
}

func TestShellStageSetsTheLoginShell(t *testing.T) {
	r := &flakyRunner{}
	eng, state := setupEngine(t, r)
	rep, err := eng.Setup(withShell(umbra.ShellFish, nil), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	if got := chshCalls(r.calls); !slices.Equal(got, []string{"sudo chsh -s /usr/bin/fish robert"}) {
		t.Fatalf("chsh calls = %v", got)
	}
	if !slices.ContainsFunc(r.calls, func(c string) bool { return strings.HasSuffix(c, "apt-get install -y --no-install-recommends fish") }) {
		t.Fatalf("fish was not installed: %v", r.calls)
	}
	for _, c := range r.calls {
		if strings.Contains(c, "zsh") {
			t.Fatalf("zsh was touched for a fish choice: %q", c)
		}
	}
	home := filepath.Join(filepath.Dir(state), "home")
	if b, _ := os.ReadFile(filepath.Join(home, ".config", "fish", "fish_plugins")); string(b) != "jorgebucaran/fisher@4.4.8\n" {
		t.Fatalf("fish_plugins = %q", b)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "fish", "conf.d", "umbra.fish")); err != nil {
		t.Fatalf("the fish config was not deployed: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".zshrc")); !os.IsNotExist(err) {
		t.Fatal("zshrc deployed for a fish choice")
	}
}

func TestShellStageKeepsTheLoginShellWhenAsked(t *testing.T) {
	f := false
	r := &flakyRunner{}
	eng, _ := setupEngine(t, r)
	if _, err := eng.Setup(withShell(umbra.ShellFish, &f), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil); err != nil {
		t.Fatal(err)
	}
	if got := chshCalls(r.calls); len(got) != 0 {
		t.Fatalf("chsh ran with make_default false: %v", got)
	}
}

func TestShellStageKeepsOmarchysLoginShell(t *testing.T) {
	r := &flakyRunner{}
	tmp := t.TempDir()
	probe := ubuntu
	probe.user = true
	probe.env = map[string]string{"USER": "robert", "OMARCHY_PATH": "/home/tester/.local/share/omarchy"}
	probe.files = map[string]string{"/etc/os-release": "ID=arch\n"}
	probe.bins = map[string]bool{"pacman": true, "git": true, "mise": true}
	eng := newTestEngine(t, probe, r, tmp, filepath.Join(tmp, "state"))
	rep, err := eng.Setup(withShell(umbra.ShellFish, nil), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	if got := chshCalls(r.calls); len(got) != 0 {
		t.Fatalf("chsh ran on Omarchy: %v", got)
	}
	if !slices.ContainsFunc(r.calls, func(c string) bool { return strings.HasSuffix(c, "pacman -S --needed --noconfirm fish") }) {
		t.Fatalf("fish was not installed: %v", r.calls)
	}
}

func TestShellStageBashChangesNothing(t *testing.T) {
	r := &flakyRunner{}
	eng, state := setupEngine(t, r)
	rep, err := eng.Setup(withShell(umbra.ShellBash, nil), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	if got := stageStatus(rep)[umbra.StageShell]; got != umbra.StageOK {
		t.Fatalf("shell stage = %q", got)
	}
	for _, c := range r.calls {
		if strings.Contains(c, "fish") || strings.Contains(c, "zsh") || strings.Contains(c, "chsh") {
			t.Fatalf("bash ran %q", c)
		}
	}
	home := filepath.Join(filepath.Dir(state), "home")
	for _, p := range []string{".zshrc", filepath.Join(".config", "fish")} {
		if _, err := os.Stat(filepath.Join(home, p)); !os.IsNotExist(err) {
			t.Fatalf("%s exists for a bash choice", p)
		}
	}
}

func TestShellStageFailureStopsTheRun(t *testing.T) {
	r := &flakyRunner{}
	eng, _ := setupEngine(t, r)
	fakeFish(t, eng.(*engine), false)
	rep, err := eng.Setup(withShell(umbra.ShellFish, nil), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err == nil || rep.OK || !strings.Contains(err.Error(), "jorgebucaran/fisher") {
		t.Fatalf("want a failure naming the plugin, got %+v, %v", rep, err)
	}
	st := stageStatus(rep)
	if st[umbra.StageShell] != umbra.StageFailed || st[umbra.StageTools] != umbra.StageNotRun {
		t.Fatalf("statuses = %v, want shell failed, tools not_run", st)
	}
}

// appendCall is the call that adds path to the shells file, as the fake runner records it.
func appendCall(prefix, path, file string) string {
	return "sudo sh -c " + `printf '%s%s\n' "$1" "$2" >> "$3"` + " sh " + prefix + " " + path + " " + file
}

func shellsFile(state string) string {
	return filepath.Join(filepath.Dir(state), "fsroot", "etc", "shells")
}

func shellsCalls(calls []string) []string {
	var out []string
	for _, c := range calls {
		if strings.Contains(c, "printf '%s%s") {
			out = append(out, c)
		}
	}
	return out
}

func TestShellStageAddsTheShellToEtcShells(t *testing.T) {
	r := &flakyRunner{}
	eng, state := setupEngine(t, r)
	if _, err := eng.Setup(withShell(umbra.ShellFish, nil), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil); err != nil {
		t.Fatal(err)
	}
	want := appendCall("", "/usr/bin/fish", shellsFile(state))
	if got := shellsCalls(r.calls); !slices.Equal(got, []string{want}) {
		t.Fatalf("shells calls = %q, want %q", got, want)
	}
}

func TestShellStageLeavesAListedShellAlone(t *testing.T) {
	r := &flakyRunner{}
	eng, state := setupEngine(t, r)
	if err := os.WriteFile(shellsFile(state), []byte("/bin/sh\n/usr/bin/fish\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Setup(withShell(umbra.ShellFish, nil), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil); err != nil {
		t.Fatal(err)
	}
	if got := shellsCalls(r.calls); len(got) != 0 {
		t.Fatalf("a listed shell was added again: %q", got)
	}
}

func TestShellStageKeepsTheLastShellsLineWhole(t *testing.T) {
	r := &flakyRunner{}
	eng, state := setupEngine(t, r)
	if err := os.WriteFile(shellsFile(state), []byte("/bin/sh\n/bin/bash"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Setup(withShell(umbra.ShellFish, nil), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil); err != nil {
		t.Fatal(err)
	}
	want := appendCall("\n", "/usr/bin/fish", shellsFile(state))
	if got := shellsCalls(r.calls); !slices.Equal(got, []string{want}) {
		t.Fatalf("shells calls = %q, want %q", got, want)
	}
}

func TestShellStageDoesNotCreateEtcShells(t *testing.T) {
	r := &flakyRunner{}
	eng, state := setupEngine(t, r)
	if err := os.Remove(shellsFile(state)); err != nil {
		t.Fatal(err)
	}
	if _, err := eng.Setup(withShell(umbra.ShellFish, nil), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil); err != nil {
		t.Fatal(err)
	}
	if got := shellsCalls(r.calls); len(got) != 0 {
		t.Fatalf("created /etc/shells: %q", got)
	}
	if len(chshCalls(r.calls)) != 1 {
		t.Fatalf("chsh calls = %v, want it to run and report", chshCalls(r.calls))
	}
}

// whereRunner answers `command -v` with a path.
type whereRunner struct {
	flakyRunner
	where string
}

func (w *whereRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	if name == "sh" && len(args) > 1 && strings.Contains(args[1], "command -v") {
		w.calls = append(w.calls, name+" "+strings.Join(args, " "))
		return w.where + "\n", nil
	}
	return w.flakyRunner.Run(ctx, name, args...)
}

func TestShellStageUsesTheShellsRealPath(t *testing.T) {
	r := &whereRunner{where: "/usr/local/bin/fish"}
	tmp := t.TempDir()
	probe := ubuntu
	probe.user = true
	probe.env = map[string]string{"USER": "robert"}
	eng := newTestEngine(t, probe, r, tmp, filepath.Join(tmp, "state"))
	if _, err := eng.Setup(withShell(umbra.ShellFish, nil), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil); err != nil {
		t.Fatal(err)
	}
	if got := chshCalls(r.calls); !slices.Equal(got, []string{"sudo chsh -s /usr/local/bin/fish robert"}) {
		t.Fatalf("chsh calls = %v", got)
	}
}

func TestShellStageIsSkippedOutsideLinux(t *testing.T) {
	tmp := t.TempDir()
	probe := stubProbe{goos: "darwin", goarch: "arm64", user: true, bins: map[string]bool{"brew": true, "git": true, "mise": true}, env: map[string]string{"USER": "robert"}}
	eng := newTestEngine(t, probe, &flakyRunner{}, tmp, filepath.Join(tmp, "state"))
	rep, err := eng.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if got := stageStatus(rep)[umbra.StageShell]; got != umbra.StageSkipped {
		t.Fatalf("shell stage on macOS = %q", got)
	}
	// macOS has no shell stage: it keeps its zsh package and ~/.zshrc, and gets no fish config.
	home := filepath.Join(tmp, "home")
	if _, err := os.Stat(filepath.Join(home, ".zshrc")); err != nil {
		t.Fatalf("macOS setup did not deploy ~/.zshrc: %v", err)
	}
	if _, err := os.Stat(filepath.Join(home, ".config", "fish")); !os.IsNotExist(err) {
		t.Fatalf("macOS setup deployed a fish config: %v", err)
	}
}

func TestNeedsRootCountsALoginShell(t *testing.T) {
	plan := umbra.Plan{Environment: umbra.Environment{OS: umbra.OSLinux}}
	if needsRoot(plan, umbra.SetupShell{Name: umbra.ShellBash}) {
		t.Fatal("bash needs no root")
	}
	if !needsRoot(plan, umbra.SetupShell{Name: umbra.ShellFish}) {
		t.Fatal("a login shell to set is root work")
	}
	f := false
	if needsRoot(plan, umbra.SetupShell{Name: umbra.ShellFish, MakeDefault: &f}) {
		t.Fatal("make_default false sets no login shell")
	}
	plan.Environment.OS = umbra.OSDarwin
	if needsRoot(plan, umbra.SetupShell{Name: umbra.ShellFish}) {
		t.Fatal("macOS has no login shell to set")
	}
	plan.Environment.OS = umbra.OSLinux
	plan.Environment.IsOmarchy = true
	if needsRoot(plan, umbra.SetupShell{Name: umbra.ShellFish}) {
		t.Fatal("Omarchy keeps its login shell")
	}
}

// sudoFails is a system where `sudo -n true` fails: any run that asks for sudo is refused.
type sudoFails struct{ flakyRunner }

func (s *sudoFails) Run(ctx context.Context, name string, args ...string) (string, error) {
	if name == "sudo" {
		s.calls = append(s.calls, name+" "+strings.Join(args, " "))
		return "", errors.New("sudo: a password is required")
	}
	return s.flakyRunner.Run(ctx, name, args...)
}

func TestMacOSSetupNeverAsksForSudo(t *testing.T) {
	r := &sudoFails{}
	tmp := t.TempDir()
	probe := stubProbe{goos: "darwin", goarch: "arm64", user: true, bins: map[string]bool{"brew": true, "git": true, "mise": true}, env: map[string]string{"USER": "robert"}}
	eng := newTestEngine(t, probe, r, tmp, filepath.Join(tmp, "state"))
	rep, err := eng.Setup(withShell(umbra.ShellFish, nil), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("macOS setup: %+v, %v", rep, err)
	}
	if !slices.ContainsFunc(r.calls, func(c string) bool { return strings.HasPrefix(c, "brew install") }) {
		t.Fatalf("no brew install ran, so the plan had no package action: %v", r.calls)
	}
	for _, c := range r.calls {
		if strings.HasPrefix(c, "sudo") && c != "sudo -n true" {
			t.Fatalf("macOS ran %q", c)
		}
	}
}

func TestShellStageFailsWhenEtcShellsCannotBeRead(t *testing.T) {
	r := &flakyRunner{}
	eng, state := setupEngine(t, r)
	// A directory where the file should be: reading it fails with something other than not-exist.
	if err := os.Remove(shellsFile(state)); err != nil {
		t.Fatal(err)
	}
	if err := os.Mkdir(shellsFile(state), 0o755); err != nil {
		t.Fatal(err)
	}
	rep, err := eng.Setup(withShell(umbra.ShellFish, nil), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err == nil || !strings.Contains(err.Error(), "/etc/shells") {
		t.Fatalf("err = %v, want a read failure", err)
	}
	if got := stageStatus(rep)[umbra.StageShell]; got != umbra.StageFailed {
		t.Fatalf("shell stage = %q", got)
	}
	if len(chshCalls(r.calls)) != 0 {
		t.Fatal("chsh ran after the failure")
	}
}
