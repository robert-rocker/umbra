package providers

import (
	"context"
	"errors"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

type recordedCall struct {
	name string
	args []string
}

type fakeRunner struct {
	bins  map[string]bool
	calls []recordedCall
}

func (f *fakeRunner) Run(_ context.Context, name string, args ...string) (string, error) {
	f.calls = append(f.calls, recordedCall{name: name, args: args})
	return "", nil
}

func (f *fakeRunner) LookPath(cmd string) bool { return f.bins[cmd] }

// host fakes who runs Umbra and whether the package indexes are filled.
func host(t *testing.T, uid int, indexesFilled bool) {
	t.Helper()
	apt, pacman := t.TempDir(), t.TempDir()
	if indexesFilled {
		for _, f := range []string{filepath.Join(apt, "archive.ubuntu.com_ubuntu_dists_noble_main_binary-amd64_Packages"), filepath.Join(pacman, "core.db")} {
			if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
				t.Fatal(err)
			}
		}
	}
	oldUID, oldApt, oldPacman := geteuid, aptListsDir, pacmanSyncDir
	geteuid = func() int { return uid }
	aptListsDir, pacmanSyncDir = apt, pacman
	t.Cleanup(func() { geteuid, aptListsDir, pacmanSyncDir = oldUID, oldApt, oldPacman })
}

func TestProvidersCommandShapes(t *testing.T) {
	host(t, 1000, true)
	reg := Registry(nil)
	cases := []struct {
		provider string
		env      umbra.Environment
		target   string
		bins     map[string]bool
		wantCmd  string
	}{
		{
			provider: "mise",
			env:      umbra.Environment{OS: umbra.OSLinux},
			target:   "starship",
			bins:     map[string]bool{"mise": true},
			wantCmd:  "mise use --global starship",
		},
		{
			provider: "mise",
			env:      umbra.Environment{OS: umbra.OSWindows},
			target:   "mise",
			bins:     map[string]bool{"winget": true},
			wantCmd:  "winget install --id jdx.mise --exact --silent --accept-package-agreements --accept-source-agreements",
		},
		{
			provider: "mise",
			env:      umbra.Environment{OS: umbra.OSDarwin},
			target:   "mise",
			bins:     map[string]bool{"brew": true},
			wantCmd:  "brew install mise",
		},
		{
			provider: "apt",
			env:      umbra.Environment{OS: umbra.OSLinux},
			target:   "zsh",
			bins:     map[string]bool{"apt-get": true},
			wantCmd:  "sudo -n apt-get install -y --no-install-recommends zsh",
		},
		{
			provider: "pacman",
			env:      umbra.Environment{OS: umbra.OSLinux},
			target:   "git",
			bins:     map[string]bool{"pacman": true},
			wantCmd:  "sudo -n pacman -S --needed --noconfirm git",
		},
		{
			provider: "dnf",
			env:      umbra.Environment{OS: umbra.OSLinux},
			target:   "zsh",
			bins:     map[string]bool{"dnf": true},
			wantCmd:  "sudo -n dnf install -y zsh",
		},
		{
			provider: "brew",
			env:      umbra.Environment{OS: umbra.OSDarwin},
			target:   "--cask ghostty",
			bins:     map[string]bool{"brew": true},
			wantCmd:  "brew install --cask ghostty",
		},
		{
			provider: "winget",
			env:      umbra.Environment{OS: umbra.OSWindows},
			target:   "Microsoft.PowerShell",
			bins:     map[string]bool{"winget": true},
			wantCmd:  "winget install --id Microsoft.PowerShell --exact --silent --accept-package-agreements --accept-source-agreements",
		},
	}

	for _, tc := range cases {
		t.Run(tc.provider+"_"+tc.target, func(t *testing.T) {
			p, ok := reg[tc.provider]
			if !ok {
				t.Fatalf("missing provider %q", tc.provider)
			}
			r := &fakeRunner{bins: tc.bins}
			if err := p.Install(context.Background(), r, tc.env, tc.target); err != nil {
				t.Fatalf("Install failed: %v", err)
			}
			if len(r.calls) != 1 {
				t.Fatalf("expected 1 call, got %d", len(r.calls))
			}
			got := r.calls[0].name + " " + strings.Join(r.calls[0].args, " ")
			if got != tc.wantCmd {
				t.Fatalf("got %q want %q", got, tc.wantCmd)
			}
		})
	}
}

