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

// fakeZsh gives the engine pinned Zsh/Antidote tarballs served in memory.
func fakeZsh(t *testing.T, e *engine, good bool) {
	t.Helper()
	specs := []struct {
		repo, ref, entry, body string
	}{
		{"mattmc3/antidote", "v2.4.0", "antidote.zsh", "# antidote\n"},
		{"Aloxaf/fzf-tab", "v1.3.0", "fzf-tab.plugin.zsh", "# fzf-tab\n"},
		{"zsh-users/zsh-completions", "0.36.0", "src/_umbra", "#compdef umbra\n"},
		{"zsh-users/zsh-autosuggestions", "v0.7.1", "zsh-autosuggestions.zsh", "# autosuggestions\n"},
		{"zdharma-continuum/fast-syntax-highlighting", "v1.56", "fast-syntax-highlighting.plugin.zsh", "# fsh\n"},
	}
	blobs := make(map[string][]byte, len(specs))
	pins := make([]fishplug.Pin, 0, len(specs))
	for _, s := range specs {
		var buf bytes.Buffer
		zw := gzip.NewWriter(&buf)
		tw := tar.NewWriter(zw)
		top := strings.ReplaceAll(s.repo, "/", "-") + "-" + s.ref
		_ = tw.WriteHeader(&tar.Header{Name: top + "/" + s.entry, Mode: 0o644, Size: int64(len(s.body)), Typeflag: tar.TypeReg})
		_, _ = tw.Write([]byte(s.body))
		_ = tw.Close()
		_ = zw.Close()
		tgz := buf.Bytes()
		sum, err := fishplug.TarballAllChecksum(bytes.NewReader(tgz))
		if err != nil {
			t.Fatal(err)
		}
		if !good && s.repo == "Aloxaf/fzf-tab" {
			sum = strings.Repeat("0", 64)
		}
		url := "https://codeload.example/zsh/" + s.repo
		blobs[url] = tgz
		pins = append(pins, fishplug.Pin{Repo: s.repo, Ref: s.ref, URL: url, SHA256: sum})
	}
	e.zshPins = pins
	e.zshGet = func(u string) (io.ReadCloser, error) {
		data, ok := blobs[u]
		if !ok {
			return nil, os.ErrNotExist
		}
		return io.NopCloser(bytes.NewReader(data)), nil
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
	if got := chshCalls(r.calls); !slices.Equal(got, []string{"sudo -n chsh -s /usr/bin/fish robert"}) {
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
	fishCfg, err := os.ReadFile(filepath.Join(home, ".config", "fish", "conf.d", "umbra.fish"))
	if err != nil {
		t.Fatalf("the fish config was not deployed: %v", err)
	}
	for _, want := range []string{`bind \e\  _umbra_spotlight`, `bind \e/ _umbra_spotlight`, `bind \x1f _umbra_spotlight`} {
		if !strings.Contains(string(fishCfg), want) {
			t.Errorf("umbra.fish missing %q:\n%s", want, fishCfg)
		}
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
	if _, err := os.Stat(filepath.Join(home, ".bashrc.d", "umbra.bash")); err != nil {
		t.Fatalf("~/.bashrc.d/umbra.bash was not deployed: %v", err)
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
	return "sudo -n sh -c " + `printf '%s%s\n' "$1" "$2" >> "$3"` + " sh " + prefix + " " + path + " " + file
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
	if got := chshCalls(r.calls); !slices.Equal(got, []string{"sudo -n chsh -s /usr/local/bin/fish robert"}) {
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

func TestShellStageZshInstallsPluginsAndDeploysModules(t *testing.T) {
	for _, tc := range []struct {
		name   string
		probe  stubProbe
		pmTail string
	}{
		{
			name:   "apt",
			probe:  ubuntu,
			pmTail: "apt-get install -y --no-install-recommends ",
		},
		{
			name: "pacman",
			probe: func() stubProbe {
				p := ubuntu
				p.files = map[string]string{"/etc/os-release": "ID=arch\n"}
				p.bins = map[string]bool{"pacman": true, "git": true, "mise": true}
				return p
			}(),
			pmTail: "pacman -S --needed --noconfirm ",
		},
		{
			name: "dnf",
			probe: func() stubProbe {
				p := ubuntu
				p.files = map[string]string{"/etc/os-release": "ID=fedora\n"}
				p.bins = map[string]bool{"dnf": true, "git": true, "mise": true}
				return p
			}(),
			pmTail: "dnf install -y ",
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := &flakyRunner{}
			tmp := t.TempDir()
			probe := tc.probe
			probe.user = true
			probe.env = map[string]string{"USER": "robert"}
			state := filepath.Join(tmp, "state")
			home := filepath.Join(tmp, "home")
			if err := os.MkdirAll(home, 0o755); err != nil {
				t.Fatal(err)
			}
			const localLine = "# my local zsh config\nexport LOCAL_ONLY=1\n"
			if err := os.WriteFile(filepath.Join(home, ".zshrc.local"), []byte(localLine), 0o644); err != nil {
				t.Fatal(err)
			}
			eng := newTestEngine(t, probe, r, tmp, state)
			rep, err := eng.Setup(withShell(umbra.ShellZsh, nil), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
			if err != nil || !rep.OK {
				t.Fatalf("setup: %+v, %v", rep, err)
			}
			if !slices.ContainsFunc(r.calls, func(c string) bool { return strings.HasSuffix(c, tc.pmTail+"zsh") }) {
				t.Errorf("missing package install %q; calls=%v", tc.pmTail+"zsh", r.calls)
			}
			for _, dropped := range []string{"zsh-autosuggestions", "zsh-syntax-highlighting"} {
				wantSuffix := tc.pmTail + dropped
				if slices.ContainsFunc(r.calls, func(c string) bool { return strings.HasSuffix(c, wantSuffix) }) {
					t.Errorf("OS package %q should not be installed; calls=%v", dropped, r.calls)
				}
			}
			zshrcBytes, err := os.ReadFile(filepath.Join(home, ".zshrc"))
			if err != nil {
				t.Fatalf("missing ~/.zshrc: %v", err)
			}
			zshrc := string(zshrcBytes)
			// mise shims on PATH before tool checks / activate / starship / zoxide.
			shimsIdx := strings.Index(zshrc, ".local/share/mise/shims")
			actIdx := strings.Index(zshrc, "mise activate zsh")
			starIdx := strings.Index(zshrc, "starship init zsh")
			zoxIdx := strings.Index(zshrc, "zoxide init zsh")
			if shimsIdx < 0 || actIdx < 0 || starIdx < 0 || zoxIdx < 0 ||
				!(shimsIdx < actIdx && shimsIdx < starIdx && shimsIdx < zoxIdx) {
				t.Fatalf("zshrc PATH order wrong:\n%s", zshrc)
			}
			// Every module listed in the loop must be deployed.
			for _, line := range strings.Split(zshrc, "\n") {
				if strings.HasPrefix(strings.TrimSpace(line), "for _zsh_module in ") {
					list := strings.TrimPrefix(strings.TrimSpace(line), "for _zsh_module in ")
					list = strings.TrimSuffix(list, "; do")
					for _, mod := range strings.Fields(list) {
						p := filepath.Join(home, ".config", "zsh", mod+".zsh")
						if _, err := os.Stat(p); err != nil {
							t.Errorf("zshrc sources module %q, but %s was not deployed: %v", mod, p, err)
						}
					}
				}
			}
			fzfBytes, err := os.ReadFile(filepath.Join(home, ".config", "zsh", "fzf.zsh"))
			if err != nil || !strings.Contains(string(fzfBytes), "source <(fzf --zsh)") {
				t.Fatalf("fzf.zsh = %q, err=%v", fzfBytes, err)
			}
			plugBytes, err := os.ReadFile(filepath.Join(home, ".config", "zsh", "plugins.zsh"))
			if err != nil {
				t.Fatal(err)
			}
			plugs := string(plugBytes)
			if !strings.Contains(plugs, "plugins.zsh") || !strings.Contains(plugs, "antidote") {
				t.Fatalf("plugins.zsh must load static Antidote bundle:\n%s", plugs)
			}
			// Static bundle installed under ~/.cache/zsh/plugins.zsh with fzf-tab -> autosuggestions -> fast-syntax-highlighting.
			bundleBytes, err := os.ReadFile(filepath.Join(home, ".cache", "zsh", "plugins.zsh"))
			if err != nil {
				t.Fatalf("missing static zsh plugins bundle: %v", err)
			}
			bundle := string(bundleBytes)
			tabIdx := strings.Index(bundle, "Aloxaf/fzf-tab/fzf-tab.plugin.zsh")
			autoIdx := strings.Index(bundle, "zsh-users/zsh-autosuggestions/zsh-autosuggestions.zsh")
			fshIdx := strings.Index(bundle, "zdharma-continuum/fast-syntax-highlighting/fast-syntax-highlighting.plugin.zsh")
			if tabIdx < 0 || autoIdx < 0 || fshIdx < 0 || !(tabIdx < autoIdx && autoIdx < fshIdx) {
				t.Fatalf("static bundle load order wrong:\n%s", bundle)
			}
			if _, err := os.Stat(filepath.Join(home, ".config", "zsh", ".zsh_plugins.txt")); err != nil {
				t.Fatalf("missing .zsh_plugins.txt: %v", err)
			}
			if _, err := os.Stat(filepath.Join(home, ".cache", "umbra", "cmd-hints.tsv")); err != nil {
				t.Fatalf("missing cmd-hints.tsv: %v", err)
			}
			hintsBytes, err := os.ReadFile(filepath.Join(home, ".config", "zsh", "hints.zsh"))
			if err != nil {
				t.Fatalf("missing hints.zsh: %v", err)
			}
			for _, want := range []string{`bindkey '\e '`, `bindkey '\e/'`, `bindkey '^_'`} {
				if !strings.Contains(string(hintsBytes), want) {
					t.Errorf("hints.zsh missing %q:\n%s", want, hintsBytes)
				}
			}
			colorsBytes, err := os.ReadFile(filepath.Join(home, ".config", "zsh", "colors.zsh"))
			if err != nil || !strings.Contains(string(colorsBytes), "FZF_DEFAULT_OPTS") {
				t.Fatalf("colors.zsh = %q, err=%v", colorsBytes, err)
			}
			localAfter, _ := os.ReadFile(filepath.Join(home, ".zshrc.local"))
			if string(localAfter) != localLine {
				t.Fatalf("~/.zshrc.local was modified: %q", localAfter)
			}
			// Re-run changes nothing.
			rep2, err := eng.Setup(withShell(umbra.ShellZsh, nil), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
			if err != nil || !rep2.OK {
				t.Fatalf("re-run: %+v, %v", rep2, err)
			}
			for _, s := range rep2.Stages {
				if s.Name == umbra.StageConfig && s.Counts["configs_changed"] != 0 {
					t.Fatalf("re-run changed %d configs", s.Counts["configs_changed"])
				}
			}
		})
	}
}

func TestShellStageZshBadChecksumFails(t *testing.T) {
	r := &flakyRunner{}
	eng, _ := setupEngine(t, r)
	fakeZsh(t, eng.(*engine), false)
	rep, err := eng.Setup(withShell(umbra.ShellZsh, nil), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err == nil && rep.OK {
		t.Fatalf("expected setup failure for bad zsh checksum, got %+v", rep)
	}
	if got := stageStatus(rep)[umbra.StageShell]; got != umbra.StageFailed {
		t.Fatalf("shell stage = %q, want failed", got)
	}
}

func TestShellStageBashDeploysUmbraBashAndMarkedHook(t *testing.T) {
	r := &flakyRunner{}
	eng, state := setupEngine(t, r)
	home := filepath.Join(filepath.Dir(state), "home")
	if err := os.MkdirAll(home, 0o755); err != nil {
		t.Fatal(err)
	}
	const userLine = "export MY_CUSTOM=1\n"
	if err := os.WriteFile(filepath.Join(home, ".bashrc"), []byte(userLine), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err := eng.Setup(withShell(umbra.ShellBash, nil), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil || !rep.OK {
		t.Fatalf("setup: %+v, %v", rep, err)
	}
	bashCfg, err := os.ReadFile(filepath.Join(home, ".bashrc.d", "umbra.bash"))
	if err != nil {
		t.Fatalf("missing umbra.bash: %v", err)
	}
	for _, want := range []string{".local/bin", ".local/share/mise/shims", "mise activate bash", "starship init bash", "zoxide init bash", `eval "$(fzf --bash)"`} {
		if !strings.Contains(string(bashCfg), want) {
			t.Errorf("umbra.bash missing %q:\n%s", want, bashCfg)
		}
	}
	rcBytes, err := os.ReadFile(filepath.Join(home, ".bashrc"))
	if err != nil {
		t.Fatal(err)
	}
	rc := string(rcBytes)
	if !strings.Contains(rc, userLine) {
		t.Fatalf("user line lost from ~/.bashrc:\n%s", rc)
	}
	if strings.Count(rc, "# >>> umbra >>>") != 1 || strings.Count(rc, "# <<< umbra <<<") != 1 {
		t.Fatalf("expected exactly one marked block in ~/.bashrc:\n%s", rc)
	}
	if !strings.Contains(rc, ".bashrc.d/umbra.bash") {
		t.Fatalf("~/.bashrc does not source umbra.bash:\n%s", rc)
	}
	// Idempotent re-run.
	rep2, err := eng.Setup(withShell(umbra.ShellBash, nil), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil || !rep2.OK {
		t.Fatalf("re-run: %+v, %v", rep2, err)
	}
	for _, s := range rep2.Stages {
		if s.Name == umbra.StageConfig && (s.Counts["configs_changed"] != 0 || s.Counts["os_hooks"] != 0) {
			t.Fatalf("re-run was not idempotent: %+v", s.Counts)
		}
	}
	rc2, _ := os.ReadFile(filepath.Join(home, ".bashrc"))
	if string(rc2) != rc {
		t.Fatalf("re-run altered ~/.bashrc:\n%s", rc2)
	}
	// Uninstall removes umbra.bash and the marked block while preserving user lines.
	if _, err := eng.Uninstall(nil); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(home, ".bashrc.d", "umbra.bash")); !os.IsNotExist(err) {
		t.Fatal("umbra.bash still exists after uninstall")
	}
	rc3Bytes, _ := os.ReadFile(filepath.Join(home, ".bashrc"))
	rc3 := string(rc3Bytes)
	if !strings.Contains(rc3, "export MY_CUSTOM=1") || strings.Contains(rc3, "# >>> umbra >>>") {
		t.Fatalf("~/.bashrc after uninstall:\n%s", rc3)
	}
}
