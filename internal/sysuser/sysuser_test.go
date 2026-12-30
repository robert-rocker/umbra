package sysuser

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/pkg/umbra"
)

// fakeRunner records every command and its stdin. `id -u <name>` succeeds for the users in
// exist; commands in fail fail; LookPath is false for the binaries in missing.
type fakeRunner struct {
	calls   []string
	stdin   []string
	exist   map[string]bool
	fail    map[string]bool
	missing map[string]bool
}

func (f *fakeRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	return f.RunInput(ctx, "", name, args...)
}

func (f *fakeRunner) RunInput(_ context.Context, stdin, name string, args ...string) (string, error) {
	cmd := strings.TrimSpace(name + " " + strings.Join(args, " "))
	f.calls = append(f.calls, cmd)
	f.stdin = append(f.stdin, stdin)
	// A package manager runs through sudo unless the tests run as root: fail it either way.
	failed := name
	if name == "sudo" && len(args) > 1 { // sudo -n <command>
		failed = args[1]
	}
	if f.fail[name] || f.fail[failed] || f.fail[cmd] {
		return "", errors.New(cmd + ": failed")
	}
	if name == "id" && len(args) == 2 && !f.exist[args[1]] {
		return "", errors.New("id: no such user")
	}
	if name == "useradd" {
		if f.exist == nil {
			f.exist = map[string]bool{}
		}
		f.exist[args[len(args)-1]] = true
	}
	return "", nil
}

func (f *fakeRunner) LookPath(c string) bool { return !f.missing[c] }

func useradds(calls []string) []string {
	var out []string
	for _, c := range calls {
		if strings.HasPrefix(c, "useradd ") {
			out = append(out, c)
		}
	}
	return out
}

func TestEnsureCreatesTheUserInTheFamilysGroup(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("file modes: Windows has no 0440 sudoers files")
	}
	for _, c := range []struct {
		family umbra.Distro
		want   string
		wheel  bool
	}{
		{umbra.DistroUbuntu, "useradd -m -s /bin/bash -G sudo robert", false},
		{umbra.DistroDebian, "useradd -m -s /bin/bash -G sudo robert", false},
		{umbra.DistroFedora, "useradd -m -s /bin/bash -G wheel robert", false},
		{umbra.DistroArch, "useradd -m -s /bin/bash -G wheel robert", true},
	} {
		root := t.TempDir()
		r := &fakeRunner{missing: map[string]bool{"visudo": true}}
		created, err := Ensure(context.Background(), r, root, c.family, "robert")
		if err != nil || !created {
			t.Fatalf("%s: created=%v err=%v", c.family, created, err)
		}
		if got := useradds(r.calls); !slices.Equal(got, []string{c.want}) {
			t.Fatalf("%s: useradd = %v, want %q", c.family, got, c.want)
		}
		wheel := filepath.Join(root, "etc", "sudoers.d", "10-umbra-wheel")
		st, err := os.Stat(wheel)
		if c.wheel {
			if err != nil {
				t.Fatalf("%s: %v", c.family, err)
			}
			raw, _ := os.ReadFile(wheel)
			if string(raw) != "%wheel ALL=(ALL:ALL) ALL\n" || st.Mode().Perm() != 0o440 {
				t.Fatalf("%s: 10-umbra-wheel = %q, mode %v", c.family, raw, st.Mode().Perm())
			}
		} else if err == nil {
			t.Fatalf("%s: wrote 10-umbra-wheel", c.family)
		}
	}

	// Arch with an active %wheel line already: no drop-in.
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "etc"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "etc", "sudoers"), []byte("root ALL=(ALL:ALL) ALL\n %wheel ALL=(ALL:ALL) ALL\n"), 0o440); err != nil {
		t.Fatal(err)
	}
	if _, err := Ensure(context.Background(), &fakeRunner{}, root, umbra.DistroArch, "robert"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(root, "etc", "sudoers.d", "10-umbra-wheel")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("an active %%wheel line still got a drop-in: %v", err)
	}

	// An existing user is left alone.
	r := &fakeRunner{exist: map[string]bool{"robert": true}}
	created, err := Ensure(context.Background(), r, t.TempDir(), umbra.DistroUbuntu, "robert")
	if err != nil || created || len(useradds(r.calls)) != 0 {
		t.Fatalf("existing user: created=%v err=%v calls=%v", created, err, r.calls)
	}

	// No sudo: it is installed first.
	r = &fakeRunner{missing: map[string]bool{"sudo": true}}
	if _, err := Ensure(context.Background(), r, t.TempDir(), umbra.DistroFedora, "robert"); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(r.calls, func(c string) bool { return strings.HasSuffix(c, "dnf install -y sudo") }) {
		t.Fatalf("sudo not installed: %v", r.calls)
	}
}