func lockedMise(t *testing.T, env map[string]string) (MiseProvider, *fakeRunner) {
	t.Helper()
	lock, err := ParseMiseLock([]byte(umbraLock))
	if err != nil {
		t.Fatal(err)
	}
	return MiseProvider{Lock: lock, Getenv: func(k string) string { return env[k] }},
		&fakeRunner{bins: map[string]bool{"mise": true}}
}

func callLines(calls []recordedCall) string {
	var out []string
	for _, c := range calls {
		out = append(out, c.name+" "+strings.Join(c.args, " "))
	}
	return strings.Join(out, "\n")
}

// ADR 0060: a tool in Umbra's mise.lock is declared in the global config, its lock entries
// are copied into the global lockfile, and it is installed with --locked: no GitHub API.
func TestMiseInstallsALockedToolWithoutTheAPI(t *testing.T) {
	home := t.TempDir()
	p, r := lockedMise(t, nil)
	if err := p.Install(context.Background(), r, umbra.Environment{OS: umbra.OSLinux, HomeDir: home}, "ripgrep"); err != nil {
		t.Fatal(err)
	}
	want := "mise config set --global tools.ripgrep latest\nmise install --locked ripgrep"
	if got := callLines(r.calls); got != want {
		t.Fatalf("calls:\n%s\nwant:\n%s", got, want)
	}
	dir := filepath.Join(home, ".config", "mise")
	if b, err := os.ReadFile(filepath.Join(dir, "config.toml")); err != nil || len(b) != 0 {
		t.Fatalf("an empty global config is created for `mise config set` (%v, %q)", err, b)
	}
	b, err := os.ReadFile(filepath.Join(dir, "mise.lock"))
	if err != nil || !strings.Contains(string(b), "rg-windows-x64.zip") || strings.Contains(string(b), "core:rust") {
		t.Fatalf("global lock should hold ripgrep's entries only (%v):\n%s", err, b)
	}
}

func TestMiseKeepsTheUsersGlobalConfigAndLock(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte("[tools]\npython = \"3.14\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mise.lock"), []byte("lockfile_version = 4\n\n[[tools.python]]\nversion = \"3.14.1\"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p, r := lockedMise(t, map[string]string{"MISE_CONFIG_DIR": dir})
	if err := p.Install(context.Background(), r, umbra.Environment{OS: umbra.OSDarwin, HomeDir: t.TempDir()}, "npm:opencode-ai"); err != nil {
		t.Fatal(err)
	}
	if got := callLines(r.calls); !strings.Contains(got, `mise config set --global tools."npm:opencode-ai" latest`) {
		t.Fatalf("calls:\n%s", got)
	}
	cfg, _ := os.ReadFile(filepath.Join(dir, "config.toml"))
	lock, _ := os.ReadFile(filepath.Join(dir, "mise.lock"))
	if !strings.Contains(string(cfg), "python") || !strings.Contains(string(lock), "3.14.1") || !strings.Contains(string(lock), "opencode") {
		t.Fatalf("config:\n%s\nlock:\n%s", cfg, lock)
	}
}

// Without a lock entry, or when the global config is one file mise was pointed at, or when the
// global lock has another format version, the tool installs as before (versions resolved online).
func TestMiseFallsBackToAnOnlineInstall(t *testing.T) {
	cases := []struct {
		name, target string
		env          map[string]string
		lock         string
	}{
		{name: "not locked", target: "node@lts"},
		{name: "one global file", target: "ripgrep", env: map[string]string{"MISE_GLOBAL_CONFIG_FILE": "/x/mise.toml"}},
		{name: "another lock format", target: "ripgrep", lock: "lockfile_version = 3\n"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			home := t.TempDir()
			if c.lock != "" {
				dir := filepath.Join(home, ".config", "mise")
				_ = os.MkdirAll(dir, 0o755)
				_ = os.WriteFile(filepath.Join(dir, "mise.lock"), []byte(c.lock), 0o644)
			}
			p, r := lockedMise(t, c.env)
			if err := p.Install(context.Background(), r, umbra.Environment{OS: umbra.OSLinux, HomeDir: home}, c.target); err != nil {
				t.Fatal(err)
			}
			if got := callLines(r.calls); got != "mise use --global "+c.target {
				t.Fatalf("calls:\n%s", got)
			}
		})
	}
}

