package runtime

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/internal/winsys"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

type doctorRunner struct {
	calls [][]string
	fn    func(name string, args ...string) (string, error)
}

func (d *doctorRunner) Run(_ context.Context, name string, args ...string) (string, error) {
	d.calls = append(d.calls, append([]string{name}, args...))
	if d.fn != nil {
		return d.fn(name, args...)
	}
	return "", nil
}

func (d *doctorRunner) LookPath(string) bool { return true }

func checkByName(rep umbra.DoctorReport, name string) (umbra.CheckResult, bool) {
	for _, c := range rep.Checks {
		if c.Name == name {
			return c, true
		}
	}
	return umbra.CheckResult{}, false
}

func saveWinDistro(t *testing.T, stateDir, distro string) {
	t.Helper()
	err := saveWindowsSaved(filepath.Join(stateDir, windowsStateFile), windowsSaved{
		Manifest: umbra.WindowsManifest{Family: "arch", Theme: umbra.ThemeUmbra, Terminal: true},
		Distro:   distro,
	})
	if err != nil {
		t.Fatal(err)
	}
}

func TestWindowsDoctorFailsWhenDistroNotRestarted(t *testing.T) {
	tmp := t.TempDir()
	lad := filepath.Join(tmp, "LocalAppData")
	state := filepath.Join(tmp, "state")
	saveWinDistro(t, state, "archlinux")

	dr := &doctorRunner{fn: func(_ string, args ...string) (string, error) {
		switch {
		case slices.Contains(args, "/etc/wsl.conf"):
			return "[boot]\nsystemd=true\n\n[user]\ndefault=rocker\n", nil
		case slices.Contains(args, "getent"):
			return "rocker:x:1000:1000::/home/rocker:/usr/bin/fish\n", nil
		case slices.Contains(args, "id -un"):
			return "root\n", nil
		}
		return "", nil
	}}
	probe := stubProbe{goos: "windows", goarch: "amd64", home: filepath.Join(tmp, "home"),
		env: map[string]string{"LOCALAPPDATA": lad}, bins: map[string]bool{"winget": true, "git": true, "mise": true}}
	eng, err := NewEngine(Options{Probe: probe, Runner: dr, HomeDir: filepath.Join(tmp, "home"), StateDir: state})
	if err != nil {
		t.Fatal(err)
	}
	rep, err := eng.Doctor(umbra.Selection{Mode: umbra.ModePersonal})
	if err != nil {
		t.Fatal(err)
	}
	chk, ok := checkByName(rep, "wsl-fresh-login")
	if !ok {
		t.Fatalf("missing wsl-fresh-login check in %+v", rep.Checks)
	}
	if chk.Status != umbra.CheckFail || !strings.Contains(chk.Hint, "Run `wsl --terminate archlinux` and reopen.") {
		t.Fatalf("check = %+v", chk)
	}
	if rep.OK() {
		t.Fatal("doctor must fail when default WSL login is root instead of setup user")
	}
}