func TestSetPasswordUsesStdin(t *testing.T) {
	r := &fakeRunner{}
	if err := SetPassword(context.Background(), r, "robert", "pw"); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 1 || r.calls[0] != "chpasswd" || r.stdin[0] != "robert:pw\n" {
		t.Fatalf("calls=%q stdin=%q", r.calls, r.stdin)
	}
	for _, c := range r.calls {
		if strings.Contains(c, "pw") {
			t.Fatalf("the password is in an argument: %q", c)
		}
	}
	for _, bad := range []string{"", "a\nb"} {
		if err := SetPassword(context.Background(), &fakeRunner{}, "robert", bad); err == nil || (bad != "" && strings.Contains(err.Error(), bad)) {
			t.Fatalf("password %q: err = %v", bad, err)
		}
	}
	r = &fakeRunner{fail: map[string]bool{"chpasswd": true}}
	if err := SetPassword(context.Background(), r, "robert", "pw-XYZ"); err == nil || strings.Contains(err.Error(), "pw-XYZ") {
		t.Fatalf("err = %v", err)
	}
}

func TestSetWSLDefaultKeepsOtherLines(t *testing.T) {
	root := t.TempDir()
	conf := filepath.Join(root, "etc", "wsl.conf")
	if err := os.MkdirAll(filepath.Dir(conf), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(conf, []byte("[boot]\nsystemd=true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	want := "[boot]\nsystemd=true\n\n[user]\ndefault=robert\n"
	for i := 0; i < 2; i++ {
		if err := SetWSLDefault(root, "robert"); err != nil {
			t.Fatal(err)
		}
		raw, _ := os.ReadFile(conf)
		if string(raw) != want {
			t.Fatalf("run %d: wsl.conf = %q, want %q", i+1, raw, want)
		}
	}

	// An existing [user] section: its default is replaced, its other keys stay.
	if err := os.WriteFile(conf, []byte("[user]\ndefault=old\n# keep\n[network]\nhostname=x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := SetWSLDefault(root, "robert"); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(conf); string(raw) != "[user]\ndefault=robert\n# keep\n[network]\nhostname=x\n" {
		t.Fatalf("wsl.conf = %q", raw)
	}

	// No file: it is created.
	root = t.TempDir()
	if err := SetWSLDefault(root, "robert"); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(filepath.Join(root, "etc", "wsl.conf")); string(raw) != "[user]\ndefault=robert\n" {
		t.Fatalf("new wsl.conf = %q", raw)
	}
}

func TestGrantSetupSudoIsRevoked(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("read-only sudoers drop-ins: Linux only")
	}
	root := t.TempDir()
	r := &fakeRunner{}
	revoke, err := GrantSetupSudo(context.Background(), r, root, "robert")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(root, "etc", "sudoers.d", "zz-umbra-setup-robert")
	st, err := os.Stat(file)
	if err != nil || st.Mode().Perm() != 0o440 {
		t.Fatalf("drop-in: %v %v", st, err)
	}
	if raw, _ := os.ReadFile(file); string(raw) != "robert ALL=(ALL:ALL) NOPASSWD: ALL\n" {
		t.Fatalf("drop-in = %q", raw)
	}
	if len(r.calls) != 1 || !strings.HasPrefix(r.calls[0], "visudo -cf ") {
		t.Fatalf("calls = %v, want a visudo check", r.calls)
	}
	if err := revoke(); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(file); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("drop-in still there after revoke: %v", err)
	}

	// A failing check leaves nothing behind.
	r = &fakeRunner{fail: map[string]bool{"visudo": true}}
	if _, err := GrantSetupSudo(context.Background(), r, root, "robert"); err == nil {
		t.Fatal("want the visudo failure")
	}
	if entries, _ := os.ReadDir(filepath.Join(root, "etc", "sudoers.d")); len(entries) != 0 {
		t.Fatalf("left %v after a failed check", entries)
	}
	if _, err := GrantSetupSudo(context.Background(), &fakeRunner{}, root, "bad name"); err == nil {
		t.Fatal("a bad name must be refused")
	}
}

func TestRemoveStaleSetupSudo(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "etc", "sudoers.d")
	if err := os.MkdirAll(dir, 0o750); err != nil {
		t.Fatal(err)
	}
	for _, n := range []string{"umbra-setup-old", "zz-umbra-setup-x", "10-umbra-wheel"} {
		if err := os.WriteFile(filepath.Join(dir, n), nil, 0o440); err != nil {
			t.Fatal(err)
		}
	}
	if err := RemoveStaleSetupSudo(root); err != nil {
		t.Fatal(err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != "10-umbra-wheel" {
		t.Fatalf("left %v", entries)
	}
	if err := RemoveStaleSetupSudo(t.TempDir()); err != nil {
		t.Fatalf("no sudoers.d: %v", err)
	}
}

func TestInstallForCopiesUmbraAndTheAIDir(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("Linux only")
	}
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "bin")
	ai := filepath.Join(tmp, "ai")
	home := filepath.Join(tmp, "home")
	for p, body := range map[string]string{
		filepath.Join(bin, "umbra"):                   "umbra-binary",
		filepath.Join(ai, "tools", "umbra_ai.py"):     "print()",
		filepath.Join(ai, ".venv", "bin", "python"):   "venv",
		filepath.Join(home, ".local", "bin", ".keep"): "",
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := InstallFor(home, os.Getuid(), os.Getgid(), filepath.Join(bin, "umbra"), ai); err != nil {
		t.Fatal(err)
	}
	if raw, err := os.ReadFile(filepath.Join(home, ".local", "bin", "umbra")); err != nil || string(raw) != "umbra-binary" {
		t.Fatalf("umbra = %q %v", raw, err)
	}
	if target, err := os.Readlink(filepath.Join(home, ".local", "bin", "um")); err != nil || target != "umbra" {
		t.Fatalf("um -> %q %v", target, err)
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "bin", "umbra-tui")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("umbra-tui appeared: %v", err)
	}
	if raw, err := os.ReadFile(filepath.Join(home, ".local", "share", "umbra", "ai", "tools", "umbra_ai.py")); err != nil || string(raw) != "print()" {
		t.Fatalf("ai dir: %q %v", raw, err)
	}
	if _, err := os.Stat(filepath.Join(home, ".local", "share", "umbra", "ai", ".venv")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("copied the .venv: %v", err)
	}
	// A second run is fine.
	if err := InstallFor(home, os.Getuid(), os.Getgid(), filepath.Join(bin, "umbra"), ai); err != nil {
		t.Fatal(err)
	}

	// The running binary is copied whatever its name; umbra-tui comes from beside it.
	self := filepath.Join(bin, "umbra_linux_amd64")
	for p, body := range map[string]string{self: "self", filepath.Join(bin, "umbra-tui"): "tui"} {
		if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := InstallFor(home, os.Getuid(), os.Getgid(), self, ""); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"umbra": "self", "umbra-tui": "tui"} {
		if raw, _ := os.ReadFile(filepath.Join(home, ".local", "bin", name)); string(raw) != want {
			t.Fatalf("%s = %q, want %q", name, raw, want)
		}
	}
	if err := InstallFor(home, os.Getuid(), os.Getgid(), "", ai); err == nil {
		t.Fatal("an empty self path must be an error")
	}
}

func TestEnsureSudoForAnExistingUser(t *testing.T) {
	root := t.TempDir()
	r := &fakeRunner{exist: map[string]bool{"robert": true}, missing: map[string]bool{"sudo": true, "visudo": true}}
	if err := EnsureSudo(context.Background(), r, root, umbra.DistroArch); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(r.calls, func(c string) bool { return strings.HasSuffix(c, "pacman -S --needed --noconfirm sudo") }) {
		t.Fatalf("sudo not installed: %v", r.calls)
	}
	if _, err := os.Stat(filepath.Join(root, "etc", "sudoers.d", "10-umbra-wheel")); err != nil {
		t.Fatalf("wheel not enabled: %v", err)
	}
	if len(useradds(r.calls)) != 0 {
		t.Fatalf("useradd ran: %v", r.calls)
	}
}

// staleGrant writes the setup grant a root run that died left for name.
func staleGrant(t *testing.T, root, name string) string {
	t.Helper()
	p := filepath.Join(root, "etc", "sudoers.d", "umbra-setup-"+name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(name+" ALL=(ALL) NOPASSWD: ALL\n"), 0o440); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestRemoveOwnSetupSudoUsesTheGrantItself(t *testing.T) {
	root := t.TempDir()
	p := staleGrant(t, root, "robert")
	if got := SetupSudoLeft(root, "robert"); got != p {
		t.Fatalf("SetupSudoLeft = %q, want %q", got, p)
	}
	r := &fakeRunner{}
	left, err := RemoveOwnSetupSudo(context.Background(), r, root, "robert")
	if err != nil || left != "" {
		t.Fatalf("left %q, err %v", left, err)
	}
	if want := "sudo -n rm -f -- " + p; !slices.Equal(r.calls, []string{want}) {
		t.Fatalf("calls = %v, want %q", r.calls, want)
	}
}

func TestRemoveOwnSetupSudoThatFailsNamesTheFile(t *testing.T) {
	root := t.TempDir()
	p := staleGrant(t, root, "robert")
	r := &fakeRunner{fail: map[string]bool{"sudo": true}}
	left, err := RemoveOwnSetupSudo(context.Background(), r, root, "robert")
	if err == nil || left != p {
		t.Fatalf("left %q, err %v, want the grant's path and an error", left, err)
	}
}

func TestRemoveOwnSetupSudoWithoutAGrantRunsNothing(t *testing.T) {
	root := t.TempDir()
	staleGrant(t, root, "someone-else")
	r := &fakeRunner{}
	if left, err := RemoveOwnSetupSudo(context.Background(), r, root, "robert"); err != nil || left != "" || len(r.calls) != 0 {
		t.Fatalf("left %q, err %v, calls %v", left, err, r.calls)
	}
	if got := SetupSudoLeft(root, "robert"); got != "" {
		t.Fatalf("SetupSudoLeft = %q, want none", got)
	}
}

func TestEnsureRunuserInstallsUtilLinux(t *testing.T) {
	for _, c := range []struct {
		family umbra.Distro
		want   string
	}{
		{umbra.DistroFedora, "dnf install -y util-linux"},
		{umbra.DistroUbuntu, "apt-get install -y --no-install-recommends util-linux"},
		{umbra.DistroArch, "pacman -S --needed --noconfirm util-linux"},
	} {
		r := &fakeRunner{missing: map[string]bool{"runuser": true}}
		if err := EnsureRunuser(context.Background(), r, c.family); err != nil {
			t.Fatalf("%s: %v", c.family, err)
		}
		var installs []string
		for _, call := range r.calls {
			if strings.HasSuffix(call, "util-linux") {
				installs = append(installs, call)
			}
		}
		if len(installs) != 1 || !strings.HasSuffix(installs[0], c.want) {
			t.Fatalf("%s: installs = %v, calls = %v, want %q", c.family, installs, r.calls, c.want)
		}
	}
	r := &fakeRunner{missing: map[string]bool{"runuser": true}, fail: map[string]bool{"dnf": true}}
	if err := EnsureRunuser(context.Background(), r, umbra.DistroFedora); err == nil || !strings.Contains(err.Error(), "runuser") {
		t.Fatalf("err = %v", err)
	}
}

func TestEnsureRunuserPresentDoesNothing(t *testing.T) {
	r := &fakeRunner{}
	if err := EnsureRunuser(context.Background(), r, umbra.DistroFedora); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) != 0 {
		t.Fatalf("calls = %v", r.calls)
	}
}

func TestRemoveOwnSetupSudoTakesBothNames(t *testing.T) {
	root := t.TempDir()
	old := staleGrant(t, root, "robert")
	now := filepath.Join(filepath.Dir(old), "zz-umbra-setup-robert")
	if err := os.WriteFile(now, nil, 0o440); err != nil {
		t.Fatal(err)
	}
	if got := SetupSudoLeft(root, "robert"); got != now+" "+old {
		t.Fatalf("SetupSudoLeft = %q", got)
	}
	r := &fakeRunner{}
	if left, err := RemoveOwnSetupSudo(context.Background(), r, root, "robert"); err != nil || left != "" {
		t.Fatalf("left %q, err %v", left, err)
	}
	if want := "sudo -n rm -f -- " + now + " " + old; !slices.Equal(r.calls, []string{want}) {
		t.Fatalf("calls = %v, want %q", r.calls, want)
	}
}

func TestGrantSetupSudoMakesSudoersReadTheDropIns(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("read-only sudoers files: Linux only")
	}
	for name, c := range map[string]struct {
		in    string
		added bool
	}{
		"@":            {"root ALL=(ALL) ALL\n@includedir /etc/sudoers.d\n", false},
		"# is no rem":  {"root ALL=(ALL) ALL\n#includedir /etc/sudoers.d\n", false},
		"commented":    {"# @includedir /etc/sudoers.d\nroot ALL=(ALL) ALL", true},
		"another path": {"@includedir /etc/other.d\n", true},
	} {
		root := t.TempDir()
		path := filepath.Join(root, "etc", "sudoers")
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(c.in), 0o440); err != nil {
			t.Fatal(err)
		}
		if _, err := GrantSetupSudo(context.Background(), &fakeRunner{}, root, "robert"); err != nil {
			t.Fatal(err)
		}
		raw, _ := os.ReadFile(path)
		if got := strings.HasSuffix(string(raw), "\n@includedir /etc/sudoers.d\n") && string(raw) != c.in; got != c.added {
			t.Errorf("%s: sudoers = %q", name, raw)
		}
		if st, err := os.Stat(path); err != nil || st.Mode().Perm() != 0o440 {
			t.Errorf("%s: %v %v", name, st, err)
		}
	}
}