// A scoped npm package ("npm:@github/copilot") has an @ that is not a version separator.
func TestMiseTargetKeepsTheNpmScope(t *testing.T) {
	cases := []struct{ in, name, request string }{
		{"ripgrep", "ripgrep", "latest"},
		{"node@lts", "node", "lts"},
		{"npm:opencode-ai", "npm:opencode-ai", "latest"},
		{"npm:@github/copilot", "npm:@github/copilot", "latest"},
		{"npm:@anthropic-ai/claude-code@2.1.0", "npm:@anthropic-ai/claude-code", "2.1.0"},
	}
	for _, tc := range cases {
		if name, request := MiseTarget(tc.in); name != tc.name || request != tc.request {
			t.Errorf("MiseTarget(%q) = %q, %q; want %q, %q", tc.in, name, request, tc.name, tc.request)
		}
	}
}

func installCalls(t *testing.T, provider, target string) string {
	t.Helper()
	r := &fakeRunner{bins: map[string]bool{"apt-get": true, "pacman": true, "dnf": true}}
	if err := Registry(nil)[provider].Install(context.Background(), r, umbra.Environment{OS: umbra.OSLinux}, target); err != nil {
		t.Fatal(err)
	}
	return callLines(r.calls)
}

// A fresh container or WSL distro runs setup as root, often with no sudo installed.
func TestRootRunsPackageManagersWithoutSudo(t *testing.T) {
	host(t, 0, true)
	for provider, want := range map[string]string{
		"apt":    "apt-get install -y --no-install-recommends git",
		"pacman": "pacman -S --needed --noconfirm git",
		"dnf":    "dnf install -y git",
	} {
		if got := installCalls(t, provider, "git"); got != want {
			t.Errorf("%s as root: got %q want %q", provider, got, want)
		}
	}
}

// A fresh Ubuntu or Arch image has empty package indexes: refresh them once, first.
func TestEmptyPackageIndexIsRefreshedFirst(t *testing.T) {
	host(t, 0, false)
	if got, want := installCalls(t, "apt", "git"), "apt-get update\napt-get install -y --no-install-recommends git"; got != want {
		t.Errorf("apt: got %q want %q", got, want)
	}
	if got, want := installCalls(t, "pacman", "git"), "pacman -Syu --noconfirm\npacman -S --needed --noconfirm git"; got != want {
		t.Errorf("pacman: got %q want %q", got, want)
	}
	host(t, 1000, false)
	if got, want := installCalls(t, "apt", "git"), "sudo -n apt-get update\nsudo -n apt-get install -y --no-install-recommends git"; got != want {
		t.Errorf("apt as a user: got %q want %q", got, want)
	}
}

