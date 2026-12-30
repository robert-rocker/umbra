package runtime

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	goruntime "runtime"
	"slices"
	"strings"
	"testing"

	"github.com/robert-rocker/umbra/internal/deploy"
	"github.com/robert-rocker/umbra/internal/sysuser"
	"github.com/robert-rocker/umbra/pkg/umbra"
)

// rootRunner is the system as root sees it, faked: `id -u` fails for a user until useradd made
// it, runuser prints child (or fails, or panics), and every command and its stdin is recorded.
type rootRunner struct {
	calls   []string
	stdin   []string
	exist   map[string]bool
	fail    map[string]bool
	missing map[string]bool // binaries LookPath does not find (visudo never is)
	// ctx is the context the child ran with.
	ctx      context.Context
	child    string
	childErr error
	// userOut and userErr answer the commands the parent runs as the user after the child.
	userOut string
	userErr error
	panics  bool
	noGrant bool // the user's `sudo -n true` fails with the grant in place
	// first runs before the first command.
	first func()
	// onRunuser runs when the child is started.
	onRunuser func()
	// onUserCmd runs for each command the parent runs as the user (asUser), after the child.
	onUserCmd func()
}

func (f *rootRunner) Run(ctx context.Context, name string, args ...string) (string, error) {
	return f.RunInput(ctx, "", name, args...)
}

func (f *rootRunner) RunInput(ctx context.Context, stdin, name string, args ...string) (string, error) {
	if f.first != nil {
		f.first()
		f.first = nil
	}
	cmd := strings.TrimSpace(name + " " + strings.Join(args, " "))
	f.calls = append(f.calls, cmd)
	f.stdin = append(f.stdin, stdin)
	// A package manager runs through sudo unless the tests run as root: fail it either way.
	failed := name
	if name == "sudo" && len(args) > 1 { // sudo -n <command>
		failed = args[1]
	}
	if f.fail[name] || f.fail[failed] {
		// As ExecRunner: the command and its output, never stdin.
		return "", fmt.Errorf("%s: exit status 1 (failed)", cmd)
	}
	switch name {
	case "id":
		if !f.exist[args[len(args)-1]] {
			return "", errors.New("id: no such user")
		}
	case "useradd":
		if f.exist == nil {
			f.exist = map[string]bool{}
		}
		f.exist[args[len(args)-1]] = true
	case "runuser":
		if strings.HasSuffix(cmd, " -- sudo -n true") {
			if f.noGrant {
				return "", errors.New("sudo: a password is required")
			}
			return "", nil
		}
		if !slices.Contains(args, "--secrets-stdin") {
			// A parent-side command run as the user (asUser): not the child.
			if f.onUserCmd != nil {
				f.onUserCmd()
			}
			return f.userOut, f.userErr
		}
		f.ctx = ctx
		if f.onRunuser != nil {
			f.onRunuser()
		}
		if f.panics {
			panic("child exploded")
		}
		return f.child, f.childErr
	}
	return "", nil
}

func (f *rootRunner) RunStdout(ctx context.Context, name string, args ...string) (string, error) {
	return f.RunInput(ctx, "", name, args...)
}

func (f *rootRunner) LookPath(c string) bool { return c != "visudo" && !f.missing[c] }

// rootSetup is an engine running as root on Ubuntu, with a temp /etc, a fake umbra binary and
// AI directory, and a robert whose home is under the temp dir.
type rootSetup struct {
	eng   *engine
	root  string // the temp root /etc lives under
	home  string // robert's home
	state string // root's state dir
}