func TestWindowsDoctorPassesForAllShellsAfterRestart(t *testing.T) {
	for _, shell := range []string{"fish", "zsh", "bash"} {
		t.Run(shell, func(t *testing.T) {
			tmp := t.TempDir()
			lad := filepath.Join(tmp, "LocalAppData")
			state := filepath.Join(tmp, "state")
			saveWinDistro(t, state, "archlinux")

			frag, err := winsys.FragmentWithUser("archlinux", "rocker", umbra.ThemeUmbra, "JetBrainsMono Nerd Font")
			if err != nil {
				t.Fatal(err)
			}
			if _, err := winsys.WriteFragment(lad, frag); err != nil {
				t.Fatal(err)
			}

			shellPath := "/usr/bin/" + shell
			dr := &doctorRunner{fn: func(_ string, args ...string) (string, error) {
				switch {
				case slices.Contains(args, "/etc/wsl.conf"):
					return "[boot]\nsystemd=true\n\n[user]\ndefault=rocker\n", nil
				case slices.Contains(args, "getent"):
					return "rocker:x:1000:1000::/home/rocker:" + shellPath + "\n", nil
				case slices.Contains(args, "id -un"):
					return "rocker\n", nil
				case slices.Contains(args, "-lic"):
					return "USER=rocker\nSHELL=" + shellPath + "\nSTARSHIP_CFG=ok\n", nil
				}
				return "", nil
			}}
			probe := stubProbe{goos: "windows", goarch: "amd64", home: filepath.Join(tmp, "home"),
				env: map[string]string{"LOCALAPPDATA": lad}, bins: map[string]bool{"winget": true, "git": true, "mise": true}}
			eng, err := NewEngine(Options{Probe: probe, Runner: dr, HomeDir: filepath.Join(tmp, "home"), StateDir: state})
			if err != nil {
				t.Fatal(err)
			}
			rep, err := eng.Doctor(umbra.Selection{Mode: umbra.ModePersonal})
			if err != nil {
				t.Fatal(err)
			}
			for _, name := range []string{"wsl-fresh-login", "wsl-terminal-profile"} {
				chk, ok := checkByName(rep, name)
				if !ok || chk.Status != umbra.CheckPass {
					t.Fatalf("%s = %+v (ok=%v)", name, chk, ok)
				}
			}
			// Zero double quotes in every wsl.exe invocation (ADR 0042).
			for _, c := range dr.calls {
				if c[0] != "wsl.exe" {
					continue
				}
				for _, a := range c[1:] {
					if strings.Contains(a, `"`) {
						t.Fatalf("wsl.exe arg contains double quote: %q", a)
					}
				}
			}
			// Confirm the wsl-fresh-login probe did NOT pass -u.
			sawNoUserProbe := false
			for _, c := range dr.calls {
				if c[0] == "wsl.exe" && slices.Contains(c, "-lic") && !slices.Contains(c, "-u") {
					sawNoUserProbe = true
				}
			}
			if !sawNoUserProbe {
				t.Fatalf("no wsl.exe probe without -u found: %+v", dr.calls)
			}
		})
	}
}

func TestWindowsDoctorReportsMissingToolsAndStarshipConfig(t *testing.T) {
	tmp := t.TempDir()
	lad := filepath.Join(tmp, "LocalAppData")
	state := filepath.Join(tmp, "state")
	saveWinDistro(t, state, "archlinux")

	dr := &doctorRunner{fn: func(_ string, args ...string) (string, error) {
		switch {
		case slices.Contains(args, "/etc/wsl.conf"):
			return "[user]\ndefault=rocker\n", nil
		case slices.Contains(args, "getent"):
			return "rocker:x:1000:1000::/home/rocker:/usr/bin/fish\n", nil
		case slices.Contains(args, "id -un"):
			return "rocker\n", nil
		case slices.Contains(args, "-lic"):
			return "USER=rocker\nSHELL=/usr/bin/bash\nMISSING=bat\nMISSING=nvim\nSTARSHIP_CFG=missing\n", nil
		}
		return "", nil
	}}
	probe := stubProbe{goos: "windows", goarch: "amd64", home: filepath.Join(tmp, "home"),
		env: map[string]string{"LOCALAPPDATA": lad}, bins: map[string]bool{"winget": true, "git": true, "mise": true}}
	eng, err := NewEngine(Options{Probe: probe, Runner: dr, HomeDir: filepath.Join(tmp, "home"), StateDir: state})
	if err != nil {
		t.Fatal(err)
	}
	rep, err := eng.Doctor(umbra.Selection{Mode: umbra.ModePersonal})
	if err != nil {
		t.Fatal(err)
	}
	chk, ok := checkByName(rep, "wsl-fresh-login")
	if !ok || chk.Status != umbra.CheckFail {
		t.Fatalf("check = %+v (ok=%v)", chk, ok)
	}
	for _, want := range []string{"login shell", "bat, nvim", "starship.toml"} {
		if !strings.Contains(chk.Message, want) {
			t.Errorf("message %q missing %q", chk.Message, want)
		}
	}
	if !strings.Contains(chk.Hint, "wsl --terminate archlinux") {
		t.Errorf("hint = %q", chk.Hint)
	}
	if os.RemoveAll(tmp) != nil {
		t.Log("cleanup skipped")
	}
}