// The bootstrap must fail when mise.run cannot be downloaded: `curl | sh` would hide it.
func TestMiseBootstrapFailsWhenTheDownloadFails(t *testing.T) {
	bin := t.TempDir()
	if err := os.WriteFile(filepath.Join(bin, "curl"), []byte("#!/bin/sh\nexit 6\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", bin+":/usr/bin:/bin")
	r := &pathRunner{noMise: true}
	err := MiseProvider{}.Install(context.Background(), r, umbra.Environment{OS: umbra.OSLinux, HomeDir: t.TempDir()}, "mise")
	if err == nil {
		t.Fatal("a failed mise.run download reported success")
	}
}

// The bootstrap must ask mise.run for the gzip archive: a system zstd CLI can lag its library
// (Fedora after a dnf install), and mise.run then picks the .tar.zst it cannot read.
func TestMiseBootstrapAsksForTheGzipArchive(t *testing.T) {
	r := &fakeRunner{bins: map[string]bool{}}
	if err := (MiseProvider{}).Install(context.Background(), r, umbra.Environment{OS: umbra.OSLinux, HomeDir: t.TempDir()}, "mise"); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 1 || r.calls[0].name != "sh" || len(r.calls[0].args) != 2 || r.calls[0].args[0] != "-c" {
		t.Fatalf("want one `sh -c` bootstrap, got %q", callLines(r.calls))
	}
	if script := r.calls[0].args[1]; !strings.Contains(script, `MISE_INSTALL_EXT=tar.gz sh "$f"`) {
		t.Fatalf("the bootstrap does not ask for the gzip archive: %q", script)
	}
}

// pathRunner runs real commands but says mise is not on the PATH.
type pathRunner struct{ noMise bool }

func (p *pathRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	return ExecRunner{}.Run(ctx, name, args...)
}
func (p *pathRunner) LookPath(cmd string) bool {
	return !(p.noMise && cmd == "mise") && ExecRunner{}.LookPath(cmd)
}

// mise.run installs to ~/.local/bin, which the running umbra's PATH may not have.
func TestMiseRunsTheBootstrappedBinary(t *testing.T) {
	home := t.TempDir()
	mise := filepath.Join(home, ".local", "bin", "mise")
	if err := os.MkdirAll(filepath.Dir(mise), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mise, []byte("#!/bin/sh\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	r := &fakeRunner{bins: map[string]bool{}}
	env := umbra.Environment{OS: umbra.OSLinux, HomeDir: home}
	if err := (MiseProvider{}).Install(context.Background(), r, env, "mise"); err != nil || len(r.calls) != 0 {
		t.Fatalf("an installed ~/.local/bin/mise must not be bootstrapped again: %v %v", err, r.calls)
	}
	if err := (MiseProvider{}).Install(context.Background(), r, env, "starship"); err != nil {
		t.Fatal(err)
	}
	if got, want := callLines(r.calls), mise+" use --global starship"; got != want {
		t.Fatalf("got %q want %q", got, want)
	}
}

func TestRunInputErrorHidesStdin(t *testing.T) {
	_, err := ExecRunner{}.RunInput(context.Background(), "pw", "sh", "-c", "exit 3")
	if err == nil {
		t.Fatal("want an error")
	}
	if strings.Contains(err.Error(), "pw") {
		t.Fatalf("error leaks stdin: %v", err)
	}
	out, err := RunInput(ExecRunner{}, context.Background(), "hello", "cat")
	if err != nil || out != "hello" {
		t.Fatalf("cat = %q, %v", out, err)
	}
	if _, err := RunInput(&fakeRunner{}, context.Background(), "x", "cat"); err == nil || err.Error() != "runner cannot take input" {
		t.Fatalf("err = %v", err)
	}
}

func TestRunStreamGivesEachLineAsItComes(t *testing.T) {
	if _, err := os.Stat("/bin/sh"); err != nil {
		t.Skip("needs /bin/sh")
	}
	var lines []string
	// The second line is only printed once the first has been handed over (the file appears).
	dir := t.TempDir()
	flag := filepath.Join(dir, "seen")
	script := `read secret; echo one; while [ ! -e "$1" ]; do sleep 0.01; done; echo two; echo "oops" >&2; exit 3`
	err := ExecRunner{}.RunStream(context.Background(), "pw-XYZ\n", func(line string) {
		lines = append(lines, line)
		if line == "one" {
			_ = os.WriteFile(flag, nil, 0o644)
		}
	}, "sh", "-c", script, "sh", flag)
	if strings.Join(lines, ",") != "one,two" {
		t.Fatalf("lines = %q", lines)
	}
	if err == nil || !strings.Contains(err.Error(), "oops") || strings.Contains(err.Error(), "pw-XYZ") {
		t.Fatalf("err = %v, want stderr and never stdin", err)
	}
	var _ StreamRunner = ExecRunner{}
}

func TestMiseUninstallUnusesTheToolGlobally(t *testing.T) {
	p, r := lockedMise(t, nil)
	if err := p.Uninstall(context.Background(), r, umbra.Environment{OS: umbra.OSLinux, HomeDir: t.TempDir()}, "bat"); err != nil {
		t.Fatal(err)
	}
	if got := callLines(r.calls); got != "mise unuse --global bat" {
		t.Fatalf("calls = %q", got)
	}
}

func TestMiseDeclared(t *testing.T) {
	cases := []struct {
		name, toml, tool string
		want             bool
	}{
		{"plain key", "[tools]\nfd = \"latest\"\n", "fd", true},
		{"quoted scoped key", "[tools]\n\"npm:@anthropic-ai/claude-code\" = \"latest\"\n", "npm:@anthropic-ai/claude-code", true},
		{"header with comment", "[tools] # mine\nfd = \"latest\"\n", "fd", true},
		{"spaced header", "[ tools ]\nfd = \"latest\"\n", "fd", true},
		{"sub-table", "[tools.fd]\nversion = \"latest\"\n", "fd", true},
		{"dotted key", "tools.fd = \"latest\"\n", "fd", true},
		// A commented-out entry still counts as declared: every doubt falls toward declared, and
		// the failure path keeps the tool recorded.
		{"commented out", "[tools]\n# fd = \"latest\"\n", "fd", true},
		{"other tool and table only", "[settings]\nexperimental = true\n[tools]\nbat = \"latest\"\n", "fd", false},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(c.toml), 0o644); err != nil {
				t.Fatal(err)
			}
			p := MiseProvider{Getenv: func(k string) string { return map[string]string{"MISE_CONFIG_DIR": dir}[k] }}
			got, known := p.Declared(umbra.Environment{OS: umbra.OSLinux}, c.tool)
			if !known || got != c.want {
				t.Fatalf("Declared = %v, known %v; want %v, true", got, known, c.want)
			}
		})
	}
	t.Run("missing file", func(t *testing.T) {
		p := MiseProvider{Getenv: func(k string) string { return map[string]string{"MISE_CONFIG_DIR": t.TempDir()}[k] }}
		if got, known := p.Declared(umbra.Environment{OS: umbra.OSLinux}, "fd"); got || !known {
			t.Fatalf("Declared = %v, known %v; want false, true", got, known)
		}
	})
	t.Run("single file config is unknown", func(t *testing.T) {
		p := MiseProvider{Getenv: func(k string) string { return map[string]string{"MISE_GLOBAL_CONFIG_FILE": "/x"}[k] }}
		if _, known := p.Declared(umbra.Environment{OS: umbra.OSLinux}, "fd"); known {
			t.Fatal("want known false")
		}
	})
}