func newRootSetup(t *testing.T, r *rootRunner, env map[string]string) rootSetup {
	t.Helper()
	if goruntime.GOOS == "windows" {
		t.Skip("a root run hands files to another user (lchown): Linux only")
	}
	tmp := t.TempDir()
	bin := filepath.Join(tmp, "bin")
	ai := filepath.Join(tmp, "ai")
	for p, body := range map[string]string{
		filepath.Join(bin, "umbra"):               "umbra-binary",
		filepath.Join(ai, "tools", "umbra_ai.py"): "print()",
	} {
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	probe := ubuntu
	probe.env = env
	s := rootSetup{root: filepath.Join(tmp, "fsroot"), home: filepath.Join(tmp, "home", "robert"), state: filepath.Join(tmp, "root-state")}
	eng, err := NewEngine(Options{
		Probe: probe, Runner: r,
		HomeDir: filepath.Join(tmp, "root-home"), StateDir: s.state,
		Root: s.root, SelfPath: filepath.Join(bin, "umbra"), AIDir: ai,
	})
	if err != nil {
		t.Fatal(err)
	}
	s.eng = eng.(*engine)
	// The system knows robert once he exists (useradd ran, or the test says so).
	s.eng.lookupUser = func(name string) (sysuser.Account, error) {
		if name != "robert" || !r.exist[name] {
			return sysuser.Account{}, errors.New("unknown user")
		}
		return sysuser.Account{Name: name, Home: s.home, UID: os.Getuid(), GID: os.Getgid()}, nil
	}
	return s
}

func withRobert() umbra.SetupManifest {
	m := minimal()
	m.User = &umbra.SetupUser{Name: "robert", Create: true}
	return m
}

var robertSecrets = umbra.SetupSecrets{UserPassword: "pw-XYZ", JiraToken: "jira-tok-123", JiraEmail: "robert@example.com"}

// childOutput is what a child `umbra setup --events` prints: two events, then its report.
func childOutput(t *testing.T, stages ...umbra.StageName) string {
	t.Helper()
	var b strings.Builder
	for _, ev := range []umbra.Event{
		{Phase: "tools", ActionID: "tool:mise:fd", Status: "ok", Message: "fd"},
		{Phase: "configs", Status: "ok", Message: "3 changed, 0 unchanged"},
	} {
		raw, _ := json.Marshal(map[string]any{"event": ev})
		b.Write(append(raw, '\n'))
	}
	rep := umbra.SetupReport{Mode: umbra.ModePersonal, Manifest: withRobert(), OK: true}
	for _, n := range stages {
		rep.Stages = append(rep.Stages, umbra.StageResult{Name: n, Status: umbra.StageOK, Timed: n != umbra.StageDetect, Seconds: 2, Counts: map[string]int{"child": 1}})
	}
	raw, _ := json.Marshal(map[string]any{"report": rep})
	b.Write(append(raw, '\n'))
	return b.String()
}

func TestRootWithoutUserIsRefused(t *testing.T) {
	r := &rootRunner{}
	s := newRootSetup(t, r, nil)
	rep, err := s.eng.Setup(minimal(), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	var me *ManifestError
	if !errors.As(err, &me) || err.Error() != "user: running as root needs user.name" {
		t.Fatalf("err = %v, want the manifest error", err)
	}
	if len(rep.Stages) != 0 || len(r.calls) != 0 {
		t.Fatalf("ran %v, stages %v", r.calls, rep.Stages)
	}
}

func TestSetupRemovesAStaleDropIn(t *testing.T) {
	r := &rootRunner{}
	s := newRootSetup(t, r, nil)
	stale := filepath.Join(s.root, "etc", "sudoers.d", "umbra-setup-old")
	if err := os.MkdirAll(filepath.Dir(stale), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(stale, []byte("old ALL=(ALL) NOPASSWD: ALL\n"), 0o440); err != nil {
		t.Fatal(err)
	}
	staleAtFirstCall := true
	r.first = func() { _, err := os.Stat(stale); staleAtFirstCall = err == nil }
	r.child = childOutput(t, umbra.StageBase, umbra.StageTools, umbra.StageConfig)
	if _, err := s.eng.Setup(withRobert(), umbra.SetupOptions{Mode: umbra.ModePersonal, Secrets: robertSecrets}, nil); err != nil {
		t.Fatal(err)
	}
	if len(r.calls) == 0 || staleAtFirstCall {
		t.Fatalf("the stale drop-in was there at the first command (calls %v)", r.calls)
	}
}

func TestUserStageCreatesTheUser(t *testing.T) {
	r := &rootRunner{child: childOutput(t, umbra.StageBase, umbra.StageTools, umbra.StageConfig)}
	s := newRootSetup(t, r, nil)
	rep, err := s.eng.Setup(withRobert(), umbra.SetupOptions{Mode: umbra.ModePersonal, Secrets: robertSecrets}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Contains(r.calls, "useradd -m -s /bin/bash -G sudo robert") {
		t.Fatalf("calls = %v", r.calls)
	}
	i := slices.Index(r.calls, "chpasswd")
	if i < 0 || r.stdin[i] != "robert:pw-XYZ\n" {
		t.Fatalf("chpasswd: calls %v", r.calls)
	}
	if raw, err := os.ReadFile(filepath.Join(s.home, ".local", "bin", "umbra")); err != nil || string(raw) != "umbra-binary" {
		t.Fatalf("umbra for robert: %q %v", raw, err)
	}
	if _, err := os.Stat(filepath.Join(s.home, ".local", "share", "umbra", "ai", "tools", "umbra_ai.py")); err != nil {
		t.Fatal(err)
	}
	user := rep.Stages[1]
	if user.Name != umbra.StageUser || user.Status != umbra.StageOK || !user.Timed || user.Counts["created"] != 1 {
		t.Fatalf("user stage = %+v", user)
	}
	// Not in WSL: wsl.conf is left alone.
	if _, err := os.Stat(filepath.Join(s.root, "etc", "wsl.conf")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("wsl.conf written outside WSL: %v", err)
	}
}

func TestUserStageInWSLIsUntimedAndSetsTheDefault(t *testing.T) {
	r := &rootRunner{child: childOutput(t, umbra.StageBase, umbra.StageTools, umbra.StageConfig)}
	s := newRootSetup(t, r, map[string]string{"UM_IS_WSL": "1"})
	rep, err := s.eng.Setup(withRobert(), umbra.SetupOptions{Mode: umbra.ModePersonal, Secrets: robertSecrets}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if user := rep.Stages[1]; user.Name != umbra.StageUser || user.Timed {
		t.Fatalf("user stage = %+v, want untimed", user)
	}
	if raw, _ := os.ReadFile(filepath.Join(s.root, "etc", "wsl.conf")); string(raw) != "[user]\ndefault=robert\n" {
		t.Fatalf("wsl.conf = %q", raw)
	}
}

func TestANewUserNeedsAPassword(t *testing.T) {
	r := &rootRunner{}
	s := newRootSetup(t, r, nil)
	rep, err := s.eng.Setup(withRobert(), umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err == nil || stageStatus(rep)[umbra.StageUser] != umbra.StageFailed {
		t.Fatalf("err = %v, stages = %v", err, stageStatus(rep))
	}
	for _, c := range r.calls {
		if strings.HasPrefix(c, "useradd") || strings.HasPrefix(c, "runuser") {
			t.Fatalf("ran %q with no password", c)
		}
	}
	// A failed user stage ends the run with the root's results.
	if st := stageStatus(rep); st[umbra.StageBase] != umbra.StageNotRun {
		t.Fatalf("stages = %v", st)
	}
}

// A password chpasswd would refuse is refused before useradd: no user is left without one.
func TestAMultiLinePasswordIsRefusedBeforeTheUserIsCreated(t *testing.T) {
	for _, pw := range []string{"first\nsecond", "pw\r"} {
		r := &rootRunner{}
		s := newRootSetup(t, r, nil)
		rep, err := s.eng.Setup(withRobert(), umbra.SetupOptions{Mode: umbra.ModePersonal, Secrets: umbra.SetupSecrets{UserPassword: pw}}, nil)
		if err == nil || stageStatus(rep)[umbra.StageUser] != umbra.StageFailed {
			t.Fatalf("%q: err = %v, stages = %v", pw, err, stageStatus(rep))
		}
		if strings.Contains(err.Error(), pw) {
			t.Fatalf("the error holds the password: %v", err)
		}
		for _, c := range r.calls {
			if strings.HasPrefix(c, "useradd") || strings.HasPrefix(c, "chpasswd") {
				t.Fatalf("%q: ran %q", pw, c)
			}
		}
	}
	if err := ValidUserPassword("one line"); err != nil {
		t.Fatalf("a one-line password: %v", err)
	}
	if ValidUserPassword("") == nil || ValidUserPassword("a\nb") == nil {
		t.Fatal("an empty or multi-line password passed")
	}
}

// The TUI asks the password of a user the saved manifest names but the system does not have.
func TestPlanSetupSaysWhenRootCreatesTheUser(t *testing.T) {
	r := &rootRunner{}
	s := newRootSetup(t, r, nil)
	plan, err := s.eng.PlanSetup(withRobert(), umbra.SetupOptions{Mode: umbra.ModePersonal})
	if err != nil {
		t.Fatal(err)
	}
	if !plan.NewUser {
		t.Fatal("robert does not exist: want NewUser")
	}
	r.exist = map[string]bool{"robert": true}
	if plan, err = s.eng.PlanSetup(withRobert(), umbra.SetupOptions{Mode: umbra.ModePersonal}); err != nil || plan.NewUser {
		t.Fatalf("robert exists: NewUser = %v (%v)", plan.NewUser, err)
	}
	// Not root: there is no user to create.
	eng, _ := setupEngine(t, &flakyRunner{})
	if plan, err = eng.PlanSetup(withRobert(), umbra.SetupOptions{Mode: umbra.ModePersonal}); err != nil || plan.NewUser {
		t.Fatalf("not root: NewUser = %v (%v)", plan.NewUser, err)
	}
}

func TestChildReadsTheHandoff(t *testing.T) {
	r := &flakyRunner{}
	eng, state := setupEngine(t, r)
	m := withRobert()
	rep, err := eng.Setup(m, umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err != nil || stageStatus(rep)[umbra.StageUser] != umbra.StageSkipped {
		t.Fatalf("no handoff: err=%v stages=%v", err, stageStatus(rep))
	}
	if err := os.WriteFile(filepath.Join(state, "setup", "handoff.json"), []byte(`{"name":"user","status":"ok","seconds":3,"timed":true,"counts":{"created":1}}`), 0o644); err != nil {
		t.Fatal(err)
	}
	rep, err = eng.Setup(m, umbra.SetupOptions{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if user := rep.Stages[1]; user.Status != umbra.StageOK || user.Counts["created"] != 1 {
		t.Fatalf("user stage = %+v", user)
	}
	if slices.ContainsFunc(r.calls, func(c string) bool { return strings.HasPrefix(c, "useradd") }) {
		t.Fatalf("the child ran useradd: %v", r.calls)
	}
}

// childMode is the --mode the child got ("" when none, or no child ran).
func childMode(r *rootRunner) string {
	for _, c := range r.calls {
		if strings.HasPrefix(c, "runuser ") {
			if _, m, ok := strings.Cut(c, " --mode "); ok {
				return m
			}
		}
	}
	return ""
}

func TestRootRunUsesTheUsersMode(t *testing.T) {
	// root has a Mode, robert does not exist yet: robert has none, so --mode is needed.
	r := &rootRunner{child: childOutput(t, umbra.StageBase)}
	s := newRootSetup(t, r, nil)
	if err := deploy.WriteMode(s.state, umbra.ModePersonal); err != nil {
		t.Fatal(err)
	}
	if _, err := s.eng.Setup(withRobert(), umbra.SetupOptions{Secrets: robertSecrets}, nil); !errors.Is(err, umbra.ErrNoMode) {
		t.Fatalf("err = %v, want ErrNoMode", err)
	}
	if len(r.calls) != 0 {
		t.Fatalf("ran %v before refusing", r.calls)
	}

	// root's Mode differs from --mode: not root's business, robert gets work.
	if _, err := s.eng.Setup(withRobert(), umbra.SetupOptions{Mode: umbra.ModeWork, Secrets: robertSecrets}, nil); err != nil {
		t.Fatal(err)
	}
	if m := childMode(r); m != "work" {
		t.Fatalf("child --mode = %q, want work", m)
	}

	// robert exists with a Mode: with no --mode, the child is told his.
	r2 := &rootRunner{exist: map[string]bool{"robert": true}, child: childOutput(t, umbra.StageBase)}
	s2 := newRootSetup(t, r2, nil)
	if err := deploy.WriteMode(s2.state, umbra.ModePersonal); err != nil {
		t.Fatal(err)
	}
	if err := deploy.WriteMode(filepath.Join(s2.home, ".local", "state", "umbra"), umbra.ModeWork); err != nil {
		t.Fatal(err)
	}
	if _, err := s2.eng.Setup(withRobert(), umbra.SetupOptions{Secrets: robertSecrets}, nil); err != nil {
		t.Fatal(err)
	}
	if m := childMode(r2); m != "work" {
		t.Fatalf("child --mode = %q, want robert's work", m)
	}
}

func TestCreateFalseStillGetsSudo(t *testing.T) {
	r := &rootRunner{exist: map[string]bool{"robert": true}, missing: map[string]bool{"sudo": true}, child: childOutput(t, umbra.StageBase)}
	s := newRootSetup(t, r, nil)
	m := withRobert()
	m.User.Create = false
	if _, err := s.eng.Setup(m, umbra.SetupOptions{Mode: umbra.ModePersonal}, nil); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(r.calls, func(c string) bool { return strings.HasSuffix(c, "install -y --no-install-recommends sudo") }) {
		t.Fatalf("sudo not installed: %v", r.calls)
	}
	if slices.ContainsFunc(r.calls, func(c string) bool { return strings.HasPrefix(c, "useradd") || c == "chpasswd" }) {
		t.Fatalf("create:false touched the user: %v", r.calls)
	}

	// A missing user stays an error, and nothing is handed over.
	r = &rootRunner{}
	s = newRootSetup(t, r, nil)
	rep, err := s.eng.Setup(m, umbra.SetupOptions{Mode: umbra.ModePersonal}, nil)
	if err == nil || !strings.Contains(err.Error(), "does not exist") || stageStatus(rep)[umbra.StageUser] != umbra.StageFailed {
		t.Fatalf("err = %v, stages = %v", err, stageStatus(rep))
	}
	if slices.ContainsFunc(r.calls, func(c string) bool { return strings.HasPrefix(c, "useradd") || strings.HasPrefix(c, "runuser") }) {
		t.Fatalf("calls = %v", r.calls)
	}
}

func TestUserStageCopiesTheRunningBinary(t *testing.T) {
	r := &rootRunner{child: childOutput(t, umbra.StageBase)}
	s := newRootSetup(t, r, nil)
	// A binary not named umbra, with umbra-tui beside it.
	dir := t.TempDir()
	self := filepath.Join(dir, "umbra_linux_amd64")
	if err := os.WriteFile(self, []byte("self"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "umbra-tui"), []byte("tui"), 0o755); err != nil {
		t.Fatal(err)
	}
	s.eng.opts.SelfPath = self
	if _, err := s.eng.Setup(withRobert(), umbra.SetupOptions{Mode: umbra.ModePersonal, Secrets: robertSecrets}, nil); err != nil {
		t.Fatal(err)
	}
	for name, want := range map[string]string{"umbra": "self", "umbra-tui": "tui"} {
		if raw, err := os.ReadFile(filepath.Join(s.home, ".local", "bin", name)); err != nil || string(raw) != want {
			t.Fatalf("%s = %q %v, want %q", name, raw, err, want)
		}
	}

	// No SelfPath: the user stage fails and says why.
	r = &rootRunner{}
	s = newRootSetup(t, r, nil)
	s.eng.opts.SelfPath = ""
	rep, err := s.eng.Setup(withRobert(), umbra.SetupOptions{Mode: umbra.ModePersonal, Secrets: robertSecrets}, nil)
	if err == nil || !strings.Contains(err.Error(), "running umbra") || stageStatus(rep)[umbra.StageUser] != umbra.StageFailed {
		t.Fatalf("err = %v, stages = %v", err, stageStatus(rep))
	}
}

func TestNoAIDirIsAWarningAndPending(t *testing.T) {
	r := &rootRunner{child: childOutput(t, umbra.StageBase)}
	s := newRootSetup(t, r, nil)
	s.eng.opts.AIDir = ""
	var warned bool
	rep, err := s.eng.Setup(withRobert(), umbra.SetupOptions{Mode: umbra.ModePersonal, Secrets: robertSecrets}, func(ev umbra.Event) {
		warned = warned || (ev.Phase == "user" && ev.Status == "warn")
	})
	if err != nil {
		t.Fatal(err)
	}
	if !warned || !slices.ContainsFunc(rep.Pending, func(p string) bool { return strings.Contains(p, "AI directory") }) {
		t.Fatalf("warned=%v pending=%v", warned, rep.Pending)
	}
	raw, _ := os.ReadFile(filepath.Join(s.home, ".local", "state", "umbra", "setup", "report.json"))
	if !strings.Contains(string(raw), "AI directory") {
		t.Fatalf("report.json lacks the pending entry: %s", raw)
	}
}

func TestRootUntilUserDoesNotHandOver(t *testing.T) {
	r := &rootRunner{child: childOutput(t, umbra.StageBase)}
	s := newRootSetup(t, r, nil)
	rep, err := s.eng.Setup(withRobert(), umbra.SetupOptions{Mode: umbra.ModePersonal, Secrets: robertSecrets, Until: umbra.StageUser}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if slices.ContainsFunc(r.calls, func(c string) bool { return strings.HasPrefix(c, "runuser") }) {
		t.Fatalf("handed over: %v", r.calls)
	}
	st := stageStatus(rep)
	if st[umbra.StageUser] != umbra.StageOK || st[umbra.StageBase] != umbra.StageNotRun {
		t.Fatalf("stages = %v", st)
	}
	if _, err := os.Stat(filepath.Join(s.root, "etc", "sudoers.d", "zz-umbra-setup-robert")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a grant without a handoff: %v", err)
	}

	// --until tools hands over, and the child stops at tools.
	r = &rootRunner{child: childOutput(t, umbra.StageBase, umbra.StageTools)}
	s = newRootSetup(t, r, nil)
	if _, err := s.eng.Setup(withRobert(), umbra.SetupOptions{Mode: umbra.ModePersonal, Secrets: robertSecrets, Until: umbra.StageTools}, nil); err != nil {
		t.Fatal(err)
	}
	if !slices.ContainsFunc(r.calls, func(c string) bool { return strings.Contains(c, " --until tools ") }) {
		t.Fatalf("calls = %v", r.calls)
	}
}

func TestUserStageEnsuresRunuserForTheHandoff(t *testing.T) {
	isInstall := func(c string) bool {
		return strings.HasSuffix(c, "install -y --no-install-recommends util-linux")
	}
	r := &rootRunner{missing: map[string]bool{"runuser": true}, child: childOutput(t, umbra.StageBase)}
	s := newRootSetup(t, r, nil)
	if _, err := s.eng.Setup(withRobert(), umbra.SetupOptions{Mode: umbra.ModePersonal, Secrets: robertSecrets}, nil); err != nil {
		t.Fatal(err)
	}
	if n := len(filterCalls(r.calls, isInstall)); n != 1 {
		t.Fatalf("util-linux installs = %d: %v", n, r.calls)
	}

	// No handoff (--until user): runuser is not needed, nothing is installed.
	r = &rootRunner{missing: map[string]bool{"runuser": true}}
	s = newRootSetup(t, r, nil)
	if _, err := s.eng.Setup(withRobert(), umbra.SetupOptions{Mode: umbra.ModePersonal, Secrets: robertSecrets, Until: umbra.StageUser}, nil); err != nil {
		t.Fatal(err)
	}
	if got := filterCalls(r.calls, isInstall); len(got) != 0 {
		t.Fatalf("installed without a handoff: %v", got)
	}

	// A failed install fails the run before the handoff: no grant, no child.
	r = &rootRunner{missing: map[string]bool{"runuser": true}, fail: map[string]bool{"apt-get": true}}
	s = newRootSetup(t, r, nil)
	_, err := s.eng.Setup(withRobert(), umbra.SetupOptions{Mode: umbra.ModePersonal, Secrets: robertSecrets}, nil)
	if err == nil || !strings.Contains(err.Error(), "runuser") {
		t.Fatalf("err = %v", err)
	}
	if slices.ContainsFunc(r.calls, func(c string) bool { return strings.HasPrefix(c, "runuser ") }) {
		t.Fatalf("handed over without runuser: %v", r.calls)
	}
	if _, err := os.Stat(s.dropIn()); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("a grant was left: %v", err)
	}
}

func filterCalls(calls []string, keep func(string) bool) []string {
	var out []string
	for _, c := range calls {
		if keep(c) {
			out = append(out, c)
		}
	}
	return out
}