// A cancelled RunStream ends promptly even when the process it started forked a child that
// keeps the output pipe open: the process is asked to stop (it forwards TERM, as runuser does),
// not killed.
func TestRunStreamCancelEndsWhileAForkedChildHoldsThePipe(t *testing.T) {
	if _, err := exec.LookPath("sh"); err != nil || runtime.GOOS == "windows" {
		t.Skip("needs a POSIX shell")
	}
	script := `child() { trap 'exit 0' TERM; i=0; while [ $i -lt 150 ]; do echo tick; sleep 0.1; i=$((i+1)); done; }
child & pid=$!
trap 'kill $pid; wait $pid; exit 0' TERM
wait $pid`
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	start := time.Now()
	lines := 0
	err := ExecRunner{}.RunStream(ctx, "", func(string) {
		if lines++; lines == 3 {
			cancel()
		}
	}, "sh", "-c", script)
	if took := time.Since(start); took > 5*time.Second {
		t.Fatalf("RunStream took %v after the cancel (err=%v)", took, err)
	}
	if err == nil {
		t.Fatal("a cancelled run reported success")
	}
}

func TestInstallLockedWritesSidecars(t *testing.T) {
	dir := t.TempDir()
	sc := filepath.Join(dir, ".mise", "locks")
	for p, c := range map[string]string{
		"npm-x/1.0.0/stale":          "s",
		"npm-y/2.0.0/aube-lock.yaml": "y",
	} {
		if err := os.MkdirAll(filepath.Dir(filepath.Join(sc, p)), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(sc, p), []byte(c), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	fsys := fstest.MapFS{
		"mise.lock":                              {Data: []byte(sidecarLock)},
		".mise/locks/npm-x/1.0.0/aube-lock.yaml": {Data: []byte("a")},
		".mise/locks/npm-x/1.0.0/package.json":   {Data: []byte("p")},
	}
	lock, err := LoadMiseLock(fsys, "mise.lock")
	if err != nil {
		t.Fatal(err)
	}
	r := &fakeRunner{bins: map[string]bool{"mise": true}}
	p := MiseProvider{Lock: lock, Getenv: func(k string) string { return map[string]string{"MISE_CONFIG_DIR": dir}[k] }}
	if err := p.Install(context.Background(), r, umbra.Environment{OS: umbra.OSLinux, HomeDir: t.TempDir()}, "npm:x"); err != nil {
		t.Fatal(err)
	}
	if b, err := os.ReadFile(filepath.Join(sc, "npm-x/1.0.0/aube-lock.yaml")); err != nil || string(b) != "a" {
		t.Fatalf("sidecar = %q, %v", b, err)
	}
	if _, err := os.Stat(filepath.Join(sc, "npm-x/1.0.0/stale")); !errors.Is(err, fs.ErrNotExist) {
		t.Fatalf("stale file should be gone: %v", err)
	}
	if b, err := os.ReadFile(filepath.Join(sc, "npm-y/2.0.0/aube-lock.yaml")); err != nil || string(b) != "y" {
		t.Fatalf("other tool's sidecar changed: %q, %v", b, err)
	}
	if !strings.HasSuffix(callLines(r.calls), "mise install --locked npm:x") {
		t.Fatalf("calls:\n%s", callLines(r.calls))
	}
}

func TestMiseDeclaredKey(t *testing.T) {
	cases := []struct {
		name, toml string
		want       bool
	}{
		{"bare key", "[tools]\nneovim = \"latest\"\n", true},
		{"quoted key", "[tools]\n\"neovim\" = \"latest\"\n", true},
		{"dotted key", "tools.neovim = \"latest\"\n", true},
		{"sub-table", "[tools.neovim]\nversion = \"latest\"\n", true},
		{"merely contains the name", "[tools]\n\"aqua:neovim/neovim\" = \"latest\"\n", false},
		{"commented out", "[tools]\n# neovim = \"latest\"\n", false},
		{"other table", "[settings]\nneovim = true\n[tools]\nfd = \"latest\"\n", false},
		{"both", "[tools]\n\"aqua:neovim/neovim\" = \"latest\"\nneovim = \"latest\"\n", true},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			dir := t.TempDir()
			if err := os.WriteFile(filepath.Join(dir, "config.toml"), []byte(c.toml), 0o644); err != nil {
				t.Fatal(err)
			}
			p := MiseProvider{Getenv: func(k string) string { return map[string]string{"MISE_CONFIG_DIR": dir}[k] }}
			got, known := p.DeclaredKey(umbra.Environment{OS: umbra.OSLinux}, "neovim")
			if !known || got != c.want {
				t.Fatalf("DeclaredKey = %v, known %v; want %v, true", got, known, c.want)
			}
		})
	}
	t.Run("missing file", func(t *testing.T) {
		p := MiseProvider{Getenv: func(k string) string { return map[string]string{"MISE_CONFIG_DIR": t.TempDir()}[k] }}
		if got, known := p.DeclaredKey(umbra.Environment{OS: umbra.OSLinux}, "neovim"); got || !known {
			t.Fatalf("got %v, %v", got, known)
		}
	})
}

func TestWriteSidecarsRefusesATargetOutsideTheLocksDir(t *testing.T) {
	for _, rel := range []string{"config.toml", "./x", ".mise/x", ".mise/locks/x", "../outside/x/1/f", ".mise/locks/../../config.toml"} {
		t.Run(rel, func(t *testing.T) {
			dir := t.TempDir()
			cfg := filepath.Join(dir, "config.toml")
			if err := os.WriteFile(cfg, []byte("[tools]\nneovim = \"latest\"\n"), 0o644); err != nil {
				t.Fatal(err)
			}
			if err := writeSidecars(dir, map[string][]byte{rel: []byte("bad")}); err == nil {
				t.Fatal("a target outside .mise/locks was accepted")
			}
			if b, err := os.ReadFile(cfg); err != nil || string(b) != "[tools]\nneovim = \"latest\"\n" {
				t.Fatalf("config.toml = %q, %v", b, err)
			}
		})
	}
}
